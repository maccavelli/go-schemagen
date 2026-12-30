package output

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
)

// Rows C2, C3 and C4 of
// 0005-MADR-public-engine-fidelity-confinement-and-bounds.md: the output root,
// the discovered entries below it, the rooted operations and what Check hands
// the toolchain.

// unsafeMsg is the text of a refused discovered entry.
func unsafeMsg(p, reason string) string { return "output path " + p + ": " + reason }

// refusedEntry requires Write and Check to refuse dir with an error holding
// msg, to change nothing under it and to launch no toolchain.
func refusedEntry(t *testing.T, dir string, files []emit.File, l emit.Layout, msg string) {
	t.Helper()
	before := snapshot(t, dir)
	rec := newRecordingGo(t)
	_, werr := Write(context.Background(), dir, files, l)
	cerr := checkWith(context.Background(), rec.bin, dir, "widgets", files, l)
	for name, err := range map[string]error{"Write": werr, "Check": cerr} {
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s error = %v, want one holding %q", name, err, msg)
		}
	}
	requireSame(t, before, snapshot(t, dir))
	if got := rec.calls(t); len(got) != 0 {
		t.Errorf("the toolchain was launched: %q", got)
	}
}

// onlyLinux is a valid package file the host and one other platform build
// differently, so Check's cross-compile runs on every host when nothing stops
// it.
const onlyLinux = "package widgets\n"

