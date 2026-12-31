package output

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"io"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-schemagen/emit"
)

// The cancellation and nil-context tests of rows B4, B5, B6 and B18 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md,
// and the cleanup after a failed MkdirAll (its PLAN, EH4 step 9). They set the
// package's seams, so none of them is parallel.

// hookCheckpoints sets the checkpoint seam to record each name in order and to
// run at, when it is not nil, with the name and how many times it has been
// seen; the seam is restored when the test ends.
func hookCheckpoints(t *testing.T, at func(name string, n int)) *[]string {
	t.Helper()
	var seen []string
	prev := checkpoint
	checkpoint = func(name string) {
		seen = append(seen, name)
		if at != nil {
			at(name, countOf(seen, name))
		}
	}
	t.Cleanup(func() { checkpoint = prev })
	return &seen
}

func countOf(seen []string, name string) int {
	n := 0
	for _, s := range seen {
		if s == name {
			n++
		}
	}
	return n
}

// cancelAt returns a context and a seam action that cancels it at the nth
// checkpoint called name.
func cancelAt(name string, nth int) (context.Context, func(string, int)) {
	ctx, cancel := context.WithCancel(context.Background())
	return ctx, func(got string, n int) {
		if got == name && n == nth {
			cancel()
		}
	}
}

func canceledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func pastCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	t.Cleanup(cancel)
	return ctx
}

// requireStopsAt requires seen to end at the nth checkpoint called name.
func requireStopsAt(t *testing.T, seen []string, name string, nth int) {
	t.Helper()
	at := -1
	for i, n := 0, 0; i < len(seen); i++ {
		if seen[i] == name {
			if n++; n == nth {
				at = i
				break
			}
		}
	}
	if at < 0 {
		t.Fatalf("checkpoint %s number %d was never reached; seen %q", name, nth, seen)
	}
	if rest := seen[at+1:]; len(rest) > 0 {
		t.Errorf("work went on after the cancellation at %s %d: later checkpoints %q", name, nth, rest)
	}
}

// crossFixture is a package whose only_linux.go makes Check cross-compile on
// every host, so the toolchain is on the path a case cancels.
func crossFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"hand.go": stub, "only_linux.go": onlyLinux})
	return dir
}

// probeFixture is a package with a hand-written file, an in-package test, an
// external test and a package under it, each importing a probe of its own, and
// no file that differs by platform.
func probeFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"hand.go":       "package widgets\n\nimport _ \"" + probeBuilt + "\"\n\ntype HandError struct{}\n",
		"hand_test.go":  "package widgets\n\nimport _ \"" + probeTested + "\"\n",
		"x_test.go":     "package widgets_test\n\nimport _ \"" + probeXTest + "\"\n",
		"inner/hand.go": "package inner\n\nimport _ \"" + probeUnder + "\"\n",
	})
	return dir
}

// importerFunc is a types.Importer made of a function.
type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// The probes the four type-checks of probeFixture import, one each. They are
// standard-library paths, so the router of a shared pass sends them to the
// shared generation, where recordImports sees them (row B12).
const (
	probeBuilt  = "bufio"
	probeTested = "bytes"
	probeXTest  = "hash/crc32"
	probeUnder  = "text/tabwriter"
)

// recordImports puts in place of the shared generation one whose importer
// records each path it is asked for and answers it with an empty package; the
// shared one is restored when the test ends.
func recordImports(t *testing.T) *[]string {
	t.Helper()
	var got []string
	fset := token.NewFileSet()
	fake := &lockedImporter{fset: fset, imp: importerFunc(func(p string) (*types.Package, error) {
		got = append(got, p)
		pkg := types.NewPackage(p, path.Base(p))
		pkg.MarkComplete()
		return pkg, nil
	})}
	prev := sharedGeneration.Load()
	sharedGeneration.Store(&importGeneration{fset: fset, imp: fake})
	t.Cleanup(func() { sharedGeneration.Store(prev) })
	return &got
}

