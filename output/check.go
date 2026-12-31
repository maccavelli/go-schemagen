package output

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/maccavelli/go-schemagen/emit"
)

// maxReported is how many type errors Check lists before it counts the rest.
const maxReported = 10

// Check type-checks files together with the hand-written Go files of dir, and
// returns an error listing what does not check.
//
// It checks the package as built, the hand-written files with the generated
// files that are not tests, and then the package as tested, which adds the
// hand-written in-package test files and the generated ones, so a name a test
// file of either kind declares twice is refused
// (0019-PLAN-generator-hardening.md, G15). The hand-written files are those
// the go command would build or test in dir for the host, less the generated
// names; dir must exist (G16). The language version is the go line of the
// go.mod that holds dir, by FindGoMod, when there is one (0049-MADR, G28).
// Imports are read from source. Standard-library packages come from a
// generation, one file set and one source importer over it, that the calls in
// the process share; when its file set reaches 128 MiB the next call replaces
// it whole, and a call in progress keeps the generation it started with. A
// call removes the files it parsed from that file set when it ends. An
// import of another package of the module under dir, such as the root's of an
// internal package, is checked from source through moduleImporter on every
// call (upstream 0052-PLAN, phase 3, the deviation of 2026-11-10). When the
// host check imports any other package, it is run again from the start on a
// private generation that serves every import of that call, the standard
// library included, so such a call imports the standard library from source
// each time (row B12 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
// Concurrent calls are safe: imports on one generation take turns.
//
// The files of the package under the root, in the layout's first directory
// other than the root, are then checked with its hand-written files, when
// its directory exists, through an importer
// that returns the root package just checked for root, its import path, and
// the generation's for any other path: the root exists only in memory
// until Write (0039-PLAN-five-adopter-additions-on-schema-1-25-0.md, 2f).
// The hand-written files of that package are checked even when nothing
// renders into it.
//
// The tree checked is the one Write leaves: the stale generated files that
// Write removes, by staleFiles, are not read as hand-written
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G1).
//
// The root's external test package, its package *_test files, is checked
// too, against the package as tested, and so is each package of the module
// under dir that it imports, from source, against the same root
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G27).
//
// Check holds paths to the contract Write states (ErrInvalidPath,
// ErrPathCollision) and runs the same preflight, before the toolchain starts:
// every generated target, layout directory, stale candidate and Go source file
// of a package it inspects, including a package of the module the root imports,
// must be a regular file or directory, never a link. dir is read through one
// os.Root; the go command, the enclosing go.mod or workspace files, trusted
// imports and the compiler's own temporary files are outside that boundary, and
// -overlay is not a sandbox against a workspace replaced while Check runs. Only
// the first layout directory other than the root is type-checked; every entry of
// Layout.Dirs is validated.
//
// The host is not the only platform the package is built for. For linux/amd64
// and windows/amd64, when the files the go command would build or test there
// differ from the host's, the package and its tests are compiled by the go
// command for that platform, with the generated files in memory through
// -overlay, since the in-process importer reads the standard library for the
// host alone (G9, as amended by 0049-PLAN-generator-fixes.md's phase 3,
// deviation 1).
//
// ctx must not be nil: a nil one is refused before any work (row B18). Check
// checks it on entry, before the host check and each package it type-checks,
// and before each compile for another platform; the go command runs under
// ctx, so a cancellation kills it, and Check waits for it to exit and drains
// its output for at most two seconds more before it removes its scratch
// directory and returns (rows B4 and B5). A cancellation returns an error that
// wraps ctx's, with the go command's output when there is some. The type
// checker and a file system call in progress are not interrupted, and the go
// command's own children are not waited for.
func Check(ctx context.Context, dir, root string, files []emit.File, layout emit.Layout) error {
	return checkWith(ctx, "go", dir, root, files, layout)
}

