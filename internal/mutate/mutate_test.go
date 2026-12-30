package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestMain replaces the run's hang guard, the timeout plus grace, with a
// deadline that never ends: no clock decides a test of this package, however
// slow the host. A test of a deadline ends it itself through the deadline seam.
// go test's own -timeout still ends a hang. The replacement records the duration
// each guard asked for, for a run whose context carries a guardLog.
func TestMain(m *testing.M) {
	withTimeout = func(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
		if l, ok := ctx.Value(guardKey{}).(*guardLog); ok {
			l.add(d)
		}
		return context.WithCancel(ctx)
	}
	os.Exit(m.Run())
}

// productionGuard is withTimeout as a real run has it: a package variable is
// initialized before TestMain replaces it.
var productionGuard = withTimeout

// guardKey is the context key of a run's guardLog.
type guardKey struct{}

// guardLog holds the durations a run's guards asked for.
type guardLog struct {
	mu    sync.Mutex
	asked []time.Duration
}

func (l *guardLog) add(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, d)
}

func (l *guardLog) durations() []time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.asked)
}

// TestSites lists the operator sites of a fixture and checks each mutant's
// line: one change at the site, the rest of the file as it was.
func TestSites(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("testdata", "ops.go"))
	if err != nil {
		t.Fatal(err)
	}
	ss, err := sites("ops.go", src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`4:11 eq-neq == -> !=`,
		`4:16 and-or || -> &&`,
		`4:21 eq-neq != -> ==`,
		`4:26 and-or && -> ||`,
		`4:31 boundary < -> <=`,
		`8:11 boundary <= -> <`,
		`8:16 and-or && -> ||`,
		`8:21 boundary > -> >=`,
		`8:25 and-or || -> &&`,
		`8:30 boundary >= -> >`,
		`12:11 plus-minus-one + 1 -> - 1`,
		`12:15 plus-minus-one - 1 -> + 1`,
		`16:9 true-false true -> false`,
		`16:15 true-false false -> true`,
		`21:10 return-error nil -> errors.New("mutant")`,
		`23:29 return-error nil -> errors.New("mutant")`,
		`35:8 eq-neq == -> !=`,
		`36:4 continue-break continue -> break`,
		`38:8 eq-neq == -> !=`,
		`39:4 continue-break break -> continue`,
	}
	var got []string
	for _, s := range ss {
		got = append(got, fmt.Sprintf("%d:%d %s %s -> %s", s.Line, s.Col, s.Op, s.Orig, s.Repl))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sites:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	lines := strings.Split(string(src), "\n")
	for _, s := range ss {
		out, err := mutant("ops.go", src, s)
		if err != nil {
			t.Fatalf("%d:%d: %v", s.Line, s.Col, err)
		}
		mutated := strings.Split(string(out), "\n")
		if s.Op == "return-error" {
			// The import of errors adds two lines after the package clause.
			if !strings.Contains(string(out), "import \"errors\"") {
				t.Errorf("%d:%d: no import of errors:\n%s", s.Line, s.Col, out)
			}
			mutated = append(mutated[:2], mutated[4:]...)
		}
		if len(mutated) != len(lines) {
			t.Fatalf("%d:%d: %d lines, want %d:\n%s", s.Line, s.Col, len(mutated), len(lines), out)
		}
		for i := range lines {
			changed := lines[i] != mutated[i]
			if changed != (i == s.Line-1) {
				t.Errorf("%d:%d: line %d is %q, was %q", s.Line, s.Col, i+1, mutated[i], lines[i])
			}
		}
		if line := mutated[s.Line-1]; !strings.Contains(line, s.Repl) {
			t.Errorf("%d:%d: line %q lacks %q", s.Line, s.Col, line, s.Repl)
		}
	}
}

// moduleFiles is a module with one source file and two tests. Its mutants
// cover every outcome: a bound of Sum that TestSum catches (killed), the
// equality of the untested IsZero (survived), a break outside a loop made a
// continue (invalid), and Sum's step made - 1, which never ends (timeout).
var moduleFiles = map[string]string{
	"go.mod": "module example.com/m\n\ngo 1.27.5\n",
	"m.go": `package m

// Sum returns 0+1+...+(n-1).
func Sum(n int) int {
	s := 0
	for i := 0; i < n; i = i + 1 {
		s += i
	}
	return s
}

// IsZero reports whether x is 0.
func IsZero(x int) bool { return x == 0 }

// Skip returns x.
func Skip(x int) int {
	switch x {
	case 0:
		break
	}
	return x
}
`,
	"m_test.go": `package m

import "testing"

func TestSum(t *testing.T) {
	if Sum(3) != 3 {
		t.Fatal(Sum(3))
	}
}

func TestSkip(t *testing.T) {
	if Skip(0) != 0 {
		t.Fatal(Skip(0))
	}
}
`,
}

// The go test -timeout of the fixtures' runs. No deadline of the run ends a go
// command in these tests (TestMain), so -timeout is the one clock left around a
// fixture's tests. A run expected to finish gets bounds far above what it takes.
// They are a hang guard, not a proof: the package test binary's own -timeout
// (the Makefile's TEST_TIMEOUT, shorter in CI) can end the run first.
// A mutant that hangs gets hangTimeout on its own command (shortHangs): the
// timeout is what its case tests. It is long enough for what a case does before
// it hangs, such as leaving its marker.
const (
	finishFloor   = "10m"
	finishTimeout = "20m"
	hangTimeout   = "30s"
)

// hang names a mutant that hangs a test: a line only its mutated file holds,
// the package argument of the go test command that runs the hanging test, and
// that test, which -skip may leave out.
type hang struct{ line, pkg, test string }

var (
	hangSum  = hang{"i = i - 1", "./...", "TestSum"} // moduleFiles' Sum
	hangSpin = hang{"n = n + 1", pkgA, "TestA"}      // siteSpin
	// siteNext is killed by a's test in stage 1. b's test would hang on it,
	// which only a run that goes on after the kill shows (row F10).
	hangNext = hang{"return n - 1", pkgB, "TestB"}
)

// commandFunc is config.command.
type commandFunc = func(ctx context.Context, name string, args ...string) *exec.Cmd

// shortHangs returns next, with -timeout set to hangTimeout on each go test
// command that would run one of hangs. next is given the run's own arguments,
// so a recorder records those.
func shortHangs(next commandFunc, hangs ...hang) commandFunc {
	return func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := next(ctx, name, args...)
		overlay := overlayOf(args)
		if name != "go" || args[0] != "test" || overlay == "" {
			return cmd
		}
		for _, h := range hangs {
			if slices.Contains(args, h.pkg) && flagOf(args, "-skip=") != h.test && strings.Contains(mutatedBy(overlay), h.line) {
				for i, a := range cmd.Args {
					if strings.HasPrefix(a, "-timeout=") {
						cmd.Args[i] = "-timeout=" + hangTimeout
					}
				}
			}
		}
		return cmd
	}
}

// mutatedBy returns the mutated file an overlay puts in place, or "" when it
// cannot be read, and the mutant then keeps the run's -timeout.
func mutatedBy(overlay string) string {
	var o struct{ Replace map[string]string }
	b, err := os.ReadFile(overlay)
	if err != nil || json.Unmarshal(b, &o) != nil {
		return ""
	}
	for _, file := range o.Replace {
		src, err := os.ReadFile(file)
		if err != nil {
			return ""
		}
		return string(src)
	}
	return ""
}

// TestRun mutates the module and requires each outcome, the failed test of a
// killed mutant, the same outcomes with two mutants at once, the tests that
// -skip names not run, and the module's files unchanged afterwards.
func TestRun(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test for each mutant")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go command is needed: %v", err)
	}
	t.Parallel()
	dir := writeModule(t, moduleFiles)
	before := snapshot(t, dir)
	want := map[string]string{
		"6 boundary":        "killed TestSum",
		"6 plus-minus-one":  "timeout ",
		"13 eq-neq":         "survived ",
		"19 continue-break": "invalid ",
	}
	base := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, jobs: 1,
		command: shortHangs(exec.CommandContext, hangSum)}
	rep := checkRun(t, base, want)
	if c := rep.Counts["."]; c["killed"] != 1 || c["survived"] != 1 || c["invalid"] != 1 || c["timeout"] != 1 {
		t.Errorf("counts %v", rep.Counts)
	}
	if b, err := os.ReadFile(rep.path); err != nil || !strings.Contains(string(b), `"outcome": "survived"`) {
		t.Errorf("report: %v\n%s", err, b)
	}
	two := base
	two.jobs = 2
	checkRun(t, two, want)
	skip := two
	skip.skip = "TestSum"
	checkRun(t, skip, map[string]string{
		"6 boundary":        "survived ",
		"6 plus-minus-one":  "survived ",
		"13 eq-neq":         "survived ",
		"19 continue-break": "invalid ",
	})
	after := snapshot(t, dir)
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Errorf("the module changed:\nbefore %v\nafter  %v", before, after)
	}
}

