package output

import (
	"context"
	"fmt"
	"go/build"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
)

// importCall is one import a spyImporter forwarded: the path and the package
// it returned.
type importCall struct {
	path string
	pkg  *types.Package
}

// spyImporter records every import it forwards to next.
type spyImporter struct {
	next  types.ImporterFrom
	mu    sync.Mutex
	calls []importCall
}

func (s *spyImporter) Import(path string) (*types.Package, error) {
	return s.ImportFrom(path, "", 0)
}

func (s *spyImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	pkg, err := s.next.ImportFrom(path, dir, mode)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, importCall{path, pkg})
	return pkg, err
}

// recorded returns a copy of the imports recorded so far.
func (s *spyImporter) recorded() []importCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]importCall(nil), s.calls...)
}

// packagesFor returns the packages the recorded imports of path returned.
func packagesFor(calls []importCall, path string) []*types.Package {
	var out []*types.Package
	for _, c := range calls {
		if c.path == path {
			out = append(out, c.pkg)
		}
	}
	return out
}

// installSpiedGeneration makes a new generation, whose source importer a spy
// wraps, the shared one, with the limit at its default and no pause hook. The
// generation, the limit and the hook are restored when the test ends. Only a
// test that is not parallel calls it.
func installSpiedGeneration(t *testing.T) (*importGeneration, *spyImporter) {
	t.Helper()
	prevGen, prevLimit, prevHook := sharedGeneration.Load(), importerLimit, afterFirstImport
	t.Cleanup(func() {
		sharedGeneration.Store(prevGen)
		importerLimit, afterFirstImport = prevLimit, prevHook
	})
	fset := token.NewFileSet()
	spy := &spyImporter{next: newLockedSourceImporter(fset)}
	gen := &importGeneration{fset: fset, imp: spy}
	sharedGeneration.Store(gen)
	importerLimit, afterFirstImport = 134217728, nil
	return gen, spy
}

// importsStrings is a generated file that imports strings and refers to the
// hand-written HandError; body is added to it.
func importsStrings(body string) []emit.File {
	return []emit.File{{Name: "types_gen.go", Src: []byte("package widgets\n\nimport \"strings\"\n\nvar _ = strings.Cut\n\n" +
		body + "func F() *HandError { return nil }\n")}}
}

// TestCheckImporterLifetime holds the shared importer generation to row B12:
// shared under the limit, replaced whole at it, held by a Check in flight
// across a reset, and never given an import from outside the standard
// library. Event order decides every case; no case is parallel.
func TestCheckImporterLifetime(t *testing.T) {
	t.Run("a: two checks under the limit share one generation", lifetimeShared)
	t.Run("b: a check at or past the limit gets a fresh generation and the same error", lifetimeReset)
	t.Run("c: a check in flight keeps its generation across a reset", lifetimeInFlight)
	t.Run("d: an import outside the standard library runs on a private generation", lifetimePrivate)
	t.Run("e: an import that does not resolve is reported from a private generation", lifetimeUnresolved)
	t.Run("f: the first check makes the shared generation", lifetimeFirst)
	t.Run("g: a generation asks once for each standard-library import", lifetimeClassifiedOnce)
	t.Run("h: a pass classifies nothing after an import outside the standard library", lifetimeStopsAtExternal)
	t.Run("i: a vendored copy below a GOPATH src never reaches the shared generation", lifetimeVendorInGopath)
	t.Run("j: every GOPATH root is compared, as given and with symbolic links evaluated", lifetimeGopathRoots)
	t.Run("k: a check leaves none of its files in the generation", lifetimeReleasesFiles)
	t.Run("l: nothing from inside GOROOT, and no local path, is kept by path", lifetimeNeutralKey)
	t.Run("m: an answer from the working directory is not kept", lifetimeWorkingDirectory)
	t.Run("n: a vendored copy that appears behind the router ends the shared pass", lifetimeVendorBehindRouter)
	t.Run("o: a directory below a GOPATH root but not below its src keeps its answers", lifetimeGopathOutsideSrc)
}

// lifetimeShared is case a of TestCheckImporterLifetime: two checks under the limit share one generation.
func lifetimeShared(t *testing.T) {
	ctx := context.Background()
	gen, spy := installSpiedGeneration(t)
	dir := dirWith(t, map[string]string{"hand.go": stub})
	for range 2 {
		if err := Check(ctx, dir, "widgets", importsStrings(""), testLayout); err != nil {
			t.Fatal(err)
		}
	}
	if sharedGeneration.Load() != gen {
		t.Error("a check under the limit replaced the generation")
	}
	pkgs := packagesFor(spy.recorded(), "strings")
	if len(pkgs) != 2 {
		t.Fatalf("the shared generation imported strings %d times over two checks, want 2", len(pkgs))
	}
	if pkgs[0] == nil || pkgs[0] != pkgs[1] {
		t.Errorf("the two checks got strings as %p and %p, want one package", pkgs[0], pkgs[1])
	}
}

