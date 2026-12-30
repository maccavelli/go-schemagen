package load

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/walkcount"
)

// enumDoc is a schema file whose definition holds an enum of n strings.
func enumDoc(n int) string {
	return `{"$defs":{"E":{"type":"string","enum":` + enumList(n) + `}}}`
}

// enumList is a JSON array of n short strings.
func enumList(n int) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i := range n {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`"v"`)
	}
	sb.WriteByte(']')
	return sb.String()
}

// nested is a JSON value of n arrays inside one another around a number.
func nested(n int) string { return strings.Repeat("[", n) + "1" + strings.Repeat("]", n) }

// limitErr returns err as a *LimitError, failing the test when it is not one.
func limitErr(t *testing.T, err error) *LimitError {
	t.Helper()
	var le *LimitError
	if !errors.As(err, &le) {
		t.Fatalf("error %v is no *LimitError", err)
	}
	return le
}

// newLoader returns a Loader with limits, failing the test on an error.
func mustLoader(t *testing.T, limits Limits) *Loader {
	t.Helper()
	l, err := NewLoader(limits)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// TestCaps requires each cap to hold at its value and refuse one past it, a
// lower override to bind, an invalid or higher one to fail before any read,
// and enum entries to be counted per enum keyword, never in instance data
// (rows B1 and B15).
func TestCaps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("zero is the default", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{})
		want := Limits{DefaultFileBytes, DefaultRunBytes, DefaultMaxDepth, DefaultMaxEnum, DefaultMaxRefHops}
		if l.limits != want || l.rem != DefaultRunBytes {
			t.Errorf("limits %+v, rem %d; want %+v, %d", l.limits, l.rem, want, DefaultRunBytes)
		}
	})
	t.Run("invalid and higher overrides fail before a read", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			name string
			in   Limits
		}{
			{"FileBytes", Limits{FileBytes: DefaultFileBytes + 1}},
			{"RunBytes", Limits{RunBytes: DefaultRunBytes + 1}},
			{"MaxDepth", Limits{MaxDepth: DefaultMaxDepth + 1}},
			{"MaxEnum", Limits{MaxEnum: DefaultMaxEnum + 1}},
			{"MaxRefHops", Limits{MaxRefHops: DefaultMaxRefHops + 1}},
			{"FileBytes", Limits{FileBytes: -1}},
			{"MaxDepth", Limits{MaxDepth: -1}},
		} {
			l, err := NewLoader(tt.in)
			if err == nil || l != nil || !strings.Contains(err.Error(), tt.name) || !strings.Contains(err.Error(), "cap of") {
				t.Errorf("NewLoader(%+v) = %v, %v; want an error naming %s and its cap", tt.in, l, err, tt.name)
			}
		}
	})
	t.Run("enum at and past the cap", func(t *testing.T) {
		t.Parallel()
		if _, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(enumDoc(DefaultMaxEnum))); err != nil {
			t.Errorf("10,000 entries: %v", err)
		}
		_, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(enumDoc(DefaultMaxEnum+1)))
		if le := limitErr(t, err); le.Limit != "MaxEnum" || le.Cap != DefaultMaxEnum || le.Pointer != "/$defs/E/enum" {
			t.Errorf("10,001 entries: %+v, want MaxEnum at /$defs/E/enum", le)
		}
		if !strings.Contains(err.Error(), "10000") || !strings.Contains(err.Error(), "#/$defs/E/enum") {
			t.Errorf("message %q names no cap or pointer", err)
		}
	})
	t.Run("lower override binds", func(t *testing.T) {
		t.Parallel()
		if _, err := mustLoader(t, Limits{MaxEnum: 5}).Acquire(ctx, "f", strings.NewReader(enumDoc(5))); err != nil {
			t.Errorf("5 entries under a cap of 5: %v", err)
		}
		_, err := mustLoader(t, Limits{MaxEnum: 5}).Acquire(ctx, "f", strings.NewReader(enumDoc(6)))
		if le := limitErr(t, err); le.Cap != 5 {
			t.Errorf("6 entries: %+v, want the cap 5", le)
		}
	})
	t.Run("enums are counted one by one", func(t *testing.T) {
		t.Parallel()
		doc := `{"$defs":{"A":{"enum":` + enumList(6000) + `},"B":{"enum":` + enumList(6000) + `}}}`
		if _, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(doc)); err != nil {
			t.Errorf("two lists of 6,000: %v", err)
		}
	})
	t.Run("instance data is not searched", func(t *testing.T) {
		t.Parallel()
		big := `{"enum":` + enumList(DefaultMaxEnum+1) + `}`
		for _, key := range []string{"default", "const", "examples", "enum", "x-note"} {
			doc := `{"$defs":{"E":{"` + key + `":[` + big + `]}}}`
			if key != "examples" && key != "enum" {
				doc = `{"$defs":{"E":{"` + key + `":` + big + `}}}`
			}
			if _, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(doc)); err != nil {
				t.Errorf("an enum key inside %s: %v", key, err)
			}
		}
	})
	t.Run("a name is no keyword", func(t *testing.T) {
		t.Parallel()
		// A real schema has properties named default, enum and const, each holding a
		// schema, and a $defs member may take any of those names.
		big := `{"type":"string","enum":` + enumList(DefaultMaxEnum+1) + `}`
		for _, tt := range []struct{ name, doc, ptr string }{
			{"property default", `{"$defs":{"T":{"type":"object","properties":{"default":` + big + `}}}}`, "/$defs/T/properties/default/enum"},
			{"property const", `{"$defs":{"T":{"type":"object","properties":{"const":` + big + `}}}}`, "/$defs/T/properties/const/enum"},
			{"property enum", `{"$defs":{"T":{"type":"object","properties":{"enum":` + big + `}}}}`, "/$defs/T/properties/enum/enum"},
			{"property x-", `{"$defs":{"T":{"type":"object","properties":{"x-note":` + big + `}}}}`, "/$defs/T/properties/x-note/enum"},
			{"definition default", `{"$defs":{"default":` + big + `}}`, "/$defs/default/enum"},
			{"pattern property", `{"$defs":{"T":{"patternProperties":{"^default$":` + big + `}}}}`, "/$defs/T/patternProperties/^default$/enum"},
			{"dependent schema", `{"$defs":{"T":{"dependentSchemas":{"enum":` + big + `}}}}`, "/$defs/T/dependentSchemas/enum/enum"},
			{"below a default name", `{"$defs":{"T":{"properties":{"default":{"properties":{"const":` + big + `}}}}}}`, "/$defs/T/properties/default/properties/const/enum"},
		} {
			_, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(tt.doc))
			if le := limitErr(t, err); le.Limit != "MaxEnum" || le.Pointer != tt.ptr {
				t.Errorf("%s: %+v, want MaxEnum at %s", tt.name, le, tt.ptr)
			}
		}
	})
	t.Run("a manifest fragment obeys the same rule", func(t *testing.T) {
		t.Parallel()
		doc := `{"version":1,"$defs":{"F":{"enum":` + enumList(DefaultMaxEnum+1) + `}}}`
		_, err := mustLoader(t, Limits{}).Acquire(ctx, "manifest", strings.NewReader(doc))
		if le := limitErr(t, err); le.Limit != "MaxEnum" || le.Pointer != "/$defs/F/enum" {
			t.Errorf("fragment: %+v", le)
		}
	})
}

