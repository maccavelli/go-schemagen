package model

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// The tests of the rows the 2026-12-26 code review of P2 added: S49 to S53
// and the seam rows SM14, SM15 and SM17 of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md.

// objectVariant is a plain object variant, which ends no cycle.
const objectVariant = `{"type":"object","properties":{"o":{"type":"string"}},"required":["o"]}`

// TestUnionCycleNoIndirectionFails pins row S49: a union that reaches itself
// through variants or flattened members, with no property, item or map value
// between, fails Build naming the cycle's path from its smallest name.
func TestUnionCycleNoIndirectionFails(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, defs, want string }{
		{"direct", `{"A":{"oneOf":[{"$ref":"#/$defs/A"},` + objectVariant + `]}}`, "model: union cycle with no indirection: A -> A"},
		{"mutual", `{"A":{"anyOf":[{"$ref":"#/$defs/B"},` + objectVariant + `]},"B":{"anyOf":[{"$ref":"#/$defs/A"},{"type":"string","title":"s"}]}}`,
			"model: union cycle with no indirection: A -> B -> A"},
		{"three definitions", `{"C":{"oneOf":[{"$ref":"#/$defs/A"},{"type":"string","title":"s"}]},` +
			`"A":{"oneOf":[{"$ref":"#/$defs/B"},{"type":"integer","title":"i"}]},` +
			`"B":{"oneOf":[{"$ref":"#/$defs/C"},{"type":"boolean","title":"b"}]}}`,
			"model: union cycle with no indirection: A -> B -> C -> A"},
		{"through a flattened member", `{"M":{"type":"object","properties":{"k":{"type":"string"}},"anyOf":[{"$ref":"#/$defs/U"}]},` +
			`"U":{"anyOf":[{"$ref":"#/$defs/M"},` + objectVariant + `]}}`,
			"model: union cycle with no indirection: M -> U -> M"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs), Plugin: &Plugin{AcceptIndistinguishableVariants: true}})
			if err == nil || err.Error() != tt.want {
				t.Errorf("Build = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestUnionCycleIndirection pins row S49's other half: a union that reaches
// itself only through an array item, a map value or a property builds.
func TestUnionCycleIndirection(t *testing.T) {
	t.Parallel()
	for _, defs := range []string{
		`{"A":{"oneOf":[{"type":"array","title":"list","items":{"$ref":"#/$defs/A"}},{"type":"string","title":"s"}]}}`,
		`{"A":{"oneOf":[{"type":"object","title":"index","additionalProperties":{"$ref":"#/$defs/A"}},{"type":"string","title":"s"}]}}`,
		`{"A":{"oneOf":[{"$ref":"#/$defs/O"},{"type":"string","title":"s"}]},` +
			`"O":{"type":"object","properties":{"next":{"$ref":"#/$defs/A"}},"required":["next"]}}`,
	} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)}); err != nil {
			t.Errorf("%s: %v", defs, err)
		}
	}
}

// valueTexts collects the Text of v and of every value inside it.
func valueTexts(v Value) []string {
	out := []string{v.Text}
	for _, item := range v.Items {
		out = append(out, valueTexts(item)...)
	}
	return out
}