// TestCheckCancel requires Check to stop on a context canceled at entry, before
// the host check and before the compiler phase, returning an error that wraps
// the context's, with the toolchain never launched (row B4).
func TestCheckCancel(t *testing.T) {
	for _, tt := range []struct {
		name string
		ctx  func(*testing.T) context.Context
		want error
	}{
		{"entry canceled", func(*testing.T) context.Context { return canceledCtx() }, context.Canceled},
		{"entry past deadline", pastCtx, context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := crossFixture(t)
			before := snapshot(t, dir)
			seen := hookCheckpoints(t, nil)
			rec := newRecordingGo(t)
			err := checkWith(tt.ctx(t), rec.bin, dir, "widgets", uses, testLayout)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Check error = %v, want %v", err, tt.want)
			}
			if !slices.Equal(*seen, []string{"entry"}) {
				t.Errorf("checkpoints %q, want only entry", *seen)
			}
			if calls := rec.calls(t); len(calls) != 0 {
				t.Errorf("the toolchain was launched after a canceled entry: %q", calls)
			}
			requireSame(t, before, snapshot(t, dir))
		})
	}
	for _, phase := range []string{"host", "compile"} {
		t.Run("before the "+phase+" phase", func(t *testing.T) {
			dir := crossFixture(t)
			ctx, at := cancelAt(phase, 1)
			seen := hookCheckpoints(t, at)
			rec := newRecordingGo(t)
			err := checkWith(ctx, rec.bin, dir, "widgets", uses, testLayout)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Check error = %v, want context.Canceled", err)
			}
			if calls := rec.calls(t); len(calls) != 0 {
				t.Errorf("the toolchain was launched after the cancellation: %q", calls)
			}
			requireStopsAt(t, *seen, phase, 1)
		})
	}
	// The four type-checks, in order: the package as built, as tested, its
	// external tests and the package under it. Each imports a probe of its own,
	// so the imports made show which of them ran; ends[n] is how many the first
	// n of them make.
	imports := []string{probeBuilt, probeBuilt, probeTested, probeXTest, probeUnder}
	ends := []int{0, 1, 3, 4, 5}
	t.Run("control: every package is type-checked", func(t *testing.T) {
		dir := probeFixture(t)
		got := recordImports(t)
		seen := hookCheckpoints(t, nil)
		rec := newRecordingGo(t)
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", uses, testLayout); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(*got, imports) || countOf(*seen, "package") != len(ends)-1 {
			t.Errorf("imports %q and checkpoints %q; want %q and %d package checks", *got, *seen, imports, len(ends)-1)
		}
	})
	for nth := 1; nth < len(ends); nth++ {
		t.Run(fmt.Sprintf("before package %d", nth), func(t *testing.T) {
			dir := probeFixture(t)
			got := recordImports(t)
			ctx, at := cancelAt("package", nth)
			seen := hookCheckpoints(t, at)
			rec := newRecordingGo(t)
			err := checkWith(ctx, rec.bin, dir, "widgets", uses, testLayout)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Check error = %v, want context.Canceled", err)
			}
			if want := imports[:ends[nth-1]]; !slices.Equal(*got, want) {
				t.Errorf("type-checked after the cancellation at package %d: imports %q, want %q", nth, *got, want)
			}
			requireStopsAt(t, *seen, "package", nth)
		})
	}
	t.Run("control: nothing canceled launches the toolchain", func(t *testing.T) {
		dir := crossFixture(t)
		seen := hookCheckpoints(t, nil)
		rec := newRecordingGo(t)
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", uses, testLayout); err != nil {
			t.Fatal(err)
		}
		if len(rec.calls(t)) == 0 {
			t.Fatal("the stub go was never called: the compile phase is not on this path")
		}
		for _, name := range []string{"entry", "host", "package", "compile"} {
			if countOf(*seen, name) == 0 {
				t.Errorf("checkpoint %s never reached; seen %q", name, *seen)
			}
		}
	})
}

