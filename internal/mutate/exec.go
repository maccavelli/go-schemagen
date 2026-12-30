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
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The outcomes of a mutant.
const (
	killed   = "killed"
	survived = "survived"
	invalid  = "invalid"
	timedOut = "timeout"
)

// result is the record of one mutant in the report.
type result struct {
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Column   int      `json:"column"`
	Operator string   `json:"operator"`
	Original string   `json:"original"`
	Mutant   string   `json:"mutant"`
	Outcome  string   `json:"outcome"`
	Failed   []string `json:"failed,omitempty"`
	Seconds  float64  `json:"seconds"`
	// Stage is the test stage that decided the mutant, 0 when no stage ran
	// (row F16 of 0003-MADR-fast-mutation-runs.md; stages arrive in FM2).
	Stage int `json:"stage"`
	// GOOS is the operating system the mutant ran on (row F44).
	GOOS string `json:"goos"`
	// Error is the go command's output when the mutant did not build.
	Error string `json:"error,omitempty"`
}

// testEvent is the part of a go test -json event the runner reads.
type testEvent struct {
	Action      string
	Package     string
	Test        string
	Output      string
	FailedBuild string
	Elapsed     float64
}

// grace is how long the go command may run beyond the test timeout, for
// building the mutant and reporting.
const grace = 2 * time.Minute

// withTimeout makes the deadline of the timeout plus grace. The package's tests
// replace it in TestMain with one that never ends, so no clock decides them.
var withTimeout = context.WithTimeout

// runMutant writes the mutant of s into work, and runs go test in dir with an
// overlay that puts it in place of the file, so the tree is never written.
func runMutant(ctx context.Context, cfg config, work string, n int, s site, src []byte) (r result) {
	r = result{File: s.File, Line: s.Line, Column: s.Col, Operator: s.Op, Original: s.Orig, Mutant: s.Repl, GOOS: runtime.GOOS}
	start := time.Now()
	defer func() { r.Seconds = time.Since(start).Round(10 * time.Millisecond).Seconds() }()
	out, err := mutant(s.File, src, s)
	if err != nil {
		r.Outcome, r.Error = invalid, err.Error()
		return r
	}
	file := filepath.Join(work, strconv.Itoa(n)+".go")
	overlay := filepath.Join(work, strconv.Itoa(n)+".json")
	abs, err := filepath.Abs(filepath.Join(cfg.dir, filepath.FromSlash(s.File)))
	if err == nil {
		err = os.WriteFile(file, out, 0o600)
	}
	if err == nil {
		var ov []byte
		ov, err = json.Marshal(map[string]map[string]string{"Replace": {abs: file}})
		if err == nil {
			err = os.WriteFile(overlay, ov, 0o600)
		}
	}
	if err != nil {
		r.Outcome, r.Error = invalid, err.Error()
		return r
	}
	if cfg.sel == selClosure {
		runStages(ctx, cfg, &r, overlay, s.File)
		return r
	}
	ctx, cancel := cfg.deadlineContext(ctx)
	defer cancel()
	cmd := cfg.cmd(ctx, "go", testArgs(cfg, overlay)...)
	cmd.Dir = cfg.dir
	setEnv(cmd, cfg.env)
	cmd.WaitDelay = 10 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	classify(&r, runErr, ctx.Err(), &stdout, stderr.String())
	return r
}

// deadlineContext returns ctx under the run's hang guard, the timeout plus
// grace, or under the test seam's deadline. The pre-flight's build, its tests
// and each mutant have one of their own; a mutant's spans every stage under
// -select=closure (row F11).
func (cfg *config) deadlineContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if cfg.deadline != nil {
		return cfg.deadline(ctx)
	}
	return withTimeout(ctx, cfg.wait+grace)
}

