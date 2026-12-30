package output

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
)

// The path contract (rows C1, C5 and C10 of
// 0005-MADR-public-engine-fidelity-confinement-and-bounds.md and the rows its
// 2026-12-28 notes add): what the generator accepts as a path before any I/O,
// and what two paths may not be to each other.

// gen is a rendered file of the root package, or of package inner under dir
// "inner", holding the layout's header.
func gen(dir, name string) emit.File {
	pkg := "widgets"
	if dir != "" {
		pkg = filepath.Base(dir)
	}
	return emit.File{Dir: dir, Name: name, Src: []byte(header + "package " + pkg + "\n")}
}

// layoutOf is testLayout with other directories.
func layoutOf(dirs ...string) emit.Layout {
	l := testLayout
	l.Dirs = dirs
	return l
}

// refusal is one path the generator must refuse, with the exact error text.
type refusal struct {
	name  string
	files []emit.File
	l     emit.Layout
	want  error
	msg   string
}

func invalidMsg(what, value, reason string) string {
	return fmt.Sprintf("%s: %s %q: %s", ErrInvalidPath, what, value, reason)
}

func collisionMsg(a, b string) string {
	return fmt.Sprintf("%s: %s and %s", ErrPathCollision, a, b)
}

// requireRefusal requires Write and Check to refuse one input with the same
// error, wrapping want, with the exact text msg, and to change nothing under
// dir (when it exists) or launch the toolchain.
func requireRefusal(t *testing.T, dir string, r refusal) {
	t.Helper()
	var before map[string]string
	if _, err := os.Stat(dir); err == nil {
		before = snapshot(t, dir)
	}
	rec := newRecordingGo(t)
	_, werr := Write(context.Background(), dir, r.files, r.l)
	cerr := checkWith(context.Background(), rec.bin, dir, "widgets", r.files, r.l)
	for name, err := range map[string]error{"Write": werr, "Check": cerr} {
		if !errors.Is(err, r.want) {
			t.Errorf("%s: error = %v, want one wrapping %v", name, err, r.want)
			continue
		}
		if err.Error() != r.msg {
			t.Errorf("%s: error text = %q, want %q", name, err, r.msg)
		}
	}
	if before != nil {
		requireSame(t, before, snapshot(t, dir))
	}
	if got := rec.calls(t); len(got) != 0 {
		t.Errorf("the toolchain was launched: %q", got)
	}
}