// TestOnly requires -only to run exactly the sites it names, each the mutant a
// full run makes there, and to refuse a site that is not one.
func TestOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test for each mutant")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go command is needed: %v", err)
	}
	t.Parallel()
	dir := writeModule(t, moduleFiles)
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, jobs: 1, only: "m.go:13:36,m.go:6:16"}
	checkRun(t, cfg, map[string]string{"6 boundary": "killed TestSum", "13 eq-neq": "survived "})
	cfg.only = "m.go:13:35"
	if _, err := run(t.Context(), cfg, io.Discard); err == nil || !strings.Contains(err.Error(), "m.go:13:35") {
		t.Errorf("-only of no site: %v", err)
	}
}

// checkRun runs cfg with a report in a temporary directory and requires the
// outcome and failed tests of each mutant, by line and operator, to be want's.
func checkRun(t *testing.T, cfg config, want map[string]string) *report {
	t.Helper()
	cfg.out = filepath.Join(t.TempDir(), "report.json")
	rep, err := run(t.Context(), cfg, os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for i, r := range rep.Mutants {
		if i > 0 && (r.Line < rep.Mutants[i-1].Line || r.Line == rep.Mutants[i-1].Line && r.Column < rep.Mutants[i-1].Column) {
			t.Errorf("-j %d: the report lists %d:%d after %d:%d", cfg.jobs, r.Line, r.Column, rep.Mutants[i-1].Line, rep.Mutants[i-1].Column)
		}
		if r.Seconds <= 0 {
			t.Errorf("-j %d: mutant %d %s took %v s", cfg.jobs, r.Line, r.Operator, r.Seconds)
		}
		got[fmt.Sprintf("%d %s", r.Line, r.Operator)] = r.Outcome + " " + strings.Join(r.Failed, ",")
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("-j %d -skip %q: mutants\n%v\nwant\n%v", cfg.jobs, cfg.skip, got, want)
	}
	return rep
}

// snapshot reads every file under dir.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRunAllEndedContext requires runAll to start no mutant once its context
// has ended (0019-PLAN-idioms-performance.md, D11).
func TestRunAllEndedContext(t *testing.T) {
	t.Parallel()
	src := []byte(moduleFiles["m.go"])
	all, err := sites("m.go", src)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cfg := config{dir: t.TempDir(), pkgs: "./...", timeout: finishTimeout, wait: 20 * time.Minute, jobs: 2}
	out, err := runAll(ctx, cfg, t.TempDir(), all, map[string][]byte{"m.go": src})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("runAll = %v, want the context's cause", err)
	}
	if len(out) != len(all) {
		t.Fatalf("%d results for %d mutants", len(out), len(all))
	}
	for i, r := range out {
		if r.File != "" {
			t.Errorf("mutant %d ran after the context ended: %+v", i, r)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.go"), src, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg = config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, jobs: 1, out: filepath.Join(t.TempDir(), "report.json")}
	if _, err := run(ctx, cfg, io.Discard); !errors.Is(err, context.Canceled) {
		t.Errorf("run = %v, want the context's cause", err)
	}
	if _, err := os.Stat(cfg.out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("run wrote a report after the context ended: %v", err)
	}
}

// blockFiles is a module with one mutant, Ready's > made >=. Its test then
// connects to the address the file addr holds, which tells the test that ran
// the mutant it started, and blocks until that test closes the connection.
var blockFiles = map[string]string{
	"go.mod": "module example.com/b\n\ngo 1.27.5\n",
	"b.go": `package b

// Ready reports whether n is positive.
func Ready(n int) bool { return n > 0 }
`,
	"b_test.go": `package b

import (
	"net"
	"os"
	"strings"
	"testing"
)

func TestReady(t *testing.T) {
	if !Ready(0) {
		return
	}
	addr, err := os.ReadFile("addr")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", strings.TrimSpace(string(addr)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Read(make([]byte, 1))
}
`,
}

// TestRunAllInterrupted ends runAll's context while a mutant's go test runs,
// and requires runAll to return without waiting for that test, and without
// starting the next mutant (0019-PLAN-idioms-performance.md, D11). Each wait
// is for an event: the mutant's test connecting, and runAll returning. No
// wall-clock deadline decides the case; the go test timeout only guards a
// hang (0001-PLAN, P2 review fix pass, ruling 4).
//
// Under -select=closure (row F14 of 0003-MADR-fast-mutation-runs.md) it
// requires the same of a mutant blocked in its first stage, and, when the run
// ends just as a mutant's second stage is made, that stage's tests never run.
// The case between stages runs first: a stage loop that ignores the context
// fails it, and the case during a stage, which would then hang, is not run.
func TestRunAllInterrupted(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test for a mutant")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go command is needed: %v", err)
	}
	t.Parallel()
	if !t.Run("module", runAllInterruptedModule) {
		return
	}
	if !t.Run("closure, between stages", runAllInterruptedBetweenStages) {
		return
	}
	t.Run("closure, during a stage", runAllInterruptedDuringStage)
}

// runAllInterruptedModule is TestRunAllInterrupted under -select=module.
func runAllInterruptedModule(t *testing.T) {
	dir, work := t.TempDir(), t.TempDir()
	for name, body := range blockFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := []byte(blockFiles["b.go"])
	all, err := sites("b.go", src)
	if err != nil || len(all) != 1 {
		t.Fatalf("sites = %v, %v; want one", all, err)
	}
	// The second mutant, the same site again, is the one that must not start.
	chosen := []site{all[0], all[0]}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.WriteFile(filepath.Join(dir, "addr"), []byte(ln.Addr().String()), 0o600); err != nil {
		t.Fatal(err)
	}
	connected := make(chan net.Conn, 1)
	go func() {
		if c, err := ln.Accept(); err == nil {
			connected <- c
		}
	}()
	// The mutant's go test timeout and the wait for its go command are far
	// above any outer timeout, so only cancellation can end the mutant before
	// the test binary's own timeout does; a runAll that ignores cancellation
	// hangs, or reports a timeout, and fails.
	cfg := config{dir: dir, pkgs: "./...", timeout: "24h", wait: 24 * time.Hour, jobs: 1}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan []result, 1)
	ended := make(chan error, 1)
	go func() {
		out, err := runAll(ctx, cfg, work, chosen, map[string][]byte{"b.go": src})
		ended <- err
		done <- out
	}()
	var conn net.Conn
	select {
	case conn = <-connected:
	case out := <-done:
		t.Fatalf("runAll returned before the mutant's test started: %+v", out)
	}
	cancel()
	// runAll must return while the mutant's test still blocks on conn: had it
	// waited for that test, this receive would block until the go test
	// timeout.
	out := <-done
	// The mutant's test ends once conn is closed, whether or not its go
	// command was ended.
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("runAll = %v, want the context's cause", err)
	}
	if out[0].Outcome == timedOut {
		t.Errorf("the first mutant ended on its deadline, not on cancellation: %+v", out[0])
	}
	if out[1].File != "" {
		t.Errorf("the second mutant ran after the context ended: %+v", out[1])
	}
}

// Sites of the interrupt fixture, testdata/interrupt: Ready's mutant blocks
// x's test; Zero's passes it, so its mutant goes on to stage 2, y's tests.
const (
	siteReady = "x/x.go:6:35"
	siteZero  = "x/x.go:9:34"
)

// interruptRun returns a -select=closure config over the interrupt fixture,
// its plan computed, and the mutant at the site at, twice: the second is the
// one that must not start.
func interruptRun(t *testing.T, at string) (config, []site, map[string][]byte) {
	t.Helper()
	dir := fixtureModule(t, "interrupt", "example.com/i")
	src, err := os.ReadFile(filepath.Join(dir, "x", "x.go"))
	if err != nil {
		t.Fatal(err)
	}
	all, err := sites("x/x.go", src)
	if err != nil {
		t.Fatal(err)
	}
	chosen, err := pick(all, at)
	if err != nil || len(chosen) != 1 {
		t.Fatalf("pick %s = %v, %v", at, chosen, err)
	}
	cfg := config{dir: dir, pkgs: "./...", sel: selClosure, timeout: "24h", floor: "24h", jobs: 1}
	if err := cfg.resolve(); err != nil {
		t.Fatal(err)
	}
	if cfg.plan, err = computePlan(t.Context(), cfg, chosen); err != nil {
		t.Fatal(err)
	}
	return cfg, []site{chosen[0], chosen[0]}, map[string][]byte{"x/x.go": src}
}

// runAllInterruptedBetweenStages ends the run as the first mutant's stage 2
// command is made, through the command seam, and requires that stage's tests
// never to run, runAll to return the context's cause, and the second mutant
// not to start (row F14).
func runAllInterruptedBetweenStages(t *testing.T) {
	cfg, chosen, srcs := interruptRun(t, siteZero)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rec := &stageRecorder{dir: cfg.dir, markers: t.TempDir()}
	rec.onStage = func(_ string, pkgs []string) {
		if slices.Contains(pkgs, "example.com/i/y") {
			cancel()
		}
	}
	cfg.command = rec.command
	out, err := runAll(ctx, cfg, t.TempDir(), chosen, srcs)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("runAll = %v, want the context's cause", err)
	}
	if got := rec.markersOf(t, 0); slices.Contains(got, "y") {
		t.Errorf("stage 2's tests ran after the run ended: markers %v", got)
	}
	if out[1].File != "" {
		t.Errorf("the second mutant ran after the context ended: %+v", out[1])
	}
}

