package model

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// The EH1 rows of docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md:
// value-schema fidelity, F1 to F8 and F11 to F14.

// shapeOf summarises what a model generates from its types: kinds, extra-key
// handling, fields with their Go types and tags, nested structs and variants.
// Two schemas whose shapes are equal produce the same generated code.
func shapeOf(m *Model) string {
	var b strings.Builder
	fieldsOf := func(owner string, fields []*Field) {
		for _, f := range fields {
			fmt.Fprintf(&b, "  %s.%s %s `%s` required=%v\n", owner, f.Key, f.Type, f.Tag, f.Required)
		}
	}
	for _, t := range m.Types {
		fmt.Fprintf(&b, "%s kind=%v keepExtra=%v\n", t.Name, t.Kind, t.KeepExtra)
		fieldsOf(t.Name, t.Fields)
		for _, ns := range t.NestedStructs {
			fmt.Fprintf(&b, " nested %s\n", ns.Name)
			fieldsOf(ns.Name, ns.Fields)
		}
		for _, vi := range t.Variants {
			fmt.Fprintf(&b, " variant %s %s null=%v", vi.TypeName, vi.FieldName, vi.IsNull)
			if vi.Inline != nil {
				fmt.Fprintf(&b, " inline=%v keepExtra=%v", vi.Inline.Kind, vi.Inline.KeepExtra)
				fieldsOf(vi.TypeName, vi.Inline.Fields)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// fragmentOf builds a schema straight from definitions, with no ParseSchema,
// as a caller that supplies a fragment to Build does.
func fragmentOf(t *testing.T, defs map[string]string) *load.Schema {
	t.Helper()
	s := &load.Schema{Defs: map[string]*load.Definition{}}
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		var d load.Definition
		if err := json.Unmarshal([]byte(defs[name]), &d); err != nil {
			t.Fatal(err)
		}
		s.Defs[name] = &d
	}
	return s
}

const (
	catchKnown = `{"type":"object","required":["type"],"properties":{"type":{"const":"a","type":"string"}}}`
	catchNot   = `{"anyOf":[{"type":"object","properties":{"type":{"type":"string","const":"a"}},"required":["type"]}]%s}`
)

// TestFalseSchemaRefused: boolean false at a value-schema position is refused
// where it stands, naming the position, and is never read as a permissive
// shape; literal false in instance data is not a schema (row F2).
func TestFalseSchemaRefused(t *testing.T) {
	t.Parallel()
	underNot := `{"U":{"anyOf":[` + catchKnown + `,{"title":"other","type":"object","required":["type"],"properties":{"type":{"type":"string"}},` +
		`"not":` + fmt.Sprintf(catchNot, `,"properties":{"z":false}`) + `}]}}`
	for _, tt := range []struct{ name, defs, where string }{
		{"definition", `{"B":false}`, "/$defs/B:"},
		{"property", `{"S":{"type":"object","properties":{"v":false}}}`, "/$defs/S/properties/v:"},
		{"items", `{"S":{"type":"object","properties":{"v":{"type":"array","items":false}}}}`, "/$defs/S/properties/v/items:"},
		{"anyOf member", `{"U":{"anyOf":[{"title":"A","type":"string"},false]}}`, "/$defs/U/anyOf/1:"},
		{"oneOf member", `{"U":{"oneOf":[false,{"title":"A","type":"string"}]}}`, "/$defs/U/oneOf/0:"},
		{"allOf member", `{"S":{"type":"object","properties":{"v":{"allOf":[false]}}}}`, "/$defs/S/properties/v/allOf/0:"},
		{"at depth", `{"S":{"type":"object","properties":{"o":{"type":"object","properties":{"v":false}}}}}`, "/$defs/S/properties/o/properties/v:"},
		{"under additionalProperties", `{"S":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"type":"object","properties":{"v":false}}}}}}`,
			"/$defs/S/properties/m/additionalProperties/properties/v:"},
		{"under not", underNot, "/$defs/U/anyOf/1/not/properties/z:"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.where) || !strings.Contains(err.Error(), "boolean schema false") {
			t.Errorf("%s: Build = %v, want the boolean schema false refused at %s", tt.name, err, tt.where)
		}
	}
	// A fragment supplied straight to Build takes the same refusal.
	_, err := Build(context.Background(), Input{Schema: fragmentOf(t, map[string]string{"S": `{"type":"object","properties":{"v":false}}`})})
	if err == nil || !strings.Contains(err.Error(), "/$defs/S/properties/v:") || !strings.Contains(err.Error(), "boolean schema false") {
		t.Errorf("fragment: Build = %v, want the boolean schema false refused", err)
	}
	// Literal false in instance data is not a schema.
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"S":{"type":"object","properties":{"b":{"type":"boolean","default":false},`+
		`"c":{"type":"boolean","const":false},"o":{"type":"object","additionalProperties":{"type":"boolean"},"default":{"x":false}}}}}`)})
	if err != nil {
		t.Fatalf("literal false in a default and a const: %v", err)
	}
	if m.Type("S") == nil {
		t.Error("S was not built")
	}
}

// TestClosedObjectContract: additionalProperties false on an object with
// declared properties, as a definition, an inline object property and a union
// variant, builds the same model as the same schema without it: unknown keys
// are dropped on decode, and nothing is kept (row F3).
func TestClosedObjectContract(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, tmpl string }{
		{"definition", `{"D":{"type":"object","properties":{"a":{"type":"string"}}%s}}`},
		{"inline object property", `{"S":{"type":"object","properties":{"o":{"type":"object","properties":{"a":{"type":"string"}}%s}}}}`},
		{"union variant", `{"U":{"anyOf":[{"title":"A","type":"object","properties":{"k":{"const":"a","type":"string"}},"required":["k"]%[1]s},` +
			`{"title":"B","type":"object","properties":{"k":{"const":"b","type":"string"}},"required":["k"]%[1]s}]}}`},
	} {
		closed, err := Build(context.Background(), Input{Schema: schemaOf(t, fmt.Sprintf(tt.tmpl, `,"additionalProperties":false`))})
		if err != nil {
			t.Errorf("%s: closed: %v", tt.name, err)
			continue
		}
		plain, err := Build(context.Background(), Input{Schema: schemaOf(t, fmt.Sprintf(tt.tmpl, ""))})
		if err != nil {
			t.Errorf("%s: plain: %v", tt.name, err)
			continue
		}
		if a, b := shapeOf(closed), shapeOf(plain); a != b {
			t.Errorf("%s: additionalProperties false changed the model:\nclosed:\n%s\nplain:\n%s", tt.name, a, b)
		}
		for _, ty := range closed.Types {
			if ty.KeepExtra {
				t.Errorf("%s: %s keeps extra keys", tt.name, ty.Name)
			}
		}
	}
	// true keeps them (row F1's other half).
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"D":{"type":"object","properties":{"a":{"type":"string"}},"additionalProperties":true}}`)})
	if err != nil || !m.Type("D").KeepExtra {
		t.Errorf("additionalProperties true: err %v, want KeepExtra", err)
	}
}