// TestPathContract requires every lexical refusal of C1 and C10, the same on
// every host, before any I/O: the layout is reported even when the root does
// not exist.
func TestPathContract(t *testing.T) {
	t.Parallel()
	const (
		dirPart  = "Layout.Dirs entry"
		namePart = "file name"
	)
	var cases []refusal
	name := func(label, n, reason string) {
		cases = append(cases, refusal{"name " + label, []emit.File{gen("", n)}, layoutOf(""), ErrInvalidPath, invalidMsg(namePart, n, reason)})
	}
	name("empty", "", "is empty")
	name("separator", "a/b_gen.go", "holds a separator")
	name("backslash", `a\b_gen.go`, "holds a backslash")
	name("control character", "a\x01_gen.go", "holds a control character")
	name("volume", "C:", "holds a character Windows refuses")
	name("Windows-invalid", "a<b_gen.go", "holds a character Windows refuses")
	name("question mark", "a?b_gen.go", "holds a character Windows refuses")
	name("dot", ".", "is a dot segment")
	name("dot dot", "..", "is a dot segment")
	name("trailing dot", "a_gen.go.", "ends with a dot")
	name("trailing space", "a_gen.go ", "holds a character outside A-Z, a-z, 0-9, dot, dash and underscore")
	name("device con", "con.go", "is a Windows device name")
	name("device NUL", "NUL", "is a Windows device name")
	name("device com1", "com1.txt", "is a Windows device name")
	name("device LPT9", "LPT9", "is a Windows device name")
	name("device mixed case", "Aux.go", "is a Windows device name")
	dir := func(label, d, reason string) {
		cases = append(cases, refusal{"dir " + label, nil, layoutOf("", d), ErrInvalidPath, invalidMsg(dirPart, d, reason)})
	}
	dir("empty segment", "a//b", "has an empty segment")
	dir("trailing separator", "inner/", "has an empty segment")
	dir("leading separator", "/inner", "has an empty segment")
	dir("dot", ".", "is a dot segment")
	dir("dot dot", "..", "is a dot segment")
	dir("dot dot inside", "a/../b", "is a dot segment")
	dir("dot inside", "a/./b", "is a dot segment")
	dir("backslash", `a\b`, "holds a backslash")
	dir("volume", "C:", "holds a character Windows refuses")
	dir("wildcard", "a...b", `holds "...", which the go command reads as a package wildcard`)
	dir("device", "x/nul", "is a Windows device name")
	// A folder named like a generated file would be read as a stale generated
	// file on the next run (the owner's ruling of 2026-12-29: "Refuse such
	// names up front (Recommended)").
	dir("generated-like name", "x_gen.go", "is named like a generated file")
	dir("generated-like test name", "x_gen_test.go", "is named like a generated file")
	dir("generated-like parent", "x_gen.go/sub", "is named like a generated file")
	dir("generated-like nested segment", "a/x_gen_test.go/b", "is named like a generated file")
	// Check types every *.go entry of a package directory as a regular file,
	// so a folder named like any Go file passed Write and failed Check (the
	// owner's ruling of 2026-12-29: "Refuse any .go-named folder
	// (Recommended)").
	dir("go-named", "gen.go", "is named like a Go source file")
	dir("go-named mixed case", "x_Gen.go", "is named like a Go source file")
	dir("go-named parent", "gen.go/sub", "is named like a Go source file")
	dir("go-named nested segment", "a/b.go/c", "is named like a Go source file")
	dir("go-named upper suffix", "x.GO", "is named like a Go source file")
	cases = append(cases, refusal{"file directory dot dot", []emit.File{gen("..", "a_gen.go")}, layoutOf(""), ErrInvalidPath,
		invalidMsg("file directory", "..", "is a dot segment")})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// A root that does not exist: the refusal comes before it is opened.
			requireRefusal(t, filepath.Join(t.TempDir(), "missing"), tc)
		})
	}

	t.Run("a child directory and a multi-segment one are accepted", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		files := []emit.File{gen("", "types_gen.go"), gen("inner", "sub_gen.go"), gen("a/b", "deep_gen.go")}
		if _, err := Write(context.Background(), dir, files, layoutOf("", "inner", "a/b")); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path()))); err != nil || string(b) != string(f.Src) {
				t.Errorf("%s: %q, %v", f.Path(), b, err)
			}
		}
	})

	// The repeat-run probe: with the folder accepted, the first run made it and
	// the second run read it as a stale generated file and failed.
	t.Run("a generated-like folder is refused on the first run, in an existing root", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		requireRefusal(t, dir, refusal{"", []emit.File{gen("", "types_gen.go")}, layoutOf("", "x_gen.go"), ErrInvalidPath,
			invalidMsg(dirPart, "x_gen.go", "is named like a generated file")})
		if _, err := os.Lstat(filepath.Join(dir, "x_gen.go")); err == nil {
			t.Error("the refused run made the folder x_gen.go")
		}
	})

	// The reviewer's repro: with the folder accepted, Write succeeded and Check
	// then refused it ("is a directory, not a regular file").
	t.Run("a go-named folder is refused by Write and Check alike, none made", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		requireRefusal(t, dir, refusal{"", []emit.File{gen("", "types_gen.go")}, layoutOf("", "gen.go"), ErrInvalidPath,
			invalidMsg(dirPart, "gen.go", "is named like a Go source file")})
		if _, err := os.Lstat(filepath.Join(dir, "gen.go")); err == nil {
			t.Error("the refused run made the folder gen.go")
		}
	})

	t.Run("the first violation wins", func(t *testing.T) {
		t.Parallel()
		root := filepath.Join(t.TempDir(), "missing")
		order := []refusal{
			// The layout's Dirs first, in listed order, then the files in listed order, lexical before collision.
			{"dirs before files", []emit.File{gen("", "con.go"), gen("", "a/b")}, layoutOf("", "..", "x:"), ErrInvalidPath, invalidMsg(dirPart, "..", "is a dot segment")},
			{"files in listed order", []emit.File{gen("", "b/c"), gen("", "con.go")}, layoutOf(""), ErrInvalidPath, invalidMsg(namePart, "b/c", "holds a separator")},
			{"lexical before collision", []emit.File{gen("", "Types_gen.go"), gen("", "types_gen.go"), gen("", "con.go")}, layoutOf(""), ErrInvalidPath, invalidMsg(namePart, "con.go", "is a Windows device name")},
		}
		for _, o := range order {
			for range 20 {
				requireRefusal(t, root, o)
			}
		}
	})
}