// runAllInterruptedDuringStage is the module case under -select=closure: the
// run ends while the mutant's stage 1 test blocks, and runAll returns without
// waiting for that test (row F14).
func runAllInterruptedDuringStage(t *testing.T) {
	cfg, chosen, srcs := interruptRun(t, siteReady)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.WriteFile(filepath.Join(cfg.dir, "addr"), []byte(ln.Addr().String()), 0o600); err != nil {
		t.Fatal(err)
	}
	connected := make(chan net.Conn, 1)
	go func() {
		if c, err := ln.Accept(); err == nil {
			connected <- c
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan []result, 1)
	ended := make(chan error, 1)
	go func() {
		out, err := runAll(ctx, cfg, t.TempDir(), chosen, srcs)
		ended <- err
		done <- out
	}()
	var conn net.Conn
	select {
	case conn = <-connected:
	case out := <-done:
		t.Fatalf("runAll returned before the mutant's test started: %+v", out)
	}
	cancel()
	out := <-done
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("runAll = %v, want the context's cause", err)
	}
	if out[0].Outcome == timedOut {
		t.Errorf("the first mutant ended on its deadline, not on cancellation: %+v", out[0])
	}
	if out[1].File != "" {
		t.Errorf("the second mutant ran after the context ended: %+v", out[1])
	}
}

// needGo skips a short run and fails without the go command.
func needGo(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs go test")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go command is needed: %v", err)
	}
}

// writeModule writes files, by slash-separated relative name, into a new
// temporary directory, commits them to a new git repository there, and
// returns it: a run hashes the tracked files of its tree and refuses a
// directory with none (row F17).
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "", "init", "--quiet", "-b", "main")
	writeFiles(t, dir, files)
	gitCommitAll(t, dir)
	return dir
}

// writeFiles writes files, by slash-separated relative name, under dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// recorder is a command seam: it runs each command as exec.CommandContext
// would and records its name and arguments.
type recorder struct {
	mu    sync.Mutex
	calls [][]string
}

func (r *recorder) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	r.mu.Lock()
	r.calls = append(r.calls, append([]string{name}, args...))
	r.mu.Unlock()
	return exec.CommandContext(ctx, name, args...)
}

// goBuilds returns the recorded go build commands.
func (r *recorder) goBuilds() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out [][]string
	for _, c := range r.calls {
		if len(c) > 1 && c[0] == "go" && c[1] == "build" {
			out = append(out, c)
		}
	}
	return out
}

// goTests returns the recorded go test commands.
func (r *recorder) goTests() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out [][]string
	for _, c := range r.calls {
		if len(c) > 1 && c[0] == "go" && c[1] == "test" {
			out = append(out, c)
		}
	}
	return out
}

// lineRE is scripts/mutate_parity.py's LINE_RE, copied: the progress line
// every log reader parses (row F16 of 0003-MADR-fast-mutation-runs.md).
var lineRE = regexp.MustCompile(`^\[(\d+)/(\d+)\] (\S+):(\d+):(\d+) (\S+) (.+?) -> (.+): (killed|survived|invalid|timeout) \(([\d.]+)s\)$`)

// methodFields returns the key=value fields of a "mutate: method" line.
func methodFields(t *testing.T, line string) map[string]string {
	t.Helper()
	rest, ok := strings.CutPrefix(line, "mutate: method ")
	if !ok {
		t.Fatalf("first line %q is not the method line", line)
	}
	out := map[string]string{}
	for f := range strings.FieldsSeq(rest) {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			t.Fatalf("method field %q has no =", f)
		}
		out[k] = v
	}
	return out
}