// checkWith is Check with the name of the go command, so a test can put a
// recording stand-in in its place.
func checkWith(ctx context.Context, goBin, dir, root string, files []emit.File, layout emit.Layout) error {
	if ctx == nil {
		return errors.New("output: Check: nil context")
	}
	if err := checkCtx(ctx, "entry"); err != nil {
		return err
	}
	if err := validatePaths(files, layout); err != nil {
		return err
	}
	r, err := openOutputRoot(dir)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // read only; a close error loses nothing.
	t := tree{r: r, dir: dir}
	stale, err := inspect(r, files, layout)
	if err != nil {
		return err
	}
	// Only the root's package and the first package under it are
	// type-checked (0005-MADR, C5); the files of any other layout directory
	// are neither.
	sub := subDir(layout)
	var rootFiles, underFiles []emit.File
	for _, f := range files {
		switch f.Dir {
		case "":
			rootFiles = append(rootFiles, f)
		case sub:
			underFiles = append(underFiles, f)
		}
	}
	host, err := listFor(t, sub, rootFiles, underFiles, stale, platform{})
	if err != nil {
		return err
	}
	version, err := goVersion(dir)
	if err != nil {
		return err
	}
	if err := checkCtx(ctx, "host"); err != nil {
		return err
	}
	if err := checkHost(ctx, t, sub, root, version, rootFiles, underFiles, host); err != nil {
		return err
	}
	seen := []fileLists{host}
	for _, p := range otherPlatforms {
		l, err := listFor(t, sub, rootFiles, underFiles, stale, p)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(seen, l.equal) {
			continue
		}
		seen = append(seen, l)
		if err := checkCtx(ctx, "compile"); err != nil {
			return err
		}
		if err := compileFor(ctx, goBin, dir, sub, files, stale, p, l.under); err != nil {
			return err
		}
	}
	return nil
}

// checkHost type-checks the package for the host in process, as Check says:
// as built, as tested, its external tests, and the package under the root. It
// runs one pass on the shared generation, which it takes once, and, when that
// pass reaches an import outside the standard library and the module under
// the root, runs the whole host check once more on a private generation
// (row B12).
func checkHost(ctx context.Context, t tree, sub, root, version string, rootFiles, underFiles []emit.File, l fileLists) error {
	err := checkHostGeneration(ctx, acquireGeneration(), false, t, sub, root, version, rootFiles, underFiles, l)
	if !errors.Is(err, errExternalRestart) {
		return err
	}
	return checkHostGeneration(ctx, newImportGeneration(), true, t, sub, root, version, rootFiles, underFiles, l)
}

// checkHostGeneration is one host-check pass on gen: every file it parses and
// every import it makes go into gen alone. With allowExternal false, an import
// outside the standard library ends the pass with errExternalRestart.
func checkHostGeneration(ctx context.Context, gen *importGeneration, allowExternal bool, t tree, sub, root, version string, rootFiles, underFiles []emit.File, l fileLists) error {
	imp := &importerSet{gen: gen, allowExternal: allowExternal, class: map[importKey]bool{}, keep: map[string]bool{}}
	pf := &passFiles{gen: gen}
	defer pf.release()
	// The root imports the module's other packages, never itself: mod serves
	// none for root.
	mod := &moduleImporter{t: t, pf: pf, root: root, version: version, next: imp, done: map[string]*types.Package{}}
	built := slices.DeleteFunc(slices.Clone(rootFiles), func(f emit.File) bool { return strings.HasSuffix(f.Name, "_test.go") })
	if err := checkCtx(ctx, "package"); err != nil {
		return err
	}
	pkg, err := checkPackage(t, "", version, l.hand, built, mod, pf)
	if err := imp.settle(err); err != nil {
		return err
	}
	tested := pkg
	if len(built) != len(rootFiles) || len(l.tests) > 0 {
		if err := checkCtx(ctx, "package"); err != nil {
			return err
		}
		tested, err = checkPackage(t, "", version, slices.Concat(l.hand, l.tests), rootFiles, mod, pf)
		if err := imp.settle(err); err != nil {
			return err
		}
	}
	if len(l.xtests) > 0 {
		if err := checkCtx(ctx, "package"); err != nil {
			return err
		}
		mi := &moduleImporter{t: t, pf: pf, root: root, version: version, pkg: tested, next: imp, done: map[string]*types.Package{}}
		_, err := checkPackage(t, "", version, l.xtests, nil, mi, pf)
		if err := imp.settle(err); err != nil {
			return err
		}
	}
	if !l.under {
		return nil
	}
	if err := checkCtx(ctx, "package"); err != nil {
		return err
	}
	_, err = checkPackage(t, sub, version, l.uhand, underFiles, servingImporter{path: root, pkg: pkg, next: imp}, pf)
	return imp.settle(err)
}

