// Command mutate runs mutation tests: it changes one operator at a time in the
// files given, runs go test against each mutant through an overlay, so the tree
// is never written, and reports which mutants the tests kill
// (0011-PLAN-engine-tests.md, D5). It reports and never gates.
//
// An interrupt or SIGTERM stops a run: the go commands running are ended, no
// other mutant runs, the temporary files are removed, and no report is written
// (0019-PLAN-idioms-performance.md, D11).
//
// Usage, in cmd/generate:
//
//	go run ./internal/mutate [-dir module] [-files glob,...] [-pkgs pattern] [-skip regexp] [-only file:line:col,...] [-only-file file] [-list] [-select module|closure] [-last pattern] [-n count] [-seed n] [-j count] [-timeout d] [-timeout-floor d] [-min-free size] [-o report.json]
//
// With -select=closure a mutant is tested only by the test packages whose
// test binary holds its package, in stages: its own package's tests, then the
// rest of that closure but the packages -last names, then those. The first
// stage that kills, times out or does not build decides the mutant; it
// survives only when every stage passes. One deadline spans the stages, and
// each stage's go test -timeout is ten times the clean time of its slowest
// package, between -timeout-floor and -timeout (rows F01 to F12 of
// 0003-MADR-fast-mutation-runs.md).
//
// Before any mutant, a run hashes the paths and git blob ids of the tracked
// files of -dir, and refuses a tree with uncommitted changes to them, a
// directory with no tracked file and any git error; it runs -pkgs once unmutated and
// refuses a tree whose tests fail, and gives every go command a build cache
// of its own under the run's work directory, removed at the end. Before each
// mutant it checks the free space of that volume against -min-free. Its first
// output line is "mutate: method ..." with the run's method and tree
// (0003-MADR-fast-mutation-runs.md, rows F13, F16, F17, F28, F29).
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math/bits"
	"math/rand/v2"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The test selections: the whole of -pkgs for each mutant (the default and
// the reference method), or the mutated package's reverse test dependencies
// in stages (0003-MADR-fast-mutation-runs.md, rows F01 to F12).
const (
	selModule  = "module"
	selClosure = "closure"
)

// defaultFloor is the least scaled timeout unless -timeout-floor says
// otherwise (row F12 of 0003-MADR-fast-mutation-runs.md, owner ruling case 6).
const defaultFloor = "2m"

// config is the tool's flags, and the seams the tests replace.
type config struct {
	dir      string // the module to test
	files    string // comma-separated globs relative to dir; "" is every non-test file of pkgs
	pkgs     string // the packages go test runs
	skip     string // go test -skip: tests not run
	only     string // comma-separated file:line:col sites to run instead of a sample
	onlyFile string // a file of sites, split by newlines or commas, meaning what only means
	list     bool   // print every site and run nothing
	sel      string // the test selection; "" is selModule
	last     string // the packages tested last under selClosure, space-separated patterns
	n        int    // mutants to run, 0 for all
	jobs     int    // mutants run at once
	seed     uint64 // the sample's seed
	timeout  string // per mutant, as go test -timeout: the cap
	floor    string // the least scaled timeout; "" is defaultFloor, or timeout when that is less
	minFree  uint64 // bytes the work volume must keep free before each mutant; 0 checks nothing
	wait     time.Duration
	floorD   time.Duration
	out      string // the JSON report; "" is a new file in os.TempDir()
	plan     *plan  // the stages under selClosure, computed once per run

	progress  io.Writer                                                        // progress lines; nil is os.Stderr
	command   func(ctx context.Context, name string, args ...string) *exec.Cmd // nil is exec.CommandContext
	freeSpace func(path string) (uint64, error)                                // nil is diskFree
	deadline  func(ctx context.Context) (context.Context, context.CancelFunc)  // the deadline of the pre-flight's commands and of each mutant; nil is the timeout plus grace
	env       []string                                                         // variables every go test command adds to the inherited environment
}

// method is a run's method and tree, as the first output line and the
// report's method object give them (rows F16, F17 and F44).
type method struct {
	Select  string `json:"select"`
	Last    string `json:"last"`
	Jobs    string `json:"j"`
	Timeout string `json:"timeout"`
	Floor   string `json:"floor"`
	Skip    string `json:"skip"`
	Tree    string `json:"tree"`
	GOOS    string `json:"goos"`
	Go      string `json:"go"`
}

// line returns the method as the log's first line.
func (m method) line() string {
	var w strings.Builder
	w.WriteString("mutate: method")
	for _, f := range [][2]string{
		{"select", m.Select}, {"last", m.Last}, {"j", m.Jobs}, {"timeout", m.Timeout}, {"floor", m.Floor},
		{"skip", m.Skip}, {"tree", m.Tree}, {"goos", m.GOOS}, {"go", m.Go},
	} {
		v := f[1]
		if strings.ContainsAny(v, " \t\"'\\") {
			v = strconv.Quote(v)
		}
		fmt.Fprintf(&w, " %s=%s", f[0], v)
	}
	return w.String()
}

// report is the JSON report.
type report struct {
	Dir     string                    `json:"dir"`
	Pkgs    string                    `json:"pkgs"`
	Skip    string                    `json:"skip,omitempty"`
	Sites   int                       `json:"sites"`
	Seed    uint64                    `json:"seed"`
	Method  method                    `json:"method"`
	Mutants []result                  `json:"mutants"`
	Counts  map[string]map[string]int `json:"counts"`
	// Clean is each test package's time, in seconds, in the unmutated
	// pre-flight: the base of a stage's scaled timeout (row F12).
	Clean map[string]float64 `json:"clean,omitempty"`
	path  string
}

func main() {
	var cfg config
	var minFree string
	flag.StringVar(&cfg.dir, "dir", ".", "the module to test")
	flag.StringVar(&cfg.files, "files", "", "files to mutate, comma-separated globs relative to -dir; default every non-test .go file of -pkgs")
	flag.StringVar(&cfg.pkgs, "pkgs", "./...", "packages to test")
	flag.StringVar(&cfg.skip, "skip", "", "go test -skip: tests not run against the mutants")
	flag.StringVar(&cfg.only, "only", "", "run only these sites, file:line:col as a report lists them, comma-separated")
	flag.StringVar(&cfg.onlyFile, "only-file", "", "run only the sites this file names, file:line:col split by newlines or commas")
	flag.BoolVar(&cfg.list, "list", false, "print every site as file:line:col op orig -> repl and run nothing")
	flag.StringVar(&cfg.sel, "select", selModule, "the tests each mutant runs: module (all of -pkgs) or closure (the test packages that hold its package, in stages)")
	flag.StringVar(&cfg.last, "last", "", "under -select=closure, the packages tested in the last stage, space-separated patterns")
	flag.IntVar(&cfg.n, "n", 0, "mutants to run, sampled with -seed; 0 runs all")
	flag.IntVar(&cfg.jobs, "j", 1, "mutants run at once, each through its own overlay")
	flag.Uint64Var(&cfg.seed, "seed", 1, "the sample's seed")
	flag.StringVar(&cfg.timeout, "timeout", "20m", "go test -timeout for each mutant, and the cap of a scaled timeout")
	flag.StringVar(&cfg.floor, "timeout-floor", "", "the least scaled timeout; default "+defaultFloor+", or -timeout when that is less")
	flag.StringVar(&minFree, "min-free", "5GiB", "free space the work volume must keep before each mutant; 0 checks nothing")
	flag.StringVar(&cfg.out, "o", "", "the JSON report; default a new file in the temporary directory")
	flag.Parse()
	var err error
	if cfg.minFree, err = parseSize(minFree); err != nil {
		fmt.Fprintln(os.Stderr, "mutate: -min-free:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	_, err = run(ctx, cfg, os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}

// parseSize reads a byte count with an optional KiB, MiB, GiB or TiB suffix,
// and refuses one that does not fit in 64 bits.
func parseSize(s string) (uint64, error) {
	orig := s
	mult := uint64(1)
	for i, suf := range []string{"KiB", "MiB", "GiB", "TiB"} {
		if n, ok := strings.CutSuffix(s, suf); ok {
			s, mult = n, 1<<(10*(i+1))
			break
		}
	}
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, err
	}
	hi, lo := bits.Mul64(n, mult)
	if hi != 0 {
		return 0, fmt.Errorf("%s is more than 64 bits of bytes", orig)
	}
	return lo, nil
}

// resolve fills cfg's defaults and checks its flags.
func (cfg *config) resolve() error {
	if cfg.sel == "" {
		cfg.sel = selModule
	}
	switch cfg.sel {
	case selModule:
		if cfg.last != "" {
			return fmt.Errorf("-last %s needs -select=%s", cfg.last, selClosure)
		}
	case selClosure:
	default:
		return fmt.Errorf("-select=%s: want %s or %s", cfg.sel, selModule, selClosure)
	}
	wait, err := time.ParseDuration(cfg.timeout)
	if err != nil {
		return fmt.Errorf("-timeout: %w", err)
	}
	cfg.wait = wait
	if cfg.floor == "" {
		cfg.floor = defaultFloor
		if wait < 2*time.Minute {
			cfg.floor = cfg.timeout
		}
	}
	floor, err := time.ParseDuration(cfg.floor)
	if err != nil {
		return fmt.Errorf("-timeout-floor: %w", err)
	}
	if floor > wait {
		return fmt.Errorf("-timeout-floor %s is above -timeout %s", cfg.floor, cfg.timeout)
	}
	cfg.floorD = floor
	if cfg.only != "" && cfg.onlyFile != "" {
		return errors.New("-only and -only-file name sites twice; give one")
	}
	if cfg.progress == nil {
		cfg.progress = os.Stderr
	}
	return nil
}

// cmd returns the command that runs name with args, through the seam.
func (cfg *config) cmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	if cfg.command != nil {
		return cfg.command(ctx, name, args...)
	}
	return exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the go and git commands, with the tool's own arguments.
}

// checkFree returns an error once the volume holding dir has less than
// cfg.minFree bytes free, or its free space cannot be read.
func (cfg *config) checkFree(dir string) error {
	if cfg.minFree == 0 {
		return nil
	}
	free := cfg.freeSpace
	if free == nil {
		free = diskFree
	}
	n, err := free(dir)
	if err != nil {
		return fmt.Errorf("free space of %s: %w", dir, err)
	}
	if n < cfg.minFree {
		return fmt.Errorf("free space %d bytes on the work volume is below -min-free %d bytes", n, cfg.minFree)
	}
	return nil
}

// readOnlyFile returns the sites a -only-file names, comma-separated as -only
// takes them.
func readOnlyFile(name string) (string, error) {
	b, err := os.ReadFile(name) //nolint:gosec // G304: the -only-file the caller names.
	if err != nil {
		return "", fmt.Errorf("-only-file: %w", err)
	}
	return strings.Join(strings.FieldsFunc(string(b), func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}), ","), nil
}

// stopped returns the run's stop error once ctx has ended, or err.
func stopped(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("stopped: %w", context.Cause(ctx))
	}
	return err
}