// TestLimitErrorSource requires a walk refusal to name the source label the
// caller supplied, before the pointer, and ParseSchema, which is given none, to
// name the pointer alone.
func TestLimitErrorSource(t *testing.T) {
	t.Parallel()
	const label = "schema/my.json"
	for name, tt := range map[string]struct{ doc, ptr string }{
		"enum":  {enumDoc(DefaultMaxEnum + 1), "#/$defs/E/enum:"},
		"depth": {`{"x-v":` + nested(DefaultMaxDepth) + `}`, "#/x-v/0"},
	} {
		_, err := mustLoader(t, Limits{}).Acquire(context.Background(), label, strings.NewReader(tt.doc))
		if le := limitErr(t, err); le.Source != label {
			t.Errorf("%s: Source %q, want %q", name, le.Source, label)
		}
		if !strings.HasPrefix(err.Error(), label+tt.ptr) {
			t.Errorf("%s: message %.80q, want it to start %q", name, err, label+tt.ptr)
		}
		_, err = ParseSchema(context.Background(), []byte(tt.doc), nil)
		if le := limitErr(t, err); le.Source != "" || !strings.HasPrefix(err.Error(), tt.ptr) {
			t.Errorf("%s: ParseSchema = %.80q, Source %q; want no source", name, err, le.Source)
		}
	}
}

