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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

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
	base := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", jobs: 1}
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
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", jobs: 1, only: "m.go:13:36,m.go:6:16"}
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
	cfg := config{dir: t.TempDir(), pkgs: "./...", timeout: "5s", wait: 5 * time.Second, jobs: 2}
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
	cfg = config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", jobs: 1, out: filepath.Join(t.TempDir(), "report.json")}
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
func TestRunAllInterrupted(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test for a mutant")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go command is needed: %v", err)
	}
	t.Parallel()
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
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 2,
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
	want := map[string]string{"select": "module", "last": "", "j": "2", "timeout": "5s", "floor": "1s", "skip": "", "tree": tree}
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
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1,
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
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=" + os.DevNull, "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid", "GIT_CONFIG_NOSYSTEM=1")
	cmd.Stdin = strings.NewReader(stdin)
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(b))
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
		cfg := config{dir: c.dir, files: c.file, pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1, out: out}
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
	gitRun(t, a, "", "clone", "--quiet", "-c", "core.autocrlf=true", a, crlf)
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
	cfg := config{dir: a, files: "h.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1, out: out}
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
	rep, err := run(t.Context(), config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", list: true, command: rec.command}, &out)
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
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1, onlyFile: list}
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
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1, only: "m.go:13:36", command: rec.command}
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
	cfg := config{dir: dir, files: "c.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1}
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
	cfg := config{dir: dir, files: "m.go", pkgs: "./...", timeout: "5s", floor: "1s", jobs: 1,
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
