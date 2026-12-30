package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-schemagen/load"
)

// The cancellation, nil-context and concurrency tests of rows B4, B18 and B19
// of docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md.
// The cancellation tests set the package's checkpoint seam, so none of them is
// parallel.

// cancelDefs are three definitions, so a cancellation can fall between two.
const cancelDefs = `{"$defs":{"A":{"type":"string"},"B":{"type":"integer"},"C":{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}}}}}`

// cancelInput is a fresh input of cancelDefs with a plug-in that counts its
// callbacks, which a callback may also use to cancel.
func cancelInput(t *testing.T, built, resolved, finished *int, onBuilt func()) Input {
	t.Helper()
	s, err := load.ParseSchema(context.Background(), []byte(cancelDefs), nil)
	if err != nil {
		t.Fatal(err)
	}
	return Input{Schema: s, Plugin: &Plugin{
		Built: func(*Model) error {
			*built++
			if onBuilt != nil {
				onBuilt()
			}
			return nil
		},
		Resolve: func(*Model, *Namer) error { *resolved++; return nil },
		Finish:  func(*Model, *Namer) error { *finished++; return nil },
	}}
}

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

// TestBuildCancel requires Build to stop on a context canceled at entry,
// between definitions, between passes, and before and after a plug-in
// callback, returning no model and an error that wraps the context's, with no
// later unit of work run (row B4).
func TestBuildCancel(t *testing.T) {
	t.Run("entry", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			ctx  func() context.Context
			want error
		}{
			{"canceled", func() context.Context { c, cancel := context.WithCancel(context.Background()); cancel(); return c }, context.Canceled},
			{"past deadline", func() context.Context {
				c, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
				t.Cleanup(cancel)
				return c
			}, context.DeadlineExceeded},
		} {
			t.Run(tt.name, func(t *testing.T) {
				var built, resolved, finished int
				seen := hookCheckpoints(t, nil)
				m, err := Build(tt.ctx(), cancelInput(t, &built, &resolved, &finished, nil))
				if !errors.Is(err, tt.want) || m != nil {
					t.Fatalf("Build = %v, %v; want no model and %v", m, err, tt.want)
				}
				if !slices.Equal(*seen, []string{"entry"}) || built+resolved+finished != 0 {
					t.Errorf("checkpoints %q and callbacks %d, %d, %d; want only entry and none", *seen, built, resolved, finished)
				}
			})
		}
	})
	t.Run("between definitions", func(t *testing.T) {
		var built, resolved, finished int
		ctx, at := cancelAt("definition", 2)
		seen := hookCheckpoints(t, at)
		m, err := Build(ctx, cancelInput(t, &built, &resolved, &finished, nil))
		if !errors.Is(err, context.Canceled) || m != nil {
			t.Fatalf("Build = %v, %v; want no model and context.Canceled", m, err)
		}
		if built != 0 {
			t.Errorf("Built ran %d times after the cancellation", built)
		}
		requireStopsAt(t, *seen, "definition", 2)
	})
	t.Run("before a callback", func(t *testing.T) {
		var built, resolved, finished int
		ctx, at := cancelAt("callback", 1)
		seen := hookCheckpoints(t, at)
		m, err := Build(ctx, cancelInput(t, &built, &resolved, &finished, nil))
		if !errors.Is(err, context.Canceled) || m != nil {
			t.Fatalf("Build = %v, %v; want no model and context.Canceled", m, err)
		}
		if built != 0 {
			t.Errorf("Built ran %d times after the cancellation before it", built)
		}
		requireStopsAt(t, *seen, "callback", 1)
	})
	t.Run("after a callback", func(t *testing.T) {
		var built, resolved, finished int
		ctx, cancel := context.WithCancel(context.Background())
		seen := hookCheckpoints(t, nil)
		m, err := Build(ctx, cancelInput(t, &built, &resolved, &finished, cancel))
		if !errors.Is(err, context.Canceled) || m != nil {
			t.Fatalf("Build = %v, %v; want no model and context.Canceled", m, err)
		}
		if built != 1 || resolved != 0 || finished != 0 {
			t.Errorf("callbacks Built %d, Resolve %d, Finish %d; want 1, 0, 0", built, resolved, finished)
		}
		requireStopsAt(t, *seen, "callback", 2)
	})
	t.Run("between passes", func(t *testing.T) {
		var built, resolved, finished int
		ctx, at := cancelAt("pass", 2)
		seen := hookCheckpoints(t, at)
		m, err := Build(ctx, cancelInput(t, &built, &resolved, &finished, nil))
		if !errors.Is(err, context.Canceled) || m != nil {
			t.Fatalf("Build = %v, %v; want no model and context.Canceled", m, err)
		}
		if resolved != 0 || finished != 0 {
			t.Errorf("Resolve ran %d and Finish %d times after the cancellation", resolved, finished)
		}
		requireStopsAt(t, *seen, "pass", 2)
	})
	t.Run("control: every checkpoint, nothing canceled", func(t *testing.T) {
		var built, resolved, finished int
		seen := hookCheckpoints(t, nil)
		if _, err := Build(context.Background(), cancelInput(t, &built, &resolved, &finished, nil)); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"entry", "definition", "callback", "pass"} {
			if countOf(*seen, name) == 0 {
				t.Errorf("checkpoint %s never reached; seen %q", name, *seen)
			}
		}
		if n := countOf(*seen, "definition"); n != 3 {
			t.Errorf("%d definition checkpoints, want one per definition, 3", n)
		}
		if n := countOf(*seen, "callback"); n != 6 {
			t.Errorf("%d callback checkpoints, want one before and one after each of 3 callbacks, 6", n)
		}
	})
}