// countingReader records the bytes it handed out.
type countingReader struct {
	r    io.Reader
	read int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += n
	return n, err
}

// failingReader returns data, then an error.
type failingReader struct{ data []byte }

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, errors.New("disk gone")
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

// TestBoundedAcquisition requires the byte cap to be enforced as the input is
// read: no more than one probe byte past the lesser of the file cap and the
// budget left, whitespace counted, whatever the reader's size (row B7).
func TestBoundedAcquisition(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pad := func(n int) string { return `{"$defs":{}}` + strings.Repeat(" ", n-len(`{"$defs":{}}`)) }
	t.Run("exact cap loads, whitespace included", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{FileBytes: 100})
		if b, err := l.Acquire(ctx, "f", strings.NewReader(pad(100))); err != nil || len(b) != 100 {
			t.Errorf("100 bytes: %d bytes, %v", len(b), err)
		}
	})
	t.Run("one more is refused, naming the source", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{FileBytes: 100})
		_, err := l.Acquire(ctx, "the-file", strings.NewReader(pad(101)))
		le := limitErr(t, err)
		if le.Limit != "FileBytes" || le.Source != "the-file" || le.Cap != 100 || le.Pointer != "" {
			t.Errorf("101 bytes: %+v", le)
		}
	})
	t.Run("a reader is never read past the probe byte", func(t *testing.T) {
		t.Parallel()
		cr := &countingReader{r: strings.NewReader(strings.Repeat(" ", 100000))}
		_, err := mustLoader(t, Limits{FileBytes: 100}).Acquire(ctx, "f", cr)
		limitErr(t, err)
		if cr.read > 101 {
			t.Errorf("read %d bytes, want at most 101", cr.read)
		}
	})
	t.Run("a reader error fails with no bytes", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{})
		b, err := l.Acquire(ctx, "f", &failingReader{data: []byte(`{"$defs"`)})
		if err == nil || b != nil || !strings.Contains(err.Error(), "disk gone") || !strings.Contains(err.Error(), "f") {
			t.Errorf("Acquire = %q, %v; want the read error naming f", b, err)
		}
		if _, err2 := l.Acquire(ctx, "g", strings.NewReader(`{}`)); err2 == nil || err2.Error() != err.Error() {
			t.Errorf("a later Acquire = %v, want the first error", err2)
		}
	})
	t.Run("malformed JSON is returned for the decoder", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{})
		raw, err := l.Acquire(ctx, "f", strings.NewReader(`{"$defs":{"A":`))
		if err != nil {
			t.Fatalf("Acquire refused malformed JSON: %v", err)
		}
		if _, err := l.DecodeSchema(ctx, raw, nil); err == nil {
			t.Fatal("DecodeSchema accepted malformed JSON")
		}
		if _, err := l.Acquire(ctx, "g", strings.NewReader(`{}`)); err == nil {
			t.Error("the decode failure did not fail the run")
		}
	})
}