// TestNotFalseRefused: not false is refused where it stands and at a
// catch-all, naming the location; a not of an enum of discriminator values
// still builds (row F4).
func TestNotFalseRefused(t *testing.T) {
	t.Parallel()
	other := `{"title":"other","type":"object","required":["type"],"properties":{"type":{"type":"string"}},"not":%s}`
	for _, tt := range []struct{ name, defs, want string }{
		{"on a definition", `{"D":{"type":"object","properties":{"a":{"type":"string"}},"not":false}}`, "/$defs/D/not:"},
		{"on a catch-all", `{"U":{"anyOf":[` + catchKnown + `,` + fmt.Sprintf(other, "false") + `]}}`, "/$defs/U/anyOf/1/not:"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Build = %v, want a refusal naming %s", tt.name, err, tt.want)
		}
	}
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"U":{"anyOf":[`+catchKnown+`,`+fmt.Sprintf(other, fmt.Sprintf(catchNot, ""))+`]}}`)})
	if err != nil {
		t.Fatalf("a not of discriminator values: %v", err)
	}
	if u := m.Type("U"); u.CatchAll != 1 {
		t.Errorf("U's catch-all is variant %d, want 1", u.CatchAll)
	}
}

// TestUnevaluatedFalseRefused: unevaluatedProperties false is refused at a
// catch-all and outside one; the true catch-all still builds (row F11).
func TestUnevaluatedFalseRefused(t *testing.T) {
	t.Parallel()
	catch := `{"title":"other","type":"object","required":["type"],"properties":{"type":{"type":"string"}},"not":` + fmt.Sprintf(catchNot, "") +
		`,"unevaluatedProperties":%s}`
	for _, tt := range []struct{ name, defs, want string }{
		{"at a catch-all", `{"U":{"anyOf":[` + catchKnown + `,` + fmt.Sprintf(catch, "false") + `]}}`, "/$defs/U/anyOf/1/unevaluatedProperties:"},
		{"outside one", `{"D":{"type":"object","properties":{"a":{"type":"string"}},"unevaluatedProperties":false}}`, "/$defs/D/unevaluatedProperties:"},
		{"on a property", `{"S":{"type":"object","properties":{"o":{"type":"object","unevaluatedProperties":false}}}}`, "/$defs/S/properties/o/unevaluatedProperties:"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "unevaluatedProperties: false") {
			t.Errorf("%s: Build = %v, want unevaluatedProperties false refused at %s", tt.name, err, tt.want)
		}
	}
	if _, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"U":{"anyOf":[`+catchKnown+`,`+fmt.Sprintf(catch, "true")+`]}}`)}); err != nil {
		t.Errorf("the true catch-all: %v", err)
	}
}