// lifetimeReset is case b of TestCheckImporterLifetime: a check at or past the limit gets a fresh generation and the same error.
func lifetimeReset(t *testing.T) {
	ctx := context.Background()
	gen, _ := installSpiedGeneration(t)
	dir := dirWith(t, map[string]string{"hand.go": stub})
	bad := importsStrings("var _ int = strings.ToUpper(\"x\")\n\n")
	first := Check(ctx, dir, "widgets", bad, testLayout)
	if first == nil {
		t.Fatal("Check accepted a type error")
	}
	same := func(step string) {
		t.Helper()
		if err := Check(ctx, dir, "widgets", bad, testLayout); err == nil || err.Error() != first.Error() {
			t.Fatalf("%s: Check = %v, want the first check's error:\n%v", step, err, first)
		}
	}
	importerLimit = gen.fset.Base() + 1
	same("one under the limit")
	if sharedGeneration.Load() != gen {
		t.Fatal("a check one under the limit replaced the generation")
	}
	importerLimit = 1
	same("past the limit")
	past := sharedGeneration.Load()
	if past == gen {
		t.Fatal("a check past the limit kept its generation")
	}
	importerLimit = past.fset.Base()
	same("at the limit")
	if sharedGeneration.Load() == past {
		t.Fatal("a check at the limit kept its generation")
	}
}

// lifetimeInFlight is case c of TestCheckImporterLifetime: a check in flight keeps its generation across a reset.
func lifetimeInFlight(t *testing.T) {
	ctx := context.Background()
	gen, spy := installSpiedGeneration(t)
	startedA, releaseA := make(chan struct{}), make(chan struct{})
	var release sync.Once
	var fired atomic.Bool
	afterFirstImport = func() {
		if fired.Swap(true) {
			return
		}
		close(startedA)
		<-releaseA
	}
	dirA := dirWith(t, map[string]string{"hand.go": stub})
	twoImports := []emit.File{{Name: "types_gen.go", Src: []byte("package widgets\n\nimport (\n\t\"strings\"\n\t\"unicode/utf8\"\n)\n\n" +
		"var _ = strings.Cut\n\nvar _ = utf8.RuneLen\n\nfunc F() *HandError { return nil }\n")}}
	done, exitedA := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(exitedA)
		done <- Check(ctx, dirA, "widgets", twoImports, testLayout)
	}()
	// Registered after installSpiedGeneration's, so it runs first: on every
	// path, Check A is released and has returned before the seams it reads
	// are restored.
	t.Cleanup(func() {
		release.Do(func() { close(releaseA) })
		<-exitedA
	})
	select {
	case <-startedA:
	case err := <-done:
		t.Fatalf("Check A returned before its first import paused it: %v", err)
	}
	paused := len(spy.recorded())
	importerLimit = 1
	if err := Check(ctx, dirWith(t, map[string]string{"hand.go": stub}), "widgets", importsStrings(""), testLayout); err != nil {
		t.Fatalf("Check B: %v", err)
	}
	genB := sharedGeneration.Load()
	if genB == gen {
		t.Fatal("Check B, past the limit, did not replace the generation")
	}
	release.Do(func() { close(releaseA) })
	if err := <-done; err != nil {
		t.Fatalf("Check A, released after the reset: %v", err)
	}
	if after := len(spy.recorded()); after <= paused {
		t.Errorf("Check A made no import on its own generation after the reset: %d imports when paused, %d after", paused, after)
	}
	if sharedGeneration.Load() != genB {
		t.Error("Check A changed the shared generation")
	}
}

// replacedModule lays out, below a new directory base it returns, the module
// base/m, which imports bytes and then nonroot.example/lib, a module outside
// the standard library that m replaces with base/lib. It returns too the source
// of lib's lib.go, with Use returning val as a ret.
func replacedModule(t *testing.T) (string, func(ret, val string) string) {
	t.Helper()
	base := t.TempDir()
	lib := func(ret, val string) string {
		return "package lib\n\nimport \"bytes\"\n\n// Use is the probe.\nfunc Use(*bytes.Buffer) " + ret + " { return " + val + " }\n"
	}
	writeTree(t, base, map[string]string{
		"lib/go.mod": "module nonroot.example/lib\n\ngo 1.26\n",
		"lib/lib.go": lib("int", "1"),
		"m/go.mod":   "module example.com/m\n\ngo 1.26\n\nrequire nonroot.example/lib v0.0.0\n\nreplace nonroot.example/lib => ../lib\n",
		"m/hand.go": "package widgets\n\nimport (\n\t\"bytes\"\n\n\t\"nonroot.example/lib\"\n)\n\n" +
			"type HandError struct{}\n\nvar N int = lib.Use(new(bytes.Buffer))\n",
	})
	return base, lib
}