func TestRootPreflight(t *testing.T) {
	t.Parallel()
	types := []emit.File{gen("", "types_gen.go")}
	inner := layoutOf("", "inner")

	t.Run("a root that does not exist", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "missing")
		rec := newRecordingGo(t)
		want := "output directory " + dir + ": does not exist"
		if _, err := Write(context.Background(), dir, types, inner); err == nil || err.Error() != want {
			t.Errorf("Write error = %v, want %q", err, want)
		}
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", types, inner); err == nil || err.Error() != want {
			t.Errorf("Check error = %v, want %q", err, want)
		}
	})
	t.Run("a root that is a file", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "file")
		writeTree(t, filepath.Dir(dir), map[string]string{"file": "x"})
		rec := newRecordingGo(t)
		if _, err := Write(context.Background(), dir, types, inner); err == nil || !strings.Contains(err.Error(), "output directory "+dir) {
			t.Errorf("Write error = %v, want one naming the root", err)
		}
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", types, inner); err == nil || !strings.Contains(err.Error(), "output directory "+dir) {
			t.Errorf("Check error = %v, want one naming the root", err)
		}
	})
	t.Run("a root that is itself a link is the root", func(t *testing.T) {
		t.Parallel()
		parent := t.TempDir()
		writeTree(t, parent, map[string]string{"real/hand.go": stub})
		link := filepath.Join(parent, "link")
		linkOrSkip(t, "real", link)
		rec := newRecordingGo(t)
		if err := checkWith(context.Background(), rec.bin, link, "widgets", uses, testLayout); err != nil {
			t.Errorf("Check: %v", err)
		}
		if _, err := Write(context.Background(), link, uses, testLayout); err != nil {
			t.Fatalf("Write: %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(parent, "real", "types_gen.go")); err != nil || string(b) != string(uses[0].Src) {
			t.Errorf("the target of the link holds %q, %v", b, err)
		}
	})

	links := []struct {
		name  string
		tree  map[string]string
		links map[string]string // link name to its target, as the link holds it
		files []emit.File
		l     emit.Layout
		msg   string
	}{
		{"a layout directory that is a link in the root", map[string]string{"real/keep.txt": "x"}, map[string]string{"inner": "real"}, types, inner,
			unsafeMsg("inner", "is a symbolic link")},
		{"a layout directory that is a link out of the root", map[string]string{"hand.go": stub}, map[string]string{"inner": "../outside"}, types, inner,
			unsafeMsg("inner", "is a symbolic link")},
		{"a layout directory that is a dangling link", map[string]string{"hand.go": stub}, map[string]string{"inner": "nowhere"}, types, inner,
			unsafeMsg("inner", "is a symbolic link")},
		{"a parent of a layout directory that is a link", map[string]string{"real/b/keep.txt": "x"}, map[string]string{"a": "real"}, types, layoutOf("", "a/b"),
			unsafeMsg("a", "is a symbolic link")},
		{"a generated target that is a link in the root", map[string]string{"other.txt": "x"}, map[string]string{"types_gen.go": "other.txt"}, types, inner,
			unsafeMsg("types_gen.go", "is a symbolic link")},
		{"a generated target that is a link out of the root", map[string]string{"hand.go": stub}, map[string]string{"types_gen.go": "../outside/target.txt"}, types, inner,
			unsafeMsg("types_gen.go", "is a symbolic link")},
		{"a generated target that is a dangling link", map[string]string{"hand.go": stub}, map[string]string{"types_gen.go": "nowhere"}, types, inner,
			unsafeMsg("types_gen.go", "is a symbolic link")},
		{"a stale candidate that is a link", map[string]string{"other.txt": "x"}, map[string]string{"old_gen.go": "other.txt"}, types, inner,
			unsafeMsg("old_gen.go", "is a symbolic link")},
	}
	for _, c := range links {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			parent := t.TempDir()
			dir := filepath.Join(parent, "root")
			writeTree(t, parent, map[string]string{"outside/target.txt": "outside\n"})
			writeTree(t, dir, c.tree)
			for name, target := range c.links {
				linkOrSkip(t, filepath.FromSlash(target), filepath.Join(dir, name))
			}
			refusedEntry(t, dir, c.files, c.l, c.msg)
			if b, err := os.ReadFile(filepath.Join(parent, "outside", "target.txt")); err != nil || string(b) != "outside\n" {
				t.Errorf("the file outside the root holds %q, %v", b, err)
			}
		})
	}

	kinds := []struct {
		name  string
		tree  map[string]string
		files []emit.File
		l     emit.Layout
		msg   string
	}{
		{"a generated target that is a directory", map[string]string{"types_gen.go/keep.txt": "x"}, types, inner,
			unsafeMsg("types_gen.go", "is a directory, not a regular file")},
		{"a stale candidate that is a directory", map[string]string{"old_gen.go/keep.txt": "x"}, types, inner,
			unsafeMsg("old_gen.go", "is a directory, not a regular file")},
		{"a layout directory that is a file", map[string]string{"inner": "x"}, types, inner, unsafeMsg("inner", "is not a directory")},
		{"a parent of a layout directory that is a file", map[string]string{"a": "x"}, types, layoutOf("", "a/b"), unsafeMsg("a", "is not a directory")},
	}
	for _, c := range kinds {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTree(t, dir, c.tree)
			refusedEntry(t, dir, c.files, c.l, c.msg)
		})
	}

	t.Run("missing children are not a refusal", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		files := []emit.File{gen("", "types_gen.go"), gen("a/b", "deep_gen.go")}
		if _, err := Write(context.Background(), dir, files, layoutOf("", "a/b", "c")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "a", "b", "deep_gen.go")); err != nil {
			t.Error(err)
		}
	})

	t.Run("a hand-written source file that is a link is Check's business only", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"real.go.txt": stub})
		linkOrSkip(t, "real.go.txt", filepath.Join(dir, "hand.go"))
		if _, err := Write(context.Background(), dir, uses, testLayout); err != nil {
			t.Errorf("Write refused a tree whose hand-written file is a link: %v", err)
		}
		rec := newRecordingGo(t)
		err := checkWith(context.Background(), rec.bin, dir, "widgets", uses, testLayout)
		if err == nil || !strings.Contains(err.Error(), unsafeMsg("hand.go", "is a symbolic link")) {
			t.Errorf("Check error = %v, want it to refuse the linked source file", err)
		}
	})
}