// TestNestingCap requires depth 128 to pass and 129 to fail with the pointer
// of the container that crosses, the root container being depth 1, in every
// kind of value (row B7).
func TestNestingCap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	acquire := func(doc string) error {
		_, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(doc))
		return err
	}
	for _, tt := range []struct {
		name string
		doc  func(n int) string
		ptr  string
		// extra is the depth of the value's own container above the nesting.
		extra int
	}{
		{"x- value", func(n int) string { return `{"$defs":{"E":{"x-v":` + nested(n) + `}}}` }, "/$defs/E/x-v", 3},
		{"default", func(n int) string { return `{"$defs":{"E":{"default":` + nested(n) + `}}}` }, "/$defs/E/default", 3},
		{"const", func(n int) string { return `{"$defs":{"E":{"const":` + nested(n) + `}}}` }, "/$defs/E/const", 3},
		{"examples", func(n int) string { return `{"$defs":{"E":{"examples":` + nested(n) + `}}}` }, "/$defs/E/examples", 3},
		{"ignored top-level key", func(n int) string { return `{"$comment":` + nested(n) + `}` }, "/$comment", 1},
		{"root", func(n int) string { return nested(n) }, "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := DefaultMaxDepth - tt.extra
			if err := acquire(tt.doc(n)); err != nil {
				t.Fatalf("depth 128: %v", err)
			}
			err := acquire(tt.doc(n + 1))
			le := limitErr(t, err)
			wantPtr := tt.ptr + strings.Repeat("/0", n)
			if le.Limit != "MaxDepth" || le.Cap != DefaultMaxDepth || le.Pointer != wantPtr {
				t.Errorf("depth 129: %+v, want MaxDepth at %q", le, wantPtr)
			}
			if !strings.Contains(err.Error(), "128") || !strings.HasPrefix(err.Error(), "f#"+tt.ptr) {
				t.Errorf("message %q names no cap or location", err)
			}
		})
	}
	t.Run("a lower override binds", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{MaxDepth: 3})
		if _, err := l.Acquire(ctx, "f", strings.NewReader(`[[[1]]]`)); err != nil {
			t.Errorf("depth 3: %v", err)
		}
		_, err := mustLoader(t, Limits{MaxDepth: 3}).Acquire(ctx, "f", strings.NewReader(`[[[[1]]]]`))
		limitErr(t, err)
	})
	t.Run("a cap refusal inside input that turns out malformed", func(t *testing.T) {
		t.Parallel()
		_, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(nested(DefaultMaxDepth+1)+`}`))
		limitErr(t, err)
	})
	t.Run("a key with a slash or tilde is escaped in the pointer", func(t *testing.T) {
		t.Parallel()
		_, err := mustLoader(t, Limits{MaxDepth: 2}).Acquire(ctx, "f", strings.NewReader(`{"a/b~c":[[1]]}`))
		if le := limitErr(t, err); le.Pointer != "/a~1b~0c/0" {
			t.Errorf("pointer %q, want /a~1b~0c/0", le.Pointer)
		}
	})
}

