package output

import (
	"bufio"
	"errors"
	"fmt"
	"go/build"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/maccavelli/go-schemagen/emit"
)

// The preflight of the output tree (rows C2 and C10 of
// 0005-MADR-public-engine-fidelity-confinement-and-bounds.md): what Write and
// Check refuse among the entries they find below the output root, before they
// read a header, compare, stage, rename, remove or start the toolchain. A
// stable tree is assumed; use-time confinement is the *os.Root's.

// join is the path of name in directory d, both by `/`; d "" is the root.
func join(d, name string) string {
	if d == "" {
		return name
	}
	return d + "/" + name
}

// rooted names the root itself the way os.Root does.
func rooted(d string) string {
	if d == "" {
		return "."
	}
	return d
}

func unsafe(p, reason string) error {
	return fmt.Errorf("output path %s: %s", shown(p), reason)
}

// fileProblem says why an existing entry is not a regular file, or "".
func fileProblem(info fs.FileInfo) string {
	switch m := info.Mode(); {
	case m&fs.ModeSymlink != 0:
		return "is a symbolic link"
	case m&fs.ModeIrregular != 0:
		return "is a reparse point or other irregular file"
	case m.IsDir():
		return "is a directory, not a regular file"
	case !m.IsRegular():
		return "is not a regular file"
	}
	return ""
}

// dirProblem says why an existing entry is not a directory, or "".
func dirProblem(info fs.FileInfo) string {
	switch m := info.Mode(); {
	case m&fs.ModeSymlink != 0:
		return "is a symbolic link"
	case m&fs.ModeIrregular != 0:
		return "is a reparse point or other irregular file"
	case !m.IsDir():
		return "is not a directory"
	}
	return ""
}

// lstat is Lstat with the path named in its error; an entry that is missing is
// reported as absent, not as an error.
func lstat(r rootFS, p string) (info fs.FileInfo, present bool, err error) {
	info, err = r.Lstat(rooted(p))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("output path %s: %w", shown(p), err)
	}
	return info, true, nil
}

// dirChain refuses a link, a reparse point or a file at any position of the
// directory d ("" is the root), and reports whether d exists.
func dirChain(r rootFS, d string) (bool, error) {
	if d == "" {
		return true, nil
	}
	for i := range len(d) + 1 {
		if i < len(d) && d[i] != '/' {
			continue
		}
		info, present, err := lstat(r, d[:i])
		if err != nil || !present {
			return false, err
		}
		if reason := dirProblem(info); reason != "" {
			return false, unsafe(d[:i], reason)
		}
	}
	return true, nil
}

// requireFile refuses an existing p that is not a regular file; a missing one
// is no refusal.
func requireFile(r rootFS, p string) error {
	info, present, err := lstat(r, p)
	if err != nil || !present {
		return err
	}
	if reason := fileProblem(info); reason != "" {
		return unsafe(p, reason)
	}
	return nil
}

func genName(name string) bool {
	return strings.HasSuffix(name, "_gen.go") || strings.HasSuffix(name, "_gen_test.go")
}

// listing is the directories inspect lists, in order: the root, then each
// Layout.Dirs entry preceded by the folders above it.
func listing(layout emit.Layout) []string {
	out := []string{""}
	for _, d := range layout.Dirs {
		for i := range len(d) {
			if d[i] == '/' {
				out = append(out, d[:i])
			}
		}
		out = append(out, d)
	}
	return out
}