// TestUndeclaredFileDir requires a rendered file's directory to be "" or
// listed exactly in Layout.Dirs (the owner's ruling of 2026-12-28, row C12,
// OPEN-2): any other directory escapes the stale scan, the collision
// check and Check's package selection.
func TestUndeclaredFileDir(t *testing.T) {
	t.Parallel()
	missing := func(t *testing.T) string { t.Helper(); return filepath.Join(t.TempDir(), "missing") }
	t.Run("a directory the layout does not list", func(t *testing.T) {
		t.Parallel()
		requireRefusal(t, missing(t), refusal{"", []emit.File{gen("other", "x_gen.go")}, layoutOf("", "inner"), ErrInvalidPath,
			invalidMsg("file directory", "other", "is not listed in Layout.Dirs")})
	})
	t.Run("a layout with no directories", func(t *testing.T) {
		t.Parallel()
		requireRefusal(t, missing(t), refusal{"", []emit.File{gen("inner", "x_gen.go")}, layoutOf(), ErrInvalidPath,
			invalidMsg("file directory", "inner", "is not listed in Layout.Dirs")})
	})
	t.Run("a different spelling of a listed directory", func(t *testing.T) {
		t.Parallel()
		requireRefusal(t, missing(t), refusal{"", []emit.File{gen("Inner", "x_gen.go")}, layoutOf("", "inner"), ErrInvalidPath,
			invalidMsg("file directory", "Inner", "is not listed in Layout.Dirs")})
	})
	t.Run("the root needs no listing", func(t *testing.T) {
		t.Parallel()
		for _, l := range []emit.Layout{layoutOf(), layoutOf("inner")} {
			dir := t.TempDir()
			if _, err := Write(context.Background(), dir, []emit.File{gen("", "types_gen.go")}, l); err != nil {
				t.Errorf("Write with Dirs %q: %v", l.Dirs, err)
			}
		}
	})
}

