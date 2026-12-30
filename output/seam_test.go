package output

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The stub go and the rooted-operation fake the confinement tests use
// (0005-MADR-public-engine-fidelity-confinement-and-bounds.md, C3 and C4).

var (
	stubOnce sync.Once
	stubPath string
	stubErr  error
	stubDir  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if stubDir != "" {
		_ = os.RemoveAll(stubDir)
	}
	os.Exit(code)
}

// stubBinary builds testdata/stubgo once per test run.
func stubBinary(t *testing.T) string {
	t.Helper()
	stubOnce.Do(func() {
		stubDir, stubErr = os.MkdirTemp("", "schemagen-output-stub-*")
		if stubErr != nil {
			return
		}
		stubPath = filepath.Join(stubDir, "stubgo")
		if filepath.Ext(os.Args[0]) == ".exe" {
			stubPath += ".exe"
		}
		cmd := exec.Command("go", "build", "-o", stubPath, "../testdata/stubgo")
		if out, err := cmd.CombinedOutput(); err != nil {
			stubErr = fmt.Errorf("build the stub go: %w\n%s", err, out)
		}
	})
	if stubErr != nil {
		t.Fatal(stubErr)
	}
	return stubPath
}

// recordingGo is a copy of the stub go in record mode, with the files it logs
// to.
type recordingGo struct{ bin, log, overlay string }

func newRecordingGo(t *testing.T) recordingGo {
	t.Helper()
	dir := t.TempDir()
	r := recordingGo{log: filepath.Join(dir, "calls.log"), overlay: filepath.Join(dir, "overlay.json")}
	r.bin = newStubGo(t, "record\n\n"+r.log+"\n"+r.overlay+"\n")
	return r
}

// newStubGo is a copy of the stub go with cfg beside it, which names its mode.
func newStubGo(t *testing.T, cfg string) string {
	t.Helper()
	src, err := os.ReadFile(stubBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "gostub")
	if filepath.Ext(os.Args[0]) == ".exe" {
		bin += ".exe"
	}
	if err := os.WriteFile(bin, src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin+".cfg", []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return bin
}

// calls returns the argv lines the stub logged, none when it never ran.
func (r recordingGo) calls(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(r.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// fakeRoot records every operation it is given, by name, and delegates to the
// rootFS it wraps unless fail returns an error for it.
type fakeRoot struct {
	rootFS

	mu    sync.Mutex
	calls []string
	// fail returns the error an operation gets in place of running, or nil.
	fail func(op, name string) error
	// mode overrides the type bits Lstat reports for a name.
	mode func(name string) (fs.FileMode, bool)
	// listing replaces what ReadDir reports for a name with these entries, so a
	// test can show a tree no host could make, such as two names that differ
	// only in case beside each other.
	listing map[string][]string
	// closeOnOpen makes OpenFile return a file already closed, for the names it selects.
	closeOnOpen func(name string) bool
	// after runs once a Rename or a Remove has succeeded, with its operation and
	// name, so a test can cancel between two publication steps (row B6).
	after func(op, name string)
}

// done runs after for an operation that succeeded.
func (f *fakeRoot) done(op, name string, err error) error {
	if err == nil && f.after != nil {
		f.after(op, name)
	}
	return err
}

func newFakeRoot(t *testing.T, dir string) *fakeRoot {
	t.Helper()
	r, err := openOutputRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return &fakeRoot{rootFS: r}
}

func (f *fakeRoot) note(op string, names ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	joined := strings.Join(names, " -> ")
	f.calls = append(f.calls, op+" "+joined)
	if f.fail != nil {
		return f.fail(op, joined)
	}
	return nil
}

// ops returns the recorded operations whose name is op.
func (f *fakeRoot) ops(op string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if rest, ok := strings.CutPrefix(c, op+" "); ok {
			out = append(out, rest)
		}
	}
	return out
}

// mutations returns the operations that change the tree.
func (f *fakeRoot) mutations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		op, _, _ := strings.Cut(c, " ")
		if slices.Contains([]string{"OpenFile", "MkdirAll", "Rename", "Remove"}, op) {
			out = append(out, c)
		}
	}
	return out
}

