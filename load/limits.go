package load

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// The defaults of Limits, which are also its caps: a caller may lower a limit
// and never raise it (row S43 of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, rows B1 and
// B15 of docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
const (
	// DefaultFileBytes is the most one input may hold, whitespace included.
	DefaultFileBytes int64 = 16 << 20
	// DefaultRunBytes is the most one run's inputs may hold together.
	DefaultRunBytes int64 = 64 << 20
	// DefaultMaxDepth is the deepest nesting of arrays and objects, the root
	// container being depth 1.
	DefaultMaxDepth = 128
	// DefaultMaxEnum is the most entries one enum array may hold.
	DefaultMaxEnum = 10000
	// DefaultMaxRefHops is the longest chain of local $ref hops a definition
	// may expand through; model.Build enforces it (Input.MaxRefHops).
	DefaultMaxRefHops = 64
)

// Limits bounds what a Loader reads. A zero field means its default, which is
// also its cap: a positive value below it is a lower limit, and a negative
// value, or one above it, is refused by NewLoader. Limits holds no context.
type Limits struct {
	// FileBytes is the most bytes one input may hold.
	FileBytes int64
	// RunBytes is the most bytes all of a Loader's inputs may hold together.
	RunBytes int64
	// MaxDepth is the deepest container nesting, the root container being 1.
	MaxDepth int
	// MaxEnum is the most entries one enum array may hold; instance data
	// (default, const, enum, examples, an x- key) is not searched for enum
	// keywords, and a name in properties, $defs, patternProperties or
	// dependentSchemas is no keyword.
	MaxEnum int
	// MaxRefHops is the longest chain of local $ref hops. Loader does not
	// read it: model.Input.MaxRefHops carries it to model.Build.
	MaxRefHops int
}

// The names of the limits, as LimitError.Limit gives them.
const (
	limitFileBytes = "FileBytes"
	limitRunBytes  = "RunBytes"
	limitMaxDepth  = "MaxDepth"
	limitMaxEnum   = "MaxEnum"
)

// LimitError is a refusal for exceeding a limit.
type LimitError struct {
	// Limit names the Limits field.
	Limit string
	// Cap is the limit's value.
	Cap int64
	// Source is the label the caller gave the input; it is empty where none
	// was given, as by ParseSchema and DuplicateKey.
	Source string
	// Pointer is the JSON Pointer of the value that crossed a walk limit,
	// relative to the input: "" is the root.
	Pointer string
}

// Error describes the refusal with its cap and where it was.
func (e *LimitError) Error() string {
	switch e.Limit {
	case limitFileBytes:
		return fmt.Sprintf("%s: input is larger than the FileBytes cap of %d bytes", e.input(), e.Cap)
	case limitRunBytes:
		return fmt.Sprintf("%s: input is larger than the bytes left of the RunBytes cap of %d bytes", e.input(), e.Cap)
	case limitMaxDepth:
		return fmt.Sprintf("%s#%s: nesting is deeper than the MaxDepth cap of %d", e.Source, e.Pointer, e.Cap)
	}
	return fmt.Sprintf("%s#%s: enum holds more than the MaxEnum cap of %d entries", e.Source, e.Pointer, e.Cap)
}

// input is the name a byte refusal gives the input: its label, or "input".
func (e *LimitError) input() string {
	if e.Source == "" {
		return "input"
	}
	return e.Source
}

// resolve returns l with each zero field its default, or an error naming the
// limit and its cap for a negative field or one above its cap.
func (l Limits) resolve() (Limits, error) {
	check := func(name string, v, def int64) (int64, error) {
		switch {
		case v == 0:
			return def, nil
		case v < 0 || v > def:
			return 0, fmt.Errorf("load: limit %s is %d; it must be from 1 to its cap of %d, or 0 for the cap", name, v, def)
		}
		return v, nil
	}
	var err error
	var out Limits
	if out.FileBytes, err = check(limitFileBytes, l.FileBytes, DefaultFileBytes); err != nil {
		return Limits{}, err
	}
	if out.RunBytes, err = check(limitRunBytes, l.RunBytes, DefaultRunBytes); err != nil {
		return Limits{}, err
	}
	for _, f := range []struct {
		name string
		in   int
		def  int
		out  *int
	}{
		{limitMaxDepth, l.MaxDepth, DefaultMaxDepth, &out.MaxDepth},
		{limitMaxEnum, l.MaxEnum, DefaultMaxEnum, &out.MaxEnum},
		{"MaxRefHops", l.MaxRefHops, DefaultMaxRefHops, &out.MaxRefHops},
	} {
		v, err := check(f.name, int64(f.in), int64(f.def))
		if err != nil {
			return Limits{}, err
		}
		*f.out = int(v)
	}
	return out, nil
}

// Loader is one run's load run: the limits and the bytes left of the run's
// budget. Every input of the run is read through Acquire, which charges the
// budget and walks the input once. The first failure of any kind, a read, a
// limit, the context or a decode, fails the Loader for good: each later call
// returns that error with no read and no charge. A Loader is not safe for
// concurrent use, is not global, and shares nothing with another Loader. It
// holds no context: each method takes one.
type Loader struct {
	limits  Limits
	rem     int64
	failed  bool
	failErr error
}

// NewLoader returns a Loader with limits, a zero field being its default. It
// refuses a negative limit and one above its cap, naming the limit and the
// cap, before anything is read.
func NewLoader(limits Limits) (*Loader, error) {
	l, err := limits.resolve()
	if err != nil {
		return nil, err
	}
	return &Loader{limits: l, rem: l.RunBytes}, nil
}