// The seam shows what a test cannot make on every host: a named pipe, a
// device, a reparse point, a permission error.
func TestRootPreflightSeam(t *testing.T) {
	t.Parallel()
	types := []emit.File{gen("", "types_gen.go")}
	inner := layoutOf("", "inner")
	permission := func(op, name string) error {
		return &fs.PathError{Op: op, Path: name, Err: fs.ErrPermission}
	}
	seam := []struct {
		name  string
		tree  map[string]string
		setup func(f *fakeRoot)
		msg   string
	}{
		{"a generated target that is a named pipe", map[string]string{"types_gen.go": "old"}, func(f *fakeRoot) {
			f.mode = func(n string) (fs.FileMode, bool) { return fs.ModeNamedPipe, n == "types_gen.go" }
		}, unsafeMsg("types_gen.go", "is not a regular file")},
		{"a generated target that is a device", map[string]string{"types_gen.go": "old"}, func(f *fakeRoot) {
			f.mode = func(n string) (fs.FileMode, bool) { return fs.ModeDevice, n == "types_gen.go" }
		}, unsafeMsg("types_gen.go", "is not a regular file")},
		{"a stale candidate that is a reparse point", map[string]string{"old_gen.go": header}, func(f *fakeRoot) {
			f.mode = func(n string) (fs.FileMode, bool) { return fs.ModeIrregular, n == "old_gen.go" }
		}, unsafeMsg("old_gen.go", "is a reparse point or other irregular file")},
		{"a layout directory that cannot be examined", map[string]string{"inner/keep.txt": "x"}, func(f *fakeRoot) {
			f.fail = func(op, n string) error {
				if op == "Lstat" && n == "inner" {
					return permission(op, n)
				}
				return nil
			}
		}, "inner"},
		{"a layout directory that cannot be listed", map[string]string{"inner/keep.txt": "x"}, func(f *fakeRoot) {
			f.fail = func(op, n string) error {
				if op == "ReadDir" && n == "inner" {
					return permission(op, n)
				}
				return nil
			}
		}, "inner"},
		{"a stale candidate whose header cannot be read", map[string]string{"old_gen.go": header + "package widgets\n"}, func(f *fakeRoot) {
			f.fail = func(op, n string) error {
				if op == "Open" && n == "old_gen.go" {
					return permission(op, n)
				}
				return nil
			}
		}, "old_gen.go"},
		{"a generated target that cannot be read", map[string]string{"types_gen.go": "old"}, func(f *fakeRoot) {
			f.fail = func(op, n string) error {
				if op == "ReadFile" && n == "types_gen.go" {
					return permission(op, n)
				}
				return nil
			}
		}, "compare types_gen.go"},
	}
	for _, c := range seam {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTree(t, dir, c.tree)
			before := snapshot(t, dir)
			f := newFakeRoot(t, dir)
			c.setup(f)
			_, err := writeRoot(context.Background(), f, types, inner)
			if err == nil || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("writeRoot error = %v, want one holding %q", err, c.msg)
			}
			if got := f.mutations(); len(got) != 0 {
				t.Errorf("the refused run changed the tree: %q", got)
			}
			requireSame(t, before, snapshot(t, dir))
		})
	}
}

func TestRootPreflightModulePackage(t *testing.T) {
	t.Parallel()
	tree := func(t *testing.T) (parent, dir string) {
		t.Helper()
		parent = t.TempDir()
		dir = filepath.Join(parent, "root")
		writeTree(t, parent, map[string]string{"x/x.go": "package x\n\nconst N = 1\n", "elsewhere/buf.go": "package buf\n\nconst N = 1\n"})
		writeTree(t, dir, map[string]string{
			"go.mod":  "module example.com/m\n\ngo 1.26\n",
			"hand.go": stub,
			"uses.go": "package widgets\n\nimport \"example.com/m/internal/buf\"\n\nvar Limit = buf.N\n",
		})
		return parent, dir
	}
	rec := newRecordingGo(t)
	t.Run("a package directory that is a link", func(t *testing.T) {
		t.Parallel()
		_, dir := tree(t)
		writeTree(t, dir, map[string]string{"internal/.keep": ""})
		linkOrSkip(t, filepath.Join("..", "..", "elsewhere"), filepath.Join(dir, "internal", "buf"))
		err := checkWith(context.Background(), rec.bin, dir, "example.com/m", uses, testLayout)
		if err == nil || !strings.Contains(err.Error(), unsafeMsg("internal/buf", "is a symbolic link")) {
			t.Errorf("Check error = %v, want it to refuse the linked package directory", err)
		}
	})
	t.Run("a source file that is a link", func(t *testing.T) {
		t.Parallel()
		_, dir := tree(t)
		writeTree(t, dir, map[string]string{"internal/buf/real.txt": "package buf\n\nconst N = 1\n"})
		linkOrSkip(t, "real.txt", filepath.Join(dir, "internal", "buf", "buf.go"))
		err := checkWith(context.Background(), rec.bin, dir, "example.com/m", uses, testLayout)
		if err == nil || !strings.Contains(err.Error(), unsafeMsg("internal/buf/buf.go", "is a symbolic link")) {
			t.Errorf("Check error = %v, want it to refuse the linked source file", err)
		}
	})
	t.Run("an import path that climbs out of the root", func(t *testing.T) {
		t.Parallel()
		_, dir := tree(t)
		writeTree(t, dir, map[string]string{"uses.go": "package widgets\n\nimport \"example.com/m/../x\"\n\nvar Limit = x.N\n"})
		err := checkWith(context.Background(), rec.bin, dir, "example.com/m", uses, testLayout)
		if err == nil || !strings.Contains(err.Error(), "../x") {
			t.Errorf("Check error = %v, want it to refuse the import path ../x", err)
		}
	})
}