type modeInfo struct {
	fs.FileInfo
	mode fs.FileMode
}

func (m modeInfo) Mode() fs.FileMode { return m.mode }
func (m modeInfo) IsDir() bool       { return m.mode.IsDir() }

func (f *fakeRoot) Lstat(name string) (fs.FileInfo, error) {
	if err := f.note("Lstat", name); err != nil {
		return nil, err
	}
	info, err := f.rootFS.Lstat(name)
	if err != nil {
		return nil, err
	}
	if f.mode != nil {
		if m, ok := f.mode(name); ok {
			return modeInfo{info, m}, nil
		}
	}
	return info, nil
}

func (f *fakeRoot) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := f.note("ReadDir", name); err != nil {
		return nil, err
	}
	if names, ok := f.listing[name]; ok {
		entries := make([]fs.DirEntry, 0, len(names))
		for _, n := range names {
			entries = append(entries, synthEntry(n))
		}
		return entries, nil
	}
	return f.rootFS.ReadDir(name)
}

// synthEntry is a regular file that exists only in a listing.
type synthEntry string

func (s synthEntry) Name() string               { return string(s) }
func (s synthEntry) IsDir() bool                { return false }
func (s synthEntry) Type() fs.FileMode          { return 0 }
func (s synthEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

func (f *fakeRoot) ReadFile(name string) ([]byte, error) {
	if err := f.note("ReadFile", name); err != nil {
		return nil, err
	}
	return f.rootFS.ReadFile(name)
}

func (f *fakeRoot) Open(name string) (io.ReadCloser, error) {
	if err := f.note("Open", name); err != nil {
		return nil, err
	}
	return f.rootFS.Open(name)
}

func (f *fakeRoot) OpenFile(name string, flag int, perm fs.FileMode) (stagedFile, error) {
	if err := f.note("OpenFile", name); err != nil {
		return nil, err
	}
	file, err := f.rootFS.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.calls[len(f.calls)-1] += fmt.Sprintf(" flag=%#x", flag)
	f.mu.Unlock()
	if f.closeOnOpen != nil && f.closeOnOpen(name) {
		_ = file.Close()
	}
	return file, nil
}

func (f *fakeRoot) MkdirAll(name string, perm fs.FileMode) error {
	if err := f.note("MkdirAll", name); err != nil {
		return err
	}
	return f.rootFS.MkdirAll(name, perm)
}

func (f *fakeRoot) Rename(oldname, newname string) error {
	if err := f.note("Rename", oldname, newname); err != nil {
		return err
	}
	return f.done("Rename", oldname+" -> "+newname, f.rootFS.Rename(oldname, newname))
}

func (f *fakeRoot) Remove(name string) error {
	if err := f.note("Remove", name); err != nil {
		return err
	}
	return f.done("Remove", name, f.rootFS.Remove(name))
}

// snapshot returns every entry under dir, by slash path: a regular file's
// bytes, a directory as "<dir>", a link as "-> target". A test compares two to
// show a refusal changed nothing.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || rel == "." {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out[rel] = "-> " + target
		case d.IsDir():
			out[rel] = "<dir>"
		case !d.Type().IsRegular():
			out[rel] = "<irregular>"
		default:
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// requireSame requires two snapshots to be equal.
func requireSame(t *testing.T, before, after map[string]string) {
	t.Helper()
	for p, v := range before {
		if got, ok := after[p]; !ok {
			t.Errorf("%s was removed", p)
		} else if got != v {
			t.Errorf("%s changed: %q, was %q", p, got, v)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("%s was added", p)
		}
	}
}

// foldsCase reports whether dir's file system treats names that differ only in
// case as one, by creating a file and looking for its other spelling.
func foldsCase(t *testing.T, dir string) bool {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "CaseProbe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := os.Lstat(filepath.Join(dir, "caseprobe"))
	if rerr := os.Remove(filepath.Join(dir, "CaseProbe")); rerr != nil {
		t.Fatal(rerr)
	}
	return err == nil
}

// linkOrSkip makes a symbolic link, or skips the test where the host cannot.
func linkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot make a symbolic link here: %v", err)
	}
}