// platform is a GOOS and GOARCH; the zero platform is the host.
type platform struct{ goos, goarch string }

func (p platform) String() string {
	if p.goos == "" {
		return "the host"
	}
	return p.goos + "/" + p.goarch
}

// otherPlatforms are the platforms besides the host that Check compiles for
// when their files differ from the host's: those CI builds for
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G9).
var otherPlatforms = []platform{{"linux", "amd64"}, {"windows", "amd64"}}

// fileLists are the hand-written files of dir the go command would build or
// test for one platform: the root's, its in-package tests, its external
// tests, and the package under the root's, which is checked when under is
// true.
type fileLists struct {
	hand, tests, xtests, uhand []string
	under                      bool
}

func (l fileLists) equal(o fileLists) bool {
	return slices.Equal(l.hand, o.hand) && slices.Equal(l.tests, o.tests) && slices.Equal(l.xtests, o.xtests) &&
		slices.Equal(l.uhand, o.uhand) && l.under == o.under
}

// listFor lists the hand-written files of dir and of the package under it for
// p, less the generated and the stale ones.
func listFor(t tree, sub string, rootFiles, underFiles []emit.File, stale []string, p platform) (fileLists, error) {
	var l fileLists
	var err error
	if l.hand, l.tests, l.xtests, err = handWritten(t, "", rootFiles, staleIn(stale, ""), p); err != nil {
		return l, err
	}
	if sub != "" {
		_, present, err := lstat(t.r, sub)
		if err != nil {
			return l, err
		}
		if present {
			if l.uhand, _, _, err = handWritten(t, sub, underFiles, staleIn(stale, sub), p); err != nil {
				return l, err
			}
		}
	}
	l.under = len(underFiles) > 0 || len(l.uhand) > 0
	return l, nil
}

// compileFor compiles the package in dir and its tests, and the package under
// it when under is set, for p with the go command, as `go test -c` builds
// them, files in place of what dir holds by -overlay: the generated files
// with their rendered bytes, and the stale files as deleted. Nothing under
// dir is written.
func compileFor(ctx context.Context, goBin, dir, sub string, files []emit.File, stale []string, p platform, under bool) error {
	tmp, err := os.MkdirTemp("", "schemagen-check-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // a temporary directory; failing to remove it loses nothing.
	// The go command resolves its working directory through symbolic links,
	// as macOS's temporary directories need, so the overlay's paths must too,
	// or they match nothing and the rendered files are silently left out.
	abs, err := filepath.Abs(dir)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return err
	}
	replace := map[string]string{}
	for i, f := range files {
		src := filepath.Join(tmp, strconv.Itoa(i)+".go")
		if err := os.WriteFile(src, f.Src, 0o600); err != nil {
			return err
		}
		replace[filepath.Join(abs, filepath.FromSlash(f.Path()))] = src
	}
	for _, s := range stale {
		replace[filepath.Join(abs, filepath.FromSlash(s))] = ""
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return err
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0o600); err != nil {
		return err
	}
	bin := filepath.Join(tmp, "bin") + string(filepath.Separator)
	if err := os.Mkdir(bin, 0o750); err != nil {
		return err
	}
	pkgs := []string{"."}
	if under {
		pkgs = append(pkgs, "./"+sub)
	}
	cmd := newCrossCompileCommand(ctx, goBin, overlayPath, bin, pkgs)
	cmd.Dir = abs
	cmd.Env = append(os.Environ(), "GOOS="+p.goos, "GOARCH="+p.goarch, "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		text := strings.ReplaceAll(strings.TrimSpace(string(out)), "\n", "\n\t")
		// A killed go command exits with a signal, not ctx's error: a
		// cancellation is named and wrapped, beside what the command said.
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("output: compiling for %s with %s stopped: %w (%w):\n\t%s", p, dir, cerr, err, text)
		}
		return fmt.Errorf("generated code does not compile for %s with %s: %w:\n\t%s", p, dir, err, text)
	}
	return nil
}

