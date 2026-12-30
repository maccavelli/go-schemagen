package output

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-schemagen/emit"
)

// header is the first line of a generated file, and the blank line after it.
var header = "// " + testLayout.Header + "\n\n"

var names = []string{"constants_gen.go", "types_gen.go", "alpha_gen.go", "beta_gen.go", "helpers_gen.go"}

// generated returns the five files, each holding its name and version.
func generated(version string) []emit.File {
	files := make([]emit.File, 0, len(names))
	for _, n := range names {
		files = append(files, emit.File{Name: n, Src: []byte("package widgets\n\n// " + n + " " + version + "\n")})
	}
	return files
}

// writeAll writes files into dir directly, at mode 0o600.
func writeAll(t *testing.T, dir string, files []emit.File) {
	t.Helper()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Src, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// requireContents requires each file of files to hold its bytes in dir.
func requireContents(t *testing.T, dir string, files []emit.File) {
	t.Helper()
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name))
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != string(f.Src) {
			t.Errorf("%s holds %q, want %q", f.Name, b, f.Src)
		}
	}
}

// requireNoTemporaryFiles requires dir to hold no staged file.
func requireNoTemporaryFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") && strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temporary file %s left in the output directory", e.Name())
		}
	}
}

func TestWriteReplacesChangedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "types_gen.go"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("sentinel\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := generated("v1")
	if _, err := Write(context.Background(), dir, files, testLayout); err != nil {
		t.Fatal(err)
	}
	requireContents(t, dir, files)
	if runtime.GOOS != "windows" {
		for _, n := range names {
			info, err := os.Stat(filepath.Join(dir, n))
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o644 {
				t.Errorf("%s has mode %v, want 0644", n, got)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "keep.txt")); err != nil || string(b) != "sentinel\n" {
		t.Errorf("sentinel changed: %q, %v", b, err)
	}
	requireNoTemporaryFiles(t, dir)
}

func TestWriteLeavesUnchangedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := generated("v1")
	if _, err := Write(context.Background(), dir, files, testLayout); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, n := range names {
		if err := os.Chtimes(filepath.Join(dir, n), past, past); err != nil {
			t.Fatal(err)
		}
	}
	modTime := func(n string) time.Time {
		info, err := os.Stat(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime()
	}

	if _, err := Write(context.Background(), dir, files, testLayout); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if got := modTime(n); !got.Equal(past) {
			t.Errorf("unchanged %s was rewritten: modified %v, want %v", n, got, past)
		}
	}

	files[1].Src = []byte("package widgets\n\n// types_gen.go v2\n")
	if _, err := Write(context.Background(), dir, files, testLayout); err != nil {
		t.Fatal(err)
	}
	requireContents(t, dir, files)
	for _, n := range names {
		changed := !modTime(n).Equal(past)
		if changed != (n == "types_gen.go") {
			t.Errorf("%s: modification time moved = %v, want %v", n, changed, n == "types_gen.go")
		}
	}
	requireNoTemporaryFiles(t, dir)
}

func TestWriteStagingFailureReplacesNothing(t *testing.T) {
	t.Parallel()
	// A name with a separator is a boundary refusal before any read, not a
	// staging failure (0005-MADR, C1): nothing is staged, so nothing is left.
	t.Run("a name with a separator is refused before anything is staged", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		old := generated("v1")
		writeAll(t, dir, old)
		files := generated("v2")
		files = append(files[:2:2], emit.File{Name: "sub/x_gen.go", Src: []byte("package widgets\n")})
		rooted := newFakeRoot(t, dir)
		_, err := writeRoot(context.Background(), rooted, files, testLayout)
		_, werr := Write(context.Background(), dir, files, testLayout)
		want := invalidMsg("file name", "sub/x_gen.go", "holds a separator")
		for name, err := range map[string]error{"Write": werr, "writeRoot": err} {
			if !errors.Is(err, ErrInvalidPath) || err.Error() != want {
				t.Errorf("%s error = %v, want %q wrapping ErrInvalidPath", name, err, want)
			}
		}
		if got := rooted.calls; len(got) != 0 {
			t.Errorf("the refused run reached the file system: %q", got)
		}
		requireContents(t, dir, old)
		requireNoTemporaryFiles(t, dir)
	})
	t.Run("a read-only directory", func(t *testing.T) {
		t.Parallel()
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs a directory the test cannot write to")
		}
		dir := t.TempDir()
		old := generated("v1")
		writeAll(t, dir, old)
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		_, err := Write(context.Background(), dir, generated("v2"), testLayout)
		if err == nil || !strings.Contains(err.Error(), "stage constants_gen.go") {
			t.Fatalf("Write error = %v, want one staging constants_gen.go", err)
		}
		requireContents(t, dir, old)
		requireNoTemporaryFiles(t, dir)
	})
}