// TestPathCollisions requires two paths that name one to be refused, in every
// case C10 lists, by Write and Check alike, on every host; and the names the
// character set rules out. Existing entries are compared after the rooted
// listing and before any read of a header, compare, stage, rename or removal.
func TestPathCollisions(t *testing.T) {
	t.Parallel()
	hand := "package widgets\n"
	owned := header + "package widgets\n"
	type tc struct {
		name     string
		existing map[string]string
		refusal
	}
	var cases []tc
	add := func(name string, existing map[string]string, files []emit.File, l emit.Layout, want error, msg string) {
		cases = append(cases, tc{name, existing, refusal{name, files, l, want, msg}})
	}
	root := layoutOf("")
	two := func(a, b string) []emit.File { return []emit.File{gen("", a), gen("", b)} }
	add("an exact duplicate", nil, two("types_gen.go", "types_gen.go"), root, ErrPathCollision, collisionMsg("types_gen.go", "types_gen.go"))
	add("a case-only file pair", nil, two("Types_gen.go", "types_gen.go"), root, ErrPathCollision, collisionMsg("Types_gen.go", "types_gen.go"))
	add("a case-only directory pair in Layout.Dirs", nil, nil, layoutOf("", "Sub", "sub"), ErrPathCollision, collisionMsg("Sub", "sub"))
	add("files in directories that differ in case", nil, []emit.File{gen("Sub", "a_gen.go"), gen("sub", "b_gen.go")}, layoutOf("", "Sub", "sub"),
		ErrPathCollision, collisionMsg("Sub", "sub"))
	add("a shared parent that differs in case", nil, nil, layoutOf("", "a/x", "A/y"), ErrPathCollision, collisionMsg("A", "a"))
	add("a Layout.Dirs entry listed twice", nil, nil, layoutOf("", "inner", "inner"), ErrPathCollision, collisionMsg("inner", "inner"))
	add("a file named like a Layout.Dirs entry", nil, []emit.File{gen("", "inner")}, layoutOf("", "inner"), ErrPathCollision, collisionMsg("inner", "inner"))
	add("an existing stale generated file in another case", map[string]string{"Types_gen.go": owned}, []emit.File{gen("", "types_gen.go")}, root,
		ErrPathCollision, collisionMsg("Types_gen.go", "types_gen.go"))
	add("an existing hand-written file in another case", map[string]string{"Types_gen.go": hand}, []emit.File{gen("", "types_gen.go")}, root,
		ErrPathCollision, collisionMsg("Types_gen.go", "types_gen.go"))
	add("an existing file in another case in a package directory", map[string]string{"inner/Sub_gen.go": hand}, []emit.File{gen("inner", "sub_gen.go")},
		layoutOf("", "inner"), ErrPathCollision, collisionMsg("inner/Sub_gen.go", "inner/sub_gen.go"))
	add("an existing directory in another case of a Layout.Dirs entry", map[string]string{"Inner/keep.txt": "x"}, nil, layoutOf("", "inner"),
		ErrPathCollision, collisionMsg("Inner", "inner"))
	add("an existing directory in another case of a rendered directory", map[string]string{"INNER/keep.txt": "x"}, []emit.File{gen("inner", "x_gen.go")},
		layoutOf("", "inner"), ErrPathCollision, collisionMsg("INNER", "inner"))
	// A folder above a Layout.Dirs entry is listed too, for this comparison only (row 11 of the EH2 table:
	// "any File.Dir prefix").
	add("an existing directory in another case below a parent of a Layout.Dirs entry", map[string]string{"a/B/keep.txt": "x"}, nil,
		layoutOf("", "a/b"), ErrPathCollision, collisionMsg("a/B", "a/b"))
	add("a non-ASCII name", nil, []emit.File{gen("", "tÿpes_gen.go")}, root, ErrInvalidPath, invalidMsg("file name", "tÿpes_gen.go", "holds a non-ASCII character"))
	add("a space", nil, []emit.File{gen("", "a b_gen.go")}, root, ErrInvalidPath,
		invalidMsg("file name", "a b_gen.go", "holds a character outside A-Z, a-z, 0-9, dot, dash and underscore"))
	add("a plus", nil, []emit.File{gen("", "a+b_gen.go")}, root, ErrInvalidPath,
		invalidMsg("file name", "a+b_gen.go", "holds a character outside A-Z, a-z, 0-9, dot, dash and underscore"))
	add("a tilde (a Windows 8.3 alias)", nil, []emit.File{gen("", "a~1_gen.go")}, root, ErrInvalidPath,
		invalidMsg("file name", "a~1_gen.go", "holds a character outside A-Z, a-z, 0-9, dot, dash and underscore"))
	add("a leading dot", nil, []emit.File{gen("", ".x_gen.go")}, root, ErrInvalidPath, invalidMsg("file name", ".x_gen.go", "starts with a dot or a dash"))
	add("a leading dash", nil, []emit.File{gen("", "-x_gen.go")}, root, ErrInvalidPath, invalidMsg("file name", "-x_gen.go", "starts with a dot or a dash"))
	add("a non-ASCII Layout.Dirs entry", nil, nil, layoutOf("", "ünder"), ErrInvalidPath, invalidMsg("Layout.Dirs entry", "ünder", "holds a non-ASCII character"))
	add("a non-ASCII stale candidate", map[string]string{"ñ_gen.go": owned}, []emit.File{gen("", "types_gen.go")}, root, ErrInvalidPath,
		invalidMsg("existing file", "ñ_gen.go", "holds a non-ASCII character"))
	add("a stale candidate that starts with a dot", map[string]string{".x_gen_test.go": hand}, []emit.File{gen("", "types_gen.go")}, root, ErrInvalidPath,
		invalidMsg("existing file", ".x_gen_test.go", "starts with a dot or a dash"))

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTree(t, dir, c.existing)
			requireRefusal(t, dir, c.refusal)
			// Existing entries are compared before anything is read or changed.
			if len(c.existing) == 0 {
				return
			}
			rooted := newFakeRoot(t, dir)
			if _, err := writeRoot(context.Background(), rooted, c.files, c.l); !errors.Is(err, c.want) {
				t.Fatalf("writeRoot error = %v, want one wrapping %v", err, c.want)
			}
			if got := rooted.mutations(); len(got) != 0 {
				t.Errorf("the refused run changed the tree: %q", got)
			}
			for _, op := range []string{"Open", "ReadFile"} {
				if got := rooted.ops(op); len(got) != 0 {
					t.Errorf("the refused run did %s before refusing: %q", op, got)
				}
			}
		})
	}

	accepted := []struct {
		name     string
		existing map[string]string
		files    []emit.File
		l        emit.Layout
	}{
		{"a dash in a name", nil, []emit.File{gen("", "a-b_gen.go")}, root},
		{"an upper-case name alone", nil, []emit.File{gen("", "A_gen.go")}, root},
		{"a file in a package directory", nil, []emit.File{gen("inner", "sub_gen.go")}, layoutOf("", "inner")},
		{"the same spelling as an existing file is the ordinary replace", map[string]string{"types_gen.go": owned}, []emit.File{gen("", "types_gen.go")}, root},
		{"a hand-written non-ASCII name that is not a candidate", map[string]string{"notes-é.txt": "x"}, []emit.File{gen("", "types_gen.go")}, root},
	}
	for _, c := range accepted {
		t.Run("accepts "+c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTree(t, dir, c.existing)
			if _, err := Write(context.Background(), dir, c.files, c.l); err != nil {
				t.Errorf("Write: %v", err)
			}
		})
	}

	// A parent that is not a layout directory is listed for the comparison only:
	// it is not scanned for stale files and its candidates are not held to the
	// character set (C10: "in a layout directory").
	t.Run("refuses a case variant below a parent, through the seam", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"a/b/keep.txt": "x"})
		f := newFakeRoot(t, dir)
		f.listing = map[string][]string{"a": {"B", "b"}}
		_, err := writeRoot(context.Background(), f, nil, layoutOf("", "a/b"))
		if !errors.Is(err, ErrPathCollision) || err.Error() != collisionMsg("a/B", "a/b") {
			t.Errorf("writeRoot error = %v, want %s", err, collisionMsg("a/B", "a/b"))
		}
		if got := f.mutations(); len(got) != 0 {
			t.Errorf("the refused run changed the tree: %q", got)
		}
	})
	t.Run("does not scan a parent that is not a layout directory for stale files", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"a/old_gen.go": owned, "a/b/keep.txt": "x"})
		if _, err := Write(context.Background(), dir, []emit.File{gen("a/b", "x_gen.go")}, layoutOf("", "a/b")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "a", "old_gen.go")); err != nil {
			t.Errorf("the stale scan reached the parent a: %v", err)
		}
	})
	t.Run("holds a stale candidate to the character set only in a layout directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"tÿpes_gen.go": owned})
		files := []emit.File{gen("inner", "x_gen.go")}
		if _, err := Write(context.Background(), dir, files, layoutOf("inner")); err != nil {
			t.Errorf("Write with the root not in Dirs: %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "tÿpes_gen.go")); err != nil || string(b) != owned {
			t.Errorf("the root file was touched: %q, %v", b, err)
		}
		rec := newRecordingGo(t)
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", files, layoutOf("inner")); errors.Is(err, ErrInvalidPath) {
			t.Errorf("Check: %v", err)
		}
	})

	// Two entries that already exist and collide with each other, neither of
	// them rendered, are the caller's business (the owner's ruling of
	// 2026-12-28 on C10, OPEN-1).
	t.Run("accepts an existing pair that differs only in case, through the seam", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		f := newFakeRoot(t, dir)
		f.listing = map[string][]string{".": {"Notes.txt", "notes.txt"}}
		if _, err := writeRoot(context.Background(), f, []emit.File{gen("", "types_gen.go")}, root); err != nil {
			t.Errorf("writeRoot: %v", err)
		}
	})
	t.Run("accepts an existing pair that differs only in case", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if foldsCase(t, dir) {
			t.Skip("this file system keeps one of two names that differ in case")
		}
		writeTree(t, dir, map[string]string{"Notes.txt": "a", "notes.txt": "b", "Other_gen.go": "package widgets\n", "other_gen.go": "package widgets\n"})
		if _, err := Write(context.Background(), dir, []emit.File{gen("", "types_gen.go")}, root); err != nil {
			t.Errorf("Write: %v", err)
		}
		rec := newRecordingGo(t)
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", []emit.File{{Name: "types_gen.go", Src: []byte("package widgets\n")}}, root); err != nil {
			t.Errorf("Check: %v", err)
		}
	})
}