// run mutates the files of cfg, runs each mutant, writes the report, and
// prints a summary that lists each survivor to w. Once ctx ends it runs no
// more mutants and returns its cause. With cfg.list it prints every site to w
// instead, runs nothing and returns no report.
func run(ctx context.Context, cfg config, w io.Writer) (*report, error) {
	if err := cfg.resolve(); err != nil {
		return nil, err
	}
	files, err := listFiles(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var all []site
	srcs := map[string][]byte{}
	for _, f := range files {
		src, err := os.ReadFile(filepath.Join(cfg.dir, filepath.FromSlash(f)))
		if err != nil {
			return nil, err
		}
		ss, err := sites(f, src)
		if err != nil {
			return nil, err
		}
		srcs[f] = src
		all = append(all, ss...)
	}
	if cfg.list {
		for _, s := range all {
			if _, err := fmt.Fprintf(w, "%s:%d:%d %s %s -> %s\n", s.File, s.Line, s.Col, s.Op, s.Orig, s.Repl); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	chosen := sample(all, cfg.n, cfg.seed)
	only := cfg.only
	if cfg.onlyFile != "" {
		if only, err = readOnlyFile(cfg.onlyFile); err != nil {
			return nil, err
		}
	}
	if only != "" {
		if chosen, err = pick(all, only); err != nil {
			return nil, err
		}
	}
	m := method{Select: cfg.sel, Last: cfg.last, Jobs: strconv.Itoa(max(cfg.jobs, 1)), Timeout: cfg.timeout, Floor: cfg.floor, Skip: cfg.skip, GOOS: runtime.GOOS}
	if m.Tree, err = treeHash(ctx, cfg); err != nil {
		return nil, stopped(ctx, err)
	}
	if m.Go, err = goVersion(ctx, cfg); err != nil {
		return nil, stopped(ctx, err)
	}
	work, err := os.MkdirTemp("", "mutate-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work) //nolint:errcheck // a temporary directory.
	cache := filepath.Join(work, "gocache")
	if err := os.Mkdir(cache, 0o700); err != nil {
		return nil, err
	}
	cfg.env = []string{"GOCACHE=" + cache}
	if _, err := fmt.Fprintln(cfg.progress, m.line()); err != nil {
		return nil, err
	}
	if cfg.sel == selClosure {
		if cfg.plan, err = computePlan(ctx, cfg, chosen); err != nil {
			return nil, stopped(ctx, err)
		}
	}
	clean, err := preflight(ctx, cfg, chosen)
	if err != nil {
		return nil, stopped(ctx, err)
	}
	if cfg.plan != nil {
		cfg.plan.clean = clean
	}
	rep := &report{Dir: cfg.dir, Pkgs: cfg.pkgs, Skip: cfg.skip, Sites: len(all), Seed: cfg.seed, Method: m, Counts: map[string]map[string]int{}}
	if len(clean) > 0 {
		rep.Clean = map[string]float64{}
		for pkg, d := range clean {
			rep.Clean[pkg] = d.Seconds()
		}
	}
	if rep.Mutants, err = runAll(ctx, cfg, work, chosen, srcs); err != nil {
		return nil, fmt.Errorf("stopped: %w", err)
	}
	for _, r := range rep.Mutants {
		pkg := path.Dir(r.File)
		if rep.Counts[pkg] == nil {
			rep.Counts[pkg] = map[string]int{}
		}
		rep.Counts[pkg][r.Outcome]++
	}
	if err := writeReport(rep, cfg.out); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(w, summary(rep)); err != nil {
		return nil, err
	}
	return rep, nil
}

// worker runs start for each mutant received from next until next closes. A
// mutant received once ctx has ended is not started: the hand-over and the end
// can be ready at once, and the dispatcher's select then picks either.
func worker(ctx context.Context, next <-chan int, start func(i int)) {
	for i := range next {
		if ctx.Err() != nil {
			continue
		}
		start(i)
	}
}

// runAll runs the mutants of chosen, cfg.jobs at a time, and returns their
// results in the order of chosen. Each mutant has its own file and overlay in
// work, so mutants run at once do not meet. Before each mutant starts, the
// free space of work's volume is checked against cfg.minFree. Once ctx ends,
// or the space is short, the mutants running are ended and no other starts,
// one already handed to a worker included; a mutant not started keeps a zero
// result, and the cause is returned.
func runAll(ctx context.Context, cfg config, work string, chosen []site, srcs map[string][]byte) ([]result, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	progress := cfg.progress
	if progress == nil {
		progress = os.Stderr
	}
	out := make([]result, len(chosen))
	next := make(chan int)
	var mu sync.Mutex
	done := 0
	var wg sync.WaitGroup
	for range max(cfg.jobs, 1) {
		wg.Go(func() {
			worker(ctx, next, func(i int) {
				s := chosen[i]
				r := runMutant(ctx, cfg, work, i, s, srcs[s.File])
				out[i] = r
				mu.Lock()
				done++
				if _, err := fmt.Fprintf(progress, "[%d/%d] %s:%d:%d %s %s -> %s: %s (%.1fs)\n", done, len(chosen), r.File, r.Line, r.Column, r.Operator, r.Original, r.Mutant, r.Outcome, r.Seconds); err != nil {
					cancel(fmt.Errorf("progress line: %w", err))
				}
				mu.Unlock()
			})
		})
	}
	for i := range chosen {
		if ctx.Err() != nil {
			break
		}
		if err := cfg.checkFree(work); err != nil {
			cancel(err)
			break
		}
		select {
		case next <- i:
		case <-ctx.Done():
		}
	}
	close(next)
	wg.Wait()
	if ctx.Err() != nil {
		return out, context.Cause(ctx)
	}
	return out, nil
}

// listFiles returns the files to mutate, relative to cfg.dir with forward
// slashes: the matches of cfg.files, or every non-test Go file of cfg.pkgs.
func listFiles(ctx context.Context, cfg config) ([]string, error) {
	var out []string
	if cfg.files == "" {
		cmd := cfg.cmd(ctx, "go", append([]string{"list", "-f", `{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}`}, strings.Fields(cfg.pkgs)...)...)
		cmd.Dir = cfg.dir
		b, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		root, err := filepath.Abs(cfg.dir)
		if err != nil {
			return nil, err
		}
		for p := range strings.FieldsSeq(string(b)) {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return nil, err
			}
			out = append(out, filepath.ToSlash(rel))
		}
	}
	for g := range strings.SplitSeq(cfg.files, ",") {
		if g = strings.TrimSpace(g); g == "" {
			continue
		}
		matches, err := filepath.Glob(filepath.Join(cfg.dir, filepath.FromSlash(g)))
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("-files %s matches no file", g)
		}
		for _, m := range matches {
			if strings.HasSuffix(m, ".go") && !strings.HasSuffix(m, "_test.go") {
				rel, err := filepath.Rel(cfg.dir, m)
				if err != nil {
					return nil, err
				}
				out = append(out, filepath.ToSlash(rel))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// sample returns n of all, chosen with seed and kept in file order, or all
// when n is 0 or not less than their number.
func sample(all []site, n int, seed uint64) []site {
	if n <= 0 || n >= len(all) {
		return all
	}
	picked := rand.New(rand.NewPCG(seed, 0)).Perm(len(all))[:n] //nolint:gosec // G404: a reproducible sample, not a secret.
	slices.Sort(picked)
	out := make([]site, 0, n)
	for _, i := range picked {
		out = append(out, all[i])
	}
	return out
}

// pick returns the sites of all that only names, as file:line:col, in file
// order, or an error naming one that is not a site.
func pick(all []site, only string) ([]site, error) {
	want := map[string]bool{}
	for s := range strings.SplitSeq(only, ",") {
		if s = strings.TrimSpace(s); s != "" {
			want[s] = true
		}
	}
	var out []site
	for _, s := range all {
		k := fmt.Sprintf("%s:%d:%d", s.File, s.Line, s.Col)
		if want[k] {
			out = append(out, s)
			delete(want, k)
		}
	}
	if len(want) > 0 {
		return nil, fmt.Errorf("-only names no site at %s", strings.Join(slices.Sorted(maps.Keys(want)), ", "))
	}
	return out, nil
}

// writeReport writes rep as indented JSON to out, or to a new file in the
// temporary directory, and records its path.
func writeReport(rep *report, out string) error {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if out == "" {
		f, err := os.CreateTemp("", "mutate-*.json")
		if err != nil {
			return err
		}
		out = f.Name()
		if err := f.Close(); err != nil {
			return err
		}
	}
	rep.path = out
	return os.WriteFile(out, append(b, '\n'), 0o600)
}

// summary returns the counts by package and outcome, and each survivor.
func summary(rep *report) string {
	var w strings.Builder
	fmt.Fprintf(&w, "mutate: %d of %d sites run; report %s\n", len(rep.Mutants), rep.Sites, rep.path)
	for _, pkg := range slices.Sorted(func(yield func(string) bool) {
		for k := range rep.Counts {
			if !yield(k) {
				return
			}
		}
	}) {
		c := rep.Counts[pkg]
		fmt.Fprintf(&w, "  %-24s killed %d, survived %d, invalid %d, timeout %d\n", pkg, c[killed], c[survived], c[invalid], c[timedOut])
	}
	var surv []result
	for _, r := range rep.Mutants {
		if r.Outcome == survived {
			surv = append(surv, r)
		}
	}
	slices.SortFunc(surv, func(a, b result) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	if len(surv) > 0 {
		w.WriteString("survived:\n")
	}
	for _, r := range surv {
		fmt.Fprintf(&w, "  %s:%d:%d %s %s -> %s\n", r.File, r.Line, r.Column, r.Operator, r.Original, r.Mutant)
	}
	return w.String()
}