// TestWriteStagedFileFailureReplacesNothing requires a temporary file that
// was created and then cannot be written to be removed, with the temporary
// files staged before it, and nothing replaced
// (0019-PLAN-generator-hardening.md, G19). Only the third file fails, so two
// are staged when it does.
func TestWriteStagedFileFailureReplacesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old := generated("v1")
	writeAll(t, dir, old)
	rooted := newFakeRoot(t, dir)
	opened := 0
	rooted.closeOnOpen = func(string) bool { opened++; return opened == 3 }
	files := generated("v2")
	_, err := writeRoot(context.Background(), rooted, files, testLayout)
	third := files[2].Path()
	if err == nil || !strings.Contains(err.Error(), "stage "+third) || !strings.Contains(err.Error(), "already closed") {
		t.Fatalf("writeRoot error = %v, want staging %s to fail on a closed file", err, third)
	}
	if got := len(rooted.ops("OpenFile")); got != 3 {
		t.Errorf("%d temporary files were created, want 3 (two staged, the third failing)", got)
	}
	// The two staged files and the failed third: all three are removed.
	if got := len(rooted.ops("Remove")); got != 3 {
		t.Errorf("%d temporary files were removed, want 3: %q", got, rooted.ops("Remove"))
	}
	requireContents(t, dir, old)
	requireNoTemporaryFiles(t, dir)
}

func TestWriteRenameFailureReports(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old := generated("v1")
	writeAll(t, dir, old)
	files := generated("v2")
	rooted := newFakeRoot(t, dir)
	rooted.fail = func(op, name string) error {
		if op == "Rename" && strings.HasSuffix(name, " -> helpers_gen.go") {
			return errors.New("planted rename failure")
		}
		return nil
	}
	_, err := writeRoot(context.Background(), rooted, files, testLayout)
	if err == nil {
		t.Fatal("writeRoot succeeded")
	}
	for _, w := range []string{
		"replace helpers_gen.go", "planted rename failure",
		"replaced: constants_gen.go, types_gen.go, alpha_gen.go, beta_gen.go", "left as they were: helpers_gen.go",
	} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not contain %q", err, w)
		}
	}
	requireContents(t, dir, files[:4])
	requireContents(t, dir, old[4:])
	requireNoTemporaryFiles(t, dir)
}

func TestWriteCompareFailureReplacesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old := generated("v1")
	writeAll(t, dir, old[:4])
	if err := os.Mkdir(filepath.Join(dir, "helpers_gen.go"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err := Write(context.Background(), dir, generated("v2"), testLayout)
	if err == nil || !strings.Contains(err.Error(), "helpers_gen.go") {
		t.Fatalf("Write error = %v, want one naming helpers_gen.go", err)
	}
	requireContents(t, dir, old[:4])
	requireNoTemporaryFiles(t, dir)
}

// TestWritePackageDirectories requires a file of package inner to go into
// its directory, made when missing, and a generated file the run does not
// render to be removed from a package directory, its hand-written files and
// any other directory left alone
// (0039-PLAN-five-adopter-additions-on-schema-1-25-0.md, 2f).
func TestWritePackageDirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	inner := emit.File{Dir: "inner", Name: "sub_gen.go", Src: []byte(header + "package inner\n")}
	if _, err := Write(context.Background(), dir, append(generated("v1"), inner), testLayout); err != nil {
		t.Fatal(err)
	}
	requireContents(t, filepath.Join(dir, "inner"), []emit.File{inner})

	udir := filepath.Join(dir, "inner")
	other := filepath.Join(dir, "other")
	if err := os.Mkdir(other, 0o750); err != nil {
		t.Fatal(err)
	}
	kept := map[string]string{
		filepath.Join(udir, "doc.go"):             "package inner\n",
		filepath.Join(udir, "notes.txt"):          "notes\n",
		filepath.Join(other, "stray_gen.go"):      "package other\n",
		filepath.Join(dir, "handwritten.go"):      "package widgets\n",
		filepath.Join(dir, "handwritten_test.go"): "package widgets\n",
	}
	for path, text := range kept {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stale := []string{filepath.Join(udir, "old_gen.go"), filepath.Join(dir, "old_gen_test.go")}
	for _, path := range stale {
		if err := os.WriteFile(path, []byte(header+"package x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The schema stops adding to package inner: its generated files go.
	removed, err := Write(context.Background(), dir, generated("v2"), testLayout)
	if err != nil {
		t.Fatal(err)
	}
	// Write names a file by its emit.File.Path, slash-separated on every OS.
	if want := []string{"old_gen_test.go", "inner" + "/old_gen.go", "inner" + "/sub_gen.go"}; !slices.Equal(removed, want) {
		t.Errorf("Write removed %q, want %q", removed, want)
	}
	requireContents(t, dir, generated("v2"))
	for _, path := range append(stale, filepath.Join(udir, "sub_gen.go")) {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s: Stat = %v, want it removed", path, err)
		}
	}
	for path, text := range kept {
		if b, err := os.ReadFile(path); err != nil || string(b) != text {
			t.Errorf("%s: %q, %v; want it kept", path, b, err)
		}
	}
	requireNoTemporaryFiles(t, udir)
}

// TestWriteKeepsHandWrittenGenTest requires a file named like a generated one
// whose first line is not the generated header, such as helpers_gen_test.go
// written by hand to test helpers_gen.go, to survive Write, while a stale
// file with the header is removed
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G16).
func TestWriteKeepsHandWrittenGenTest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	hand := "package widgets\n\nimport \"testing\"\n\nfunc TestHelpersProbe(t *testing.T) {}\n"
	kept := map[string]string{
		"helpers_gen_test.go": hand,
		"notes_gen.go":        "// Code generated by another tool; DO NOT EDIT.\n\npackage widgets\n",
		"late_gen.go":         "package widgets\n\n" + header,
	}
	for name, text := range kept {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "old_gen.go"), []byte(header+"package widgets\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := Write(context.Background(), dir, generated("v1"), testLayout)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []string{"old_gen.go"}) {
		t.Errorf("Write removed %q, want [old_gen.go]", removed)
	}
	for name, text := range kept {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != text {
			t.Errorf("%s: %q, %v; want it kept", name, b, err)
		}
	}
}

// TestWriteNamesRemovedFiles requires Write to return the path under the
// output directory of each stale generated file it removes, in each package
// directory, and nothing when there is none
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G16).
func TestWriteNamesRemovedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	removed, err := Write(context.Background(), dir, generated("v1"), testLayout)
	if err != nil || len(removed) != 0 {
		t.Fatalf("Write = %q, %v; want nothing removed", removed, err)
	}
	if err := os.Mkdir(filepath.Join(dir, "inner"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"old_gen.go", filepath.Join("inner", "gone_gen.go")} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(header+"package x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err = Write(context.Background(), dir, generated("v1"), testLayout)
	if err != nil {
		t.Fatal(err)
	}
	// By its emit.File.Path, slash-separated on every OS.
	if want := []string{"old_gen.go", "inner" + "/gone_gen.go"}; !slices.Equal(removed, want) {
		t.Errorf("Write removed %q, want %q", removed, want)
	}
}

// testLayout is the layout these cases were written for.
var testLayout = emit.Layout{Package: "widgets", Header: "Code generated by fixturegen; DO NOT EDIT.", Dirs: []string{"", "inner"}}