// defaultOf builds a definition T with the one property p, and returns p's
// field.
func defaultOf(t *testing.T, prop string) (*Field, error) {
	t.Helper()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"T":{"type":"object","properties":{"p":`+prop+`}}}`)})
	if err != nil {
		return nil, err
	}
	return m.Type("T").Fields[0], nil
}

// TestIntegerDefaultsExact pins row S50 for integers: a default keeps every
// digit in its rendered value and its doc, is refused outside its Go type's
// range, and a whole number written with a fraction is that integer.
func TestIntegerDefaultsExact(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ prop, text string }{
		{`{"type":"integer","format":"uint64","default":9223372036854775808}`, "9223372036854775808"},
		{`{"type":"integer","default":9007199254740993}`, "9007199254740993"},
		{`{"type":"integer","format":"uint64","default":18446744073709551615}`, "18446744073709551615"},
		{`{"type":"integer","default":-9223372036854775808}`, "-9223372036854775808"},
		{`{"type":"integer","default":1.0}`, "1"},
	} {
		f, err := defaultOf(t, tt.prop)
		if err != nil {
			t.Errorf("%s: %v", tt.prop, err)
			continue
		}
		if !slices.Contains(valueTexts(f.Default.Value), tt.text) {
			t.Errorf("%s: rendered %+v, want the literal %s", tt.prop, f.Default.Value, tt.text)
		}
		if want := "Defaults to " + tt.text + " if unset."; !slices.Contains(f.Doc, want) {
			t.Errorf("%s: doc %q, want %q", tt.prop, f.Doc, want)
		}
	}
	for _, tt := range []struct{ prop, want string }{
		{`{"type":"integer","default":9223372036854775808}`, "T.p: default 9223372036854775808 is not a int64"},
		{`{"type":"integer","format":"uint8","default":-1}`, "T.p: default -1 is not a uint8"},
		{`{"type":"integer","format":"uint64","default":18446744073709551616}`, "T.p: default 18446744073709551616 is not a uint64"},
		{`{"type":"integer","default":1.5}`, "T.p: default 1.5 is not a int64"},
	} {
		if _, err := defaultOf(t, tt.prop); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Build = %v, want %q", tt.prop, err, tt.want)
		}
	}
}

// TestNumberDefaultRange pins row S50 for numbers: a default must not
// overflow its float type, float32 for "float", and renders as before.
func TestNumberDefaultRange(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ prop, want string }{
		{`{"type":"number","format":"float","default":1e39}`, "T.p: default 1e39 is out of range for float32"},
		{`{"type":"number","default":1e309}`, "T.p: default 1e309 is out of range for float64"},
	} {
		if _, err := defaultOf(t, tt.prop); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Build = %v, want %q", tt.prop, err, tt.want)
		}
	}
	for _, tt := range []struct{ prop, text string }{
		{`{"type":"number","format":"float","default":3.4e38}`, "340000000000000000000000000000000000000"},
		{`{"type":"number","default":0.25}`, "0.25"},
		{`{"type":"number","default":5}`, "5"},
	} {
		f, err := defaultOf(t, tt.prop)
		if err != nil {
			t.Errorf("%s: %v", tt.prop, err)
			continue
		}
		if !slices.Contains(valueTexts(f.Default.Value), tt.text) {
			t.Errorf("%s: rendered %+v, want the literal %s", tt.prop, f.Default.Value, tt.text)
		}
	}
	// A const compares the default by value, a float64 against its digits.
	if _, err := defaultOf(t, `{"type":"integer","const":2,"default":2.0}`); err != nil {
		t.Errorf("a default equal to its const by value: %v", err)
	}
	if _, err := defaultOf(t, `{"type":"integer","const":2,"default":3}`); err == nil || !strings.Contains(err.Error(), "T.p: default 3 is not its const 2") {
		t.Errorf("a default other than its const: %v", err)
	}
}

// TestRuntimeNamesReserved pins row S51's last sentence: a definition named
// like a validation runtime declaration fails Build naming both owners.
func TestRuntimeNamesReserved(t *testing.T) {
	t.Parallel()
	for _, name := range RuntimeNames {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"`+name+`":{"type":"string"}}`)})
		if want := "the validation runtime: " + name + " is already declared by definition " + name; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: Build = %v, want %q", name, err, want)
		}
	}
}

// TestBuildWithoutSchema pins row S52: an Input without a schema is an error,
// never a panic.
func TestBuildWithoutSchema(t *testing.T) {
	t.Parallel()
	for _, in := range []Input{{}, {Plugin: &Plugin{}, File: "schema.json"}} {
		if m, err := Build(context.Background(), in); m != nil || err == nil || err.Error() != "model: no schema" {
			t.Errorf("Build(%+v) = %v, %v; want model: no schema", in, m, err)
		}
	}
}

// TestNamedPrimitiveBoundError pins row S53: a bound bounds refuses on a named
// primitive returns its own error; one it accepts keeps the generic refusal.
func TestNamedPrimitiveBoundError(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ defs, want string }{
		{`{"N":{"type":"integer","minLength":1}}`, "model: N: minLength on int64, not a string"},
		{`{"N":{"type":"integer","format":"int32","minimum":1e30}}`, "model: N: minimum 1e30 is out of range for int32"},
		{`{"N":{"type":"integer","format":"int32","minimum":5}}`, "model: N: a bound on a named primitive type is not checked"},
	} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)}); err == nil || err.Error() != tt.want {
			t.Errorf("%s: Build = %v, want %q", tt.defs, err, tt.want)
		}
	}
}

// TestMinItemsOtherThanOneRefused pins row S53: minItems other than 1, or on
// a property that is not an array, fails naming the property.
func TestMinItemsOtherThanOneRefused(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ prop, want string }{
		{`{"type":"array","items":{"type":"string"},"minItems":2}`, "model: T.p: minItems 2 is not checked; only 1, a non-empty array, is"},
		{`{"type":"array","items":{"type":"string"},"minItems":0}`, "model: T.p: minItems 0 is not checked; only 1, a non-empty array, is"},
	} {
		if _, err := defaultOf(t, tt.prop); err == nil || err.Error() != tt.want {
			t.Errorf("%s: Build = %v, want %q", tt.prop, err, tt.want)
		}
	}
	if _, err := defaultOf(t, `{"type":"array","items":{"type":"string"},"minItems":1}`); err != nil {
		t.Errorf("minItems 1: %v", err)
	}
}