// waitDelay is how long the go command's output pipes are drained after it
// exits or is killed (row B5 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
// It is cleanup, not a compile timeout. Only a test that is not parallel
// changes it, restoring it when it ends.
var waitDelay = 2 * time.Second

// commandBuilt is the seam that shows compileFor runs the builder's command
// (row B5): when an in-package test that is not parallel sets it, it is called
// with each command newCrossCompileCommand returns.
var commandBuilt func(*exec.Cmd)

// newCrossCompileCommand is the go command compileFor runs: `go test -c`
// writing into binDir, with the overlay at overlayPath, for pkgs. It is bound
// to ctx, which kills it when canceled, and its output pipes are drained for
// at most waitDelay after it exits or is killed, so a child of it that holds
// them cannot keep Check waiting (row B5).
func newCrossCompileCommand(ctx context.Context, goBin, overlayPath, binDir string, pkgs []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, goBin, slices.Concat([]string{"test", "-c", "-o", binDir, "-overlay", overlayPath}, pkgs)...) //nolint:gosec // G204: the go command, with paths Check makes.
	cmd.WaitDelay = waitDelay
	if commandBuilt != nil {
		commandBuilt(cmd)
	}
	return cmd
}

// checkpoint is the cancellation seam of row B4 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md:
// when an in-package test that is not parallel sets it, it is called with the
// name of each point where Check or Write checks its context, just before the
// check.
var checkpoint func(name string)

// checkCtx is one point where Check or Write checks ctx, named for the
// checkpoint seam.
func checkCtx(ctx context.Context, name string) error {
	if checkpoint != nil {
		checkpoint(name)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("output: stopped at %s: %w", name, err)
	}
	return nil
}

// moduleImporter serves the external test package of the root: pkg, the root
// as tested, for root; each package of the module under dir that is imported,
// type-checked from source against that same root, cached in done; and next's
// for any other path (0049-MADR-remediate-the-2026-11-01-debugging-pass.md,
// G27). With pkg nil it serves the root's own checks, which import the
// module's other packages and never the root; an import of the root is then
// refused (upstream 0052-PLAN, phase 3, the deviation of 2026-11-10). It is used by one check at a time.
type moduleImporter struct {
	t             tree
	pf            *passFiles
	root, version string
	pkg           *types.Package
	next          types.ImporterFrom
	done          map[string]*types.Package
}

func (m *moduleImporter) Import(path string) (*types.Package, error) {
	return m.ImportFrom(path, "", 0)
}

