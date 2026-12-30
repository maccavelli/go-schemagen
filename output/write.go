// Package output type-checks the generated files and writes them into the
// output directory.
package output

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/maccavelli/go-schemagen/emit"
)

// fileMode is the mode of every file the generator writes, as git records
// committed source.
const fileMode = 0o644

// Write replaces the files of dir that differ from files, staging all of them
// before replacing any.
//
// Every path is checked before dir is opened: a File.Name is one segment, a
// File.Dir is "" or exactly an entry of layout.Dirs, and every segment of a
// name, of a directory and of a Layout.Dirs entry holds only A-Z, a-z, 0-9,
// dot, dash and underscore and does not start with a dot or a dash, and no
// segment of a directory ends in _gen.go or _gen_test.go (the next run would
// read that folder as a stale generated file). Nothing is
// cleaned: a path that is not in that form is refused, wrapping
// ErrInvalidPath. Two paths that are equal, or equal under ASCII case folding
// (in any case on every host), are refused, wrapping ErrPathCollision; so is a
// rendered file or a Layout.Dirs entry that is a case variant of an entry the
// directories already hold. The same spelling as an existing entry is the
// ordinary replace.
//
// dir must be a directory that exists; the opened directory, reached through
// links in its own path if any, is the root, and every later operation goes
// through one os.Root, so none can leave it. Below it, a symbolic link, a
// reparse point or another file that is not regular, where a file or a
// directory of the layout is expected, is refused with its relative path, and
// nothing is replaced. The tree is assumed stable while Write runs and the
// plug-in that rendered the files trusted (a path contract, not a sandbox
// against a hostile process).
//
// A file whose bytes equal the existing file's is left alone. Every other file
// is written to an engine-named temporary file in its directory, created
// exclusively, synced, set to fileMode, and closed; if any of that fails, the
// temporary files are removed and nothing is replaced. Each is then renamed
// into place in the order of files. A rename that fails ends the run with an
// error naming the files already replaced and those left as they were.
//
// Each file goes into its package's directory under dir, which is made when
// missing. Once every file is in place, the stale files inspect lists are
// removed: a schema that stops adding to a package under the root leaves
// its directory with its hand-written files only
// (0039-PLAN-five-adopter-additions-on-schema-1-25-0.md, 2f). Write returns
// the paths under dir of the files it removed, so the caller can name them
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G16).
//
// ctx must not be nil: a nil one is refused before any work (row B18). Write
// checks it on entry, before anything is read, then before each file is
// staged, each rename and each stale removal (rows B4 and B6). Canceled before
// the first rename, it removes the temporary files and replaces and deletes
// nothing; directories it made, empty, may remain. Canceled after a rename or
// a removal, it lets that one stand, makes no further rename or removal,
// removes the temporary files left, and returns the files it removed with an
// error that wraps ctx's and names the files replaced, those pending and the
// stale files not yet removed. A file system call in progress is not
// interrupted, and once the last step is done the publication stands
// whatever ctx says. Nothing is rolled back.
func Write(ctx context.Context, dir string, files []emit.File, layout emit.Layout) ([]string, error) {
	if ctx == nil {
		return nil, errors.New("output: Write: nil context")
	}
	if err := checkCtx(ctx, "entry"); err != nil {
		return nil, err
	}
	if err := validatePaths(files, layout); err != nil {
		return nil, err
	}
	r, err := openOutputRoot(dir)
	if err != nil {
		return nil, err
	}
	defer r.Close() //nolint:errcheck // the root is only read or renamed within; a close error loses nothing.
	return writeRoot(ctx, r, files, layout)
}

// staged is a file written to its temporary path and not yet renamed; name
// is its path under the output directory.
type staged struct {
	name, tmp string
}