// TestLayoutDirsAllValidated requires every entry of Layout.Dirs to be
// validated, though only the first directory other than the root is
// type-checked (C5).
func TestLayoutDirsAllValidated(t *testing.T) {
	t.Parallel()
	rec := newRecordingGo(t)
	files := []emit.File{
		{Name: "types_gen.go", Src: []byte("package widgets\n")},
		{Dir: "a", Name: "x_gen.go", Src: []byte("package a\n")},
		// Not type-checked: only the first directory other than the root is.
		{Dir: "b", Name: "y_gen.go", Src: []byte("package b\n\nvar _ = undefinedInB\n")},
	}
	t.Run("two legal subdirectories keep the selection", func(t *testing.T) {
		t.Parallel()
		if err := checkWith(context.Background(), rec.bin, t.TempDir(), "widgets", files, layoutOf("", "a", "b")); err != nil {
			t.Errorf("Check: %v", err)
		}
	})
	t.Run("the first subdirectory is still type-checked", func(t *testing.T) {
		t.Parallel()
		bad := append([]emit.File{{Dir: "a", Name: "x_gen.go", Src: []byte("package a\n\nvar _ = undefinedInA\n")}}, files[0], files[2])
		err := checkWith(context.Background(), rec.bin, t.TempDir(), "widgets", bad, layoutOf("", "a", "b"))
		if err == nil || !strings.Contains(err.Error(), "undefined: undefinedInA") {
			t.Errorf("Check = %v, want it to refuse undefined: undefinedInA", err)
		}
	})
	t.Run("an invalid second directory", func(t *testing.T) {
		t.Parallel()
		requireRefusal(t, filepath.Join(t.TempDir(), "missing"), refusal{"", nil, layoutOf("", "a", "b:"), ErrInvalidPath,
			invalidMsg("Layout.Dirs entry", "b:", "holds a character Windows refuses")})
	})
	t.Run("a linked second directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"real/keep.txt": "x"})
		linkOrSkip(t, "real", filepath.Join(dir, "b"))
		for name, run := range map[string]func() error{
			"Write": func() error {
				_, err := Write(context.Background(), dir, files[:2], layoutOf("", "a", "b"))
				return err
			},
			"Check": func() error {
				return checkWith(context.Background(), rec.bin, dir, "widgets", files[:2], layoutOf("", "a", "b"))
			},
		} {
			err := run()
			if err == nil || !strings.Contains(err.Error(), "b") || !strings.Contains(err.Error(), "symbolic link") {
				t.Errorf("%s = %v, want it to refuse the link b", name, err)
			}
		}
	})
}