// TestClosedEmptyObjectNotMap: an object with no properties and
// additionalProperties false as a property, an items schema or a map value is
// refused, where it would have typed as map[string]any; as a definition it
// builds (row F13).
func TestClosedEmptyObjectNotMap(t *testing.T) {
	t.Parallel()
	closed := `{"type":"object","additionalProperties":false}`
	for _, tt := range []struct{ name, defs, where string }{
		{"property", `{"S":{"type":"object","properties":{"v":` + closed + `}}}`, "/$defs/S/properties/v:"},
		{"items", `{"S":{"type":"object","properties":{"v":{"type":"array","items":` + closed + `}}}}`, "/$defs/S/properties/v/items:"},
		{"map value", `{"S":{"type":"object","properties":{"v":{"type":"object","additionalProperties":` + closed + `}}}}`, "/$defs/S/properties/v/additionalProperties:"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.where) || !strings.Contains(err.Error(), "additionalProperties: false") {
			t.Errorf("%s: Build = %v, want the closed empty object refused at %s", tt.name, err, tt.where)
		}
	}
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"E":`+closed+`}`)})
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if k := m.Type("E").Kind; k != KindEmptyObject {
		t.Errorf("E is %v, want the empty struct", k)
	}
}

// TestRefusalOrderDeterministic: an input with two violations reports the same
// one on every run, the first in sorted definition order and then in
// subschema order (row F14).
func TestRefusalOrderDeterministic(t *testing.T) {
	t.Parallel()
	defs := `{"Z":{"type":"object","properties":{"v":false}},"A":{"type":"object","properties":{"b":false,"a":false}},"M":{"type":"object","properties":{"v":false}}}`
	var first string
	for i := range 20 {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)})
		if err == nil {
			t.Fatal("Build accepted two violations")
		}
		if i == 0 {
			first = err.Error()
			if !strings.Contains(first, "/$defs/A/properties/a:") {
				t.Fatalf("first refusal %q, want the sorted-first definition's sorted-first property", first)
			}
		}
		if err.Error() != first {
			t.Fatalf("run %d reported %q, run 0 reported %q", i, err, first)
		}
	}
}

// nullUnion is a named union whose members are a null const, a string and an
// object, in the order the schema writes them.
const nullUnion = `{"Opt":{"anyOf":[{"title":"None","const":null%s},{"title":"Text","type":"string"},` +
	`{"title":"Pair","type":"object","properties":{"a":{"type":"string"}},"required":["a"]}]}}`

// TestNullConstMember: an exact-null const member of a named union is the
// existing null variant, when every other member rejects null; an overlapping
// or unproven null branch fails Build (row F5).
func TestNullConstMember(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"", `,"type":"null"`} {
		m, err := Build(context.Background(), Input{Schema: schemaOf(t, fmt.Sprintf(nullUnion, typed))})
		if err != nil {
			t.Fatalf("typed %q: %v", typed, err)
		}
		u := m.Type("Opt")
		if u.Kind != KindUnion || len(u.Variants) != 3 {
			t.Fatalf("typed %q: Opt is %v with %d variants", typed, u.Kind, len(u.Variants))
		}
		none := u.Variants[0]
		if !none.IsNull || none.Inline == nil || none.Inline.Kind != InlineEmpty || none.FieldName != "None" {
			t.Errorf("typed %q: the null member is %+v, want the null variant None", typed, none)
		}
		if u.Variants[1].IsNull || u.Variants[2].IsNull {
			t.Errorf("typed %q: a member other than the null const is a null variant", typed)
		}
	}
	// With no const, an untyped member is no null branch: it is refused as
	// before (row F7's neighbour: absent is no constraint).
	for _, tt := range []struct{ name, defs, want string }{
		{"overlaps a type null member", `{"Opt":{"anyOf":[{"title":"None","const":null},{"title":"Nil","type":"null"},{"title":"Text","type":"string"}]}}`,
			"/$defs/Opt/anyOf/0: const null overlaps the member at /$defs/Opt/anyOf/1"},
		{"overlaps a second null const", `{"Opt":{"anyOf":[{"title":"None","const":null},{"title":"Nil","const":null},{"title":"Text","type":"string"}]}}`,
			"/$defs/Opt/anyOf/0: const null overlaps the member at /$defs/Opt/anyOf/1"},
		{"unproven member", `{"Opt":{"anyOf":[{"title":"None","const":null},{"title":"Any"},{"title":"Text","type":"string"}]}}`,
			"/$defs/Opt/anyOf/0: const null overlaps the member at /$defs/Opt/anyOf/1"},
		{"member that admits null by type list", `{"Opt":{"anyOf":[{"title":"None","const":null},{"title":"Maybe","type":["string","null"]}]}}`,
			"/$defs/Opt/anyOf/0: const null overlaps the member at /$defs/Opt/anyOf/1"},
		// Under JSON Schema 2020-12 properties and required constrain only
		// objects, so a member with no type accepts null: it is unproven.
		{"typeless member with properties", `{"Opt":{"oneOf":[{"title":"None","const":null},{"title":"Pair","properties":{"a":{"type":"string"}},"required":["a"]}]}}`,
			"/$defs/Opt/oneOf/0: const null overlaps the member at /$defs/Opt/oneOf/1"},
		{"$ref to a typeless definition with properties", `{"P":{"properties":{"a":{"type":"string"}},"required":["a"]},` +
			`"Opt":{"oneOf":[{"title":"None","const":null},{"title":"Pair","$ref":"#/$defs/P"}]}}`,
			"/$defs/Opt/oneOf/0: const null overlaps the member at /$defs/Opt/oneOf/1"},
		{"with a $ref", `{"X":{"type":"string"},"Opt":{"anyOf":[{"title":"None","const":null,"$ref":"#/$defs/X"},{"title":"Text","type":"integer"}]}}`,
			"/$defs/Opt/anyOf/0:"},
		{"with an enum", `{"Opt":{"anyOf":[{"title":"None","const":null,"enum":["a"]},{"title":"Text","type":"integer"}]}}`, "/$defs/Opt/anyOf/0:"},
		{"with a type other than null", `{"Opt":{"anyOf":[{"title":"None","const":null,"type":"string"},{"title":"Text","type":"integer"}]}}`, "/$defs/Opt/anyOf/0:"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Build = %v, want %q", tt.name, err, tt.want)
		}
	}
	// An absent const is no constraint, and a non-null const is its own variant kind.
	if _, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"Opt":{"anyOf":[{"title":"Text","type":"string"},{"title":"Pair","type":"object","properties":{"a":{"type":"string"}},"required":["a"]}]}}`)}); err != nil {
		t.Errorf("no const: %v", err)
	}
}