// writeRoot is Write on an open root, through the rooted seam.
func writeRoot(ctx context.Context, r rootFS, files []emit.File, layout emit.Layout) ([]string, error) {
	if err := validatePaths(files, layout); err != nil {
		return nil, err
	}
	stale, err := inspect(r, files, layout)
	if err != nil {
		return nil, err
	}
	var changed []emit.File
	for _, f := range files {
		old, err := r.ReadFile(f.Path())
		switch {
		case err == nil && bytes.Equal(old, f.Src):
			continue
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("compare %s: %w", f.Path(), err)
		}
		changed = append(changed, f)
	}

	temps := make([]staged, 0, len(changed))
	for _, f := range changed {
		if err := checkCtx(ctx, "stage"); err != nil {
			pending := make([]staged, 0, len(changed))
			for _, c := range changed {
				pending = append(pending, staged{name: c.Path()})
			}
			return nil, errors.Join(stopped(err, nil, pending, stale), remove(r, temps))
		}
		if f.Dir != "" {
			if err := r.MkdirAll(f.Dir, 0o755); err != nil {
				return nil, errors.Join(fmt.Errorf("stage %s: %w", f.Path(), err), remove(r, temps))
			}
		}
		tmp, err := stage(r, f)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("stage %s: %w", f.Path(), err), remove(r, temps))
		}
		temps = append(temps, staged{name: f.Path(), tmp: tmp})
	}

	for i, s := range temps {
		if err := checkCtx(ctx, "rename"); err != nil {
			return nil, errors.Join(stopped(err, temps[:i], temps[i:], stale), remove(r, temps[i:]))
		}
		if err := r.Rename(s.tmp, s.name); err != nil {
			// A renamed temporary file is the destination now; only the
			// rest are removed.
			return nil, errors.Join(fmt.Errorf("replace %s: %w; replaced: %s; left as they were: %s",
				s.name, err, nameList(temps[:i]), nameList(temps[i:])), remove(r, temps[i:]))
		}
	}
	removed := make([]string, 0, len(stale))
	for i, name := range stale {
		if err := checkCtx(ctx, "remove"); err != nil {
			return removed, stopped(err, temps, nil, stale[i:])
		}
		if err := r.Remove(name); err != nil {
			return removed, fmt.Errorf("remove the stale %s: %w", name, err)
		}
		removed = append(removed, name)
	}
	return removed, nil
}

// stopped is Write's error for a cancellation: err, which wraps the context's,
// with the files replaced, those pending, and the stale files not yet removed
// (row B6).
func stopped(err error, replaced, pending []staged, stale []string) error {
	left := "none"
	if len(stale) > 0 {
		left = strings.Join(stale, ", ")
	}
	return fmt.Errorf("%w; replaced: %s; pending: %s; not yet removed: %s", err, nameList(replaced), nameList(pending), left)
}

// stage writes f to a new temporary file next to its target and returns its
// path under the root. The name, `.<name>.<random>.tmp`, starts with a dot, so
// the go command and gofmt ignore a leftover. os.Root has no CreateTemp, so
// the engine names the file and creates it exclusively.
func stage(r rootFS, f emit.File) (string, error) {
	for range 10 {
		tmp := join(f.Dir, "."+f.Name+"."+strings.ToLower(rand.Text())+".tmp")
		t, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = t.Write(f.Src)
		if err == nil {
			err = t.Sync()
		}
		if err == nil {
			err = t.Chmod(fileMode)
		}
		if cerr := t.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", errors.Join(err, r.Remove(tmp))
		}
		return tmp, nil
	}
	return "", fmt.Errorf("no unused temporary name: %w", fs.ErrExist)
}

// remove deletes the temporary files of temps.
func remove(r rootFS, temps []staged) error {
	var errs []error
	for _, s := range temps {
		if err := r.Remove(s.tmp); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// nameList lists the destination names of temps, or "none".
func nameList(temps []staged) string {
	if len(temps) == 0 {
		return "none"
	}
	names := make([]string, 0, len(temps))
	for _, s := range temps {
		names = append(names, s.name)
	}
	return strings.Join(names, ", ")
}