func (m *moduleImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if path == m.root {
		if m.pkg == nil {
			return nil, fmt.Errorf("%s: imports the root it is checked for", path)
		}
		return m.pkg, nil
	}
	rel, ok := strings.CutPrefix(path, m.root+"/")
	if !ok {
		return m.next.ImportFrom(path, dir, mode)
	}
	if p, ok := m.done[path]; ok {
		return p, nil
	}
	if err := m.t.sources(rel); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	ctxt := m.t.context(platform{})
	bp, err := ctxt.ImportDir(m.t.display(rel), 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	fset := m.pf.gen.fset
	parsed := make([]*ast.File, 0, len(bp.GoFiles))
	for _, name := range bp.GoFiles {
		src, err := m.t.read(rel + "/" + name)
		if err != nil {
			return nil, err
		}
		f, err := m.pf.parse(m.t.display(rel+"/"+name), src)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, f)
	}
	var first error
	conf := types.Config{GoVersion: m.version, Importer: m, Error: func(err error) {
		if first == nil {
			first = err
		}
	}}
	p, _ := conf.Check(path, fset, parsed, nil) //nolint:errcheck // Error keeps the first error, the one returned.
	if first != nil {
		return nil, fmt.Errorf("%s, checked against the generated root: %w", path, first)
	}
	m.done[path] = p
	return p, nil
}

// staleIn returns the names of the files of stale, paths under the output
// directory, that are in its package directory d.
func staleIn(stale []string, d string) map[string]bool {
	out := map[string]bool{}
	for _, p := range stale {
		dir, name, found := strings.CutLast(p, "/")
		if !found {
			dir, name = "", p
		}
		if dir == d {
			out[name] = true
		}
	}
	return out
}

// servingImporter returns pkg for path and defers every other import to next.
type servingImporter struct {
	path string
	pkg  *types.Package
	next types.ImporterFrom
}

func (s servingImporter) Import(path string) (*types.Package, error) {
	return s.ImportFrom(path, "", 0)
}

func (s servingImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if path == s.path {
		return s.pkg, nil
	}
	return s.next.ImportFrom(path, dir, mode)
}

// checkPackage type-checks the hand-written files named hand, in the package
// directory rel of the tree, with the generated files, importing through imp
// and parsing through pf into the file set of imp's generation, and returns
// the package. Its error is formatted before pf releases the files.
func checkPackage(t tree, rel, version string, hand []string, files []emit.File, imp types.ImporterFrom, pf *passFiles) (*types.Package, error) {
	fset := pf.gen.fset
	parsed := make([]*ast.File, 0, len(hand)+len(files))
	for _, name := range hand {
		p := join(rel, name)
		src, err := t.read(p)
		if err != nil {
			return nil, err
		}
		f, err := pf.parse(t.display(p), src)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, f)
	}
	// The package's name, from its files: a hand-written file's when nothing
	// is generated into the directory.
	pkg := ""
	if len(parsed) > 0 {
		pkg = parsed[0].Name.Name
	}
	for _, gf := range files {
		f, err := pf.parse(t.display(join(rel, gf.Name)), gf.Src)
		if err != nil {
			return nil, err
		}
		pkg = f.Name.Name
		parsed = append(parsed, f)
	}

	var errs []types.Error
	conf := types.Config{
		GoVersion: version,
		Importer:  imp,
		Error: func(err error) {
			te, ok := errors.AsType[types.Error](err)
			if !ok {
				te = types.Error{Fset: fset, Msg: err.Error()}
			}
			errs = append(errs, te)
		},
	}
	checked, _ := conf.Check(pkg, fset, parsed, nil) //nolint:errcheck // Error collects every error, including the one returned.
	if len(errs) == 0 {
		return checked, nil
	}
	generated := map[string]bool{}
	for _, gf := range files {
		generated[t.display(join(rel, gf.Name))] = true
	}
	return nil, report(t.display(rel), fset, errs, generated)
}