// fail records err as the Loader's first failure and returns it.
func (l *Loader) fail(err error) error {
	if !l.failed {
		l.failed, l.failErr = true, err
	}
	return err
}

// enter is the start of every method: a nil context is an error, a Loader that
// has failed returns its first error, and a canceled context fails the
// Loader.
func (l *Loader) enter(ctx context.Context, op string) error {
	if ctx == nil {
		return nilContext(op)
	}
	if l.failed {
		return l.failErr
	}
	if err := check(ctx, "entry"); err != nil {
		return l.fail(fmt.Errorf("load: %s: %w", op, err))
	}
	return nil
}

// nilContext is the refusal of a nil context by the operation op (row B18 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
func nilContext(op string) error { return fmt.Errorf("load: %s: nil context", op) }

// check is one point where the load checks ctx: it names the point to the
// checkpoint seam and returns ctx's error. A nil ctx is a walk with no
// context, DuplicateKey's, which nothing cancels.
func check(ctx context.Context, name string) error {
	if checkpoint != nil {
		checkpoint(name)
	}
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// checkedReader checks its context before each read of r.
type checkedReader struct {
	ctx context.Context
	r   io.Reader
}

func (c checkedReader) Read(p []byte) (int, error) {
	if err := check(c.ctx, "read"); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Acquire reads the whole of r, which is the input labeled label, and walks
// it: it returns the bytes, which it has charged to the run's budget, once the
// walk has found no repeated key, no nesting past MaxDepth and no enum array
// past MaxEnum. At most one byte more than the least of FileBytes and the
// budget left is read from r, whatever r reports of its size. JSON that does
// not parse is returned as read, for the decoder to refuse.
//
// ctx is checked on entry, before each read of r and at each token of the
// walk; a cancellation returns an error wrapping ctx's, no bytes, and fails
// the Loader. A read in progress is not interrupted.
func (l *Loader) Acquire(ctx context.Context, label string, r io.Reader) ([]byte, error) {
	if err := l.enter(ctx, "Acquire"); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(checkedReader{ctx: ctx, r: r}, min(l.limits.FileBytes, l.rem)+1))
	if err != nil {
		return nil, l.fail(fmt.Errorf("read %s: %w", label, err))
	}
	return l.admit(ctx, label, b)
}

// admit charges b, an input already read, against the limits and walks it.
func (l *Loader) admit(ctx context.Context, label string, b []byte) ([]byte, error) {
	switch n := int64(len(b)); {
	case n > l.limits.FileBytes:
		return nil, l.fail(&LimitError{Limit: limitFileBytes, Cap: l.limits.FileBytes, Source: label})
	case n > l.rem:
		return nil, l.fail(&LimitError{Limit: limitRunBytes, Cap: l.limits.RunBytes, Source: label})
	}
	l.rem -= int64(len(b))
	if err := walk(ctx, b, l.limits); err != nil {
		if le, ok := errors.AsType[*LimitError](err); ok {
			le.Source = label
		}
		return nil, l.fail(err)
	}
	return b, nil
}

// DecodeSchema decodes raw, which Acquire returned, as ParseSchema does: it
// walks nothing and charges nothing, and each call returns a Schema of its
// own. A failure fails the Loader. ctx is checked on entry; the decode itself
// is not interrupted.
func (l *Loader) DecodeSchema(ctx context.Context, raw []byte, ext Extensions) (*Schema, error) {
	if err := l.enter(ctx, "DecodeSchema"); err != nil {
		return nil, err
	}
	s, err := decodeSchema(raw, ext)
	if err != nil {
		return nil, l.fail(err)
	}
	return s, nil
}

// DuplicateKey fails on a key that one JSON object of b holds twice, naming
// where, since decoding would keep the last and drop the others silently
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G5 g), and on
// nesting past DefaultMaxDepth and an enum array past DefaultMaxEnum, naming
// the JSON Pointer. It reads the bytes it is given and caps neither their
// size nor a run's: the caller owns them. JSON that does not parse is left to
// the decoder, which reports it. It keeps its signature for any caller, and
// takes no context: nothing cancels its walk (row B14).
func DuplicateKey(b []byte) error {
	return walk(nil, b, Limits{ //nolint:staticcheck // SA1012: walk reads a nil context as none (check).
		MaxDepth: DefaultMaxDepth, MaxEnum: DefaultMaxEnum,
	})
}

// ParseSchema decodes the definitions of a schema file one by one, so an
// error names the definition it came from, and gives every x- keyword to the
// plug-in's Extension of it, refusing one ext does not register (SM16). Other
// top-level keys are ignored. It is the single-input form of a Loader: b is
// checked against the default limits and walked once, in place.
//
// ctx must not be nil: a nil one is refused before any work (row B18). It is
// checked on entry, at each token of the walk and before the decode; a
// cancellation returns no schema and an error wrapping ctx's (row B4). The
// decode in progress is not interrupted.
func ParseSchema(ctx context.Context, b []byte, ext Extensions) (*Schema, error) {
	if ctx == nil {
		return nil, nilContext("ParseSchema")
	}
	l, err := NewLoader(Limits{})
	if err != nil {
		return nil, err
	}
	if err := l.enter(ctx, "ParseSchema"); err != nil {
		return nil, err
	}
	if _, err := l.admit(ctx, "", b); err != nil {
		return nil, err
	}
	if err := check(ctx, "decode"); err != nil {
		return nil, fmt.Errorf("load: ParseSchema: %w", err)
	}
	return decodeSchema(b, ext)
}

// checkpoint is the cancellation seam of row B4 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md:
// when an in-package test that is not parallel sets it, it is called with the
// name of each point where the load checks its context, just before the check.
var checkpoint func(name string)