// TestCheckCancelReapsGo pins how the go command is bound to Check's context
// (row B5). Its configuration case decides plant EH4-06 at once, with no timer,
// and its builder case that compileFor runs that command. The behavioral case,
// a helper holding the output pipe, is decided by event order with no timer
// (owner, 2026-12-30): without the two pins it could hang until go test's own
// -timeout, so it runs only after both passed.
func TestCheckCancelReapsGo(t *testing.T) {
	configured := t.Run("wait-delay-configured", func(t *testing.T) {
		prev := waitDelay
		waitDelay = 1234 * time.Millisecond
		t.Cleanup(func() { waitDelay = prev })
		cmd := newCrossCompileCommand(t.Context(), "go", "overlay.json", "bin"+string(filepath.Separator), []string{".", "./inner"})
		if cmd.WaitDelay != waitDelay {
			t.Fatalf("cmd.WaitDelay is %v, want %v", cmd.WaitDelay, waitDelay)
		}
		if cmd.Cancel == nil {
			t.Fatal("cmd.Cancel is nil: the command is not bound to the context, so a cancellation leaves it running")
		}
		want := []string{"test", "-c", "-o", "bin" + string(filepath.Separator), "-overlay", "overlay.json", ".", "./inner"}
		if !slices.Equal(cmd.Args[1:], want) {
			t.Errorf("command arguments %q, want %q", cmd.Args[1:], want)
		}
	})
	used := t.Run("compileFor-uses-builder", func(t *testing.T) {
		dir := crossFixture(t)
		rec := newRecordingGo(t)
		built := recordCommands(t, nil)
		if err := checkWith(context.Background(), rec.bin, dir, "widgets", uses, testLayout); err != nil {
			t.Fatal(err)
		}
		runs := len(rec.calls(t))
		if runs == 0 || len(*built) != runs {
			t.Fatalf("newCrossCompileCommand built %d commands for %d runs of go: compileFor builds its own", len(*built), runs)
		}
		for _, cmd := range *built {
			if cmd.ProcessState == nil {
				t.Error("a command of newCrossCompileCommand was never run: compileFor ran another")
			}
		}
	})
	t.Run("canceled-before-start", func(t *testing.T) {
		dir := crossFixture(t)
		rec := newRecordingGo(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		built := recordCommands(t, cancel)
		err := checkWith(ctx, rec.bin, dir, "widgets", uses, testLayout)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Check error = %v, want context.Canceled", err)
		}
		if len(*built) != 1 || (*built)[0].Process != nil || len(rec.calls(t)) != 0 {
			t.Errorf("%d commands built and go calls %q, want one command that never started", len(*built), rec.calls(t))
		}
	})
	if !configured || !used {
		t.Fatal("helper-pipe-closed-on-cancel not run: without the WaitDelay and builder pins it could hang")
	}
	t.Run("helper-pipe-closed-on-cancel", cancelWithHeldPipe)
}

// recordCommands sets the commandBuilt seam to keep each command and then run
// then, when it is not nil; the seam is restored when the test ends.
func recordCommands(t *testing.T, then func()) *[]*exec.Cmd {
	t.Helper()
	var built []*exec.Cmd
	prev := commandBuilt
	commandBuilt = func(cmd *exec.Cmd) {
		built = append(built, cmd)
		if then != nil {
			then()
		}
	}
	t.Cleanup(func() { commandBuilt = prev })
	return &built
}

// acceptHelper returns the first connection on l whose first line is token, a
// space and a process ID, with its reader and that ID. Any local process can
// connect to l, so every other connection is closed and ignored, and each is
// read on its own, so one that says nothing holds up no other. It fails when l
// is closed first, and when the token comes with an unreadable ID.
func acceptHelper(l net.Listener, token string) (net.Conn, *bufio.Reader, int, error) {
	type hello struct {
		conn  net.Conn
		reply *bufio.Reader
		pid   int
		err   error
	}
	var mu sync.Mutex
	unread, over := map[net.Conn]bool{}, false
	found, failed := make(chan hello, 1), make(chan error, 1)
	// end closes every connection still unread; mu is held.
	end := func() {
		over = true
		for c := range unread {
			_ = c.Close()
		}
	}
	greet := func(c net.Conn) {
		reply := bufio.NewReader(c)
		line, rerr := reply.ReadSlice('\n') // bounded by the reader's buffer.
		got, id, ok := strings.Cut(strings.TrimSpace(string(line)), " ")
		mu.Lock()
		defer mu.Unlock()
		if over {
			return
		}
		delete(unread, c)
		if rerr != nil || !ok || got != token {
			_ = c.Close()
			return
		}
		end()
		pid, err := strconv.Atoi(id)
		if err != nil || pid <= 0 {
			err = fmt.Errorf("the helper's process ID is unreadable: %q", id)
		}
		found <- hello{c, reply, pid, err}
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				failed <- err
				return
			}
			mu.Lock()
			if over {
				_ = c.Close()
			} else {
				unread[c] = true
				go greet(c)
			}
			mu.Unlock()
		}
	}()
	select {
	case h := <-found:
		return h.conn, h.reply, h.pid, h.err
	case err := <-failed:
		mu.Lock()
		defer mu.Unlock()
		end()
		select {
		case h := <-found:
			return h.conn, h.reply, h.pid, h.err
		default:
			return nil, nil, 0, err
		}
	}
}