// TestRunBudget requires every input of a run to be charged against one
// budget, a failure to be final, and two Loaders to share nothing (row B8).
func TestRunBudget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const doc = `{"$defs":{}}` // 12 bytes
	t.Run("the budget is spent, and a nonempty input past it fails", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{FileBytes: 12, RunBytes: 48})
		for i := range 4 {
			if _, err := l.Acquire(ctx, fmt.Sprint("f", i), strings.NewReader(doc)); err != nil {
				t.Fatalf("input %d: %v", i, err)
			}
		}
		_, err := l.Acquire(ctx, "fifth", strings.NewReader("1"))
		if le := limitErr(t, err); le.Limit != "RunBytes" || le.Source != "fifth" || le.Cap != 48 {
			t.Errorf("fifth: %+v, want RunBytes", le)
		}
	})
	t.Run("a budget below the file cap is the cap named", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{FileBytes: 12, RunBytes: 20})
		if _, err := l.Acquire(ctx, "a", strings.NewReader(doc)); err != nil {
			t.Fatal(err)
		}
		cr := &countingReader{r: strings.NewReader(doc)}
		_, err := l.Acquire(ctx, "b", cr)
		if le := limitErr(t, err); le.Limit != "RunBytes" {
			t.Errorf("second input: %+v, want RunBytes", le)
		}
		if cr.read > 9 {
			t.Errorf("read %d bytes, want at most the 8 left and a probe byte", cr.read)
		}
	})
	t.Run("an input read again is charged again", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{RunBytes: 20})
		if _, err := l.Acquire(ctx, "a", strings.NewReader(doc)); err != nil {
			t.Fatal(err)
		}
		if _, err := l.Acquire(ctx, "a", strings.NewReader(doc)); err == nil {
			t.Error("the same input twice fit a budget of 20")
		}
	})
	t.Run("decoding owned bytes charges nothing", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{RunBytes: 12})
		raw, err := l.Acquire(ctx, "a", strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		before := l.rem
		s1, err1 := l.DecodeSchema(ctx, raw, nil)
		s2, err2 := l.DecodeSchema(ctx, raw, nil)
		if err1 != nil || err2 != nil || l.rem != before {
			t.Fatalf("decode: %v, %v; rem %d -> %d", err1, err2, before, l.rem)
		}
		if s1 == s2 || s1.Defs == nil || len(s1.Defs) != 0 {
			t.Errorf("two decodes gave %p and %p", s1, s2)
		}
	})
	t.Run("an empty input charges nothing but is walked", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{RunBytes: 5})
		if _, err := l.Acquire(ctx, "empty", strings.NewReader("")); err != nil || l.rem != 5 {
			t.Errorf("empty: %v, rem %d", err, l.rem)
		}
	})
	t.Run("a failure is final", func(t *testing.T) {
		t.Parallel()
		l := mustLoader(t, Limits{FileBytes: 12})
		_, first := l.Acquire(ctx, "big", strings.NewReader(doc+" "))
		if first == nil {
			t.Fatal("no first failure")
		}
		cr := &countingReader{r: strings.NewReader(doc)}
		rem := l.rem
		if _, err := l.Acquire(ctx, "next", cr); !errors.Is(err, first) || cr.read != 0 || l.rem != rem {
			t.Errorf("later Acquire = %v, read %d, rem %d -> %d; want the first error and no read", err, cr.read, rem, l.rem)
		}
		if _, err := l.DecodeSchema(ctx, []byte(doc), nil); !errors.Is(err, first) {
			t.Errorf("later DecodeSchema = %v, want the first error", err)
		}
	})
	t.Run("a canceled context fails the run, a nil one is an error", func(t *testing.T) {
		t.Parallel()
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		l := mustLoader(t, Limits{})
		if _, err := l.Acquire(canceled, "a", strings.NewReader(doc)); !errors.Is(err, context.Canceled) {
			t.Errorf("canceled: %v", err)
		}
		if _, err := l.Acquire(ctx, "b", strings.NewReader(doc)); !errors.Is(err, context.Canceled) {
			t.Errorf("after cancel: %v, want the cancellation again", err)
		}
		//nolint:staticcheck // SA1012: the nil context is the case.
		if _, err := mustLoader(t, Limits{}).Acquire(nil, "c", strings.NewReader(doc)); err == nil || !strings.Contains(err.Error(), "Acquire") {
			t.Errorf("nil context: %v, want an error naming Acquire", err)
		}
	})
	t.Run("two Loaders share nothing", func(t *testing.T) {
		t.Parallel()
		a, b := mustLoader(t, Limits{RunBytes: 12}), mustLoader(t, Limits{RunBytes: 12})
		if _, err := a.Acquire(ctx, "x", strings.NewReader(doc)); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Acquire(ctx, "y", strings.NewReader(doc)); err == nil {
			t.Fatal("a's budget was not spent")
		}
		if _, err := b.Acquire(ctx, "z", strings.NewReader(doc)); err != nil {
			t.Errorf("b: %v", err)
		}
	})
}

// TestCapsBeforeDecode requires the caps to run before any decode: a member
// holding an unknown keyword, then a member nested past the cap, fails with
// the cap (row B9).
func TestCapsBeforeDecode(t *testing.T) {
	t.Parallel()
	doc := `{"$defs":{"A":{"bogusKeyword":1},"B":{"x-v":` + nested(DefaultMaxDepth) + `}}}`
	_, err := ParseSchema(context.Background(), []byte(doc), nil)
	if le := limitErr(t, err); le.Limit != "MaxDepth" || !strings.HasPrefix(le.Pointer, "/$defs/B/x-v/0") {
		t.Errorf("ParseSchema = %v, want the nesting cap under /$defs/B", err)
	}
	if _, err := ParseSchema(context.Background(), []byte(`{"$defs":{"A":{"bogusKeyword":1}}}`), nil); err == nil || !strings.Contains(err.Error(), "bogusKeyword") {
		t.Errorf("without the deep member: %v, want the unknown keyword", err)
	}
}

