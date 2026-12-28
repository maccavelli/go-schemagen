package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// listPkg is the part of a go list -json record the closure reads.
type listPkg struct {
	ImportPath string
	Dir        string
	Name       string
	ForTest    string
	Match      []string
	Deps       []string

	TestGoFiles  []string
	XTestGoFiles []string
}

// stage is one go test command of a mutant under -select=closure: its number
// (1 the mutated package's own tests, 2 the rest of the closure but the -last
// packages, 3 the -last packages) and the test packages it runs, by import
// path.
type stage struct {
	n    int
	pkgs []string
}

// plan is a run's test selection under -select=closure, computed once per run
// (row F06 of 0003-MADR-fast-mutation-runs.md): the package of each directory,
// the reverse test dependencies of each package, and the packages -last names.
// The pre-flight adds each test package's clean time (row F12).
type plan struct {
	byDir   map[string]string        // package directory relative to -dir, slash-separated, to import path
	closure map[string][]string      // import path to the test packages whose binary holds it, sorted
	last    map[string]bool          // the import paths -last names
	clean   map[string]time.Duration // a test package's time unmutated, from the pre-flight
	build   map[string][]string      // import path to the packages stage 0 builds for a mutant of it (row F04), sorted
}

// testPkgSuffix ends the import path go list -test gives a test binary's main
// package.
const testPkgSuffix = ".test"

// basePath strips the " [p.test]" a test variant of a package carries.
func basePath(p string) string {
	base, _, _ := strings.Cut(p, " [")
	return base
}

// computePlan lists the module once with go list -test -deps -json, from
// cfg.dir, and returns the closure of every package: the test packages whose
// test binary, internal and external tests included, depends on it (row F01),
// kept to the packages -pkgs names (row F05). A package outside that set
// builds the same test binary as for the unmutated tree, so its result cannot
// change. Every site of chosen must lie in a listed package.
func computePlan(ctx context.Context, cfg config, chosen []site) (*plan, error) {
	pkgPats, lastPats := strings.Fields(cfg.pkgs), strings.Fields(cfg.last)
	args := append([]string{"list", "-test", "-deps", "-json", "./..."}, pkgPats...)
	cmd := cfg.cmd(ctx, "go", append(args, lastPats...)...)
	cmd.Dir = cfg.dir
	setEnv(cmd, cfg.env)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("go list -test -deps: %w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("go list -test -deps: %w", err)
	}
	pkgs, err := decodeList(strings.NewReader(string(out)))
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(cfg.dir)
	if err != nil {
		return nil, err
	}
	p := &plan{byDir: map[string]string{}, closure: map[string][]string{}, last: map[string]bool{}, clean: map[string]time.Duration{}, build: map[string][]string{}}
	inPkgs := map[string]bool{}
	testless := map[string]listPkg{}
	for _, lp := range pkgs {
		if lp.ForTest != "" || basePath(lp.ImportPath) != lp.ImportPath || strings.HasSuffix(lp.ImportPath, testPkgSuffix) {
			continue
		}
		if rel, ok := relDir(root, lp.Dir); ok {
			p.byDir[rel] = lp.ImportPath
		}
		if len(lp.TestGoFiles) == 0 && len(lp.XTestGoFiles) == 0 {
			testless[lp.ImportPath] = lp
		}
		for _, m := range lp.Match {
			inPkgs[lp.ImportPath] = inPkgs[lp.ImportPath] || slices.Contains(pkgPats, m)
			p.last[lp.ImportPath] = p.last[lp.ImportPath] || slices.Contains(lastPats, m)
		}
	}
	for _, lp := range pkgs {
		tested, ok := strings.CutSuffix(lp.ImportPath, testPkgSuffix)
		if !ok || lp.Name != "main" || lp.ForTest != "" {
			continue
		}
		if !inPkgs[tested] {
			continue
		}
		seen := map[string]bool{}
		for _, d := range lp.Deps {
			dep := basePath(d)
			if !seen[dep] {
				seen[dep] = true
				p.closure[dep] = append(p.closure[dep], tested)
			}
		}
	}
	for k := range p.closure {
		slices.Sort(p.closure[k])
	}
	p.planBuilds(inPkgs, testless)
	for _, s := range chosen {
		if _, ok := p.byDir[path.Dir(s.File)]; !ok {
			return nil, fmt.Errorf("%s: go list names no package in its directory, so its tests are not known", s.File)
		}
	}
	return p, nil
}

