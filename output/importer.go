package output

import (
	"errors"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// importGeneration is one token.FileSet and one source importer over it, which
// every import and parse of a host-check pass shares, so a standard-library
// package has one *types.Package in that pass (row B12 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
// imp is an interface so an in-package test can wrap it with a spy. inGoroot
// holds, as an importKey set keyed by path alone, the import paths that a
// shared pass on this generation found in GOROOT from a neutral directory and
// that go/build answers from the toolchain alone (importerSet.goroot); it
// lives as long as the generation, as the packages do, and is safe for
// concurrent use. It holds at most one key per GOROOT package directory.
type importGeneration struct {
	fset     *token.FileSet
	imp      types.ImporterFrom
	inGoroot sync.Map
}

// passFiles are the files one host-check pass parses into its generation's
// file set: the package it checks, its tests and the module's packages. The
// pass removes them from the set when it ends, so a generation keeps the
// standard library's files only; Base() is not lowered.
type passFiles struct {
	gen   *importGeneration
	files []*token.File
}

// parse parses src as name into the generation's file set and records the
// file for release.
func (p *passFiles) parse(name string, src []byte) (*ast.File, error) {
	f, err := parser.ParseFile(p.gen.fset, name, src, parser.SkipObjectResolution)
	if f != nil {
		if tf := p.gen.fset.File(f.FileStart); tf != nil {
			p.files = append(p.files, tf)
		}
	}
	return f, err
}

// release removes the pass's files from the generation's file set.
func (p *passFiles) release() {
	for _, f := range p.files {
		p.gen.fset.RemoveFile(f)
	}
	p.files = nil
}

// newImportGeneration returns a generation with nothing imported.
func newImportGeneration() *importGeneration {
	fset := token.NewFileSet()
	return &importGeneration{fset: fset, imp: newLockedSourceImporter(fset)}
}

// newLockedSourceImporter returns a source importer over fset whose imports
// hold its lock.
func newLockedSourceImporter(fset *token.FileSet) *lockedImporter {
	return &lockedImporter{fset: fset, imp: importer.ForCompiler(fset, "source", nil)}
}

// sharedGeneration is the generation Check calls share: it keeps the
// standard-library packages it has imported, so a process that checks many
// outputs imports them once, and the import paths it found in GOROOT that the
// toolchain alone answers. It holds nothing else, since the standard library
// cannot change under a process running one toolchain, while every other
// package is read afresh for each Check, and each pass removes the files it
// parsed when it ends. An import from inside GOROOT or below a GOPATH src is
// asked again on every pass: from there go/build looks in a vendor directory
// before GOROOT, so a vendored copy that appears must never be imported into
// the shared generation.
var sharedGeneration atomic.Pointer[importGeneration]

// importerLimit is the size of a shared generation, as its file set's Base
// (the bytes of source parsed into it plus one per file), at which the next
// Check replaces it whole: 128 MiB. Only a test that is not parallel changes
// it, restoring it when it ends.
var importerLimit = 134217728

// afterFirstImport is the pause seam of row B12: when an in-package test that
// is not parallel sets it, it is called once per host-check pass, after the
// pass's first import has returned and outside the generation's lock.
var afterFirstImport func()

// errExternalImport is what the router of a shared pass answers for an
// import outside the standard library and the module under the root.
var errExternalImport = errors.New("output: an import outside the standard library and the module under the root")

// errExternalRestart ends a shared pass that reached such an import, so the
// host check runs again on a private generation.
var errExternalRestart = errors.New("output: the host check imports outside the standard library")

// acquireGeneration returns the shared generation, first replacing it whole
// with a fresh one when its file set has reached importerLimit. Of calls that
// race to replace one generation, one replacement wins and every call returns
// the winner. It is called once, at the start of a Check, never during one.
func acquireGeneration() *importGeneration {
	for {
		g := sharedGeneration.Load()
		if g != nil && g.fset.Base() < importerLimit {
			return g
		}
		if fresh := newImportGeneration(); sharedGeneration.CompareAndSwap(g, fresh) {
			return fresh
		}
	}
}

// importKey is an import path and the absolute directory it is imported from.
type importKey struct{ path, dir string }

// importerSet routes the imports of one host-check pass to gen, the
// generation the pass took when it started, and to no other. On a shared pass
// (allowExternal false) it sends only standard-library packages there: the
// first import of any other package sets external and is answered with
// errExternalImport, so it never reaches the shared generation, and so is
// every later import of the pass, unasked, since the pass is abandoned. On a
// private pass every import goes to gen. One pass is used by one goroutine.
type importerSet struct {
	gen             *importGeneration
	allowExternal   bool
	class           map[importKey]bool // true for a standard-library package
	keep            map[string]bool    // by directory: true when outside GOROOT and every GOPATH src
	external        bool
	firstImportDone bool
}

func (s *importerSet) Import(path string) (*types.Package, error) {
	return s.ImportFrom(path, ".", 0)
}

func (s *importerSet) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if !s.allowExternal && (s.external || !s.goroot(path, dir)) {
		s.external = true
		return nil, errExternalImport
	}
	pkg, err := s.gen.imp.ImportFrom(path, dir, mode)
	if !s.firstImportDone {
		s.firstImportDone = true
		if afterFirstImport != nil {
			afterFirstImport()
		}
	}
	// The router asked where path resolves without the generation's lock,
	// and the source importer resolved it again under the lock: a vendored
	// copy that appeared in between comes back under its own path (it keys
	// its packages by build.Package.ImportPath, srcimporter.go line 82 in
	// go1.27.5). The shared pass must not type-check against it, and the
	// cached copy can be stale, so the pass ends as at a package outside the
	// standard library and the private pass reads it afresh.
	if !s.allowExternal && err == nil && pkg.Path() != path {
		s.external = true
		return nil, errExternalImport
	}
	return pkg, err
}

