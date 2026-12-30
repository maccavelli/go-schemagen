package model

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// TestRenderDefaults requires each case of the default renderer to give the
// Go value decoding the default gives: nothing for a zero value, a literal,
// a constant, a composite of written-out items, new of a pointer's value,
// and a raw value's JSON (0019-PLAN-idioms-performance.md, D3). A null
// default is no default, so null is tested as an item.
func TestRenderDefaults(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{
		"Mode":{"type":"string","enum":["auto","manual"]},
		"Inner":{"type":"object","properties":{"x":{"type":"boolean","default":false},"n":{"type":["integer","null"],"format":"int32"}}},
		"Opts":{"type":"object","properties":{
			"off":{"type":"boolean","default":false},
			"on":{"type":"boolean","default":true},
			"empty":{"type":"string","default":""},
			"name":{"type":"string","default":"auto"},
			"zeroN":{"type":"integer","format":"int32","default":0},
			"n":{"type":"integer","format":"int32","default":3},
			"f":{"type":"number","format":"double","default":1.5},
			"mode":{"allOf":[{"$ref":"#/$defs/Mode"}],"default":"manual"},
			"inner":{"allOf":[{"$ref":"#/$defs/Inner"}],"default":{"n":null}},
			"labels":{"type":"object","additionalProperties":{"type":"string"},"default":{}},
			"pairs":{"type":"object","additionalProperties":{"type":"boolean"},"default":{"b":false,"a":true}},
			"list":{"type":"array","items":{"type":"string"},"default":[]},
			"names":{"type":"array","items":{"type":"string"},"default":["a",""]},
			"inners":{"type":"array","items":{"$ref":"#/$defs/Inner"},"default":[{}]},
			"title":{"type":["string","null"],"default":"x"},
			"count":{"type":["integer","null"],"format":"int32","default":3},
			"modeP":{"anyOf":[{"$ref":"#/$defs/Mode"},{"type":"null"}],"default":"auto"},
			"raw":{"description":"Anything.","default":{"a":1}},
			"raws":{"type":"array","items":{"description":"Anything."},"default":[null,1]}}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	str := func(s string) Value { return Value{Kind: ValueString, Text: s} }
	// An optional default other than its zero value, which the schema
	// admits, is a pointer's, so an explicit zero value is sent
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G6); mode's
	// enumeration excludes "", so it keeps its type.
	ptr := func(typ string, v Value) Value { return Value{Kind: ValuePointer, Type: Named(typ), Items: []Value{v}} }
	for _, tt := range []struct {
		key  string
		want Value
	}{
		{"off", Value{}},
		{"on", ptr(GoBool, Value{Kind: ValueBool, Text: "true"})},
		{"empty", Value{}},
		{"name", ptr("string", str(`"auto"`))},
		{"zeroN", Value{}},
		{"n", ptr(goInt32, Value{Kind: ValueNumber, Text: "3"})},
		{"f", ptr(goFloat64, Value{Kind: ValueNumber, Text: "1.5"})},
		{"mode", Value{Kind: ValueConst, Text: "ModeManual"}},
		{"inner", Value{}},
		{"labels", Value{Kind: ValueMap, Type: wrap(RefMap, Named("string"))}},
		{"pairs", Value{Kind: ValueMap, Type: wrap(RefMap, Named(GoBool)), Keys: []string{"a", "b"},
			Items: []Value{{Kind: ValueBool, Text: "true"}, {Kind: ValueBool, Text: "false"}}}},
		{"list", Value{Kind: ValueSlice, Type: wrap(RefSlice, Named("string"))}},
		{"names", Value{Kind: ValueSlice, Type: wrap(RefSlice, Named("string")), Items: []Value{str(`"a"`), str(`""`)}}},
		{"inners", Value{Kind: ValueSlice, Type: wrap(RefSlice, Named("Inner")), Items: []Value{{Kind: ValueStruct}}}},
		{"title", Value{Kind: ValuePointer, Type: Named("string"), Items: []Value{str(`"x"`)}}},
		{"count", Value{Kind: ValuePointer, Type: Named(goInt32), Items: []Value{{Kind: ValueNumber, Text: "3"}}}},
		{"modeP", Value{Kind: ValuePointer, Type: Named("Mode"), Items: []Value{{Kind: ValueConst, Text: "ModeAuto"}}}},
		{"raw", Value{Kind: ValueRaw, Type: rawJSON(), Text: `{"a":1}`}},
		{"raws", Value{Kind: ValueSlice, Type: wrap(RefSlice, rawJSON()),
			Items: []Value{{Kind: ValueRaw, Type: rawJSON(), Text: "null"}, {Kind: ValueRaw, Type: rawJSON(), Text: "1"}}}},
	} {
		f := fieldByKey(t, m.Type("Opts").Fields, tt.key)
		if f.Default == nil {
			t.Errorf("%s: no default", tt.key)
			continue
		}
		if got := f.Default.Value; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: default %s renders %+v, want %+v", tt.key, f.Default.JSON, got, tt.want)
		}
	}
}

