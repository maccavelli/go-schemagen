package load

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/go-schemagen/internal/walkcount"
)

// The cancellation and nil-context tests of rows B4 and B18 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md.
// They set the package's checkpoint seam, so none of them is parallel.

// cancelDoc is a schema file with enough tokens to cancel inside its walk.
var cancelDoc = []byte(`{"$defs":{"A":{"type":"string"},"B":{"type":"integer"},"C":{"type":"boolean"}}}`)

// hookCheckpoints sets the checkpoint seam to record each name in order and to
// run at, when it is not nil, after recording; the seam is restored when the
// test ends.
func hookCheckpoints(t *testing.T, at func(name string, n int)) *[]string {
	t.Helper()
	var seen []string
	prev := checkpoint
	checkpoint = func(name string) {
		seen = append(seen, name)
		if at != nil {
			at(name, count(seen, name))
		}
	}
	t.Cleanup(func() { checkpoint = prev })
	return &seen
}

// count is how many times name appears in seen.
func count(seen []string, name string) int {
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

// canceled is a context canceled before the call; past is one whose deadline
// has already passed.
func canceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func past(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	t.Cleanup(cancel)
	return ctx
}

// requireStopsAt requires seen to end at the nth checkpoint called name: no
// checkpoint, and so no later unit of work, came after the cancellation.
func requireStopsAt(t *testing.T, seen []string, name string, nth int) {
	t.Helper()
	at := -1
	for i, n := 0, 0; i < len(seen); i++ {
		if seen[i] == name {
			n++
			if n == nth {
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

// chunks is a reader that returns at most size bytes a call and counts its
// calls.
type chunks struct {
	r     io.Reader
	size  int
	reads int
}

func (c *chunks) Read(p []byte) (int, error) {
	c.reads++
	return c.r.Read(p[:min(len(p), c.size)])
}

// parseCanceledBeforeDecode cancels ParseSchema after its walk, at the check
// before the decode, which a registered extension counts.
func parseCanceledBeforeDecode(t *testing.T) {
	doc := []byte(`{"$defs":{"A":{"type":"string","x-count":1}}}`)
	decoded := 0
	ext := Extensions{"x-count": func(*Definition, json.RawMessage) error { decoded++; return nil }}
	if _, err := ParseSchema(context.Background(), doc, ext); err != nil || decoded != 1 {
		t.Fatalf("control: ParseSchema error %v with %d decodes, want none and 1", err, decoded)
	}
	decoded = 0
	ctx, at := cancelAt("decode", 1)
	seen := hookCheckpoints(t, at)
	s, err := ParseSchema(ctx, doc, ext)
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Errorf("ParseSchema = %v, %v; want no schema and context.Canceled", s, err)
	}
	if decoded != 0 {
		t.Errorf("the input was decoded %d times after the cancellation before the decode", decoded)
	}
	requireStopsAt(t, *seen, "decode", 1)
}

// TestParseCancel requires ParseSchema and a Loader's Acquire and DecodeSchema
// to stop on a context canceled at entry, at a token of the walk and at a read
// of the acquisition, returning no result and an error that wraps the context's
// (row B4).
func TestParseCancel(t *testing.T) {
	t.Run("ParseSchema entry", func(t *testing.T) {
		seen := hookCheckpoints(t, nil)
		walks := walkcount.Load()
		s, err := ParseSchema(canceled(), cancelDoc, nil)
		if !errors.Is(err, context.Canceled) || s != nil {
			t.Fatalf("ParseSchema = %v, %v; want no schema and context.Canceled", s, err)
		}
		if !slices.Equal(*seen, []string{"entry"}) {
			t.Errorf("checkpoints %q, want only entry", *seen)
		}
		if got := walkcount.Load() - walks; got != 0 {
			t.Errorf("the input was walked %d times after a canceled entry", got)
		}
	})
	t.Run("ParseSchema past deadline", func(t *testing.T) {
		seen := hookCheckpoints(t, nil)
		s, err := ParseSchema(past(t), cancelDoc, nil)
		if !errors.Is(err, context.DeadlineExceeded) || s != nil {
			t.Fatalf("ParseSchema = %v, %v; want no schema and context.DeadlineExceeded", s, err)
		}
		if !slices.Equal(*seen, []string{"entry"}) {
			t.Errorf("checkpoints %q, want only entry", *seen)
		}
	})
	t.Run("ParseSchema mid-walk", func(t *testing.T) {
		ctx, at := cancelAt("token", 3)
		seen := hookCheckpoints(t, at)
		s, err := ParseSchema(ctx, cancelDoc, nil)
		if !errors.Is(err, context.Canceled) || s != nil {
			t.Fatalf("ParseSchema = %v, %v; want no schema and context.Canceled", s, err)
		}
		requireStopsAt(t, *seen, "token", 3)
	})
	t.Run("ParseSchema before the decode", parseCanceledBeforeDecode)
	t.Run("Acquire entry", func(t *testing.T) {
		seen := hookCheckpoints(t, nil)
		l := mustLoader(t, Limits{})
		r := &chunks{r: strings.NewReader(string(cancelDoc)), size: 4}
		b, err := l.Acquire(canceled(), "f.json", r)
		if !errors.Is(err, context.Canceled) || b != nil {
			t.Fatalf("Acquire = %q, %v; want no bytes and context.Canceled", b, err)
		}
		if r.reads != 0 {
			t.Errorf("the input was read %d times after a canceled entry", r.reads)
		}
		if !slices.Equal(*seen, []string{"entry"}) {
			t.Errorf("checkpoints %q, want only entry", *seen)
		}
		if _, again := l.Acquire(context.Background(), "g.json", strings.NewReader("{}")); !errors.Is(again, context.Canceled) {
			t.Errorf("a later Acquire = %v, want the Loader failed for good by the cancellation", again)
		}
	})
	t.Run("Acquire mid-read", func(t *testing.T) {
		ctx, at := cancelAt("read", 2)
		seen := hookCheckpoints(t, at)
		walks := walkcount.Load()
		l := mustLoader(t, Limits{})
		r := &chunks{r: strings.NewReader(string(cancelDoc)), size: 4}
		b, err := l.Acquire(ctx, "f.json", r)
		if !errors.Is(err, context.Canceled) || b != nil {
			t.Fatalf("Acquire = %q, %v; want no bytes and context.Canceled", b, err)
		}
		if r.reads != 1 {
			t.Errorf("the input was read %d times, want 1: the read after the cancellation went on", r.reads)
		}
		if got := walkcount.Load() - walks; got != 0 {
			t.Errorf("a canceled acquisition was walked %d times", got)
		}
		requireStopsAt(t, *seen, "read", 2)
	})
	t.Run("Acquire mid-walk", func(t *testing.T) {
		ctx, at := cancelAt("token", 3)
		seen := hookCheckpoints(t, at)
		l := mustLoader(t, Limits{})
		b, err := l.Acquire(ctx, "f.json", strings.NewReader(string(cancelDoc)))
		if !errors.Is(err, context.Canceled) || b != nil {
			t.Fatalf("Acquire = %q, %v; want no bytes and context.Canceled", b, err)
		}
		requireStopsAt(t, *seen, "token", 3)
	})
	t.Run("DecodeSchema entry and past deadline", func(t *testing.T) {
		for _, tt := range []struct {
			ctx  context.Context
			want error
		}{{canceled(), context.Canceled}, {past(t), context.DeadlineExceeded}} {
			seen := hookCheckpoints(t, nil)
			s, err := mustLoader(t, Limits{}).DecodeSchema(tt.ctx, cancelDoc, nil)
			if !errors.Is(err, tt.want) || s != nil {
				t.Errorf("DecodeSchema = %v, %v; want no schema and %v", s, err, tt.want)
			}
			if !slices.Equal(*seen, []string{"entry"}) {
				t.Errorf("checkpoints %q, want only entry", *seen)
			}
		}
	})
}

// noPanic runs f and turns a panic into a failure that names op.
func noPanic(t *testing.T, op string, f func() error) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s panicked on a nil context: %v", op, r)
		}
	}()
	return f()
}

// TestNilContext requires every operation that takes a context to refuse a nil
// one with an error naming the operation, before any work, and never to panic
// (row B18).
func TestNilContext(t *testing.T) {
	for _, tt := range []struct {
		op   string
		call func(ctx context.Context, r io.Reader) error
	}{
		{"ParseSchema", func(ctx context.Context, _ io.Reader) error { _, err := ParseSchema(ctx, cancelDoc, nil); return err }},
		{"Acquire", func(ctx context.Context, r io.Reader) error {
			_, err := mustLoader(t, Limits{}).Acquire(ctx, "f.json", r)
			return err
		}},
		{"DecodeSchema", func(ctx context.Context, _ io.Reader) error {
			_, err := mustLoader(t, Limits{}).DecodeSchema(ctx, cancelDoc, nil)
			return err
		}},
	} {
		t.Run(tt.op, func(t *testing.T) {
			seen := hookCheckpoints(t, nil)
			walks := walkcount.Load()
			r := &chunks{r: strings.NewReader(string(cancelDoc)), size: 4}
			err := noPanic(t, tt.op, func() error { return tt.call(nil, r) })
			if err == nil || !strings.Contains(err.Error(), tt.op+": nil context") {
				t.Fatalf("%s(nil) = %v, want an error naming %s and the nil context", tt.op, err, tt.op)
			}
			if len(*seen) != 0 || r.reads != 0 || walkcount.Load() != walks {
				t.Errorf("work was done before the refusal: checkpoints %q, %d reads, %d walks", *seen, r.reads, walkcount.Load()-walks)
			}
		})
	}
}