// handWritten returns the names of the Go files the go command would build in
// the package directory rel of the tree for p, of its in-package test files,
// and of its external test files, less the generated ones and the stale ones
// Write removes, by name. The directory's Go files are held to C2 first. A
// missing directory is refused: the generated code needs the hand-written
// runtime beside it (0019-PLAN-generator-hardening.md, G16).
func handWritten(t tree, rel string, files []emit.File, stale map[string]bool, p platform) (hand, tests, xtests []string, err error) {
	_, present, err := lstat(t.r, rel)
	if err != nil {
		return nil, nil, nil, err
	}
	if !present {
		return nil, nil, nil, fmt.Errorf("output directory %s: does not exist", t.display(rel))
	}
	if err := t.sources(rel); err != nil {
		return nil, nil, nil, err
	}
	ctxt := t.context(p)
	bp, err := ctxt.ImportDir(t.display(rel), 0)
	if _, ok := errors.AsType[*build.NoGoError](err); ok {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("output directory: %w", err)
	}
	if len(bp.CgoFiles) > 0 {
		return nil, nil, nil, fmt.Errorf("output directory: cgo file %s is not supported", bp.CgoFiles[0])
	}
	generated := func(name string) bool {
		return stale[name] || slices.ContainsFunc(files, func(f emit.File) bool { return f.Name == name })
	}
	for _, name := range bp.GoFiles {
		if !generated(name) {
			hand = append(hand, name)
		}
	}
	for _, name := range bp.TestGoFiles {
		if !generated(name) {
			tests = append(tests, name)
		}
	}
	for _, name := range bp.XTestGoFiles {
		if !generated(name) {
			xtests = append(xtests, name)
		}
	}
	return hand, tests, xtests, nil
}

// FindGoMod returns the path and the bytes of the go.mod that holds dir: the
// first one found walking up from dir, as the go command finds it. The path
// is "" when there is none. The generator takes the root's import path from
// it, and Check the language version, so the two read the same file
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G28).
func FindGoMod(dir string) (string, []byte, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, err
	}
	for d := abs; ; {
		path := filepath.Join(d, "go.mod")
		b, err := os.ReadFile(path) //nolint:gosec // G304: a go.mod at or above the generator's explicit output directory.
		if err == nil {
			return path, b, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", nil, err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", nil, nil
		}
		d = parent
	}
}

// goVersion returns the go line of the go.mod that holds dir, by FindGoMod,
// as a types.Config GoVersion, or "" when there is none.
func goVersion(dir string) (string, error) {
	path, b, err := FindGoMod(dir)
	if err != nil || path == "" {
		return "", err
	}
	for line := range strings.Lines(string(b)) {
		line, _, _ = strings.Cut(line, "//")
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "go "); ok {
			return "go" + strings.TrimSpace(v), nil
		}
	}
	return "", nil
}

// report lists errs, those in generated files first and each part in
// position order, a secondary error after its primary, at most maxReported of
// them, and counts the rest.
func report(dir string, fset *token.FileSet, errs []types.Error, generated map[string]bool) error {
	// A secondary error's message starts with a tab and belongs to the
	// primary error before it.
	var groups [][]types.Error
	for _, e := range errs {
		if strings.HasPrefix(e.Msg, "\t") && len(groups) > 0 {
			groups[len(groups)-1] = append(groups[len(groups)-1], e)
			continue
		}
		groups = append(groups, []types.Error{e})
	}
	slices.SortStableFunc(groups, func(a, b []types.Error) int {
		pa, pb := fset.Position(a[0].Pos), fset.Position(b[0].Pos)
		return cmp.Or(compareBool(generated[pb.Filename], generated[pa.Filename]), cmp.Compare(pa.Filename, pb.Filename),
			cmp.Compare(pa.Line, pb.Line), cmp.Compare(pa.Column, pb.Column))
	})
	lines := make([]string, 0, len(errs))
	for _, g := range groups {
		for _, e := range g {
			lines = append(lines, e.Error())
		}
	}
	msg := fmt.Sprintf("generated code does not type-check with %s:\n\t%s", dir, strings.Join(lines[:min(len(lines), maxReported)], "\n\t"))
	if n := len(lines) - maxReported; n > 0 {
		msg += fmt.Sprintf("\n\tand %d more", n)
	}
	return errors.New(msg)
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// subDir is the one package directory under the root that the layout names,
// whose package Check type-checks against the root's, or "" for none (SM11).
func subDir(l emit.Layout) string {
	for _, d := range l.Dirs {
		if d != "" {
			return d
		}
	}
	return ""
}