// goroot reports whether path, imported from dir, is a standard-library
// package, by the call the source importer makes to find it: dir made
// absolute as srcimporter makes it, then classifyImport. Each answer is kept
// for the pass. One is also kept on the generation, for its life and by path
// alone, when dir is neutral (outside GOROOT and every GOPATH src), path is
// not local, and the toolchain alone answers it (answeredByToolchain): then
// go/build's answer is the same from every neutral directory, and the
// standard library cannot change under one toolchain, so a generation asks
// once for each such path. Any other answer is asked again on the next pass.
//
// Why the key may drop the directory (go/build/build.go, go1.27.5). For a
// path that is not local, Context.Import reads srcDir in four places only:
// importGo returns when srcDir is below GOROOT/src (lines 1184 to 1186) and,
// before any go list, when GOROOT/src holds the path as a directory (lines
// 1189 to 1192); the vendor search runs only for a srcDir below GOROOT/src or
// below a GOPATH root's src/ (lines 686 to 723, the test at line 690); and
// gorootFirst reads srcDir only for a path that starts "vendor/" (lines 731
// to 733). Nothing after Found reads it. So from a neutral directory such a
// path takes GOROOT first, from GOROOT alone (lines 735 to 745), whatever the
// directory holds. A local path is joined to srcDir (lines 612 to 665) and
// names a different package from each directory, so it is never kept.
// TestNeutralImportAnswers holds this reading to the installed toolchain.
func (s *importerSet) goroot(path, dir string) bool {
	if dir == "" {
		dir = "."
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	k := importKey{path, dir}
	if g, ok := s.class[k]; ok {
		return g
	}
	keep, ok := s.keep[dir]
	if !ok {
		keep = outsideGopathSrc(dir) && outsideGoroot(dir)
		s.keep[dir] = keep
	}
	// From a neutral directory, go/build's answer for a path that is not
	// local does not depend on the directory: the generation keys it by path.
	keep = keep && !build.IsLocalImport(path)
	gk := k
	if keep {
		gk = importKey{path: path}
	}
	g := s.gen.goroot(gk, keep, dir)
	s.class[k] = g
	return g
}

// outsideGoroot reports whether the absolute directory dir is outside
// build.Default.GOROOT, compared as go/build compares them. From below
// GOROOT/src, go/build searches GOROOT's vendor directories first (build.go
// line 715) and skips go list (lines 1184 to 1186), and from anywhere in
// GOROOT it puts GOROOT first for a "vendor/" path (line 733), so an answer
// there can depend on the directory. All of GOROOT counts as inside, which
// costs only a question per pass.
func outsideGoroot(dir string) bool {
	root := build.Default.GOROOT
	if root == "" {
		return true
	}
	_, inside := hasSubdir(root, dir)
	return !inside
}

// goroot reports whether k is in GOROOT. When keep is true, it asks
// classifyImport only if the generation has not already found k there, and
// keeps a GOROOT answer; when keep is false, it asks and keeps nothing. Two
// passes that meet a new key at once may both ask; their answers are equal.
func (g *importGeneration) goroot(k importKey, keep bool, dir string) bool {
	if keep {
		if _, ok := g.inGoroot.Load(k); ok {
			return true
		}
	}
	if !classifyImport(k.path, dir) {
		return false
	}
	if keep && answeredByToolchain(k.path) {
		g.inGoroot.Store(k, struct{}{})
	}
	return true
}

// answeredByToolchain reports whether go/build answers path, from a neutral
// directory, from GOROOT alone: GOROOT/src holds it as a directory, so
// importGo hands it back before any go list (build.go lines 1189 to 1192 in
// go1.27.5), and it does not start "vendor/", for which GOPATH is searched
// before GOROOT (lines 731 to 733 and 759 to 769). Any other GOROOT answer may
// come from go list in the process's working directory (lines 1233 to 1238),
// or from GOPATH's contents, and is not kept.
func answeredByToolchain(path string) bool {
	if strings.HasPrefix(path, "vendor/") || build.Default.GOROOT == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(build.Default.GOROOT, "src", filepath.FromSlash(path)))
	return err == nil && fi.IsDir()
}