// runStages runs a mutant's stages in order under one deadline, each a go
// test of its packages through overlay with the scaled timeout of row F12 and
// the run's -skip (row F15), and sets r from them. A mutant with no stage
// survives, stage 0, with no go test run (row F04): every test binary it
// could change runs as it does unmutated. The first stage that kills, times
// out or does not build decides the mutant, and later stages do not run (rows
// F02, F09 and F10); it survives only when every stage passes, and its stage
// is then the last. Once ctx ends no other stage starts (row F14).
//
// Before stage 1, stage 0 builds the packages the test binaries do not compile
// for the mutant, which go test compiles in the module selection (row F04): a
// mutant that breaks their compilation is invalid, stage 0.
func runStages(ctx context.Context, cfg config, r *result, overlay, file string) {
	mctx, cancel := cfg.deadlineContext(ctx)
	defer cancel()
	r.Outcome = survived
	if !buildStage(mctx, cfg, r, overlay, cfg.plan.build[cfg.plan.byDir[path.Dir(file)]]) {
		return
	}
	stages := cfg.plan.stagesFor(file)
	for _, st := range stages {
		stageCtx := mctx
		var sr result
		cmd := cfg.cmd(stageCtx, "go", goTestArgs(overlay, cfg.stageTimeout(st.pkgs).String(), cfg.skip, st.pkgs)...)
		cmd.Dir = cfg.dir
		setEnv(cmd, cfg.env)
		cmd.WaitDelay = 10 * time.Second
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		runErr := cmd.Run()
		classify(&sr, runErr, mctx.Err(), &stdout, stderr.String())
		r.Stage, r.Outcome, r.Failed, r.Error = st.n, sr.Outcome, sr.Failed, sr.Error
		if r.Outcome != survived || ctx.Err() != nil {
			return
		}
	}
}

// buildStage is stage 0 of a mutant: go build of pkgs through overlay, its
// output discarded. It returns false, with r set, when the mutant is decided:
// a build failure is invalid, and a deadline that ends is a timeout. Nothing
// to build, or a build that succeeds, returns true.
func buildStage(ctx context.Context, cfg config, r *result, overlay string, pkgs []string) bool {
	if len(pkgs) == 0 {
		return true
	}
	cmd := cfg.cmd(ctx, "go", append([]string{"build", "-overlay=" + overlay, "-o", os.DevNull}, pkgs...)...)
	cmd.Dir = cfg.dir
	setEnv(cmd, cfg.env)
	cmd.WaitDelay = 10 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	switch {
	case err == nil:
		return true
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		r.Outcome = timedOut
	default:
		r.Outcome, r.Error = invalid, strings.TrimSpace(out.String())
	}
	return false
}

// setEnv adds vars to the environment cmd inherits. It is called after
// cmd.Dir is set, so the inherited environment keeps the PWD that names
// cmd.Dir, by which the go command resolves -overlay's paths.
func setEnv(cmd *exec.Cmd, vars []string) {
	if len(vars) > 0 {
		cmd.Env = append(cmd.Environ(), vars...)
	}
}

// testArgs returns the go test arguments of a run under -select=module:
// through overlay when it is not empty, with the run's -timeout and -skip,
// over cfg.pkgs.
func testArgs(cfg config, overlay string) []string {
	return goTestArgs(overlay, cfg.timeout, cfg.skip, strings.Fields(cfg.pkgs))
}

// goTestArgs returns the arguments of one go test command: through overlay
// when it is not empty, with timeout, and -skip when skip is not empty, over
// pkgs.
func goTestArgs(overlay, timeout, skip string, pkgs []string) []string {
	args := []string{"test"}
	if overlay != "" {
		args = append(args, "-overlay="+overlay)
	}
	args = append(args, "-count=1", "-failfast", "-json", "-timeout="+timeout)
	if skip != "" {
		args = append(args, "-skip="+skip)
	}
	return append(args, pkgs...)
}