// planBuilds sets p.build (row F04): for a package, the packages in -pkgs
// that have no test files and import it, directly or not, and the package
// itself when it is in -pkgs and no test binary holds it. go test compiles
// those packages, and no stage of the mutant does, so a stage-0 go build
// over them gives a mutant that breaks their compilation the invalid outcome
// the module selection gives it. A package a test binary holds needs no build
// of its own: that binary does not build with it broken.
func (p *plan) planBuilds(inPkgs map[string]bool, testless map[string]listPkg) {
	for _, pkg := range p.byDir {
		var targets []string
		if inPkgs[pkg] && len(p.closure[pkg]) == 0 {
			targets = append(targets, pkg)
		}
		for q, lp := range testless {
			if q != pkg && inPkgs[q] && slices.ContainsFunc(lp.Deps, func(d string) bool { return basePath(d) == pkg }) {
				targets = append(targets, q)
			}
		}
		slices.Sort(targets)
		if len(targets) > 0 {
			p.build[pkg] = targets
		}
	}
}

// decodeList reads the stream of go list -json records.
func decodeList(r io.Reader) ([]listPkg, error) {
	var out []listPkg
	dec := json.NewDecoder(r)
	for {
		var lp listPkg
		if err := dec.Decode(&lp); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list -json: %w", err)
		}
		out = append(out, lp)
	}
}

// relDir returns dir relative to root, slash-separated, when dir lies under
// root, resolving symbolic links when the plain paths do not match.
func relDir(root, dir string) (string, bool) {
	for range 2 {
		if rel, err := filepath.Rel(root, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel), true
		}
		r, err1 := filepath.EvalSymlinks(root)
		d, err2 := filepath.EvalSymlinks(dir)
		if err1 != nil || err2 != nil {
			return "", false
		}
		root, dir = r, d
	}
	return "", false
}

// stagesFor returns the stages of a mutant of file, empty ones left out (row
// F03): stage 1 the mutated package's own tests, stage 2 the rest of its
// closure but the -last packages, stage 3 the -last packages of its closure
// (row F02). A package -last names is tested in stage 3 even when it is the
// mutated one.
func (p *plan) stagesFor(file string) []stage {
	pkg := p.byDir[path.Dir(file)]
	var by [3][]string
	for _, t := range p.closure[pkg] {
		switch {
		case p.last[t]:
			by[2] = append(by[2], t)
		case t == pkg:
			by[0] = append(by[0], t)
		default:
			by[1] = append(by[1], t)
		}
	}
	var out []stage
	for i, pkgs := range by {
		if len(pkgs) > 0 {
			out = append(out, stage{n: i + 1, pkgs: pkgs})
		}
	}
	return out
}

// union returns the test packages of every stage of chosen's mutants, sorted:
// what the pre-flight runs unmutated under -select=closure.
func (p *plan) union(chosen []site) []string {
	var out []string
	for _, s := range chosen {
		for _, st := range p.stagesFor(s.File) {
			out = append(out, st.pkgs...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// scaledTimeout returns the timeout of a stage whose slowest package took
// clean unmutated: ten times clean, at least floor and at most limit (row F12,
// owner rulings 2026-12-26 and 2026-12-27).
func scaledTimeout(clean, floor, limit time.Duration) time.Duration {
	return min(max(10*clean, floor), limit)
}

// stageTimeout returns the go test -timeout of a stage over pkgs: the scaled
// timeout of its slowest package, between the run's floor and cap. A package
// with no clean time gets the cap.
func (cfg *config) stageTimeout(pkgs []string) time.Duration {
	var slowest time.Duration
	for _, pkg := range pkgs {
		c, ok := cfg.plan.clean[pkg]
		if !ok {
			return cfg.wait
		}
		slowest = max(slowest, c)
	}
	return scaledTimeout(slowest, cfg.floorD, cfg.wait)
}