// outsideGopathSrc reports whether the absolute directory dir is outside the
// src directory of every root build.Default.GOPATH names. For a path that
// GOROOT holds, go/build's answer depends on the importing directory in one
// place only: below a GOPATH root's src, it looks in each vendor directory
// above dir before GOROOT (go/build/build.go, lines 686 to 723 in go1.27.5).
// It compares as go/build does, as given and then with symbolic links
// evaluated, and every root, where go/build skips a root equal to GOROOT or
// starting "~" (lines 236 to 262); below src includes a testdata directory,
// which go/build skips. Counting more directories as inside costs only a
// question per pass.
func outsideGopathSrc(dir string) bool {
	for _, root := range filepath.SplitList(build.Default.GOPATH) {
		if root == "" {
			continue
		}
		if sub, ok := hasSubdir(root, dir); ok && strings.HasPrefix(sub, "src/") {
			return false
		}
	}
	return true
}

// hasSubdir reports whether dir is below root, and the slash-separated path
// from root to dir, as go/build's Context.hasSubdir does with no HasSubdir
// hook: by the paths as given, then with symbolic links evaluated in root, in
// dir, and in both.
func hasSubdir(root, dir string) (string, bool) {
	if sub, ok := lexicalSubdir(root, dir); ok {
		return sub, true
	}
	rootSym, _ := filepath.EvalSymlinks(root) //nolint:errcheck // as go/build: a path that does not resolve compares as "".
	dirSym, _ := filepath.EvalSymlinks(dir)   //nolint:errcheck // as above.
	if sub, ok := lexicalSubdir(rootSym, dir); ok {
		return sub, true
	}
	if sub, ok := lexicalSubdir(root, dirSym); ok {
		return sub, true
	}
	return lexicalSubdir(rootSym, dirSym)
}

// lexicalSubdir reports whether dir is below root by their cleaned spellings
// alone, and the slash-separated path from root to dir.
func lexicalSubdir(root, dir string) (string, bool) {
	root = filepath.Clean(root)
	if !strings.HasSuffix(root, string(filepath.Separator)) {
		root += string(filepath.Separator)
	}
	after, found := strings.CutPrefix(filepath.Clean(dir), root)
	if !found {
		return "", false
	}
	return filepath.ToSlash(after), true
}

// classifyImport reports whether path, imported from the absolute directory
// dir, is a standard-library package: build.Default.Import, the call the
// source importer makes to find it, places it in GOROOT. A path that does not
// resolve is not one. It is a variable only so an in-package test that is not
// parallel can count its calls.
var classifyImport = func(path, dir string) bool {
	bp, err := build.Default.Import(path, dir, 0)
	return err == nil && bp.Goroot
}

// settle is err, or errExternalRestart when the pass reached an import
// outside the standard library.
func (s *importerSet) settle(err error) error {
	if s.external {
		return errExternalRestart
	}
	return err
}

// lockedImporter is a source importer, which is not safe for concurrent use,
// whose every import holds mu.
type lockedImporter struct {
	mu   sync.Mutex
	fset *token.FileSet
	imp  types.Importer
}

func (l *lockedImporter) Import(path string) (*types.Package, error) {
	return l.ImportFrom(path, "", 0)
}

func (l *lockedImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if from, ok := l.imp.(types.ImporterFrom); ok {
		return from.ImportFrom(path, dir, mode)
	}
	return l.imp.Import(path)
}