// TestAcceptHelperIgnoresStrangers requires a connection that does not present
// the token to be closed and ignored, and one that says nothing to hold up no
// other. Every wait is for an event: no timer decides.
func TestAcceptHelperIgnoresStrangers(t *testing.T) {
	for _, tt := range []struct{ name, says string }{
		{"a process ID alone", "4242\n"},
		{"another token", "not-the-token 4242\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			dial := func(says string) net.Conn {
				c, err := net.Dial("tcp", listener.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = c.Close() })
				if _, err := io.WriteString(c, says); err != nil {
					t.Fatal(err)
				}
				return c
			}
			type result struct {
				conn net.Conn
				pid  int
				err  error
			}
			accepted := make(chan result, 1)
			go func() {
				conn, _, pid, err := acceptHelper(listener, "the-token")
				accepted <- result{conn, pid, err}
			}()
			t.Cleanup(func() { _ = listener.Close() })

			dial("") // says nothing.
			stranger := dial(tt.says)
			closed := make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, stranger)
				close(closed)
			}()
			select {
			case <-closed:
			case r := <-accepted:
				if r.conn != nil {
					_ = r.conn.Close()
				}
				t.Fatalf("a connection without the token was accepted, with process ID %d, %v", r.pid, r.err)
			}
			dial("the-token 77\n")
			r := <-accepted
			if r.conn != nil {
				defer r.conn.Close()
			}
			if r.err != nil || r.pid != 77 {
				t.Errorf("accepted process ID %d, %v; want the token's 77", r.pid, r.err)
			}
		})
	}
}

// cancelWithHeldPipe cancels Check while a helper of the stub go, which
// outlives it, holds the pipe Check reads the go command's output from. The
// helper connects to the test once it runs and lives until the release file is
// written, which happens only in cleanup, so a Check that returns did so while
// the pipe was held. Every wait is for an event: no timer decides.
func cancelWithHeldPipe(t *testing.T) {
	prev := waitDelay
	waitDelay = 50 * time.Millisecond
	t.Cleanup(func() { waitDelay = prev })

	// Every directory and the stub are made before the temporary directory
	// moves to scratch, which is then compileFor's alone.
	dir, scratch := crossFixture(t), t.TempDir()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(t.TempDir(), "release")
	token := rand.Text()
	bin := newStubGo(t, "helper\n\n"+release+"\n"+listener.Addr().String()+"\n"+token+"\n")
	built := recordCommands(t, nil)
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, scratch)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var checkErr error
	var conn net.Conn
	helper := 0
	t.Cleanup(func() {
		cancel()
		if err := os.WriteFile(release, nil, 0o600); err != nil {
			t.Error(err)
		}
		if helper > 0 {
			if p, err := os.FindProcess(helper); err == nil {
				_ = p.Kill() // it may already have left on the release file.
			}
		}
		_ = listener.Close() // closed already when Check returned.
		if conn != nil {
			_, _ = io.Copy(io.Discard, conn) // ends when the helper is gone.
			_ = conn.Close()
		}
		<-done
	})
	go func() {
		checkErr = checkWith(ctx, bin, dir, "widgets", uses, testLayout)
		close(done)
		_ = listener.Close() // ends an Accept no helper will reach.
	}()

	var reply *bufio.Reader
	var pid int
	conn, reply, pid, err = acceptHelper(listener, token)
	if conn == nil {
		<-done
		t.Fatalf("Check returned before the helper started: %v (accept: %v)", checkErr, err)
	}
	if err != nil {
		t.Fatal(err)
	}
	helper = pid
	select {
	case <-done:
		t.Fatalf("Check returned before the cancellation: %v", checkErr)
	default:
	}
	cancel()
	<-done

	if _, err := io.WriteString(conn, "alive?\n"); err != nil {
		t.Fatalf("the helper was gone when Check returned: %v", err)
	}
	if line, err := reply.ReadString('\n'); err != nil || line != "alive\n" {
		t.Fatalf("the helper was gone when Check returned: %q, %v", line, err)
	}
	if !errors.Is(checkErr, context.Canceled) {
		t.Errorf("Check error = %v, want context.Canceled", checkErr)
	}
	if len(*built) != 1 || (*built)[0].ProcessState == nil {
		t.Errorf("the go command was not waited for: %d commands built", len(*built))
	}
	left, err := os.ReadDir(scratch)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("Check left its scratch directory behind: %v", left)
	}
}