// TestWriteRooted requires every operation Write makes below the output
// directory to go through the rooted seam, by a relative name, with exclusive
// creation of its temporary files and no mutation outside the fixture (C3).
func TestWriteRooted(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	writeTree(t, dir, map[string]string{
		"types_gen.go": header + "package widgets\n\n// v1\n",
		"stale_gen.go": header + "package widgets\n",
		"keep.txt":     "kept\n",
	})
	writeTree(t, parent, map[string]string{"sibling/s.txt": "sentinel\n"})
	before := snapshot(t, parent)

	f := newFakeRoot(t, dir)
	// An unrooted fallback would act on this name and find nothing.
	f.rootFS = decoyName{f.rootFS, filepath.Join(parent, "no-such-root")}
	files := []emit.File{
		{Name: "types_gen.go", Src: []byte(header + "package widgets\n\n// v2\n")},
		gen("inner", "sub_gen.go"),
	}
	removed, err := writeRoot(context.Background(), f, files, testLayout)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []string{"stale_gen.go"}) {
		t.Errorf("removed %q, want [stale_gen.go]", removed)
	}

	f.mu.Lock()
	calls := slices.Clone(f.calls)
	f.mu.Unlock()
	for _, c := range calls {
		for _, n := range strings.Fields(strings.NewReplacer(" -> ", " ").Replace(c))[1:] {
			if strings.HasPrefix(n, "flag=") {
				continue
			}
			if filepath.IsAbs(n) || strings.Contains(n, "..") || strings.Contains(n, `\`) {
				t.Errorf("operation %q names %q, want a relative slash path", c, n)
			}
		}
	}
	tmpName := regexp.MustCompile(`^(inner/)?\.(types|sub)_gen\.go\.[a-z0-9]+\.tmp$`)
	exclusive := fmt.Sprintf("flag=%#x", os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	opens := f.ops("OpenFile")
	if len(opens) != 2 {
		t.Fatalf("OpenFile calls = %q, want one per changed file", opens)
	}
	temps := map[string]bool{}
	for _, o := range opens {
		name, flag, _ := strings.Cut(o, " ")
		if flag != exclusive || !tmpName.MatchString(name) {
			t.Errorf("OpenFile %q: want an exclusive create of an engine-made .<name>.<random>.tmp", o)
		}
		temps[name] = true
	}
	renames := f.ops("Rename")
	if len(renames) != 2 {
		t.Fatalf("Rename calls = %q, want one per changed file", renames)
	}
	for i, want := range []string{"types_gen.go", "inner/sub_gen.go"} {
		from, to, _ := strings.Cut(renames[i], " -> ")
		if to != want || !temps[from] || path.Dir(from) != path.Dir(to) {
			t.Errorf("Rename %q, want a staged file of the same directory renamed to %s", renames[i], want)
		}
	}
	if got := f.ops("Remove"); !slices.Equal(got, []string{"stale_gen.go"}) {
		t.Errorf("Remove calls = %q, want only the stale file", got)
	}

	after := snapshot(t, parent)
	want := maps.Clone(before)
	want["root/types_gen.go"] = string(files[0].Src)
	delete(want, "root/stale_gen.go")
	want["root/inner"] = "<dir>"
	want["root/inner/sub_gen.go"] = string(files[1].Src)
	requireSame(t, want, after)
}

// decoyName is a rootFS that reports a root name nothing can open.
type decoyName struct {
	rootFS
	name string
}

func (d decoyName) Name() string { return d.name }

// evidence runs checkWith with the recording go and returns what it logged.
func evidence(t *testing.T, dir string, files []emit.File, l emit.Layout) (recordingGo, error) {
	t.Helper()
	rec := newRecordingGo(t)
	return rec, checkWith(context.Background(), rec.bin, dir, "widgets", files, l)
}

// TestCheckPreflightNoToolLaunch requires every path refusal to come before the
// toolchain starts, on a fixture whose only_linux.go would otherwise make
// Check cross-compile on every host (C4).
func TestCheckPreflightNoToolLaunch(t *testing.T) {
	t.Parallel()
	base := map[string]string{"hand.go": stub, "only_linux.go": onlyLinux}
	with := func(extra map[string]string) map[string]string {
		m := maps.Clone(base)
		maps.Copy(m, extra)
		return m
	}
	cases := []struct {
		name  string
		tree  map[string]string
		links map[string]string
		files []emit.File
		l     emit.Layout
	}{
		{"a lexical failure", base, nil, []emit.File{gen("", "con.go")}, testLayout},
		{"a collision", base, nil, []emit.File{gen("", "Types_gen.go"), gen("", "types_gen.go")}, testLayout},
		{"an existing case variant", with(map[string]string{"Types_gen.go": "package widgets\n"}), nil, uses, testLayout},
		{"an undeclared directory", base, nil, []emit.File{gen("other", "x_gen.go")}, testLayout},
		{"a layout directory that is a link", with(map[string]string{"real/keep.txt": "x"}), map[string]string{"inner": "real"}, uses, testLayout},
		{"a generated target that is a directory", with(map[string]string{"types_gen.go/keep.txt": "x"}), nil, uses, testLayout},
		{"a stale candidate that is a link", with(map[string]string{"other.txt": "x"}), map[string]string{"old_gen.go": "other.txt"}, uses, testLayout},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTree(t, dir, c.tree)
			for name, target := range c.links {
				linkOrSkip(t, target, filepath.Join(dir, name))
			}
			rec, err := evidence(t, dir, c.files, c.l)
			if err == nil {
				t.Fatal("Check accepted the output")
			}
			if got := rec.calls(t); len(got) != 0 {
				t.Errorf("the toolchain was launched after a refusal (%v): %q", err, got)
			}
		})
	}
	t.Run("control: an accepted fixture does launch it", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, base)
		rec, err := evidence(t, dir, uses, testLayout)
		if err != nil {
			t.Fatal(err)
		}
		got := rec.calls(t)
		if len(got) == 0 {
			t.Fatal("the stub go was never called: only_linux.go does not force a cross-compile on this host")
		}
		for _, c := range got {
			if !strings.HasPrefix(c, "test -c -o ") || !strings.Contains(c, " -overlay ") {
				t.Errorf("the toolchain was called as %q, want go test -c with -overlay", c)
			}
		}
	})
}

// TestCheckOverlayKeys requires the overlay handed to the toolchain to hold
// only the keys Check means: the validated output-relative paths under the
// evaluated root, each rendered file backed by an index-only name in private
// scratch, each stale file deleted, and nothing written under the output
// directory (C4).
func TestCheckOverlayKeys(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	owned := header + "package widgets\n"
	writeTree(t, dir, map[string]string{
		"hand.go":            stub,
		"only_linux.go":      onlyLinux,
		"old_gen.go":         owned,
		"inner/stale_gen.go": header + "package inner\n",
		"inner/doc.go":       "// Package inner.\npackage inner\n",
	})
	files := []emit.File{
		uses[0],
		{Name: "a-b_gen.go", Src: []byte("package widgets\n")},
		{Dir: "inner", Name: "sub_gen.go", Src: []byte("package inner\n")},
	}
	before := snapshot(t, dir)
	rec, err := evidence(t, dir, files, testLayout)
	if err != nil {
		t.Fatal(err)
	}
	requireSame(t, before, snapshot(t, dir))

	b, err := os.ReadFile(rec.overlay)
	if err != nil {
		t.Fatalf("the stub copied no overlay: %v", err)
	}
	var ov struct{ Replace map[string]string }
	if err := json.Unmarshal(b, &ov); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, p := range []string{"types_gen.go", "a-b_gen.go", "inner/sub_gen.go"} {
		want[filepath.Join(abs, filepath.FromSlash(p))] = true
	}
	for _, p := range []string{"old_gen.go", "inner/stale_gen.go"} {
		want[filepath.Join(abs, filepath.FromSlash(p))] = false
	}
	if len(ov.Replace) != len(want) {
		t.Errorf("overlay keys = %q, want exactly %d", slices.Sorted(maps.Keys(ov.Replace)), len(want))
	}
	index := regexp.MustCompile(`^[0-9]+\.go$`)
	var scratch string
	for key, backing := range ov.Replace {
		rendered, ok := want[key]
		if !ok {
			t.Errorf("unexpected overlay key %s", key)
			continue
		}
		if !rendered {
			if backing != "" {
				t.Errorf("stale %s is backed by %q, want deleted", key, backing)
			}
			continue
		}
		if !index.MatchString(filepath.Base(backing)) {
			t.Errorf("%s is backed by %q, want an index-only name", key, backing)
		}
		if scratch == "" {
			scratch = filepath.Dir(backing)
		} else if filepath.Dir(backing) != scratch {
			t.Errorf("backing files are in two directories: %q and %q", scratch, filepath.Dir(backing))
		}
		if rel, err := filepath.Rel(abs, backing); err == nil && !strings.HasPrefix(rel, "..") {
			t.Errorf("%s is backed by %q inside the output directory", key, backing)
		}
	}
	if _, err := os.Stat(scratch); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the private scratch %s was left behind: %v", scratch, err)
	}
}