// TestNullDefaultPlacement: default null on an optional direct nullable
// pointer field of a named object is supported and generates no default code;
// a non-nullable field, a required field and a nullable type constrained to a
// non-null const are refused (row F6).
func TestNullDefaultPlacement(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"Opts":{"type":"object","properties":{`+
		`"note":{"type":["string","null"],"default":null},"ref":{"anyOf":[{"$ref":"#/$defs/Leaf"},{"type":"null"}],"default":null}}},`+
		`"Leaf":{"type":"object","properties":{"x":{"type":"string"}}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range m.Type("Opts").Fields {
		if f.Type.Kind != RefPointer || f.Default != nil || f.Required {
			t.Errorf("%s: type %s, default %v, required %v; want an optional pointer with no default code", f.Key, f.Type, f.Default, f.Required)
		}
		for _, line := range f.Doc {
			if strings.Contains(line, "Defaults to") {
				t.Errorf("%s: documents a default: %q", f.Key, line)
			}
		}
	}
	for _, tt := range []struct{ name, defs, want string }{
		{"non-nullable string", `{"O":{"type":"object","properties":{"s":{"type":"string","default":null}}}}`, "/$defs/O/properties/s:"},
		{"required nullable", `{"O":{"type":"object","properties":{"s":{"type":["string","null"],"default":null}},"required":["s"]}}`, "/$defs/O/properties/s:"},
		{"nullable constrained to a const", `{"O":{"type":"object","properties":{"s":{"type":["string","null"],"const":"x","default":null}}}}`, "/$defs/O/properties/s:"},
		{"nullable enum without null", `{"O":{"type":"object","properties":{"s":{"type":["string","null"],"enum":["a"],"default":null}}}}`, "/$defs/O/properties/s:"},
		{"nullable object without a pointer type", `{"O":{"type":"object","properties":{"s":{"type":["object","null"],"default":null}}}}`, "/$defs/O/properties/s:"},
		{"on a definition", `{"D":{"type":["string","null"],"default":null}}`, "/$defs/D:"},
		{"below a nested object", `{"O":{"type":"object","properties":{"n":{"type":"object","properties":{"s":{"type":["string","null"],"default":null}}}}}}`,
			"/$defs/O/properties/n/properties/s:"},
		{"in an inline variant", `{"U":{"anyOf":[{"title":"A","type":"object","properties":{"k":{"const":"a","type":"string"},"s":{"type":["string","null"],"default":null}},"required":["k"]},` +
			`{"title":"B","type":"object","properties":{"k":{"const":"b","type":"string"}},"required":["k"]}]}}`, "/$defs/U/anyOf/0/properties/s:"},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "default") {
			t.Errorf("%s: Build = %v, want a default refusal at %s", tt.name, err, tt.want)
		}
	}
	// No default at all, and a non-null default, are unchanged.
	for _, defs := range []string{
		`{"O":{"type":"object","properties":{"s":{"type":["string","null"]}}}}`,
		`{"O":{"type":"object","properties":{"s":{"type":"string","default":"x"}}}}`,
	} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)}); err != nil {
			t.Errorf("%s: %v", defs, err)
		}
	}
}