// cancelWriteFixture is an output directory with the five files at v1 and two
// stale generated files, and the v2 files Write is asked to write.
func cancelWriteFixture(t *testing.T) (string, []emit.File, []emit.File) {
	t.Helper()
	dir := t.TempDir()
	old := generated("v1")
	writeAll(t, dir, old)
	for _, name := range []string{"old_gen.go", "zold_gen.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(header+"package widgets\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, old, generated("v2")
}

// exists reports whether name is in dir.
func exists(t *testing.T, dir, name string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// TestWriteCancel requires Write to stop on a context canceled at entry, before
// any file system operation, and before or between stages, replacing and
// deleting nothing and leaving no temporary file (rows B4 and B6).
func TestWriteCancel(t *testing.T) {
	for _, tt := range []struct {
		name string
		ctx  func(*testing.T) context.Context
		want error
	}{
		{"entry canceled", func(*testing.T) context.Context { return canceledCtx() }, context.Canceled},
		{"entry past deadline", pastCtx, context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, _, files := cancelWriteFixture(t)
			before := snapshot(t, dir)
			seen := hookCheckpoints(t, nil)
			removed, err := Write(tt.ctx(t), dir, files, testLayout)
			if !errors.Is(err, tt.want) || removed != nil {
				t.Fatalf("Write = %q, %v; want nothing removed and %v", removed, err, tt.want)
			}
			if !slices.Equal(*seen, []string{"entry"}) {
				t.Errorf("checkpoints %q, want only entry, before any file system operation", *seen)
			}
			requireSame(t, before, snapshot(t, dir))
		})
	}
	for _, nth := range []int{1, 3} {
		t.Run(fmt.Sprintf("before stage %d", nth), func(t *testing.T) {
			dir, _, files := cancelWriteFixture(t)
			before := snapshot(t, dir)
			ctx, at := cancelAt("stage", nth)
			seen := hookCheckpoints(t, at)
			rooted := newFakeRoot(t, dir)
			removed, err := writeRoot(ctx, rooted, files, testLayout)
			if !errors.Is(err, context.Canceled) || removed != nil {
				t.Fatalf("writeRoot = %q, %v; want nothing removed and context.Canceled", removed, err)
			}
			if got := len(rooted.ops("OpenFile")); got != nth-1 {
				t.Errorf("%d files were staged, want %d", got, nth-1)
			}
			if got := len(rooted.ops("Remove")); got != nth-1 {
				t.Errorf("%d temporary files were removed, want the %d staged: %q", got, nth-1, rooted.ops("Remove"))
			}
			if got := rooted.ops("Rename"); len(got) != 0 {
				t.Errorf("files were replaced after the cancellation: %q", got)
			}
			requireStopsAt(t, *seen, "stage", nth)
			requireSame(t, before, snapshot(t, dir))
		})
	}
}

// requireNames requires err's text to hold each of wants.
func requireNames(t *testing.T, err error, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not name %q", err, w)
		}
	}
}