// preflight runs the tests once on the unmutated tree, with the run's flags
// and build cache, which it warms: cfg.pkgs under -select=module, and under
// -select=closure the union of the stages of chosen's mutants, nothing when
// that is empty. A tree whose tests fail would credit every mutant with a
// kill, so a failure is an error naming the failing packages (row F13 of
// 0003-MADR-fast-mutation-runs.md). It returns each test package's elapsed
// time, by import path, from which a stage's timeout is scaled (row F12).
func preflight(ctx context.Context, cfg config, chosen []site) (map[string]time.Duration, error) {
	args := testArgs(cfg, "")
	if cfg.plan != nil {
		if err := preflightBuild(ctx, cfg, chosen); err != nil {
			return nil, err
		}
		union := cfg.plan.union(chosen)
		if len(union) == 0 {
			return map[string]time.Duration{}, nil
		}
		args = goTestArgs("", cfg.timeout, cfg.skip, union)
	}
	ctx, cancel := cfg.deadlineContext(ctx)
	defer cancel()
	cmd := cfg.cmd(ctx, "go", args...)
	cmd.Dir = cfg.dir
	setEnv(cmd, cfg.env)
	cmd.WaitDelay = 10 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	switch {
	case err == nil:
		return cleanTimes(&stdout), nil
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, fmt.Errorf("pre-flight: the unmutated tree's tests did not end within %s", cfg.wait+grace)
	}
	if failed := failedPackages(&stdout); len(failed) > 0 {
		return nil, fmt.Errorf("pre-flight: the unmutated tree fails go test in %s", strings.Join(failed, ", "))
	}
	return nil, fmt.Errorf("pre-flight: go test of the unmutated tree failed: %w: %s", err, strings.TrimSpace(stderr.String()))
}

// preflightBuild builds, unmutated, the packages stage 0 builds for chosen's
// mutants (row F04), which no test package's pre-flight run compiles: a
// package among them that does not build already would make every mutant
// importing it invalid, so the run is refused as the module selection's is
// (row F13, amended 2026-12-28).
func preflightBuild(ctx context.Context, cfg config, chosen []site) error {
	var targets []string
	for _, s := range chosen {
		targets = append(targets, cfg.plan.build[cfg.plan.byDir[path.Dir(s.File)]]...)
	}
	slices.Sort(targets)
	targets = slices.Compact(targets)
	if len(targets) == 0 {
		return nil
	}
	ctx, cancel := cfg.deadlineContext(ctx)
	defer cancel()
	cmd := cfg.cmd(ctx, "go", append([]string{"build", "-o", os.DevNull}, targets...)...)
	cmd.Dir = cfg.dir
	setEnv(cmd, cfg.env)
	cmd.WaitDelay = 10 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	switch {
	case err == nil:
		return nil
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("pre-flight: the unmutated tree's build did not end within %s", cfg.wait+grace)
	}
	return fmt.Errorf("pre-flight: the unmutated tree does not build in %s: %w: %s", strings.Join(targets, ", "), err, strings.TrimSpace(out.String()))
}

// cleanTimes returns the elapsed time of each package that passed, from go
// test -json events.
func cleanTimes(stdout io.Reader) map[string]time.Duration {
	out := map[string]time.Duration{}
	dec := json.NewDecoder(stdout)
	for {
		var e testEvent
		if dec.Decode(&e) != nil {
			return out
		}
		if e.Action == "pass" && e.Test == "" && e.Package != "" {
			out[e.Package] = time.Duration(e.Elapsed * float64(time.Second))
		}
	}
}

// failedPackages returns the packages whose test binary failed or did not
// build, from go test -json events, sorted.
func failedPackages(stdout io.Reader) []string {
	var out []string
	dec := json.NewDecoder(stdout)
	for {
		var e testEvent
		if dec.Decode(&e) != nil {
			break
		}
		if e.Action == "fail" && e.Test == "" && e.Package != "" && !slices.Contains(out, e.Package) {
			out = append(out, e.Package)
		}
	}
	slices.Sort(out)
	return out
}

// treeEntry is one tracked file: its path relative to the run's -dir, with
// forward slashes, and the id of its blob in git's object store.
type treeEntry struct {
	path, blob string
}