// TestNullPlacementsRefused: const null and default null anywhere but the
// supported placements, and an exact-null member beside another assertion, are
// refused with the keyword location, through loaded input, direct Build and a
// definition copied by load.DeepCopyDefinition (row F12).
func TestNullPlacementsRefused(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, defs, want string }{
		{"standalone null const definition", `{"N":{"const":null}}`, "/$defs/N:"},
		{"typed standalone null const definition", `{"N":{"type":"null","const":null}}`, "/$defs/N:"},
		{"null const property", `{"S":{"type":"object","properties":{"v":{"const":null}}}}`, "/$defs/S/properties/v:"},
		{"null const items", `{"S":{"type":"object","properties":{"v":{"type":"array","items":{"const":null}}}}}`, "/$defs/S/properties/v/items:"},
		{"null const map value", `{"S":{"type":"object","properties":{"v":{"type":"object","additionalProperties":{"const":null}}}}}`, "/$defs/S/properties/v/additionalProperties:"},
		{"null const in a property's own anyOf", `{"S":{"type":"object","properties":{"v":{"anyOf":[{"type":"string"},{"const":null}]}}}}`, "/$defs/S/properties/v/anyOf/1:"},
		{"null default on a required field", `{"S":{"type":"object","properties":{"v":{"type":["string","null"],"default":null}},"required":["v"]}}`, "/$defs/S/properties/v:"},
		{"null default on a definition", `{"D":{"type":["string","null"],"default":null}}`, "/$defs/D:"},
		{"null const with $ref", `{"X":{"type":"string"},"U":{"anyOf":[{"title":"N","const":null,"$ref":"#/$defs/X"},{"type":"integer","title":"I"}]}}`, "/$defs/U/anyOf/0:"},
		{"null const with enum", `{"U":{"anyOf":[{"title":"N","const":null,"enum":["a"]},{"type":"integer","title":"I"}]}}`, "/$defs/U/anyOf/0:"},
	}
	for _, tt := range cases {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s, loaded: Build = %v, want a refusal at %s", tt.name, err, tt.want)
		}
		raw := map[string]string{}
		var top map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tt.defs), &top); err != nil {
			t.Fatal(err)
		}
		for k, v := range top {
			raw[k] = string(v)
		}
		// Direct Build of a fragment, and of a deep copy of it.
		frag := fragmentOf(t, raw)
		if _, err := Build(context.Background(), Input{Schema: frag}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s, direct: Build = %v, want a refusal at %s", tt.name, err, tt.want)
		}
		cp := &load.Schema{Defs: map[string]*load.Definition{}}
		for name, d := range frag.Defs {
			cp.Defs[name] = load.DeepCopyDefinition(d)
		}
		if _, err := Build(context.Background(), Input{Schema: cp}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s, copied: Build = %v, want a refusal at %s (a copy lost the keyword's presence)", tt.name, err, tt.want)
		}
	}
	// Absent keywords and non-null values are unchanged.
	for _, defs := range []string{
		`{"S":{"type":"object","properties":{"v":{"type":"string","const":"x"}}}}`,
		`{"S":{"type":"object","properties":{"v":{"type":"string","default":"x"}}}}`,
	} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)}); err != nil {
			t.Errorf("%s: %v", defs, err)
		}
	}
}