// requireStale requires the two stale files of cancelWriteFixture to be
// present or gone as stated.
func requireStale(t *testing.T, dir string, old, zold bool) {
	t.Helper()
	if got := exists(t, dir, "old_gen.go"); got != old {
		t.Errorf("old_gen.go present %v, want %v", got, old)
	}
	if got := exists(t, dir, "zold_gen.go"); got != zold {
		t.Errorf("zold_gen.go present %v, want %v", got, zold)
	}
}

// cancelAfter is a fakeRoot over dir whose context is canceled once op on name
// succeeds; an empty name matches every name.
func cancelAfter(t *testing.T, dir, op, name string) (context.Context, *fakeRoot) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	rooted := newFakeRoot(t, dir)
	rooted.after = func(gotOp, gotName string) {
		if gotOp == op && (name == "" || gotName == name) {
			cancel()
		}
	}
	return ctx, rooted
}

// TestWriteCancelPublication requires a cancellation during publication to
// stop it where it was: before the first rename nothing is replaced; after a
// rename or a stale removal the in-flight step stands, no later one is made,
// the temporary files are removed, and the error wraps the context's with the
// files replaced, pending and not yet removed; once the last step is done, the
// completed publication wins (row B6).
func TestWriteCancelPublication(t *testing.T) {
	t.Run("before the first rename", func(t *testing.T) {
		dir, old, files := cancelWriteFixture(t)
		ctx, at := cancelAt("rename", 1)
		hookCheckpoints(t, at)
		rooted := newFakeRoot(t, dir)
		removed, err := writeRoot(ctx, rooted, files, testLayout)
		if !errors.Is(err, context.Canceled) || len(removed) != 0 {
			t.Fatalf("writeRoot = %q, %v; want nothing removed and context.Canceled", removed, err)
		}
		if got := rooted.ops("Rename"); len(got) != 0 {
			t.Errorf("files were replaced after the cancellation: %q", got)
		}
		requireContents(t, dir, old)
		requireNoTemporaryFiles(t, dir)
		requireStale(t, dir, true, true)
		requireNames(t, err, "replaced: none", "pending: constants_gen.go, types_gen.go, alpha_gen.go, beta_gen.go, helpers_gen.go",
			"not yet removed: old_gen.go, zold_gen.go")
	})
	t.Run("after the first rename", func(t *testing.T) {
		dir, old, files := cancelWriteFixture(t)
		ctx, rooted := cancelAfter(t, dir, "Rename", "")
		removed, err := writeRoot(ctx, rooted, files, testLayout)
		if !errors.Is(err, context.Canceled) || len(removed) != 0 {
			t.Fatalf("writeRoot = %q, %v; want nothing removed and context.Canceled", removed, err)
		}
		if got := rooted.ops("Rename"); len(got) != 1 {
			t.Errorf("%d renames, want the 1 in flight when the cancellation came: %q", len(got), got)
		}
		requireContents(t, dir, files[:1])
		requireContents(t, dir, old[1:])
		requireNoTemporaryFiles(t, dir)
		requireStale(t, dir, true, true)
		requireNames(t, err, "replaced: constants_gen.go;", "pending: types_gen.go, alpha_gen.go, beta_gen.go, helpers_gen.go;",
			"not yet removed: old_gen.go, zold_gen.go")
	})
	t.Run("after the first stale removal", func(t *testing.T) {
		dir, _, files := cancelWriteFixture(t)
		ctx, rooted := cancelAfter(t, dir, "Remove", "old_gen.go")
		removed, err := writeRoot(ctx, rooted, files, testLayout)
		if !errors.Is(err, context.Canceled) || !slices.Equal(removed, []string{"old_gen.go"}) {
			t.Fatalf("writeRoot = %q, %v; want old_gen.go removed and context.Canceled", removed, err)
		}
		requireContents(t, dir, files)
		requireNoTemporaryFiles(t, dir)
		requireStale(t, dir, false, true)
		requireNames(t, err, "pending: none;", "not yet removed: zold_gen.go")
	})
	t.Run("after the last step", func(t *testing.T) {
		dir, _, files := cancelWriteFixture(t)
		ctx, rooted := cancelAfter(t, dir, "Remove", "zold_gen.go")
		removed, err := writeRoot(ctx, rooted, files, testLayout)
		if err != nil || !slices.Equal(removed, []string{"old_gen.go", "zold_gen.go"}) {
			t.Fatalf("writeRoot = %q, %v; want both stale files removed and no error: the publication was complete", removed, err)
		}
		requireContents(t, dir, files)
	})
}

