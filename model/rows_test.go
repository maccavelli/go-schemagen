package model

import (
	"context"
	"strings"
	"testing"
)

// The P2 rows of docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md
// that the lifted tests do not name: S2 and S45 (cycles), S3 (union
// signatures), S5 and S46 (open enums) and S21 (boolean schemas).

// TestRefCycleNoIndirectionFails refuses definitions whose allOf entries
// reach back to themselves, naming the cycle from its smallest name, before
// any other allOf check (S45).
func TestRefCycleNoIndirectionFails(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, defs, want string }{
		{"two", `{"B":{"allOf":[{"$ref":"#/$defs/A"}]},"A":{"allOf":[{"$ref":"#/$defs/B"}]}}`,
			"model: allOf cycle with no indirection: A -> B -> A"},
		{"self", `{"A":{"allOf":[{"$ref":"#/$defs/A"}]}}`, "model: allOf cycle with no indirection: A -> A"},
		{"three", `{"C":{"allOf":[{"$ref":"#/$defs/A"}]},"B":{"allOf":[{"$ref":"#/$defs/C"}]},"A":{"allOf":[{"$ref":"#/$defs/B"}]},` +
			`"Z":{"allOf":[{"$ref":"#/$defs/A"}]}}`, "model: allOf cycle with no indirection: A -> B -> C -> A"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || err.Error() != tt.want {
			t.Errorf("%s: Build = %v, want %s", tt.name, err, tt.want)
		}
	}
	// Outside a cycle, an allOf on a definition keeps its refusal.
	_, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"A":{"allOf":[{"$ref":"#/$defs/B"}]},"B":{"type":"object","properties":{"x":{"type":"string"}}}}`)})
	if err == nil || !strings.Contains(err.Error(), "A: allOf on a definition is not supported") {
		t.Errorf("acyclic allOf on a definition: Build = %v, want it refused as before", err)
	}
}

// TestRefCycleIndirection builds a definition that refers to itself through
// a pointer (a nullable reference), a slice and a map into a recursive Go
// type (S2). A reference by value, a required or optional property that is
// not nullable, has no indirection: Go refuses the type, and output.Check's
// go/types check fails naming the cycle.
func TestRefCycleIndirection(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"Node":{"type":"object","properties":{
"next":{"anyOf":[{"$ref":"#/$defs/Node"},{"type":"null"}]},
"children":{"type":"array","items":{"$ref":"#/$defs/Node"}},
"named":{"type":"object","additionalProperties":{"$ref":"#/$defs/Node"}}}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]RefKind{"next": RefPointer, "children": RefSlice, "named": RefMap}
	for _, f := range m.Type("Node").Fields {
		k, ok := want[f.Key]
		if !ok {
			continue
		}
		delete(want, f.Key)
		elem := f.Type
		if elem.Kind != k || elem.Elem == nil || elem.Elem.Name != "Node" {
			t.Errorf("%s: type %+v, want a %v of Node", f.Key, elem, k)
		}
	}
	if len(want) != 0 {
		t.Errorf("fields missing: %v", want)
	}
}

// TestUnionSignatures decodes variants that differ by JSON type, by a const
// or by their required keys; refuses variants it cannot tell apart, with the
// pointer, unless the plug-in's rule accepts them; and sends a payload to the
// variant a plug-in's key-less fallback rule names (S3, SM13).
func TestUnionSignatures(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, defs string }{
		{"json type", `{"U":{"anyOf":[{"title":"Text","type":"string"},{"title":"Count","type":"integer"}]}}`},
		{"const", `{"U":{"oneOf":[{"type":"object","title":"A","properties":{"k":{"const":"a","type":"string"}},"required":["k"]},` +
			`{"type":"object","title":"B","properties":{"k":{"const":"b","type":"string"}},"required":["k"]}]}}`},
		{"required keys", `{"A":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]},` +
			`"B":{"type":"object","properties":{"b":{"type":"string"}},"required":["b"]},` +
			`"U":{"anyOf":[{"$ref":"#/$defs/A"},{"$ref":"#/$defs/B"}]}}`},
	} {
		m, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err != nil {
			t.Errorf("%s: Build = %v, want the variants told apart", tt.name, err)
			continue
		}
		if m.Type("U").Kind != KindUnion {
			t.Errorf("%s: U is %v, want a union", tt.name, m.Type("U").Kind)
		}
	}
	// Variants the engine cannot tell apart: refused, naming the later
	// variant's pointer, with no plug-in and with a plug-in that leaves the
	// rule false; accepted, in schema order, when the rule is true.
	for _, tt := range []struct{ name, defs, want string }{
		{"two strings", `{"U":{"anyOf":[{"title":"A","type":"string"},{"title":"B","type":"string"}]}}`,
			"model: #/$defs/U/anyOf/1: variants 1 and 2 cannot be told apart"},
		{"same required keys", `{"A":{"type":"object","properties":{"k":{"type":"string"}},"required":["k"]},` +
			`"B":{"type":"object","properties":{"k":{"type":"string"},"x":{"type":"string"}},"required":["k"]},` +
			`"U":{"oneOf":[{"$ref":"#/$defs/A"},{"type":"null"},{"$ref":"#/$defs/B"}]}}`,
			"model: #/$defs/U/oneOf/2: variants 1 and 3 cannot be told apart"},
		{"untyped titled", `{"U":{"anyOf":[{"title":"Ext"},{"title":"Bare"}]}}`,
			"model: #/$defs/U/anyOf/1: variants 1 and 2 cannot be told apart"},
	} {
		for _, p := range []*Plugin{nil, {}} {
			if _, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs), Plugin: p}); err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("%s, plug-in %v: Build = %v, want %s", tt.name, p != nil, err, tt.want)
			}
		}
		m, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs), Plugin: &Plugin{AcceptIndistinguishableVariants: true}})
		if err != nil {
			t.Errorf("%s, accepted by the rule: Build = %v", tt.name, err)
			continue
		}
		if u := m.Type("U"); u.Kind != KindUnion || u.DiscKey != "" {
			t.Errorf("%s, accepted by the rule: U is %v discriminated by %q, want an undiscriminated union", tt.name, u.Kind, u.DiscKey)
		}
	}
	// A discriminated union tells its variants apart by the discriminator; a
	// plug-in's key-less fallback rule names where a payload whose
	// discriminator names no variant goes.
	keyless := `{"U":{"anyOf":[{"title":"A","type":"object","properties":{"k":{"const":"a","type":"string"}},"required":["k"]},` +
		`{"title":"Plain","type":"object","description":"Any other kind decodes as Plain.","properties":{"k":{"type":"string"},"x":{"type":"string"}},"required":["x"]}]}}`
	rule := &Plugin{Rules: Rules{KeyLessFallbacks: []FallbackRule{{Definition: "U", Source: "Any other kind decodes as Plain."}}}}
	for _, p := range []*Plugin{nil, rule} {
		m, err := Build(context.Background(), Input{Schema: schemaOf(t, keyless), Plugin: p})
		if err != nil {
			t.Fatalf("plug-in rule %v: %v", p != nil, err)
		}
		u := m.Type("U")
		if u.DiscKey != "k" || u.Variants[1].Fallback != (p != nil) {
			t.Errorf("plug-in rule %v: U discriminated by %q, Plain fallback %v", p != nil, u.DiscKey, u.Variants[1].Fallback)
		}
	}
}

// TestEnumClosedByDefault: an enum without x-open-enum, or with it false, is
// closed: the type is a closed enum, and a struct holding it checks the value
// (S5, S46).
func TestEnumClosedByDefault(t *testing.T) {
	t.Parallel()
	for _, marker := range []string{"", `,"x-open-enum":false`} {
		m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"E":{"type":"string","enum":["a","b"]`+marker+`},`+
			`"S":{"type":"object","properties":{"e":{"$ref":"#/$defs/E"}}}}`)})
		if err != nil {
			t.Fatal(err)
		}
		if m.Type("E").Kind != KindEnum || !m.IsClosedEnum("E") {
			t.Errorf("marker %q: E is %v, closed %v; want a closed enum", marker, m.Type("E").Kind, m.IsClosedEnum("E"))
		}
		if v := m.Type("S").Validation; v == nil || len(v.Checks) != 1 || v.Checks[0].Kind != CheckClosedEnum {
			t.Errorf("marker %q: S's validation %+v, want one closed-enum check", marker, v)
		}
	}
}