// TestAbsolutePathTypeRefused pins row S53: an absolute-path rule on a
// property whose Go type is not a string, a pointer to one or a slice of
// them fails naming the property and the type.
func TestAbsolutePathTypeRefused(t *testing.T) {
	t.Parallel()
	p := &Plugin{Rules: Rules{AbsolutePaths: []PathRule{{Definition: "T", Property: "a", Source: "x"}}}}
	for _, tt := range []struct{ prop, want string }{
		{`{"type":"string","allOf":[{"$ref":"#/$defs/P"}]}`, "model: T: a: an absolute path must be a string, a pointer to one, or a slice of them, not P"},
		{`{"type":"array","items":{"type":"string","allOf":[{"$ref":"#/$defs/P"}]}}`,
			"model: T: a: an absolute path must be a string, a pointer to one, or a slice of them, not []P"},
	} {
		_, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"P":{"type":"string"},"T":{"type":"object","properties":{"a":`+tt.prop+`}}}`)})
		if err == nil || err.Error() != tt.want {
			t.Errorf("%s: Build = %v, want %q", tt.prop, err, tt.want)
		}
	}
}

// TestPluginBuiltHook pins SM14: Built sees every type once they are built,
// before the union pass and Resolve; a doc it edits reaches the doc notes'
// pass; its error is returned after Build's prefix.
func TestPluginBuiltHook(t *testing.T) {
	t.Parallel()
	var order []string
	p := &Plugin{
		Rules: Rules{DocNotes: []DocNote{{Definition: "Obj", Lines: []string{"A note."}}}},
		Built: func(m *Model) error {
			order = append(order, "built")
			if len(m.Types) != 2 || m.Validates("Obj") {
				t.Errorf("Built saw %d types, Validates(Obj) = %v; want 2 types, before validations", len(m.Types), m.Validates("Obj"))
			}
			m.Type("Obj").Doc = append([]string{"Marked."}, m.Type("Obj").Doc...)
			return nil
		},
		Resolve: func(*Model, *Namer) error { order = append(order, "resolve"); return nil },
	}
	m, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"Obj":{"type":"object","description":"src","properties":{"s":{"type":"string","minLength":1}}},
		"U":{"oneOf":[{"type":"string","title":"s"},{"type":"integer","title":"i"}]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"built", "resolve"}) {
		t.Errorf("hooks ran %v, want built then resolve", order)
	}
	if got := m.Type("Obj").Doc; !slices.Equal(got, []string{"Marked.", "src", "", "A note."}) {
		t.Errorf("Obj's doc = %q, want the mark first and the note last", got)
	}
	planted := errors.New("planted")
	p.Built = func(*Model) error { return planted }
	if _, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"Obj":{"type":"string"}}`)}); !errors.Is(err, planted) || err.Error() != "model: planted" {
		t.Errorf("Build = %v, want model: planted", err)
	}
}

// TestNameSuffixes pins SM15: an inline property's type sheds the parent's
// suffix the plug-in names, falls through to the next step when that name is
// taken, and sheds nothing with no plug-in.
func TestNameSuffixes(t *testing.T) {
	t.Parallel()
	defs := `{"GetItemParams":{"type":"object","properties":{"filter":{"type":"object","properties":{"q":{"type":"string"}}}}}}`
	for _, tt := range []struct {
		name     string
		plugin   *Plugin
		defs     string
		want     string
		wantNone bool
	}{
		{"with the suffix", &Plugin{NameSuffixes: []string{"Other", "Params"}}, defs, "GetItemFilter", false},
		{"without a plug-in", nil, defs, "GetItemParamsFilter", false},
		{"the shed name taken", &Plugin{NameSuffixes: []string{"Params"}},
			strings.Replace(defs, "{", `{"GetItemFilter":{"type":"string"},`, 1), "GetItemParamsFilter", false},
	} {
		m, err := Build(context.Background(), Input{Plugin: tt.plugin, Schema: schemaOf(t, tt.defs)})
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if got := m.Type("GetItemParams").Nested["filter"]; got != tt.want {
			t.Errorf("%s: the nested type is %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestSkipConstructors pins SM17: a union the plug-in's SkipConstructors names
// gets no constructors; another keeps its own.
func TestSkipConstructors(t *testing.T) {
	t.Parallel()
	defs := `{"A":{"oneOf":[{"type":"string","title":"s"},{"type":"integer","title":"i"}]},"B":{"oneOf":[{"type":"string","title":"s"},{"type":"integer","title":"i"}]}}`
	p := &Plugin{SkipConstructors: func(name string, d *load.Definition) bool { return name == "A" && d != nil }}
	m, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, defs)})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Type("A").Helpers) != 0 || len(m.Type("B").Helpers) != 2 {
		t.Errorf("A has %d constructors, B %d; want 0 and 2", len(m.Type("A").Helpers), len(m.Type("B").Helpers))
	}
}
