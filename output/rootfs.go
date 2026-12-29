package output

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// rootFS is every operation the engine performs below the output directory,
// by a name relative to it with `/` separators. The production implementation
// is one *os.Root (osRoot), so no operation can leave the directory; a test
// puts a recording and error-injecting fake in its place
// (0005-MADR-public-engine-fidelity-confinement-and-bounds.md, C3).
type rootFS interface {
	// Name is the root's directory.
	Name() string
	Lstat(name string) (fs.FileInfo, error)
	// ReadDir lists a directory, sorted by name.
	ReadDir(name string) ([]fs.DirEntry, error)
	ReadFile(name string) ([]byte, error)
	Open(name string) (io.ReadCloser, error)
	OpenFile(name string, flag int, perm fs.FileMode) (stagedFile, error)
	MkdirAll(name string, perm fs.FileMode) error
	Rename(oldname, newname string) error
	Remove(name string) error
}

// stagedFile is a temporary file being written.
type stagedFile interface {
	io.WriteCloser
	Sync() error
	Chmod(mode fs.FileMode) error
}

// osRoot is a rootFS over an *os.Root.
type osRoot struct{ r *os.Root }

// openOutputRoot opens the output directory the caller names. Its own path may
// follow links: the opened target is the root (C2). A missing directory is
// reported in the words Check has always used.
func openOutputRoot(dir string) (*osRoot, error) {
	r, err := os.OpenRoot(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("output directory %s: does not exist", dir)
	case err != nil:
		return nil, fmt.Errorf("output directory %s: %w", dir, err)
	}
	return &osRoot{r}, nil
}

// Close closes the root.
func (o *osRoot) Close() error { return o.r.Close() }

func (o *osRoot) Name() string                              { return o.r.Name() }
func (o *osRoot) Lstat(name string) (fs.FileInfo, error)    { return o.r.Lstat(name) }
func (o *osRoot) ReadFile(name string) ([]byte, error)      { return o.r.ReadFile(name) }
func (o *osRoot) MkdirAll(name string, p fs.FileMode) error { return o.r.MkdirAll(name, p) }
func (o *osRoot) Rename(oldname, newname string) error      { return o.r.Rename(oldname, newname) }
func (o *osRoot) Remove(name string) error                  { return o.r.Remove(name) }

func (o *osRoot) Open(name string) (io.ReadCloser, error) { return o.r.Open(name) }

func (o *osRoot) OpenFile(name string, flag int, perm fs.FileMode) (stagedFile, error) {
	return o.r.OpenFile(name, flag, perm)
}

func (o *osRoot) ReadDir(name string) ([]fs.DirEntry, error) {
	d, err := o.r.Open(name)
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}