// TestProgressLineFormat requires the method line first, every progress line
// to match mutate_parity.py's LINE_RE byte for byte, and the report's method
// object, stage and goos (rows F16, F17 and F44).
func TestProgressLineFormat(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := writeModule(t, moduleFiles)
	var progress bytes.Buffer
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 2,
		only: "m.go:6:16,m.go:13:36,m.go:19:3", progress: &progress}
	rep := checkRun(t, cfg, map[string]string{
		"6 boundary": "killed TestSum", "13 eq-neq": "survived ", "19 continue-break": "invalid ",
	})
	lines := strings.Split(strings.TrimRight(progress.String(), "\n"), "\n")
	m := methodFields(t, lines[0])
	tree, err := treeHash(t.Context(), config{dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"select": "module", "last": "", "j": "2", "timeout": finishTimeout, "floor": finishFloor, "skip": "", "tree": tree}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("method %s=%q, want %q (line %q)", k, m[k], v, lines[0])
		}
	}
	if m["goos"] == "" || !strings.HasPrefix(m["go"], "go") {
		t.Errorf("method line lacks goos or go: %q", lines[0])
	}
	if len(lines) != 4 {
		t.Fatalf("%d lines, want the method line and 3 progress lines:\n%s", len(lines), progress.String())
	}
	for _, l := range lines[1:] {
		if !lineRE.MatchString(l) {
			t.Errorf("progress line %q does not match LINE_RE", l)
		}
	}
	b, err := os.ReadFile(rep.path)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Method  map[string]string `json:"method"`
		Mutants []map[string]any  `json:"mutants"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for k, v := range m {
		if raw.Method[k] != v {
			t.Errorf("report method %s=%q, the method line has %q", k, raw.Method[k], v)
		}
	}
	for _, mu := range raw.Mutants {
		if mu["stage"] != float64(0) || mu["goos"] != m["goos"] {
			t.Errorf("mutant %v: want stage 0 and goos %q", mu, m["goos"])
		}
	}
}

// failingFiles is moduleFiles with a test that fails on the unmutated tree.
func failingFiles() map[string]string {
	files := maps.Clone(moduleFiles)
	files["m_test.go"] = strings.Replace(files["m_test.go"], "Sum(3) != 3", "Sum(3) != 4", 1)
	return files
}

// TestPreflightRefusesFailingTree requires a run over a tree whose tests fail
// unmutated to refuse before any mutant: an error naming the failing package,
// no progress line and no report (row F13).
func TestPreflightRefusesFailingTree(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := writeModule(t, failingFiles())
	var progress bytes.Buffer
	out := filepath.Join(t.TempDir(), "report.json")
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1,
		only: "m.go:13:36", progress: &progress, out: out}
	_, err := run(t.Context(), cfg, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "pre-flight") || !strings.Contains(err.Error(), "example.com/m") {
		t.Errorf("run = %v, want a pre-flight refusal naming example.com/m", err)
	}
	if strings.Contains(progress.String(), "[1/") {
		t.Errorf("a mutant ran after a failing pre-flight:\n%s", progress.String())
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("run wrote a report after a failing pre-flight: %v", err)
	}
}

// gitRun runs git in dir with hooks off and fixture identities, and returns
// its output.
func gitRun(t *testing.T, dir, stdin string, args ...string) string {
	t.Helper()
	// The null device is not a usable config file on every git (git
	// 2.56.0.windows.1 fails with "unable to access 'NUL'"), so the global
	// config is an empty file.
	empty := emptyGitFile(t)
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=" + os.DevNull, "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+empty)
	cmd.Stdin = strings.NewReader(stdin)
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(b))
}

// emptyGitFile returns the path of an empty file in a fresh temp dir, for a git
// setting that must name a file holding nothing.
func emptyGitFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// gitCommitAll stages everything in dir and commits it with plumbing, so no
// hook runs and no editor opens.
func gitCommitAll(t *testing.T, dir string) {
	t.Helper()
	gitRun(t, dir, "", "add", "-A")
	tree := gitRun(t, dir, "", "write-tree")
	args := []string{"commit-tree", tree}
	if head, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", "HEAD").Output(); err == nil {
		args = append(args, "-p", strings.TrimSpace(string(head)))
	}
	commit := gitRun(t, dir, "fixture\n", args...)
	gitRun(t, dir, "", "update-ref", "refs/heads/main", commit)
}

// lsTreeHash recomputes the tree hash of dir's HEAD commit from git ls-tree,
// independently of treeHash: the sha256 over each tracked path and its blob
// id, NUL-terminated, in byte order of path (rows F17 and F42).
func lsTreeHash(t *testing.T, dir string) string {
	t.Helper()
	out := gitRun(t, dir, "", "ls-tree", "-r", "-z", "HEAD")
	type entry struct{ path, blob string }
	var entries []entry
	for rec := range strings.SplitSeq(out, "\x00") {
		if rec == "" {
			continue
		}
		meta, p, _ := strings.Cut(rec, "\t")
		f := strings.Fields(meta) // <mode> <type> <object>
		entries = append(entries, entry{p, f[2]})
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.path, b.path) })
	h := sha256.New()
	for _, e := range entries {
		fmt.Fprintf(h, "%s\x00%s\x00", e.path, e.blob)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestTreeHashRefuses requires a run's tree to be known: a directory outside
// any git work tree is refused with git's own reason, a git work tree with no
// tracked file is refused, and neither run writes a report (row F17, owner
// ruling 2026-12-27: no tree=none).
func TestTreeHashRefuses(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is needed: %v", err)
	}
	t.Parallel()
	ctx := t.Context()
	outside := t.TempDir()
	writeFiles(t, outside, map[string]string{"go.mod": "module example.com/o\n\ngo 1.27.5\n", "o.go": "package o\n"})
	if h, err := treeHash(ctx, config{dir: outside}); err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("treeHash outside git = %q, %v; want a refusal with git's reason", h, err)
	}
	empty := t.TempDir()
	gitRun(t, empty, "", "init", "--quiet", "-b", "main")
	writeFiles(t, empty, map[string]string{"go.mod": "module example.com/e\n\ngo 1.27.5\n", "e.go": "package e\n"})
	if h, err := treeHash(ctx, config{dir: empty}); err == nil || !strings.Contains(err.Error(), "tracked") {
		t.Errorf("treeHash with no tracked file = %q, %v; want a refusal", h, err)
	}
	for _, c := range []struct{ dir, file, want string }{{outside, "o.go", "not a git repository"}, {empty, "e.go", "tracked"}} {
		out := filepath.Join(t.TempDir(), "report.json")
		cfg := config{dir: c.dir, files: c.file, pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1, out: out}
		if _, err := run(ctx, cfg, io.Discard); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("run in %s = %v, want a refusal naming %q", c.dir, err, c.want)
		}
		if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a refused run wrote a report: %v", err)
		}
	}
}

// TestTreeHashRefusalNamesBothSidesOfARename requires the refusal of a dirty
// tree to name a staged rename's two paths whole, from the two -z records of
// git status (row F17, pass 3 of FM1).
func TestTreeHashRefusalNamesBothSidesOfARename(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is needed: %v", err)
	}
	t.Parallel()
	// A staged rename is two -z records, "R  new" and then "old" with no
	// status prefix; the refusal names both paths whole.
	if got, want := porcelainPaths([]byte("R  new.go\x00old.go\x00 M h.go\x00")), []string{"new.go", "old.go", "h.go"}; !slices.Equal(got, want) {
		t.Errorf("porcelainPaths = %q, want %q", got, want)
	}
	dir := t.TempDir()
	gitRun(t, dir, "", "init", "--quiet", "-b", "main")
	body := "package h\n\n// Pos reports whether n is positive.\nfunc Pos(n int) bool { return n > 0 }\n// Neg reports whether n is negative.\nfunc Neg(n int) bool { return n < 0 }\n"
	writeFiles(t, dir, map[string]string{"go.mod": "module example.com/h\n\ngo 1.27.5\n", "old.go": body})
	gitCommitAll(t, dir)
	gitRun(t, dir, "", "mv", "old.go", "new.go")
	_, err := treeHash(t.Context(), config{dir: dir})
	if err == nil || !strings.HasSuffix(err.Error(), "refused: new.go, old.go") {
		t.Errorf("treeHash with a staged rename = %v, want a refusal ending %q", err, "refused: new.go, old.go")
	}
}

// TestTreeHash requires the tree hash over the tracked files only: stable
// whatever order the files were committed in, equal to the hash recomputed
// from git ls-tree at the commit, the same for a checkout whose files have
// CRLF line endings, changed by a tracked testdata file, unchanged by
// ignored and untracked files, and a dirty tracked tree, staged or not,
// refused by treeHash and by run (row F17, owner ruling 2026-12-27).
func TestTreeHash(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is needed: %v", err)
	}
	t.Parallel()
	ctx := t.Context()
	files := map[string]string{
		"go.mod":         "module example.com/h\n\ngo 1.27.5\n",
		"h.go":           "package h\n\n// Pos reports whether n is positive.\nfunc Pos(n int) bool { return n > 0 }\n",
		"testdata/x.txt": "one\n",
		".gitignore":     "*.log\n",
	}
	hash := func(dir string) string {
		t.Helper()
		h, err := treeHash(ctx, config{dir: dir})
		if err != nil {
			t.Fatalf("treeHash(%s): %v", dir, err)
		}
		return h
	}
	a := t.TempDir()
	gitRun(t, a, "", "init", "--quiet", "-b", "main")
	writeFiles(t, a, files)
	gitCommitAll(t, a)
	h1 := hash(a)
	if len(h1) != 64 {
		t.Fatalf("hash %q is not a sha256", h1)
	}
	if want := lsTreeHash(t, a); h1 != want {
		t.Errorf("hash %s, but git ls-tree at the commit gives %s", h1, want)
	}
	// A checkout with CRLF line endings, as a Windows host makes, has other
	// file contents and the same blobs, so the same hash.
	crlf := filepath.Join(t.TempDir(), "crlf")
	// The checkout is built here and not left to the host: gitRun hides the
	// host's system and global config, and the clone's own info/attributes
	// (which outranks any global attributes file) marks every path as text, so
	// core.autocrlf=true converts to CRLF whatever the host sets.
	gitRun(t, a, "", "clone", "--quiet", "--no-checkout", "-c", "core.autocrlf=true",
		"-c", "core.attributesFile="+emptyGitFile(t), a, crlf)
	if err := os.WriteFile(filepath.Join(crlf, ".git", "info", "attributes"), []byte("* text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, crlf, "", "checkout", "--quiet", "main")
	if b, err := os.ReadFile(filepath.Join(crlf, "h.go")); err != nil || !strings.Contains(string(b), "\r\n") {
		t.Fatalf("the autocrlf checkout of h.go has no CRLF (%v); the case would prove nothing", err)
	}
	if h := hash(crlf); h != h1 {
		t.Errorf("a CRLF checkout of the same commit hashes %s, want %s", h, h1)
	}
	b := t.TempDir()
	gitRun(t, b, "", "init", "--quiet", "-b", "main")
	names := slices.Sorted(func(yield func(string) bool) {
		for k := range files {
			if !yield(k) {
				return
			}
		}
	})
	for _, name := range slices.Backward(names) {
		writeFiles(t, b, map[string]string{name: files[name]})
		gitCommitAll(t, b)
	}
	if hb := hash(b); hb != h1 {
		t.Errorf("the same files committed in another order hash %s, want %s", hb, h1)
	}
	writeFiles(t, a, map[string]string{"run.log": "ignored\n", "new.txt": "untracked\n"})
	if h := hash(a); h != h1 {
		t.Errorf("an ignored and an untracked file changed the hash: %s, want %s", h, h1)
	}
	for _, n := range []string{"run.log", "new.txt"} {
		if err := os.Remove(filepath.Join(a, n)); err != nil {
			t.Fatal(err)
		}
	}
	writeFiles(t, a, map[string]string{"testdata/x.txt": "two\n"})
	gitCommitAll(t, a)
	if h := hash(a); h == h1 {
		t.Errorf("a changed tracked testdata file left the hash %s", h)
	}
	writeFiles(t, a, map[string]string{"h.go": files["h.go"] + "// edited\n"})
	if _, err := treeHash(ctx, config{dir: a}); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("treeHash of a dirty tree = %v, want a refusal", err)
	}
	out := filepath.Join(t.TempDir(), "report.json")
	cfg := config{dir: a, files: "h.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1, out: out}
	if _, err := run(ctx, cfg, io.Discard); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("run over a dirty tree = %v, want a refusal", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("run over a dirty tree wrote a report: %v", err)
	}
	gitRun(t, a, "", "add", "h.go")
	if _, err := treeHash(ctx, config{dir: a}); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("treeHash of a staged, uncommitted change = %v, want a refusal", err)
	}
}

// TestListMatchesSites requires -list to print every site, as file:line:col
// op orig -> repl, and to run no command at all (row F18).
func TestListMatchesSites(t *testing.T) {
	t.Parallel()
	dir := writeModule(t, moduleFiles)
	rec := &recorder{}
	var out bytes.Buffer
	rep, err := run(t.Context(), config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, list: true, command: rec.command}, &out)
	if err != nil || rep != nil {
		t.Fatalf("run -list = %v, %v; want no report and no error", rep, err)
	}
	ss, err := sites("m.go", []byte(moduleFiles["m.go"]))
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for _, s := range ss {
		fmt.Fprintf(&want, "%s:%d:%d %s %s -> %s\n", s.File, s.Line, s.Col, s.Op, s.Orig, s.Repl)
	}
	if out.String() != want.String() {
		t.Errorf("-list printed:\n%s\nwant:\n%s", out.String(), want.String())
	}
	if len(rec.calls) != 0 {
		t.Errorf("-list ran commands: %v", rec.calls)
	}
}

// TestOnlyFile requires -only-file, with sites split by newlines and commas
// and a last line with no newline, to run exactly the mutants -only does, and
// to refuse -only beside it and a site that is not one (row F18).
func TestOnlyFile(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := writeModule(t, moduleFiles)
	list := filepath.Join(t.TempDir(), "sites.txt")
	if err := os.WriteFile(list, []byte("m.go:13:36,\r\n m.go:6:16"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1, onlyFile: list}
	checkRun(t, cfg, map[string]string{"6 boundary": "killed TestSum", "13 eq-neq": "survived "})
	both := cfg
	both.only = "m.go:6:16"
	if _, err := run(t.Context(), both, io.Discard); err == nil || !strings.Contains(err.Error(), "-only-file") {
		t.Errorf("-only with -only-file: %v", err)
	}
	if err := os.WriteFile(list, []byte("m.go:13:35\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t.Context(), cfg, io.Discard); err == nil || !strings.Contains(err.Error(), "m.go:13:35") {
		t.Errorf("-only-file of no site: %v", err)
	}
}

// TestDefaultSelectModule requires a config with no -select to run the whole
// of -pkgs in one go command per mutant, after one pre-flight (row F19).
func TestDefaultSelectModule(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := writeModule(t, moduleFiles)
	rec := &recorder{}
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1, only: "m.go:13:36", command: rec.command}
	checkRun(t, cfg, map[string]string{"13 eq-neq": "survived "})
	tests := rec.goTests()
	if len(tests) != 2 {
		t.Fatalf("%d go test commands, want the pre-flight and one mutant: %v", len(tests), tests)
	}
	for _, c := range tests {
		var pkgs []string
		for _, a := range c[2:] {
			if !strings.HasPrefix(a, "-") {
				pkgs = append(pkgs, a)
			}
		}
		if !slices.Equal(pkgs, []string{"./..."}) {
			t.Errorf("go test command %v tests %v, want the whole module", c, pkgs)
		}
	}
}

// cacheFiles is a module whose test writes the GOCACHE it sees, and the one a
// nested go command reports, to the file that the file "out" names.
var cacheFiles = map[string]string{
	"go.mod": "module example.com/c\n\ngo 1.27.5\n",
	"c.go":   "package c\n\n// Pos reports whether n is positive.\nfunc Pos(n int) bool { return n > 0 }\n",
	"c_test.go": `package c

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestPos(t *testing.T) {
	if !Pos(1) {
		t.Fatal("Pos(1)")
	}
	out, err := os.ReadFile("out")
	if err != nil {
		t.Fatal(err)
	}
	nested, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	seen := os.Getenv("GOCACHE") + "\n" + strings.TrimSpace(string(nested)) + "\n"
	if err := os.WriteFile(strings.TrimSpace(string(out)), []byte(seen), 0o600); err != nil {
		t.Fatal(err)
	}
}
`,
}

// TestRunUsesOwnCache requires every go command of a run, and the go commands
// its tests start, to use one GOCACHE under the run's work directory, removed
// when the run ends (row F28).
func TestRunUsesOwnCache(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := writeModule(t, cacheFiles)
	seen := filepath.Join(t.TempDir(), "seen.txt")
	if err := os.WriteFile(filepath.Join(dir, "out"), []byte(seen), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config{dir: dir, files: "c.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1}
	checkRun(t, cfg, map[string]string{"4 boundary": "survived "})
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(got) != 2 || got[0] == "" || got[0] != got[1] {
		t.Fatalf("the test saw GOCACHE %q; want one value, inherited by the nested go command", got)
	}
	if !strings.HasPrefix(filepath.Base(filepath.Dir(got[0])), "mutate-") {
		t.Errorf("GOCACHE %s is not under the run's work directory", got[0])
	}
	if _, err := os.Stat(got[0]); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("GOCACHE %s outlived the run: %v", got[0], err)
	}
}

// TestParseSize requires -min-free's sizes read with their suffixes, and a
// size that does not fit in 64 bits refused rather than wrapped (row F29).
func TestParseSize(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   string
		want uint64
		err  bool
	}{
		{"0", 0, false},
		{"512", 512, false},
		{"5GiB", 5 << 30, false},
		{"16777215TiB", (1<<24 - 1) << 40, false},
		{"16777216TiB", 0, true},
		{"17179869184GiB", 0, true},
		{"18446744073709551615", 1<<64 - 1, false},
		{"18446744073709551615KiB", 0, true},
		{"5 GiB", 5 << 30, false},
		{"GiB", 0, true},
		{"-1", 0, true},
	} {
		got, err := parseSize(c.in)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("parseSize(%q) = %d, %v; want %d, error %v", c.in, got, err, c.want, c.err)
		}
	}
}

// TestMinFreeStops requires the free space of the work volume to be checked
// before each mutant: once it drops below -min-free the run stops as an
// interrupt does, with an error naming -min-free and no report (row F29).
func TestMinFreeStops(t *testing.T) {
	needGo(t)
	t.Parallel()
	if free, err := diskFree(t.TempDir()); err != nil || free == 0 {
		t.Fatalf("diskFree = %d, %v; want the free bytes of the temporary volume", free, err)
	}
	dir := writeModule(t, moduleFiles)
	var calls atomic.Int32
	free := func(string) (uint64, error) {
		if calls.Add(1) == 1 {
			return 10 << 30, nil
		}
		return 1 << 10, nil
	}
	out := filepath.Join(t.TempDir(), "report.json")
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1,
		only: "m.go:13:36,m.go:19:3", minFree: 5 << 30, freeSpace: free, out: out}
	_, err := run(t.Context(), cfg, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "-min-free") {
		t.Errorf("run = %v, want a stop naming -min-free", err)
	}
	if n := calls.Load(); n < 2 {
		t.Errorf("free space checked %d times, want once before each mutant started", n)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("run wrote a report after stopping on free space: %v", err)
	}
}

// fixtureModule writes the fixture module testdata/<name>, with a go.mod of
// module path mod, into a new git repository (row F17) and returns its
// directory, symbolic links resolved, so the go command and the overlay name
// the same paths.
func fixtureModule(t *testing.T, name, mod string) string {
	t.Helper()
	files := map[string]string{"go.mod": "module " + mod + "\n\ngo 1.27.5\n"}
	root := filepath.Join("testdata", name)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(writeModule(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// stageRecorder is a command seam for -select=closure runs. It records every
// command; it gives each go test command of a mutant (one with an -overlay)
// MUTATE_MARKERS, a directory of its own named by the mutant's place in the
// run, where the fixture's tests leave a file per package that ran; and it
// calls onStage, when set, with the overlay and the packages of each such
// command, once the command is made and before it starts. onBuild is the same
// for each go build with an -overlay, the stage 0 build of a mutant; it
// receives the overlay.
type stageRecorder struct {
	recorder
	dir, markers string
	onStage      func(overlay string, pkgs []string)
	onBuild      func(overlay string)
}

func (s *stageRecorder) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := s.recorder.command(ctx, name, args...)
	ov := overlayOf(args)
	if ov == "" {
		return cmd
	}
	m := filepath.Join(s.markers, strings.TrimSuffix(filepath.Base(ov), ".json"))
	if err := os.MkdirAll(m, 0o750); err != nil {
		panic(err)
	}
	cmd.Env = append(os.Environ(), "PWD="+s.dir, "MUTATE_MARKERS="+m)
	if s.onStage != nil {
		s.onStage(ov, pkgsOf(args))
	}
	if s.onBuild != nil && len(args) > 0 && args[0] == "build" {
		s.onBuild(ov)
	}
	return cmd
}

// markersOf returns the packages whose tests ran for the mutant at place i.
func (s *stageRecorder) markersOf(t *testing.T, i int) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(s.markers, strconv.Itoa(i)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// stagesOf returns the packages of each go test command the mutant at place
// i ran, in order, and the -timeout and -skip flag of each.
func (s *stageRecorder) stagesOf(i int) (pkgs [][]string, flags [][2]string) {
	for _, c := range s.goTests() {
		ov := overlayOf(c)
		if ov == "" || strings.TrimSuffix(filepath.Base(ov), ".json") != strconv.Itoa(i) {
			continue
		}
		pkgs = append(pkgs, pkgsOf(c))
		flags = append(flags, [2]string{flagOf(c, "-timeout="), flagOf(c, "-skip=")})
	}
	return pkgs, flags
}

// overlayOf returns the -overlay file of a go command's arguments, or "".
func overlayOf(args []string) string {
	return flagOf(args, "-overlay=")
}

// flagOf returns the value of the argument that starts with prefix, or "".
func flagOf(args []string, prefix string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, prefix); ok {
			return v
		}
	}
	return ""
}

// pkgsOf returns the packages of a go test command's arguments: those after
// "test" that are not flags.
func pkgsOf(args []string) []string {
	var out []string
	for i, a := range args {
		if a == "test" {
			for _, p := range args[i+1:] {
				if !strings.HasPrefix(p, "-") {
					out = append(out, p)
				}
			}
			break
		}
	}
	return out
}

// The sites of the staged-run fixture, testdata/staged; a/a.go's comments
// say which stage decides each.
const (
	sitePos   = "a/a.go:9:33"  // killed in stage 1
	siteLimit = "a/a.go:13:35" // killed only by b, the -last package: stage 3
	siteNext  = "a/a.go:18:33" // killed in stage 1; b's test would hang
	siteSpin  = "a/a.go:24:9"  // hangs a's own test: timeout in stage 1
	siteClamp = "a/a.go:36:3"  // does not compile: invalid in stage 1
	siteEven  = "a/a.go:43:36" // survives every stage
	siteNeg   = "e/e.go:6:33"  // e has no tests: killed by d in stage 2
	siteZeroF = "f/f.go:6:34"  // no test binary holds f: survived, stage 0
	siteBreak = "g/g.go:13:3"  // g is test-less and held by no test binary: does not compile, invalid, stage 0
	siteNextG = "g/g.go:20:33" // compiles: survived, stage 0, after the build of g and h
	siteSize  = "g/g.go:24:16" // compiles in g and breaks only h, its importer: invalid, stage 0
)

// The staged fixture's packages.
const (
	pkgA = "example.com/s/a"
	pkgB = "example.com/s/b"
	pkgC = "example.com/s/c"
	pkgD = "example.com/s/d"
	pkgE = "example.com/s/e"
	pkgF = "example.com/s/f"
	pkgG = "example.com/s/g"
	pkgH = "example.com/s/h"
)

// stagedConfig returns a -select=closure config over the staged fixture, with
// the floor and cap of row F12 set as for every run expected to finish.
func stagedConfig(dir, last, only string) config {
	return config{dir: dir, files: "a/a.go,e/e.go,f/f.go,g/g.go", pkgs: "./...", sel: selClosure, last: last,
		timeout: finishTimeout, floor: finishFloor, jobs: 1, only: only}
}

// TestClosure requires the closure of a package to be the test packages whose
// test binary depends on it, an external test's import included (row F01),
// kept to the packages -pkgs names (row F05), and computed by one go list per
// run (row F06).
func TestClosure(t *testing.T) {
	needGo(t)
	t.Parallel()
	ctx := t.Context()
	dir := fixtureModule(t, "staged", "example.com/s")
	for _, c := range []struct {
		pkgs  string
		want  map[string][]string
		build map[string][]string // the packages stage 0 builds (row F04)
	}{
		{"./...", map[string][]string{pkgA: {pkgA, pkgB, pkgC}, pkgB: {pkgB, pkgC}, pkgE: {pkgD}, pkgF: nil},
			map[string][]string{pkgA: nil, pkgE: nil, pkgF: {pkgF}, pkgG: {pkgG, pkgH}, pkgH: {pkgH}}},
		{"./a/... ./b/...", map[string][]string{pkgA: {pkgA, pkgB}, pkgB: {pkgB}, pkgE: nil},
			map[string][]string{pkgA: nil, pkgF: nil, pkgG: nil}},
	} {
		cfg := config{dir: dir, pkgs: c.pkgs, sel: selClosure, last: "./b", timeout: finishTimeout, floor: finishFloor}
		if err := cfg.resolve(); err != nil {
			t.Fatal(err)
		}
		p, err := computePlan(ctx, cfg, nil)
		if err != nil {
			t.Fatalf("-pkgs %s: %v", c.pkgs, err)
		}
		for pkg, want := range c.want {
			if got := p.closure[pkg]; !slices.Equal(got, want) {
				t.Errorf("-pkgs %s: the closure of %s is %v, want %v", c.pkgs, pkg, got, want)
			}
		}
		for pkg, want := range c.build {
			if got := p.build[pkg]; !slices.Equal(got, want) {
				t.Errorf("-pkgs %s: stage 0 builds %v for %s, want %v", c.pkgs, got, pkg, want)
			}
		}
		if !p.last[pkgB] || p.last[pkgA] {
			t.Errorf("-pkgs %s: -last ./b names %v", c.pkgs, p.last)
		}
	}
	rec := &recorder{}
	cfg := stagedConfig(dir, "./b", sitePos+","+siteEven+","+siteNeg)
	cfg.command = rec.command
	rep := stagedRun(t, cfg)
	var got []string
	for _, r := range rep.Mutants {
		got = append(got, fmt.Sprintf("%s:%d:%d %s", r.File, r.Line, r.Column, r.Outcome))
	}
	if want := []string{sitePos + " killed", siteEven + " survived", siteNeg + " killed"}; !slices.Equal(got, want) {
		t.Errorf("mutants %v, want %v", got, want)
	}
	var lists int
	for _, c := range rec.calls {
		if len(c) > 1 && c[0] == "go" && c[1] == "list" {
			lists++
		}
	}
	if lists != 1 {
		t.Errorf("%d go list commands for a run of three mutants, want one: %v", lists, rec.calls)
	}
}

// firedContext is a mutant deadline the test ends itself: once fired, its
// Err is context.DeadlineExceeded, as an expired deadline's is, so no clock
// decides the case (row F11, owner ruling 2026-12-27, case 6).
type firedContext struct {
	context.Context
	cancel context.CancelFunc
	fired  atomic.Bool
}

func (c *firedContext) Err() error {
	if c.fired.Load() {
		return context.DeadlineExceeded
	}
	return c.Context.Err()
}

func (c *firedContext) fire() {
	c.fired.Store(true)
	c.cancel()
}

// deadlines is a deadline seam that hands out firedContexts and keeps them in
// order.
type deadlines struct {
	mu  sync.Mutex
	all []*firedContext
}

func (d *deadlines) next(ctx context.Context) (context.Context, context.CancelFunc) {
	inner, cancel := context.WithCancel(ctx)
	c := &firedContext{Context: inner, cancel: cancel}
	d.mu.Lock()
	d.all = append(d.all, c)
	d.mu.Unlock()
	return c, cancel
}

func (d *deadlines) snapshot() []*firedContext {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.all)
}

// TestDeadlines requires each deadline the run puts on a go command to be the
// one the deadline seam gives, and its end to end that command: the pre-flight
// refuses the run, for its tests under either selection and for its build, and
// a module selection's mutant is a timeout (rows F11 and F13). The test ends
// the deadline itself as the command is made, so no clock decides it. A
// closure mutant's deadline is TestStagedRun's and TestBuildStage's case.
func TestDeadlines(t *testing.T) {
	needGo(t)
	t.Parallel()
	module := writeModule(t, moduleFiles)
	staged := fixtureModule(t, "staged", "example.com/s")
	moduleCfg := config{dir: module, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1, only: "m.go:13:36"}
	const testsEnd = "pre-flight: the unmutated tree's tests did not end within"
	for _, c := range []struct {
		name    string
		cfg     config
		verb    string // the go command whose deadline the test ends
		overlay bool   // a mutant's command, not the pre-flight's
		refusal string // the run's error; "" wants the mutant a timeout
	}{
		{"module pre-flight", moduleCfg, "test", false, testsEnd},
		{"closure pre-flight build", stagedConfig(staged, "./b", siteZeroF), "build", false,
			"pre-flight: the unmutated tree's build did not end within"},
		{"closure pre-flight tests", stagedConfig(staged, "./b", sitePos), "test", false, testsEnd},
		{"module mutant", moduleCfg, "test", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dl := &deadlines{}
			cfg := c.cfg
			cfg.deadline = dl.next
			cfg.out = filepath.Join(t.TempDir(), "report.json")
			cfg.command = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				if name == "go" && args[0] == c.verb && (overlayOf(args) != "") == c.overlay {
					for _, d := range dl.snapshot() {
						d.fire()
					}
				}
				return exec.CommandContext(ctx, name, args...)
			}
			rep, err := run(t.Context(), cfg, io.Discard)
			switch {
			case c.refusal != "":
				if err == nil || !strings.Contains(err.Error(), c.refusal) {
					t.Errorf("run = %v, want %q", err, c.refusal)
				}
			case err != nil:
				t.Fatal(err)
			case len(rep.Mutants) != 1 || rep.Mutants[0].Outcome != timedOut:
				t.Errorf("mutants %+v, want one timeout", rep.Mutants)
			}
		})
	}
}

// TestGuardDuration pins the hang guard of a real run, the timeout plus grace,
// which TestMain otherwise replaces: each go command of the pre-flight and each
// mutant asks for that duration, and the production guard ends its context that
// long after it is made. It reads the deadline and waits for none, so no clock
// decides it.
func TestGuardDuration(t *testing.T) {
	needGo(t)
	t.Parallel()
	module := writeModule(t, moduleFiles)
	staged := fixtureModule(t, "staged", "example.com/s")
	for _, c := range []struct {
		name   string
		cfg    config
		guards int // the pre-flight's commands and the mutants
	}{
		{"module", config{dir: module, files: "m.go", pkgs: "./...", timeout: finishTimeout, floor: finishFloor, jobs: 1,
			only: "m.go:13:36"}, 2},
		{"closure", stagedConfig(staged, "./b", sitePos+","+siteZeroF), 4},
	} {
		log := &guardLog{}
		cfg := c.cfg
		cfg.out = filepath.Join(t.TempDir(), "report.json")
		if _, err := run(context.WithValue(t.Context(), guardKey{}, log), cfg, io.Discard); err != nil {
			t.Fatal(err)
		}
		wait, err := time.ParseDuration(cfg.timeout)
		if err != nil {
			t.Fatal(err)
		}
		// The two minutes are row F11's decided grace, written out: built
		// from the code's own constant, any grace would pass.
		want := wait + 2*time.Minute
		got := log.durations()
		if len(got) != c.guards || slices.ContainsFunc(got, func(d time.Duration) bool { return d != want }) {
			t.Errorf("%s: the run's guards asked for %v, want %d of %s", c.name, got, c.guards, want)
		}
	}

	before := time.Now()
	ctx, cancel := productionGuard(t.Context(), time.Hour)
	after := time.Now()
	defer cancel()
	end, ok := ctx.Deadline()
	if !ok || end.Before(before.Add(time.Hour)) || end.After(after.Add(time.Hour)) {
		t.Errorf("the production guard of 1h: deadline %v, %v; want 1h after it is made", end, ok)
	}
}

// stagedWant is the expected result of one mutant of TestStagedRun.
type stagedWant struct {
	site    string
	outcome string
	stage   int
	failed  []string
	stages  [][]string // the packages of each go test command, in order
	markers []string   // the packages whose tests ran
}

// TestStagedRun runs mutants of the staged fixture under -select=closure and
// requires each outcome, the stage that decided it, the go test command of
// each stage, and the tests that ran, seen through the markers the fixture's
// tests leave (rows F02 to F04 and F09 to F11):
//
//   - a kill in stage 1 ends the mutant: stages 2 and 3 never run;
//   - a mutant killed only by the -last package is decided in stage 3;
//   - a kill in stage 1 counts as killed though the -last package's test
//     would hang, and that test never runs (F10);
//   - a mutant that does not build is invalid in stage 1, and one that hangs
//     its own package's test is a timeout in stage 1 (F09);
//   - a mutant every stage passes survives, its stage the last;
//   - a test-less package is decided in stage 2, its empty stage 1 skipped
//     (F03); a package no test binary holds survives, stage 0, with no go
//     test run (F04);
//   - with -last naming the mutated package, its own tests run in stage 3;
//   - the one deadline spans every stage: the test ends it, through the
//     deadline seam, as a mutant's stage 2 is made, and that stage is a
//     timeout and stage 3 never starts (F11). The deadline the test ends is
//     the one made before the mutant's stage 1, so a deadline made per stage
//     does not stop stage 2.
func TestStagedRun(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := fixtureModule(t, "staged", "example.com/s")
	aOnly := [][]string{{pkgA}}
	every := [][]string{{pkgA}, {pkgC}, {pkgB}}
	wants := []stagedWant{
		{sitePos, killed, 1, []string{"TestA"}, aOnly, []string{"a"}},
		{siteLimit, killed, 3, []string{"TestB"}, every, []string{"a", "b", "c"}},
		{siteNext, killed, 1, []string{"TestA"}, aOnly, []string{"a"}},
		{siteSpin, timedOut, 1, nil, aOnly, []string{"a"}},
		{siteClamp, invalid, 1, nil, aOnly, nil},
		{siteEven, survived, 3, nil, every, []string{"a", "b", "c"}},
		{siteNeg, killed, 2, []string{"TestD"}, [][]string{{pkgD}}, []string{"d"}},
		{siteZeroF, survived, 0, nil, nil, nil},
	}
	var only []string
	for _, w := range wants {
		only = append(only, w.site)
	}
	rec := &stageRecorder{dir: dir, markers: t.TempDir()}
	cfg := stagedConfig(dir, "./b", strings.Join(only, ","))
	cfg.command = shortHangs(rec.command, hangSpin, hangNext)
	rep := stagedRun(t, cfg)
	checkStaged(t, rec, rep, wants)

	// -last names the mutated package: stage 1 is empty, and a's own tests
	// run last (F03).
	rec = &stageRecorder{dir: dir, markers: t.TempDir()}
	cfg = stagedConfig(dir, "./a", sitePos)
	cfg.command = shortHangs(rec.command, hangSpin, hangNext)
	rep = stagedRun(t, cfg)
	checkStaged(t, rec, rep, []stagedWant{{sitePos, killed, 3, []string{"TestA"}, [][]string{{pkgB, pkgC}, {pkgA}}, []string{"a", "b", "c"}}})

	// One deadline spans the stages (F11): Even's mutant passes stage 1;
	// the test ends its deadline as stage 2 is made.
	rec = &stageRecorder{dir: dir, markers: t.TempDir()}
	dl := &deadlines{}
	var before []*firedContext
	rec.onStage = func(_ string, pkgs []string) {
		switch {
		case slices.Equal(pkgs, []string{pkgA}):
			before = dl.snapshot()
		case slices.Equal(pkgs, []string{pkgC}):
			for _, c := range before {
				c.fire()
			}
		}
	}
	cfg = stagedConfig(dir, "./b", siteEven)
	cfg.command, cfg.deadline = rec.command, dl.next
	rep = stagedRun(t, cfg)
	checkStaged(t, rec, rep, []stagedWant{{siteEven, timedOut, 2, nil, [][]string{{pkgA}, {pkgC}}, []string{"a"}}})
}

// TestBuildStage requires stage 0 (row F04, amended 2026-12-28): a mutant that
// breaks the compilation of a package no test binary holds, one with no test
// files that go test compiles in the module selection, is invalid, stage 0,
// with no go test run, not survived. g is such a package and h, which imports
// it, has no tests either, so a build of g's mutant covers both. A mutant that
// compiles survives stage 0 after that build; a package a test binary holds
// has no build of its own, and its mutants are decided by their stages as
// before.
func TestBuildStage(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := fixtureModule(t, "staged", "example.com/s")
	type want struct {
		site    string
		outcome string
		stage   int
		builds  []string // the packages the stage-0 go build names; nil is no build
		tests   bool     // whether a go test command ran
	}
	// In the report's order: the files as -files lists them.
	wants := []want{
		{sitePos, killed, 1, nil, true},
		{siteNeg, killed, 2, nil, true},
		{siteZeroF, survived, 0, []string{pkgF}, false},
		{siteBreak, invalid, 0, []string{pkgG, pkgH}, false},
		{siteNextG, survived, 0, []string{pkgG, pkgH}, false},
		{siteSize, invalid, 0, []string{pkgG, pkgH}, false},
	}
	var only []string
	for _, w := range wants {
		only = append(only, w.site)
	}
	rec := &stageRecorder{dir: dir, markers: t.TempDir()}
	cfg := stagedConfig(dir, "./b", strings.Join(only, ","))
	cfg.command = rec.command
	rep := stagedRun(t, cfg)
	if len(rep.Mutants) != len(wants) {
		t.Fatalf("%d mutants, want %d", len(rep.Mutants), len(wants))
	}
	for i, w := range wants {
		r := rep.Mutants[i]
		if site := fmt.Sprintf("%s:%d:%d", r.File, r.Line, r.Column); site != w.site {
			t.Fatalf("mutant %d is %s, want %s", i, site, w.site)
		}
		if r.Outcome != w.outcome || r.Stage != w.stage {
			t.Errorf("%s: %s, stage %d; want %s, stage %d (error %q)", w.site, r.Outcome, r.Stage, w.outcome, w.stage, r.Error)
		}
		if w.outcome == invalid && r.Error == "" {
			t.Errorf("%s: invalid with no build error", w.site)
		}
		var builds []string
		for _, c := range rec.goBuilds() {
			if strings.TrimSuffix(filepath.Base(overlayOf(c)), ".json") == strconv.Itoa(i) {
				for _, a := range c {
					if strings.HasPrefix(a, "example.com/") {
						builds = append(builds, a)
					}
				}
			}
		}
		if !slices.Equal(builds, w.builds) {
			t.Errorf("%s: go build of %v, want %v", w.site, builds, w.builds)
		}
		if tests, _ := rec.stagesOf(i); (len(tests) > 0) != w.tests {
			t.Errorf("%s: go test commands over %v, want some: %v", w.site, tests, w.tests)
		}
	}

	// The mutant's one deadline (F11) covers stage 0: the test ends it as the
	// mutant's go build is made, and that is a timeout, stage 0, not invalid,
	// with no go test run. A build under any other context would not stop.
	rec = &stageRecorder{dir: dir, markers: t.TempDir()}
	dl := &deadlines{}
	rec.onBuild = func(string) {
		for _, c := range dl.snapshot() {
			c.fire()
		}
	}
	cfg = stagedConfig(dir, "./b", siteNextG)
	cfg.command, cfg.deadline = rec.command, dl.next
	rep = stagedRun(t, cfg)
	if len(rep.Mutants) != 1 {
		t.Fatalf("%d mutants, want one", len(rep.Mutants))
	}
	if r := rep.Mutants[0]; r.Outcome != timedOut || r.Stage != 0 || r.Error != "" {
		t.Errorf("%s with the deadline ended in its build: %s, stage %d, error %q; want timeout, stage 0", siteNextG, r.Outcome, r.Stage, r.Error)
	}
	if tests, _ := rec.stagesOf(0); len(tests) != 0 {
		t.Errorf("go test commands %v ran after the deadline ended the build", tests)
	}
}

// TestPreflightBuilds requires the closure pre-flight to build the packages
// stage 0 builds (row F04), and a run over a tree where one does not build,
// before any mutation, to be refused as the module selection's is (row F13,
// amended 2026-12-28): i, a package with no tests that imports f and does not
// compile, would otherwise make every mutant of f invalid.
func TestPreflightBuilds(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := fixtureModule(t, "staged", "example.com/s")
	broken := "package i\n\nimport \"example.com/s/f\"\n\nvar _ = f.Zero(0) + 1\n"
	if err := os.MkdirAll(filepath.Join(dir, "i"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "i", "i.go"), []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &stageRecorder{dir: dir, markers: t.TempDir()}
	var progress bytes.Buffer
	out := filepath.Join(t.TempDir(), "report.json")
	cfg := stagedConfig(dir, "./b", siteZeroF)
	cfg.command, cfg.progress, cfg.out = rec.command, &progress, out
	_, err := run(t.Context(), cfg, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "pre-flight") || !strings.Contains(err.Error(), "example.com/s/i") {
		t.Errorf("run = %v, want a pre-flight refusal naming example.com/s/i", err)
	}
	if strings.Contains(progress.String(), "[1/") {
		t.Errorf("a mutant ran after a failing pre-flight:\n%s", progress.String())
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("run wrote a report after a failing pre-flight: %v", err)
	}
}

// TestWorkerSkipsAfterEnd requires a worker that receives a mutant once the
// context has ended not to start it (row F14). runAll's dispatcher can hand a
// mutant over and see the context end at once, which no interrupt test can
// force, so the worker is run directly over a channel already holding the
// mutant, with the context ended: its guard is the only thing that stops it.
func TestWorkerSkipsAfterEnd(t *testing.T) {
	t.Parallel()
	next := make(chan int, 2)
	next <- 0
	next <- 1
	close(next)
	var started []int
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	worker(ctx, next, func(i int) { started = append(started, i) })
	if len(started) != 0 {
		t.Errorf("a worker started mutants %v after the context ended", started)
	}
	next = make(chan int, 2)
	next <- 0
	next <- 1
	close(next)
	started = nil
	worker(t.Context(), next, func(i int) { started = append(started, i) })
	if !slices.Equal(started, []int{0, 1}) {
		t.Errorf("a worker with a live context started %v, want [0 1]", started)
	}
}

// stagedRun runs cfg with a report in a temporary directory.
func stagedRun(t *testing.T, cfg config) *report {
	t.Helper()
	cfg.out = filepath.Join(t.TempDir(), "report.json")
	rep, err := run(t.Context(), cfg, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// checkStaged requires rep's mutants, in the order of wants, to be wants.
func checkStaged(t *testing.T, rec *stageRecorder, rep *report, wants []stagedWant) {
	t.Helper()
	if len(rep.Mutants) != len(wants) {
		t.Fatalf("%d mutants, want %d", len(rep.Mutants), len(wants))
	}
	for i, w := range wants {
		r := rep.Mutants[i]
		if site := fmt.Sprintf("%s:%d:%d", r.File, r.Line, r.Column); site != w.site {
			t.Fatalf("mutant %d is %s, want %s", i, site, w.site)
		}
		if r.Outcome != w.outcome || r.Stage != w.stage || !slices.Equal(r.Failed, w.failed) {
			t.Errorf("%s: %s, stage %d, failed %v; want %s, stage %d, failed %v (error %q)",
				w.site, r.Outcome, r.Stage, r.Failed, w.outcome, w.stage, w.failed, r.Error)
		}
		stages, _ := rec.stagesOf(i)
		if fmt.Sprint(stages) != fmt.Sprint(w.stages) {
			t.Errorf("%s: go test commands over %v, want %v", w.site, stages, w.stages)
		}
		if got := rec.markersOf(t, i); !slices.Equal(got, w.markers) {
			t.Errorf("%s: the tests of %v ran, want %v", w.site, got, w.markers)
		}
	}
}

// TestScaledTimeout requires a stage's go test -timeout to be ten times the
// clean time of its slowest package, at least the floor and at most the cap,
// both read from the config (row F12, owner rulings 2026-12-26 and
// 2026-12-27): as a table, through the config's settings, and on the flag
// each stage's go command is given, against the clean times the run's report
// records. A mutant that hangs its package's test ends as a timeout.
func TestScaledTimeout(t *testing.T) {
	t.Parallel()
	const floor, limit = 2 * time.Minute, 20 * time.Minute
	for _, c := range []struct{ clean, want time.Duration }{
		{0, floor},
		{time.Second, floor},
		{11 * time.Second, floor},
		{12 * time.Second, floor},
		{13 * time.Second, 130 * time.Second},
		{30 * time.Second, 5 * time.Minute},
		{119 * time.Second, 1190 * time.Second},
		{120 * time.Second, limit},
		{141 * time.Second, limit},
	} {
		if got := scaledTimeout(c.clean, floor, limit); got != c.want {
			t.Errorf("scaledTimeout(%s, 2m, 20m) = %s, want %s", c.clean, got, c.want)
		}
	}
	small := config{timeout: "5s", floor: "1s", sel: selClosure}
	if err := small.resolve(); err != nil {
		t.Fatal(err)
	}
	small.plan = &plan{clean: map[string]time.Duration{"p": 300 * time.Millisecond, "q": 50 * time.Millisecond, "r": 2 * time.Second}}
	for _, c := range []struct {
		pkgs []string
		want time.Duration
	}{
		{[]string{"p"}, 3 * time.Second},
		{[]string{"q"}, time.Second},
		{[]string{"r"}, 5 * time.Second},
		{[]string{"q", "p"}, 3 * time.Second},
		{[]string{"q", "unknown"}, 5 * time.Second},
	} {
		if got := small.stageTimeout(c.pkgs); got != c.want {
			t.Errorf("floor 1s, cap 5s: stageTimeout(%v) = %s, want %s", c.pkgs, got, c.want)
		}
	}
	def := config{timeout: "20m", sel: selClosure}
	if err := def.resolve(); err != nil {
		t.Fatal(err)
	}
	def.plan = &plan{clean: map[string]time.Duration{"p": 30 * time.Second, "q": time.Second}}
	if got := def.stageTimeout([]string{"p"}); got != 5*time.Minute {
		t.Errorf("the default floor and cap: stageTimeout(30s) = %s, want 5m", got)
	}
	if got := def.stageTimeout([]string{"q"}); got != 2*time.Minute {
		t.Errorf("the default floor and cap: stageTimeout(1s) = %s, want 2m", got)
	}
	// Wrong bounds would leave the hanging mutant below to go test's -timeout
	// alone, since no deadline ends it here: stop before it is run.
	if t.Failed() {
		return
	}

	needGo(t)
	dir := fixtureModule(t, "staged", "example.com/s")
	rec := &stageRecorder{dir: dir, markers: t.TempDir()}
	cfg := stagedConfig(dir, "./b", siteLimit+","+siteSpin)
	cfg.command = shortHangs(rec.command, hangSpin)
	rep := stagedRun(t, cfg)
	if got := rep.Mutants[1].Outcome; got != timedOut {
		t.Errorf("%s, which hangs a's test: %s, want timeout", siteSpin, got)
	}
	cfg.floorD, cfg.wait = 10*time.Minute, 20*time.Minute
	for i := range rep.Mutants {
		pkgs, flags := rec.stagesOf(i)
		if len(pkgs) == 0 {
			t.Errorf("mutant %d ran no stage", i)
		}
		for j, ps := range pkgs {
			var slowest time.Duration
			for _, p := range ps {
				secs, ok := rep.Clean[p]
				if !ok {
					t.Fatalf("the report has no clean time for %s: %v", p, rep.Clean)
				}
				slowest = max(slowest, time.Duration(secs*float64(time.Second)))
			}
			if want := scaledTimeout(slowest, cfg.floorD, cfg.wait).String(); flags[j][0] != want {
				t.Errorf("mutant %d, stage over %v: -timeout=%s, want %s (clean %s)", i, ps, flags[j][0], want, slowest)
			}
		}
	}
}

// TestSkip requires -skip under -select=closure on the pre-flight and on
// every stage's go command, so the tests it names never decide a mutant (row
// F15). Limit's mutant, which only b's TestB kills, then survives. The
// module selection's -skip is TestRun's case.
func TestSkip(t *testing.T) {
	needGo(t)
	t.Parallel()
	dir := fixtureModule(t, "staged", "example.com/s")
	rec := &stageRecorder{dir: dir, markers: t.TempDir()}
	cfg := stagedConfig(dir, "./b", siteLimit)
	cfg.skip = "TestB"
	cfg.command = rec.command
	rep := stagedRun(t, cfg)
	if r := rep.Mutants[0]; r.Outcome != survived || r.Stage != 3 {
		t.Errorf("%s with -skip TestB: %s, stage %d; want survived, stage 3", siteLimit, r.Outcome, r.Stage)
	}
	var pre int
	for _, c := range rec.goTests() {
		if overlayOf(c) == "" {
			pre++
			if flagOf(c, "-skip=") != "TestB" {
				t.Errorf("the pre-flight %v lacks -skip=TestB", c)
			}
		}
	}
	if pre != 1 {
		t.Errorf("%d pre-flight commands, want one", pre)
	}
	pkgs, flags := rec.stagesOf(0)
	if len(pkgs) != 3 {
		t.Errorf("stages %v, want three", pkgs)
	}
	for j, f := range flags {
		if f[1] != "TestB" {
			t.Errorf("stage %d over %v has -skip=%q, want TestB", j+1, pkgs[j], f[1])
		}
	}
}