// TestWriteMkdirAllFailureRemovesTemps requires a directory Write cannot make
// to leave no temporary file: those staged before it are removed and nothing
// is replaced (the PLAN's EH4 step 9).
func TestWriteMkdirAllFailureRemovesTemps(t *testing.T) {
	dir := t.TempDir()
	old := []emit.File{{Name: "types_gen.go", Src: []byte("package widgets\n// v1\n")}}
	writeAll(t, dir, old)
	files := []emit.File{
		{Name: "types_gen.go", Src: []byte("package widgets\n// v2\n")},
		{Dir: "inner", Name: "sub_gen.go", Src: []byte("package inner\n")},
	}
	rooted := newFakeRoot(t, dir)
	rooted.fail = func(op, name string) error {
		if op == "MkdirAll" && name == "inner" {
			return errors.New("planted mkdir failure")
		}
		return nil
	}
	_, err := writeRoot(context.Background(), rooted, files, testLayout)
	if err == nil || !strings.Contains(err.Error(), "stage inner/sub_gen.go") || !strings.Contains(err.Error(), "planted mkdir failure") {
		t.Fatalf("writeRoot error = %v, want staging inner/sub_gen.go to fail on its directory", err)
	}
	staged := rooted.ops("OpenFile")
	if len(staged) != 1 {
		t.Fatalf("%d files were staged, want types_gen.go's: %q", len(staged), staged)
	}
	if got := rooted.ops("Remove"); len(got) != 1 || !strings.HasPrefix(staged[0], got[0]+" ") {
		t.Errorf("removed %q, want the one staged temporary file of %q", got, staged)
	}
	if got := rooted.ops("Rename"); len(got) != 0 {
		t.Errorf("files were replaced: %q", got)
	}
	requireContents(t, dir, old)
	requireNoTemporaryFiles(t, dir)
}

// TestNilContext requires Check and Write to refuse a nil context with an error
// naming the operation, before any work, and never to panic (row B18).
func TestNilContext(t *testing.T) {
	try := func(op string, f func() error) error {
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("%s panicked on a nil context: %v", op, r)
				}
			}()
			err = f()
		}()
		return err
	}
	t.Run("Check", func(t *testing.T) {
		dir := crossFixture(t)
		before := snapshot(t, dir)
		seen := hookCheckpoints(t, nil)
		rec := newRecordingGo(t)
		err := try("Check", func() error { return checkWith(nil, rec.bin, dir, "widgets", uses, testLayout) }) //nolint:staticcheck // SA1012: the nil context is the case.
		if err == nil || !strings.Contains(err.Error(), "Check: nil context") {
			t.Fatalf("Check(nil) = %v, want an error naming Check and the nil context", err)
		}
		if len(*seen) != 0 || len(rec.calls(t)) != 0 {
			t.Errorf("work was done before the refusal: checkpoints %q, toolchain calls %q", *seen, rec.calls(t))
		}
		requireSame(t, before, snapshot(t, dir))
	})
	t.Run("Write", func(t *testing.T) {
		dir, _, files := cancelWriteFixture(t)
		before := snapshot(t, dir)
		seen := hookCheckpoints(t, nil)
		err := try("Write", func() error { _, err := Write(nil, dir, files, testLayout); return err }) //nolint:staticcheck // SA1012: the nil context is the case.
		if err == nil || !strings.Contains(err.Error(), "Write: nil context") {
			t.Fatalf("Write(nil) = %v, want an error naming Write and the nil context", err)
		}
		if len(*seen) != 0 {
			t.Errorf("work was done before the refusal: checkpoints %q", *seen)
		}
		requireSame(t, before, snapshot(t, dir))
	})
}