// TestOneWalkPerInput requires an input to cost one token walk: through a
// Loader and through ParseSchema, and that a duplicate key inside a default
// is still refused (rows B9 and B14). It is not parallel: it reads a counter
// every walk adds to.
func TestOneWalkPerInput(t *testing.T) {
	ctx := context.Background()
	walks := func(f func()) int64 {
		before := walkcount.Load()
		f()
		return walkcount.Load() - before
	}
	const doc = `{"$defs":{"A":{"type":"string"}}}`
	if n := walks(func() {
		l := mustLoader(t, Limits{})
		raw, err := l.Acquire(ctx, "f", strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := l.DecodeSchema(ctx, raw, nil); err != nil {
				t.Fatal(err)
			}
		}
	}); n != 1 {
		t.Errorf("Acquire and two decodes walked %d times, want 1", n)
	}
	if n := walks(func() {
		if _, err := ParseSchema(context.Background(), []byte(doc), nil); err != nil {
			t.Fatal(err)
		}
	}); n != 1 {
		t.Errorf("ParseSchema walked %d times, want 1", n)
	}
	if n := walks(func() {
		if err := DuplicateKey([]byte(doc)); err != nil {
			t.Fatal(err)
		}
	}); n != 1 {
		t.Errorf("DuplicateKey walked %d times, want 1", n)
	}
	dup := `{"$defs":{"A":{"type":"string","default":{"k":1,"k":2}}}}`
	for name, f := range map[string]func() error{
		"DuplicateKey": func() error { return DuplicateKey([]byte(dup)) },
		"ParseSchema":  func() error { _, err := ParseSchema(context.Background(), []byte(dup), nil); return err },
		"Acquire": func() error {
			_, err := mustLoader(t, Limits{}).Acquire(ctx, "f", strings.NewReader(dup))
			return err
		},
	} {
		if err := f(); err == nil || !strings.Contains(err.Error(), `key "k" appears twice`) || !strings.HasPrefix(err.Error(), "$defs.A.default.k:") {
			t.Errorf("%s of a duplicate key inside a default = %v", name, err)
		}
	}
}

// TestDuplicateKeyRefusesCaps requires the exported DuplicateKey to refuse a
// cap violation with the default limits (row 22 of the EH3 table).
func TestDuplicateKeyRefusesCaps(t *testing.T) {
	t.Parallel()
	limitErr(t, DuplicateKey([]byte(nested(DefaultMaxDepth+1))))
	limitErr(t, DuplicateKey([]byte(enumDoc(DefaultMaxEnum+1))))
	if err := DuplicateKey([]byte(`{"a":`)); err != nil {
		t.Errorf("malformed input: %v, want it left to the decoder", err)
	}
}

// TestLimitErrorOrder requires the first refusal in document order to be the
// one returned, the same on every run, whichever kind it is (row F14).
func TestLimitErrorOrder(t *testing.T) {
	t.Parallel()
	deep := nested(DefaultMaxDepth + 1)
	big := enumList(DefaultMaxEnum + 1)
	for _, tt := range []struct {
		name, doc, want string
	}{
		{"depth then enum", `{"$defs":{"A":{"x-v":` + deep + `,"enum":` + big + `}}}`, "MaxDepth"},
		{"enum then depth", `{"$defs":{"A":{"enum":` + big + `,"x-v":` + deep + `}}}`, "MaxEnum"},
		{"enum then enum", `{"$defs":{"A":{"enum":` + big + `},"B":{"enum":` + big + `}}}`, "MaxEnum"},
		{"depth then duplicate", `{"$defs":{"A":{"x-v":` + deep + `},"A":{}}}`, "MaxDepth"},
		{"duplicate then depth", `{"$defs":{"A":{},"A":{"x-v":` + deep + `}}}`, "appears twice"},
		{"enum then duplicate", `{"$defs":{"A":{"enum":` + big + `},"A":{}}}`, "MaxEnum"},
		{"duplicate then enum", `{"$defs":{"A":{},"A":{"enum":` + big + `}}}`, "appears twice"},
	} {
		var first string
		for i := range 20 {
			_, err := mustLoader(t, Limits{}).Acquire(context.Background(), "f", strings.NewReader(tt.doc))
			if err == nil {
				t.Fatalf("%s: accepted", tt.name)
			}
			got := err.Error()
			if le, ok := errors.AsType[*LimitError](err); ok {
				got = le.Limit + " " + got
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("%s: %q, want %s", tt.name, got, tt.want)
			}
			if i == 0 {
				first = got
			} else if got != first {
				t.Fatalf("%s: run %d gave %q, run 0 gave %q", tt.name, i, got, first)
			}
		}
	}
}