// lifetimePrivate is case d of TestCheckImporterLifetime: an import outside the standard library runs on a private generation.
func lifetimePrivate(t *testing.T) {
	ctx := context.Background()
	gen, spy := installSpiedGeneration(t)
	base, lib := replacedModule(t)
	dir := filepath.Join(base, "m")
	// The source importer resolves a path outside the standard library
	// with go list in the working directory, as srcimporter does.
	t.Chdir(dir)
	noExternal := func(step string) {
		t.Helper()
		if n := len(packagesFor(spy.recorded(), "nonroot.example/lib")); n != 0 {
			t.Errorf("%s: the shared generation was asked for nonroot.example/lib %d times", step, n)
		}
		if sharedGeneration.Load() != gen {
			t.Errorf("%s: the shared generation was replaced", step)
		}
	}
	if err := Check(ctx, dir, "example.com/m", uses, testLayout); err != nil {
		t.Fatalf("Check refused a root that passes the standard library's *bytes.Buffer to its import: %v", err)
	}
	noExternal("first check")
	if err := os.WriteFile(filepath.Join(base, "lib", "lib.go"), []byte(lib("string", "\"x\"")), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Check(ctx, dir, "example.com/m", uses, testLayout)
	if err == nil || !strings.Contains(err.Error(), "lib.Use(new(bytes.Buffer)) (value of type string)") {
		t.Errorf("Check after the import changed = %v, want the type error it causes", err)
	}
	noExternal("second check")
}

// lifetimeUnresolved is case e of TestCheckImporterLifetime: an import that does not resolve is reported from a private generation.
func lifetimeUnresolved(t *testing.T) {
	ctx := context.Background()
	gen, spy := installSpiedGeneration(t)
	dir := dirWith(t, map[string]string{"hand.go": "package widgets\n\nimport _ \"nonroot.example/missing\"\n\ntype HandError struct{}\n"})
	err := Check(ctx, dir, "widgets", uses, testLayout)
	if err == nil || !strings.Contains(err.Error(), "nonroot.example/missing") {
		t.Errorf("Check = %v, want it to refuse the import nothing provides, naming it", err)
	}
	if n := len(packagesFor(spy.recorded(), "nonroot.example/missing")); n != 0 {
		t.Errorf("the shared generation was asked for nonroot.example/missing %d times", n)
	}
	if sharedGeneration.Load() != gen {
		t.Error("the shared generation was replaced")
	}
}

// lifetimeFirst is case f of TestCheckImporterLifetime: the first check makes the shared generation.
func lifetimeFirst(t *testing.T) {
	installSpiedGeneration(t)
	sharedGeneration.Store(nil)
	first := acquireGeneration()
	if first == nil || sharedGeneration.Load() != first || acquireGeneration() != first {
		t.Error("the first acquisition did not make one shared generation")
	}
}

// countClassifications makes classifyImport count its calls per import key
// before it answers them, until the test ends, and returns a reader of the
// counts. Only a test that is not parallel calls it.
func countClassifications(t *testing.T) func() map[importKey]int {
	t.Helper()
	prev := classifyImport
	t.Cleanup(func() { classifyImport = prev })
	var mu sync.Mutex
	counts := map[importKey]int{}
	classifyImport = func(path, dir string) bool {
		mu.Lock()
		counts[importKey{path, dir}]++
		mu.Unlock()
		return prev(path, dir)
	}
	return func() map[importKey]int {
		mu.Lock()
		defer mu.Unlock()
		return maps.Clone(counts)
	}
}

// lifetimeClassifiedOnce is case g of TestCheckImporterLifetime: a generation
// asks once for each standard-library import key, a fresh generation asks
// again, an import outside the standard library is asked on every check, and
// one path from two neutral directories is one key.
func lifetimeClassifiedOnce(t *testing.T) {
	ctx := context.Background()
	gen, _ := installSpiedGeneration(t)
	counts := countClassifications(t)
	dir := dirWith(t, map[string]string{"hand.go": stub})
	check := func(step string) {
		t.Helper()
		if err := Check(ctx, dir, "widgets", importsStrings(""), testLayout); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	asked := func(step string, want int) {
		t.Helper()
		got := counts()
		if got[importKey{"strings", dir}] == 0 {
			t.Fatalf("%s: strings from %s was never classified: %v", step, dir, got)
		}
		for k, n := range got {
			if n != want {
				t.Errorf("%s: %s from %s was classified %d times, want %d", step, k.path, k.dir, n, want)
			}
		}
	}
	check("first check")
	check("second check")
	if sharedGeneration.Load() != gen {
		t.Fatal("a check under the limit replaced the generation")
	}
	asked("two checks on one generation", 1)
	importerLimit = 1
	check("check past the limit")
	fresh := sharedGeneration.Load()
	if fresh == gen {
		t.Fatal("a check past the limit kept its generation")
	}
	importerLimit = 134217728
	check("second check on the fresh generation")
	if sharedGeneration.Load() != fresh {
		t.Fatal("a check under the limit replaced the fresh generation")
	}
	asked("two checks on a fresh generation", 2)
	missing := dirWith(t, map[string]string{"hand.go": "package widgets\n\nimport _ \"nonroot.example/missing\"\n\ntype HandError struct{}\n"})
	for i := range 2 {
		if err := Check(ctx, missing, "widgets", uses, testLayout); err == nil {
			t.Fatalf("check %d accepted an import nothing provides", i+1)
		}
	}
	var n int
	for k, c := range counts() {
		if k.path == "nonroot.example/missing" {
			n += c
		}
	}
	if n != 2 {
		t.Errorf("nonroot.example/missing was classified %d times over two checks, want 2: one on each shared pass", n)
	}
	// From a directory outside GOROOT and every GOPATH src, go/build answers
	// a path that is not local the same way, so the generation keys the
	// answer by path: a second such directory on the same generation asks
	// nothing, and the first directory's key is not asked again.
	other := dirWith(t, map[string]string{"hand.go": stub})
	for _, d := range []string{other, dir, other} {
		if err := Check(ctx, d, "widgets", importsStrings(""), testLayout); err != nil {
			t.Fatalf("two directories on one generation: check from %s: %v", d, err)
		}
	}
	if sharedGeneration.Load() != fresh {
		t.Fatal("a check under the limit replaced the fresh generation")
	}
	got := counts()
	if c := got[importKey{"strings", other}]; c != 0 {
		t.Errorf("two directories on one generation: strings from %s was classified %d times, want 0", other, c)
	}
	if c := got[importKey{"strings", dir}]; c != 2 {
		t.Errorf("two directories on one generation: strings from %s was classified %d times, want 2, once on each generation", dir, c)
	}
}

// lifetimeStopsAtExternal is case h of TestCheckImporterLifetime: once a
// shared pass has met an import outside the standard library, it classifies
// no later import.
func lifetimeStopsAtExternal(t *testing.T) {
	ctx := context.Background()
	installSpiedGeneration(t)
	counts := countClassifications(t)
	dir := dirWith(t, map[string]string{"hand.go": "package widgets\n\nimport (\n\t_ \"nonroot.example/first\"\n\t_ \"strings\"\n\t_ \"nonroot.example/second\"\n)\n\ntype HandError struct{}\n"})
	err := Check(ctx, dir, "widgets", uses, testLayout)
	if err == nil || !strings.Contains(err.Error(), "nonroot.example/first") {
		t.Errorf("Check = %v, want it to refuse the import nothing provides, naming it", err)
	}
	got := counts()
	if got[importKey{"nonroot.example/first", dir}] != 1 {
		t.Fatalf("nonroot.example/first from %s was not classified once: %v", dir, got)
	}
	if len(got) != 1 {
		t.Errorf("a shared pass classified imports after its first one outside the standard library: %v", got)
	}
}

// lifetimeVendorInGopath is case i of TestCheckImporterLifetime, the review
// probe of row B12: from a directory below a GOPATH root's src, a path the
// standard library holds can name a vendored copy instead, so its answer is
// kept for its pass only, and the vendored copy never reaches the shared
// generation.
func lifetimeVendorInGopath(t *testing.T) {
	_, spy := installSpiedGeneration(t)
	gopath, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setGopath(t, gopath)
	vendorNeverShared(t, spy, "below a GOPATH src", filepath.Join(gopath, "src", "x"))
}

// setGopath sets build.Default.GOPATH until the test ends. build.Default
// reads GOPATH once, when the process starts; the source importer and the
// router both use build.Default. Only a test that is not parallel calls it.
func setGopath(t *testing.T, gopath string) {
	t.Helper()
	prev := build.Default.GOPATH
	build.Default.GOPATH = gopath
	t.Cleanup(func() { build.Default.GOPATH = prev })
}

// importsStringsWith is a generated file that imports strings, with body.
func importsStringsWith(body string) []emit.File {
	return []emit.File{{Name: "types_gen.go", Src: []byte("package widgets\n\nimport \"strings\"\n\n" + body + "\nfunc F() *HandError { return nil }\n")}}
}

// vendorNeverShared checks from dir, which build.Default.GOPATH places below
// a root's src: once on the standard library's strings, then on a vendored
// strings, then on a change to it. The change gives the type error it causes,
// and the shared generation never imports the vendored copy. where names
// the case in every message.
func vendorNeverShared(t *testing.T, spy *spyImporter, where, dir string) {
	t.Helper()
	ctx := context.Background()
	writeTree(t, dir, map[string]string{"hand.go": stub})
	gen := importsStringsWith
	if err := Check(ctx, dir, "widgets", gen("var _ = strings.Cut\n"), testLayout); err != nil {
		t.Fatalf("%s: check on the standard library's strings: %v", where, err)
	}
	vendor := func(ret, val string) {
		t.Helper()
		writeTree(t, dir, map[string]string{"vendor/strings/s.go": "package strings\n\nfunc V() " + ret + " { return " + val + " }\n"})
	}
	vendor("int", "1")
	if bp, err := build.Default.Import("strings", dir, 0); err != nil || bp.Goroot || bp.ImportPath != "x/vendor/strings" {
		t.Fatalf("%s: the fixture does not vendor strings: build.Default.Import gives %q, Goroot %v, err %v", where, bp.ImportPath, bp.Goroot, err)
	}
	vendored := gen("var _ int = strings.V()\n")
	if err := Check(ctx, dir, "widgets", vendored, testLayout); err != nil {
		t.Errorf("%s: check on the vendored strings: %v", where, err)
	}
	vendor("string", "\"x\"")
	err := Check(ctx, dir, "widgets", vendored, testLayout)
	if err == nil || !strings.Contains(err.Error(), "cannot use strings.V()") {
		t.Errorf("%s: check after the vendored strings changed = %v, want the type error it causes", where, err)
	}
	for _, c := range spy.recorded() {
		if c.pkg != nil && c.pkg.Path() != c.path {
			t.Errorf("%s: the shared generation imported %q as package path %q", where, c.path, c.pkg.Path())
		}
	}
}

// lifetimeGopathRoots is case j of TestCheckImporterLifetime: GOPATH names a
// decoy root first and then a symbolic link to the root that holds the
// checked directory, so the router must compare every root, and each with
// symbolic links evaluated, as go/build does.
func lifetimeGopathRoots(t *testing.T) {
	_, spy := installSpiedGeneration(t)
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	links, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(links, "gopath")
	linkOrSkip(t, real, link)
	decoy := filepath.Join(links, "decoy")
	writeTree(t, decoy, map[string]string{"src/README": "a GOPATH root that holds nothing\n"})
	setGopath(t, decoy+string(os.PathListSeparator)+link)
	dir := filepath.Join(real, "src", "x")
	if _, ok := lexicalSubdir(link, dir); ok {
		t.Fatalf("the fixture: %s is below %s by its spelling alone", dir, link)
	}
	vendorNeverShared(t, spy, "below a GOPATH root reached through a link after a decoy root", dir)
}

// lifetimeReleasesFiles is case k of TestCheckImporterLifetime: a check that
// passes, fails to type-check or fails to parse leaves none of its files in
// the generation's file set, its error text is unchanged, and the generation
// keeps one strings across the checks. Nor does a check whose shared pass is
// abandoned at an import outside the standard library.
func lifetimeReleasesFiles(t *testing.T) {
	ctx := context.Background()
	gen, spy := installSpiedGeneration(t)
	dir := dirWith(t, map[string]string{"hand.go": stub, "hand_test.go": "package widgets\n", "x_test.go": "package widgets_test\n\nimport _ \"strings\"\n"})
	// checked is the directory of the check left looks for.
	checked := dir
	left := func(step string) {
		t.Helper()
		var names []string
		gen.fset.Iterate(func(f *token.File) bool {
			if strings.HasPrefix(f.Name(), checked) {
				names = append(names, f.Name())
			}
			return true
		})
		if len(names) > 0 {
			t.Errorf("%s: the generation's file set still holds %d of the check's files: %v", step, len(names), names)
		}
	}
	if err := Check(ctx, dir, "widgets", importsStrings(""), testLayout); err != nil {
		t.Fatal(err)
	}
	left("a passing check")
	bad := importsStrings("var _ int = strings.ToUpper(\"x\")\n\n")
	first := Check(ctx, dir, "widgets", bad, testLayout)
	if first == nil || !strings.Contains(first.Error(), "strings.ToUpper") {
		t.Fatalf("Check = %v, want the type error", first)
	}
	left("a check that does not type-check")
	if err := Check(ctx, dir, "widgets", []emit.File{{Name: "types_gen.go", Src: []byte("package widgets\n\nfunc (\n")}}, testLayout); err == nil {
		t.Fatal("Check accepted a file that does not parse")
	}
	left("a check that does not parse")
	// Positions were resolved before the release: the next failing check
	// reports the same text.
	if again := Check(ctx, dir, "widgets", bad, testLayout); again == nil || again.Error() != first.Error() {
		t.Errorf("second failing check = %v, want %v", again, first)
	}
	left("a second check that does not type-check")
	pkgs := packagesFor(spy.recorded(), "strings")
	if len(pkgs) < 2 || pkgs[0] == nil || pkgs[0] != pkgs[len(pkgs)-1] {
		t.Errorf("the generation did not keep one strings across checks: %d imports", len(pkgs))
	}
	// The shared pass parses the module's files, imports bytes and ends at
	// lib; the check then runs again on a private generation.
	base, _ := replacedModule(t)
	checked = filepath.Join(base, "m")
	t.Chdir(checked)
	if err := Check(ctx, checked, "example.com/m", uses, testLayout); err != nil {
		t.Fatalf("check that imports outside the standard library: %v", err)
	}
	if len(packagesFor(spy.recorded(), "bytes")) == 0 || len(packagesFor(spy.recorded(), "nonroot.example/lib")) != 0 {
		t.Fatal("the fixture: no shared pass ran and ended at nonroot.example/lib")
	}
	left("a check whose shared pass was abandoned")
}

// storeKeys returns the import keys g keeps.
func storeKeys(g *importGeneration) map[importKey]bool {
	out := map[importKey]bool{}
	g.inGoroot.Range(func(k, _ any) bool {
		if key, ok := k.(importKey); ok {
			out[key] = true
		}
		return true
	})
	return out
}

// lifetimeNeutralKey is case l of TestCheckImporterLifetime: from a neutral
// directory a standard-library answer is kept by path; from inside GOROOT
// nothing is, since go/build searches GOROOT's vendor tree first there; and a
// local path, which names a different package from each directory, never is.
func lifetimeNeutralKey(t *testing.T) {
	gen, _ := installSpiedGeneration(t)
	pass := func() *importerSet {
		return &importerSet{gen: gen, class: map[importKey]bool{}, keep: map[string]bool{}}
	}
	neutral, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !pass().goroot("strings", neutral) {
		t.Fatal("strings from a neutral directory is not in GOROOT")
	}
	if !storeKeys(gen)[importKey{path: "strings"}] {
		t.Errorf("strings from a neutral directory was not kept by path: %v", storeKeys(gen))
	}
	inGoroot := filepath.Join(build.Default.GOROOT, "src", "net")
	const vendored = "golang.org/x/net/dns/dnsmessage"
	if !pass().goroot(vendored, inGoroot) {
		t.Fatalf("the fixture: GOROOT's vendored %s is not GOROOT from %s", vendored, inGoroot)
	}
	for k := range storeKeys(gen) {
		if k.path == vendored {
			t.Errorf("an answer from inside GOROOT was kept: %v", k)
		}
	}
	// The installed GOROOT holds no copy that the two rules below would
	// misanswer, so they are pinned on a GOROOT the test lays out: base/go is
	// GOROOT, with src/p and a copy of p in src/x/vendor, and base/n/a is a
	// neutral directory as deep below base as src is, so the local path
	// ../../go/src/p names src/p from both.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, base, map[string]string{"go/src/p/p.go": "package p\n", "go/src/x/vendor/p/p.go": "package p\n", "n/a/README": "neutral\n"})
	prevRoot := build.Default.GOROOT
	build.Default.GOROOT = filepath.Join(base, "go")
	t.Cleanup(func() { build.Default.GOROOT = prevRoot })
	// From inside GOROOT, go/build searches GOROOT's vendor directories
	// first, so p from src/x names the copy.
	fromX := filepath.Join(base, "go", "src", "x")
	if bp, err := build.Default.Import("p", fromX, 0); err != nil || !bp.Goroot || bp.ImportPath != "x/vendor/p" || !answeredByToolchain("p") {
		t.Fatalf("the fixture: p from %s is %q, Goroot %v, err %v", fromX, bp.ImportPath, bp.Goroot, err)
	}
	if !pass().goroot("p", fromX) {
		t.Fatalf("the fixture: p from %s is not GOROOT", fromX)
	}
	if storeKeys(gen)[importKey{path: "p"}] {
		t.Errorf("an answer from inside GOROOT was kept by path: p from %s names x/vendor/p", fromX)
	}
	// A local path names a different package from each directory.
	const rel = "../../go/src/p"
	neutralA := filepath.Join(base, "n", "a")
	if !answeredByToolchain(rel) || !pass().goroot(rel, neutralA) {
		t.Fatalf("the fixture: %q from %s is not GOROOT, or not a directory below GOROOT/src", rel, neutralA)
	}
	for k := range storeKeys(gen) {
		if k.path == rel {
			t.Errorf("a local import %q was kept: %v", rel, k)
		}
	}
	if pass().goroot(rel, filepath.Join(neutralA, "deeper")) {
		t.Errorf("%q from a deeper directory was answered as GOROOT", rel)
	}
}

// lifetimeWorkingDirectory is case m of TestCheckImporterLifetime: go/build
// answers a path GOROOT/src does not hold as a directory with go list in the
// process's working directory, so from a neutral directory GOROOT's vendored
// dnsmessage is GOROOT only while the working directory is inside GOROOT/src.
// Such an answer depends on process state, not the toolchain, and is not kept.
func lifetimeWorkingDirectory(t *testing.T) {
	gen, _ := installSpiedGeneration(t)
	const p = "golang.org/x/net/dns/dnsmessage"
	dir := dirWith(t, map[string]string{"hand.go": "package widgets\n\nimport _ \"" + p + "\"\n\ntype HandError struct{}\n"})
	t.Chdir(filepath.Join(build.Default.GOROOT, "src", "net"))
	if bp, err := build.Default.Import(p, dir, 0); err != nil || !bp.Goroot {
		t.Fatalf("the fixture: %s from %s with the working directory in GOROOT/src/net is not GOROOT: %v", p, dir, err)
	}
	if err := Check(context.Background(), dir, "widgets", uses, testLayout); err != nil {
		t.Fatalf("check with the working directory in GOROOT/src/net: %v", err)
	}
	for k := range storeKeys(gen) {
		if k.path == p {
			t.Errorf("the generation kept %v, an answer that depends on the working directory", k)
		}
	}
}

// hookClassification makes classifyImport, for path imported from dir, run
// before and after the real answer, each once, from the next time they are
// set; until the test ends. It returns the setter and a report of whether
// both have run since they were last set. Only a test that is not parallel
// calls it.
func hookClassification(t *testing.T, path, dir string) (set func(before, after func()), ran func() bool) {
	t.Helper()
	prev := classifyImport
	t.Cleanup(func() { classifyImport = prev })
	var mu sync.Mutex
	var before, after func()
	classifyImport = func(p, d string) bool {
		if p != path || d != dir {
			return prev(p, d)
		}
		mu.Lock()
		b, a := before, after
		before, after = nil, nil
		mu.Unlock()
		if b != nil {
			b()
		}
		g := prev(p, d)
		if a != nil {
			a()
		}
		return g
	}
	set = func(b, a func()) {
		mu.Lock()
		defer mu.Unlock()
		before, after = b, a
	}
	ran = func() bool {
		mu.Lock()
		defer mu.Unlock()
		return before == nil && after == nil
	}
	return set, ran
}

// lifetimeVendorBehindRouter is case n of TestCheckImporterLifetime: the
// router finds strings in GOROOT, and only then, before the source importer
// resolves it again, a vendored copy appears. The source importer caches that
// copy under its own path, so a later check whose copy changed the same way
// would get the stale one. The shared pass ends instead, and the private pass
// reads the copy afresh.
func lifetimeVendorBehindRouter(t *testing.T) {
	ctx := context.Background()
	installSpiedGeneration(t)
	gopath, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setGopath(t, gopath)
	dir := filepath.Join(gopath, "src", "x")
	writeTree(t, dir, map[string]string{"hand.go": stub})
	vendorDir, hidden := filepath.Join(dir, "vendor"), filepath.Join(dir, "vendor.hidden")
	vendor := func(ret, val string) {
		writeTree(t, dir, map[string]string{"vendor/strings/s.go": "package strings\n\nfunc V() " + ret + " { return " + val + " }\n"})
	}
	rename := func(from, to string) {
		if err := os.Rename(from, to); err != nil {
			t.Error(err)
		}
	}
	set, ran := hookClassification(t, "strings", dir)
	vendored := importsStringsWith("var _ int = strings.V()\n")
	set(nil, func() { vendor("int", "1") })
	if err := Check(ctx, dir, "widgets", vendored, testLayout); err != nil {
		t.Fatalf("check on a vendored strings that appeared behind the router: %v", err)
	}
	if !ran() {
		t.Fatal("the fixture: the first check never asked for strings")
	}
	set(func() { rename(vendorDir, hidden) }, func() {
		rename(hidden, vendorDir)
		vendor("string", "\"x\"")
	})
	err = Check(ctx, dir, "widgets", vendored, testLayout)
	if !ran() {
		t.Fatal("the fixture: the second check never asked for strings")
	}
	if err == nil || !strings.Contains(err.Error(), "cannot use strings.V()") {
		t.Errorf("check after the vendored strings changed behind the router = %v, want the type error it causes", err)
	}
}

// lifetimeGopathOutsideSrc is case o of TestCheckImporterLifetime: go/build's
// vendor search runs only below a GOPATH root's src/, so a directory below
// the root but not below src, and src itself, are neutral: strings from them
// is asked once in all.
func lifetimeGopathOutsideSrc(t *testing.T) {
	ctx := context.Background()
	installSpiedGeneration(t)
	counts := countClassifications(t)
	gopath, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setGopath(t, gopath)
	dirs := []string{filepath.Join(gopath, "pkg", "x"), filepath.Join(gopath, "src")}
	for _, d := range dirs {
		writeTree(t, d, map[string]string{"hand.go": stub})
	}
	for range 2 {
		for _, d := range dirs {
			if err := Check(ctx, d, "widgets", importsStrings(""), testLayout); err != nil {
				t.Fatalf("check from %s: %v", d, err)
			}
		}
	}
	var n int
	for k, c := range counts() {
		if k.path == "strings" {
			n += c
		}
	}
	if n != 1 {
		t.Errorf("strings from a GOPATH root outside its src was classified %d times over four checks, want 1: %v", n, counts())
	}
}

// compareNeutral imports path from the directories a and b. It returns how
// the two answers differ, or "" when they are alike, and whether both found
// path in GOROOT under its own path.
func compareNeutral(path, a, b string) (differ string, inGoroot bool) {
	pa, errA := build.Default.Import(path, a, 0)
	pb, errB := build.Default.Import(path, b, 0)
	switch {
	case (errA == nil) != (errB == nil) || errA != nil && errA.Error() != errB.Error():
		return fmt.Sprintf("%s: from %s: %v; from %s: %v", path, a, errA, b, errB), false
	case errA != nil:
		return "", false
	case !pa.Goroot || !pb.Goroot || pa.ImportPath != path || pb.ImportPath != path || pa.Dir != pb.Dir:
		return fmt.Sprintf("%s: from %s: Goroot %v, %q in %s; from %s: Goroot %v, %q in %s",
			path, a, pa.Goroot, pa.ImportPath, pa.Dir, b, pb.Goroot, pb.ImportPath, pb.Dir), false
	}
	return "", true
}

// TestNeutralImportAnswers holds the reading of go/build that row B12's key
// rule rests on (importerSet.goroot) to the installed toolchain. From two
// neutral directories, one empty and one a module with vendored and local
// copies of standard-library paths that is also the working directory, every
// GOROOT directory answeredByToolchain accepts gets one answer, from GOROOT
// under its own path. The same vendored copy below a GOPATH src does change
// the answer, so the comparison can see a difference. A toolchain whose
// go/build reads the importing directory elsewhere fails here. It is not
// parallel: it changes the working directory and build.Default.
func TestNeutralImportAnswers(t *testing.T) {
	goroot := build.Default.GOROOT
	if goroot == "" {
		t.Fatal("build.Default.GOROOT is empty")
	}
	temp := func() string {
		t.Helper()
		d, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	gopath, plain, busy := temp(), temp(), temp()
	setGopath(t, gopath)
	files := map[string]string{"go.mod": "module neutral.example\n\ngo 1.26\n"}
	for _, p := range []string{"strings", "net/http", "encoding/json"} {
		pkg := "package " + p[strings.LastIndex(p, "/")+1:] + "\n"
		files["vendor/"+p+"/v.go"], files[p+"/v.go"] = pkg, pkg
	}
	writeTree(t, busy, files)
	inside := filepath.Join(gopath, "src", "x")
	writeTree(t, inside, map[string]string{"vendor/strings/v.go": "package strings\n"})
	if bp, err := build.Default.Import("strings", inside, 0); err != nil || bp.Goroot {
		t.Fatalf("the control: a vendored strings below a GOPATH src left the answer in GOROOT (err %v)", err)
	}
	t.Chdir(busy)
	src := filepath.Join(goroot, "src")
	var asked, found int
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == src {
			return err
		}
		if name := d.Name(); name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		ip := filepath.ToSlash(rel)
		if !answeredByToolchain(ip) {
			return nil
		}
		asked++
		if differ, inGoroot := compareNeutral(ip, plain, busy); differ != "" {
			t.Error(differ)
		} else if inGoroot {
			found++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d of %d GOROOT directories answered from GOROOT, alike from both directories", found, asked)
	if found < 100 {
		t.Errorf("only %d of %d GOROOT directories were answered from GOROOT: too few to pin the reading", found, asked)
	}
	for _, p := range []string{"vendor/golang.org/x/net/dns/dnsmessage", "golang.org/x/net/dns/dnsmessage", "nonexistent.example/x"} {
		if answeredByToolchain(p) {
			t.Errorf("answeredByToolchain(%q) = true, want false", p)
		}
	}
}