// TestNilContext requires Build to refuse a nil context with an error naming
// it, before any work, and never to panic (row B18).
func TestNilContext(t *testing.T) {
	var built, resolved, finished int
	seen := hookCheckpoints(t, nil)
	in := cancelInput(t, &built, &resolved, &finished, nil)
	var m *Model
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("Build panicked on a nil context: %v", r)
			}
		}()
		m, err = Build(nil, in) //nolint:staticcheck // SA1012: the nil context is the case.
		return err
	}()
	if err == nil || m != nil || !strings.Contains(err.Error(), "Build: nil context") {
		t.Fatalf("Build(nil) = %v, %v; want no model and an error naming Build and the nil context", m, err)
	}
	if len(*seen) != 0 || built+resolved+finished != 0 {
		t.Errorf("work was done before the refusal: checkpoints %q, callbacks %d", *seen, built+resolved+finished)
	}
}

// TestBuildConcurrent requires Build calls on distinct inputs to run at once
// with the results one at a time gives; under -race it shows they share no
// unguarded state (row B19).
func TestBuildConcurrent(t *testing.T) {
	t.Parallel()
	const n = 8
	names := func(m *Model) string {
		var out []string
		for _, ty := range m.Types {
			out = append(out, fmt.Sprintf("%s:%d", ty.Name, ty.Kind))
		}
		return strings.Join(out, ",")
	}
	input := func() Input {
		s, err := load.ParseSchema(context.Background(), []byte(cancelDefs), nil)
		if err != nil {
			t.Fatal(err)
		}
		return Input{Schema: s}
	}
	want, err := Build(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	ins := make([]Input, n)
	for i := range ins {
		ins[i] = input()
	}
	start := make(chan struct{})
	results := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			m, err := Build(context.Background(), ins[i])
			if err != nil {
				errs[i] = err
				return
			}
			results[i] = names(m)
		})
	}
	close(start)
	wg.Wait()
	for i := range n {
		if errs[i] != nil {
			t.Errorf("Build %d: %v", i, errs[i])
		} else if results[i] != names(want) {
			t.Errorf("Build %d gave %s, want %s", i, results[i], names(want))
		}
	}
}