// inspect is the preflight both Write and Check run, in this order: every
// layout directory, and the root, is examined and listed through the root;
// each existing entry is held to the character set when it is a stale
// candidate and compared with the rendered set; then each generated target and
// stale candidate must be a regular file; last, the headers of the stale
// candidates are read. It returns the stale generated files, by path under the
// root, in the order of layout.Dirs.
//
// The root is always listed: a rendered file may go there whether or not
// Layout.Dirs names it, and a case variant of its name is the same hazard in
// any directory (C10). So is every folder above a Layout.Dirs entry, which
// holds the entry's own name. Those are listed for the case comparison only:
// only the directories of Layout.Dirs are scanned for stale files and hold
// their candidates to the character set, the root only when Layout.Dirs lists
// "".
func inspect(r rootFS, files []emit.File, layout emit.Layout) ([]string, error) {
	rendered := map[string]bool{}
	for _, f := range files {
		rendered[f.Path()] = true
	}
	byFold := renderedByFold(files, layout)
	scanned := map[string]bool{}
	for _, d := range layout.Dirs {
		scanned[d] = true
	}

	listed := map[string][]fs.DirEntry{}
	for _, d := range listing(layout) {
		if _, done := listed[d]; done {
			continue
		}
		present, err := dirChain(r, d)
		if err != nil {
			return nil, err
		}
		if !present {
			continue
		}
		entries, err := r.ReadDir(rooted(d))
		if err != nil {
			return nil, fmt.Errorf("output path %s: %w", shown(d), err)
		}
		listed[d] = entries
		for _, e := range entries {
			p := join(d, e.Name())
			if scanned[d] && genName(e.Name()) && !rendered[p] {
				if reason := segmentProblem(e.Name()); reason != "" {
					return nil, invalid("existing file", p, reason)
				}
			}
			if err := existingCollision(byFold, p); err != nil {
				return nil, err
			}
		}
	}

	for _, f := range files {
		if err := requireFile(r, f.Path()); err != nil {
			return nil, err
		}
	}
	var stale []string
	for _, d := range layout.Dirs {
		for _, e := range listed[d] {
			p := join(d, e.Name())
			if !genName(e.Name()) || rendered[p] {
				continue
			}
			if err := requireFile(r, p); err != nil {
				return nil, err
			}
			ours, err := generatedFile(r, p, layout.Header)
			if err != nil {
				return nil, err
			}
			if ours {
				stale = append(stale, p)
			}
		}
	}
	return stale, nil
}

// generatedFile reports whether the first line of the file at p is the comment
// header.
func generatedFile(r rootFS, p, header string) (bool, error) {
	f, err := r.Open(p)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", p, err)
	}
	defer f.Close() //nolint:errcheck // read only; a close error loses nothing.
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read %s: %w", p, err)
	}
	return strings.TrimRight(line, "\r\n") == "// "+header, nil
}

// tree is the output tree as Check reads it: through r only, named in
// messages by dir as the caller gave it.
type tree struct {
	r   rootFS
	dir string
}

// display is the name an error or a parsed position gives the file at p.
func (t tree) display(p string) string {
	return filepath.Join(t.dir, filepath.FromSlash(p))
}

// rel is the root-relative name of a path the go/build hooks are given.
func (t tree) rel(p string) (string, error) {
	r, err := filepath.Rel(t.dir, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("output path %s: outside the output directory", p)
	}
	return filepath.ToSlash(r), nil
}

// sources refuses the Go files of package directory d that are not regular
// files, for the packages Check inspects (C4); d must exist.
func (t tree) sources(d string) error {
	present, err := dirChain(t.r, d)
	if err != nil || !present {
		return err
	}
	entries, err := t.r.ReadDir(rooted(d))
	if err != nil {
		return fmt.Errorf("output path %s: %w", shown(d), err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".go") {
			if err := requireFile(t.r, join(d, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// parse reads the file at p through the root.
func (t tree) read(p string) ([]byte, error) {
	b, err := t.r.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("output path %s: %w", p, err)
	}
	return b, nil
}

// context is a go/build context for platform p whose directory reads go
// through the root, so discovery and the parsing of imports cannot leave it.
func (t tree) context(p platform) build.Context {
	ctxt := build.Default
	// With cgo on, a file that imports "C" is listed as such whatever the
	// environment says, so it is refused rather than silently left out.
	ctxt.CgoEnabled = true
	if p.goos != "" {
		ctxt.GOOS, ctxt.GOARCH = p.goos, p.goarch
	}
	ctxt.ReadDir = func(d string) ([]fs.FileInfo, error) {
		name, err := t.rel(d)
		if err != nil {
			return nil, err
		}
		entries, err := t.r.ReadDir(rooted(name))
		if err != nil {
			return nil, err
		}
		infos := make([]fs.FileInfo, 0, len(entries))
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				return nil, err
			}
			infos = append(infos, info)
		}
		return infos, nil
	}
	ctxt.OpenFile = func(path string) (io.ReadCloser, error) {
		name, err := t.rel(path)
		if err != nil {
			return nil, err
		}
		return t.r.Open(name)
	}
	ctxt.IsDir = func(path string) bool {
		name, err := t.rel(path)
		if err != nil {
			return false
		}
		info, err := t.r.Lstat(rooted(name))
		return err == nil && info.IsDir()
	}
	// Import paths are not derived from the file system.
	ctxt.HasSubdir = func(root, dir string) (string, bool) { return "", false }
	return ctxt
}