// TestOpenEnumMarked: x-open-enum true opens a string enum, with the same
// constants, and no check on a struct that holds it; anywhere else it is
// refused (S46).
func TestOpenEnumMarked(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"E":{"type":"string","enum":["a","b"],"x-open-enum":true},`+
		`"S":{"type":"object","properties":{"e":{"$ref":"#/$defs/E"}}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	e := m.Type("E")
	if e.Kind != KindOpenEnum || m.IsClosedEnum("E") || len(e.Enum) != 2 || e.Enum[0].Const != "EA" || e.Enum[1].Const != "EB" {
		t.Errorf("E = %v %+v, want an open enum with EA and EB", e.Kind, e.Enum)
	}
	if v := m.Type("S").Validation; v != nil && len(v.Checks) > 0 {
		t.Errorf("S's validation %+v, want no check of an open enum", v)
	}
	for _, defs := range []string{
		`{"E":{"type":"string","x-open-enum":true}}`,
		`{"S":{"type":"object","properties":{"e":{"type":"string","enum":["a"],"x-open-enum":true}}}}`,
	} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)}); err == nil || !strings.Contains(err.Error(), "x-open-enum opens the enum of a definition") {
			t.Errorf("%s: Build = %v, want x-open-enum refused", defs, err)
		}
	}
}

// TestBooleanSchema reads true as the lifted generator does: a permissive
// shape, which the model gives no Go type of its own (S21, row F1 of the 0005
// MADR). The false half of S21 is superseded by row F2: false is refused
// where it stands, and never lowered to the same permissive shape.
func TestBooleanSchema(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"B":true,"S":{"type":"object","properties":{"v":true}}}`)})
	if err != nil {
		t.Fatalf("true: %v", err)
	}
	if k := m.Type("B").Kind; k != KindAny {
		t.Errorf("true: B is %v, want KindAny", k)
	}
	if f := m.Type("S").Fields[0]; f.Type.Kind != RefRaw {
		t.Errorf("true: S.v is %+v, want raw JSON", f.Type)
	}
	for _, defs := range []string{`{"B":false}`, `{"S":{"type":"object","properties":{"v":false}}}`} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)}); err == nil || !strings.Contains(err.Error(), "boolean schema false") {
			t.Errorf("%s: Build = %v, want the boolean schema false refused", defs, err)
		}
	}
}
