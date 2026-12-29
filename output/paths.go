package output

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/maccavelli/go-schemagen/emit"
)

// The path contract (rows C1 and C10 of
// 0005-MADR-public-engine-fidelity-confinement-and-bounds.md, and the notes
// the owner's rulings of 2026-12-28 add): what a name or directory may be and
// what two paths may not be to each other. Nothing here calls the
// path/filepath package or the file system, so every host decides the same.

// ErrInvalidPath is wrapped by every refusal of a path Write or Check was
// given or found: a malformed or unsafe name, a name outside the character
// set, a directory the layout does not list.
var ErrInvalidPath = errors.New("invalid output path")

// ErrPathCollision is wrapped by every refusal of two paths that name one:
// equal, or equal under ASCII case folding segment by segment.
var ErrPathCollision = errors.New("output path collision")

func invalid(what, value, reason string) error {
	return fmt.Errorf("%w: %s %q: %s", ErrInvalidPath, what, value, reason)
}

// device lists the Windows device names, which a file system there reserves
// whatever the extension.
var device = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}

func init() {
	for i := '1'; i <= '9'; i++ {
		device["COM"+string(i)] = true
		device["LPT"+string(i)] = true
	}
}

// segmentProblem says why seg is not a path segment the generator accepts, or
// returns "".
func segmentProblem(seg string) string {
	switch seg {
	case "":
		return "has an empty segment"
	case ".", "..":
		return "is a dot segment"
	}
	for i := range len(seg) {
		switch c := seg[i]; {
		case c == '/':
			return "holds a separator"
		case c == '\\':
			return "holds a backslash"
		case c < ' ' || c == 0x7f:
			return "holds a control character"
		case c >= 0x80:
			return "holds a non-ASCII character"
		case strings.IndexByte(`<>:"|?*`, c) >= 0:
			return "holds a character Windows refuses"
		case !isNameByte(c):
			return "holds a character outside A-Z, a-z, 0-9, dot, dash and underscore"
		}
	}
	switch {
	case strings.HasSuffix(seg, "."):
		return "ends with a dot"
	case seg[0] == '.' || seg[0] == '-':
		return "starts with a dot or a dash"
	}
	base, _, _ := strings.Cut(seg, ".")
	if device[strings.ToUpper(base)] {
		return "is a Windows device name"
	}
	return ""
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_'
}

// validName checks one file name.
func validName(what, name string) error {
	if name == "" {
		return invalid(what, name, "is empty")
	}
	if p := segmentProblem(name); p != "" {
		return invalid(what, name, p)
	}
	return nil
}

// validDir checks a directory, "" being the root; a Layout.Dirs entry must
// not hold "...", which `go test -c ./a...b` reads as a wildcard.
func validDir(what, dir string) error {
	if dir == "" {
		return nil
	}
	for seg := range strings.SplitSeq(dir, "/") {
		if p := segmentProblem(seg); p != "" {
			return invalid(what, dir, p)
		}
		// Next run it would be read as a stale generated file (the owner's ruling of 2026-12-29).
		if genName(seg) {
			return invalid(what, dir, "is named like a generated file")
		}
		// Check needs every *.go entry of a package directory to be a regular
		// file, so a folder named like any Go file passes Write and fails
		// Check (the owner's ruling of 2026-12-29, C13). The suffix is
		// compared case-folded: a case-insensitive file system reads x.GO as x.go.
		if strings.HasSuffix(foldASCII(seg), ".go") {
			return invalid(what, dir, "is named like a Go source file")
		}
	}
	if strings.Contains(dir, "...") {
		return invalid(what, dir, `holds "...", which the go command reads as a package wildcard`)
	}
	return nil
}

// validatePaths checks, before any I/O, every path the render and the layout
// name: the layout's Dirs in listed order, then the files in listed order,
// lexical rules before collisions, so the first violation is the same on every
// host (row F14). A file's directory is "" or an entry of layout.Dirs.
func validatePaths(files []emit.File, layout emit.Layout) error {
	for _, d := range layout.Dirs {
		if err := validDir("Layout.Dirs entry", d); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := validDir("file directory", f.Dir); err != nil {
			return err
		}
		if err := validName("file name", f.Name); err != nil {
			return err
		}
		if f.Dir != "" && !slices.Contains(layout.Dirs, f.Dir) {
			return invalid("file directory", f.Dir, "is not listed in Layout.Dirs")
		}
	}
	return renderedCollisions(files, layout)
}

// foldASCII lower-cases the ASCII letters of s and touches nothing else, so a
// name holding other bytes is compared by its ASCII letters only.
func foldASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// kind is what a path in the compared set is.
type kind int

const (
	kindFile      kind = iota // a rendered file
	kindDirEntry              // an entry of Layout.Dirs
	kindDirParent             // a directory above an entry, shared by its neighbours
)

// shown is a path as an error names it.
func shown(p string) string {
	if p == "" {
		return "."
	}
	return p
}

func collision(a, b string) error {
	a, b = shown(a), shown(b)
	if a > b {
		a, b = b, a
	}
	return fmt.Errorf("%w: %s and %s", ErrPathCollision, a, b)
}

type member struct {
	path string
	kind kind
}

// compared lists the set C10 compares on the rendered side: the files, the
// entries of Layout.Dirs and the directories above them.
func compared(files []emit.File, layout emit.Layout) []member {
	var set []member
	for _, d := range layout.Dirs {
		set = append(set, member{d, kindDirEntry})
		for i := range len(d) {
			if d[i] == '/' {
				set = append(set, member{d[:i], kindDirParent})
			}
		}
	}
	for _, f := range files {
		set = append(set, member{f.Path(), kindFile})
	}
	return set
}

// sameByDesign reports whether two members of one spelling may coexist:
// directories above an entry are shared, and an entry may be above another.
func sameByDesign(a, b member) bool {
	return a.kind == kindDirParent && b.kind != kindFile || b.kind == kindDirParent && a.kind != kindFile
}

// renderedCollisions refuses two members of the rendered set that are one path:
// equal (a file twice, an entry twice, a file named like a directory) or
// equal under ASCII case folding.
func renderedCollisions(files []emit.File, layout emit.Layout) error {
	groups := map[string][]member{}
	for _, m := range compared(files, layout) {
		k := foldASCII(m.path)
		groups[k] = append(groups[k], m)
	}
	for _, k := range slices.Sorted(mapsKeys(groups)) {
		g := groups[k]
		for i := range g {
			for _, o := range g[i+1:] {
				if g[i].path != o.path || !sameByDesign(g[i], o) {
					return collision(g[i].path, o.path)
				}
			}
		}
	}
	return nil
}

func mapsKeys[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// existingCollision refuses an existing entry, at path p, that is the rendered
// set's path in another spelling: a case variant of a rendered file or of a
// directory a rendered file or Layout.Dirs entry names. The same spelling is
// the ordinary replace. Existing entries are not compared with each other
// (0005-MADR, C10, the owner's ruling of 2026-12-28).
func existingCollision(rendered map[string][]member, p string) error {
	for _, m := range rendered[foldASCII(p)] {
		if m.path != p {
			return collision(m.path, p)
		}
	}
	return nil
}

// renderedByFold indexes the rendered set by folded path.
func renderedByFold(files []emit.File, layout emit.Layout) map[string][]member {
	out := map[string][]member{}
	for _, m := range compared(files, layout) {
		k := foldASCII(m.path)
		out[k] = append(out[k], m)
	}
	return out
}