// hashEntries returns the tree hash of entries: the sha256 over each path and
// blob id, NUL-terminated, in byte order of path. A blob id is the hash of the
// file's content as git stores it, after line-ending conversion, so the same
// commit hashes the same on every operating system, and the hash can be
// recomputed at a commit from git ls-tree -r (rows F17 and F42).
func hashEntries(entries []treeEntry) string {
	entries = slices.Clone(entries)
	slices.SortFunc(entries, func(a, b treeEntry) int { return strings.Compare(a.path, b.path) })
	h := sha256.New()
	for _, e := range entries {
		h.Write([]byte(e.path + "\x00" + e.blob + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// git runs git in cfg.dir with optional locks off, so a run never rewrites
// the tree's index, and returns its output. A failure is returned with git's
// own message, or the context's error once ctx has ended.
func (cfg *config) git(ctx context.Context, args ...string) ([]byte, error) {
	cmd := cfg.cmd(ctx, "git", append([]string{"-C", cfg.dir}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		if msg := strings.TrimSpace(string(ee.Stderr)); msg != "" {
			return nil, fmt.Errorf("git %s: %w: %s", args[0], err, msg)
		}
	}
	return nil, fmt.Errorf("git %s: %w", args[0], err)
}

// porcelainPaths returns the paths named by git status --porcelain=v1 -z
// output. A record is "XY path"; when X or Y is R or C (a rename or a copy)
// the next record is the original path alone, with no "XY " prefix, and is
// named too.
func porcelainPaths(st []byte) []string {
	var names []string
	follow := false
	for e := range strings.SplitSeq(strings.TrimRight(string(st), "\x00"), "\x00") {
		if follow {
			names = append(names, e)
			follow = false
			continue
		}
		if len(e) <= 3 {
			continue
		}
		names = append(names, e[3:])
		follow = strings.ContainsAny(e[:2], "RC")
	}
	return names
}

// treeHash returns the tree hash of the files git tracks under cfg.dir: the
// sha256 over the path and blob id of each (hashEntries), from git ls-files
// -s, so ignored and untracked files do not count. It refuses, with the
// reason, a tracked file that differs from the index or HEAD (the hash would
// not name a commit), a directory with no tracked files, and any git error:
// a run's tree is always known (row F17, owner ruling 2026-12-27).
func treeHash(ctx context.Context, cfg config) (string, error) {
	st, err := cfg.git(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=no", "--", ".")
	if err != nil {
		return "", err
	}
	if len(st) > 0 {
		return "", fmt.Errorf("the tree has uncommitted changes to tracked files, refused: %s", strings.Join(porcelainPaths(st), ", "))
	}
	ls, err := cfg.git(ctx, "ls-files", "-s", "-z")
	if err != nil {
		return "", err
	}
	var entries []treeEntry
	for rec := range strings.SplitSeq(string(ls), "\x00") {
		if rec == "" {
			continue
		}
		// <mode> SP <object> SP <stage> TAB <path>
		meta, p, ok := strings.Cut(rec, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return "", fmt.Errorf("git ls-files -s: malformed entry %q", rec)
		}
		entries = append(entries, treeEntry{path: p, blob: fields[1]})
	}
	if len(entries) == 0 {
		return "", fmt.Errorf("no file under %s is tracked by git, refused: the tree hash names the tracked files, so a run needs a git work tree (row F17)", cfg.dir)
	}
	return hashEntries(entries), nil
}

// goVersion returns the version of the go command the run's tests use.
func goVersion(ctx context.Context, cfg config) (string, error) {
	b, err := cfg.cmd(ctx, "go", "env", "GOVERSION").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOVERSION: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// classify sets r's outcome from the go command's exit and its -json events:
// exit 0 is survived; a build failure is invalid; a test timeout, or the
// command outliving its deadline, is timeout; a failed test is killed.
func classify(r *result, runErr, ctxErr error, stdout io.Reader, stderr string) {
	if runErr == nil {
		r.Outcome = survived
		return
	}
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		r.Outcome = timedOut
		return
	}
	var built, failed, timeout bool
	var buildOut strings.Builder
	dec := json.NewDecoder(stdout)
	for {
		var e testEvent
		if dec.Decode(&e) != nil {
			break
		}
		switch {
		case e.Action == "build-output":
			buildOut.WriteString(e.Output)
		case e.Action == "build-fail" || e.FailedBuild != "":
			built = true
		case e.Action == "fail":
			failed = true
			if e.Test != "" && !slices.Contains(r.Failed, e.Test) {
				r.Failed = append(r.Failed, e.Test)
			}
		case strings.Contains(e.Output, "panic: test timed out after"):
			timeout = true
		}
	}
	slices.Sort(r.Failed)
	switch {
	case built || !failed:
		r.Outcome, r.Error = invalid, strings.TrimSpace(buildOut.String()+stderr)
		r.Failed = nil
	case timeout:
		r.Outcome, r.Failed = timedOut, nil
	default:
		r.Outcome = killed
	}
}