// TestRenderDefaultsRefuses requires a default no rule renders to be refused,
// naming the definition and the property.
func TestRenderDefaultsRefuses(t *testing.T) {
	t.Parallel()
	const defs = `"U":{"oneOf":[{"title":"S","type":"string"},{"title":"I","type":"integer"}]},
		"Inner":{"type":"object","required":["id"],"properties":{"id":{"type":"string"},"x":{"type":"boolean","default":false}}},
		"Loose":{"type":"object","properties":{"x":{"type":"boolean","default":true}}},`
	for _, tt := range []struct{ name, prop, want string }{
		{"union", `{"allOf":[{"$ref":"#/$defs/U"}],"default":"s"}`, `Opts.p: default "s": no Go value of U, a union, is rendered`},
		{"union item", `{"type":"array","items":{"$ref":"#/$defs/U"},"default":["s"]}`, `Opts.p: default ["s"]: item 0: no Go value of U, a union, is rendered`},
		{"non-zero struct", `{"allOf":[{"$ref":"#/$defs/Inner"}],"default":{"id":"a"}}`, "Opts.p: default {\"id\":\"a\"}: Inner.id is not the zero struct"},
		{"a field's non-zero default", `{"allOf":[{"$ref":"#/$defs/Loose"}],"default":{}}`, "Opts.p: default {}: Loose.x is not the zero struct"},
		{"no required key", `{"allOf":[{"$ref":"#/$defs/Inner"}],"default":{"x":false}}`, `Opts.p: default {"x":false}: Inner lacks the required key "id"`},
	} {
		_, err := Build(context.Background(), Input{Schema: schemaOf(t, `{`+defs+`"Opts":{"type":"object","properties":{"p":`+tt.prop+`}}}`)})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want one containing %q", tt.name, err, tt.want)
		}
	}
}

// TestPointerScalarDefaultOfGoFloat requires an optional number field whose
// default is a float64, as a definition written as a Go value holds it rather
// than the loader's json.Number, to be a pointer's like the loaded one, so its
// zero value can be sent (0049-MADR, G6; row S50).
func TestPointerScalarDefaultOfGoFloat(t *testing.T) {
	t.Parallel()
	s := schemaOf(t, `{"Opts":{"type":"object","properties":{"f":{"type":"number","format":"double","default":1.5}}}}`)
	s.Defs["Opts"].Properties["f"].Default = 1.5
	m, err := Build(context.Background(), Input{Schema: s})
	if err != nil {
		t.Fatal(err)
	}
	f := fieldByKey(t, m.Type("Opts").Fields, "f")
	want := Value{Kind: ValuePointer, Type: Named(goFloat64), Items: []Value{{Kind: ValueNumber, Text: "1.5"}}}
	if f.Type.Kind != RefPointer || f.Default == nil || !reflect.DeepEqual(f.Default.Value, want) {
		t.Errorf("field f: type %+v, default %+v; want a pointer type and %+v", f.Type, f.Default, want)
	}
}
