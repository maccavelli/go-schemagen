package load

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseSchemaRejectsUnknownKeywords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, schema string
		want         []string
	}{
		{
			name:   "top level of a definition",
			schema: `{"$defs":{"A":{"type":"object"},"B":{"type":"string","x-new":1}}}`,
			want:   []string{`definition "B"`, `unknown field "x-new"`},
		},
		{
			name:   "nested in a property",
			schema: `{"$defs":{"C":{"type":"object","properties":{"p":{"type":"string","x-nested":true}}}}}`,
			want:   []string{`definition "C"`, `unknown field "x-nested"`},
		},
		{
			name:   "an unknown keyword that is not an extension",
			schema: `{"$defs":{"D":{"type":"string","pattern2":"x"}}}`,
			want:   []string{`definition "D"`, `unknown field "pattern2"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseSchema(context.Background(), []byte(tt.schema), nil)
			if err == nil {
				t.Fatal("parsed a schema with an unknown keyword")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

func TestParseSchemaKeepsModeledKeywords(t *testing.T) {
	t.Parallel()
	s, err := ParseSchema(context.Background(), []byte(`{"$schema":"x","$defs":{"N":{"type":"integer","format":"uint64","minimum":0,"maximum":9},
		"M":{"type":"object","additionalProperties":{"type":"string"},"not":{"required":["a"]},"unevaluatedProperties":false},
		"S":{"type":"string","minLength":1}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	n, m := s.Defs["N"], s.Defs["M"]
	if n.Format != "uint64" || n.Minimum == nil || *n.Minimum != "0" || n.Maximum == nil || *n.Maximum != "9" {
		t.Errorf("N decoded as %+v", n)
	}
	if m.AdditionalProperties == nil || m.AdditionalProperties.Type != "string" || m.Not == nil || m.UnevaluatedProperties == nil {
		t.Errorf("M decoded as %+v", m)
	}
	if ml := s.Defs["S"].MinLength; ml == nil || *ml != 1 {
		t.Errorf("S.MinLength = %v", ml)
	}
}

// TestExtensionsRegistered pins SM16: a plug-in's registered x- keyword reaches
// its Extension once per node, with its compacted value, at every depth; the
// Extension may keep or drop its entry and set the node's decoding; an
// unregistered keyword is refused at the top of a definition and nested; an
// Extension's error is returned naming the definition and the keyword.
func TestExtensionsRegistered(t *testing.T) {
	t.Parallel()
	var seen []string
	ext := Extensions{
		"x-lenient": func(d *Definition, raw json.RawMessage) error {
			seen = append(seen, string(raw))
			d.Decoding.DefaultOnError = true
			return nil
		},
		"x-drop": func(d *Definition, raw json.RawMessage) error {
			delete(d.Extensions, "x-drop")
			return nil
		},
		"x-fail": func(*Definition, json.RawMessage) error { return errors.New("planted") },
	}
	s, err := ParseSchema(context.Background(), []byte(`{"$defs":{"T":{"type":"object","x-lenient": [ 1 , 2 ],"x-drop":true,
		"properties":{"p":{"type":"string","x-lenient":"a"},"q":{"type":"string"}}}}}`), ext)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []string{`[1,2]`, `"a"`}) {
		t.Errorf("the extension saw %q, want each node's compacted value once, the definition first", seen)
	}
	tdef := s.Defs["T"]
	if !tdef.Decoding.DefaultOnError || !tdef.Properties["p"].Decoding.DefaultOnError || tdef.Properties["q"].Decoding.DefaultOnError {
		t.Errorf("decoding: T %+v, p %+v, q %+v", tdef.Decoding, tdef.Properties["p"].Decoding, tdef.Properties["q"].Decoding)
	}
	if got := string(tdef.Extensions["x-lenient"]); got != `[1,2]` {
		t.Errorf("T's kept entry = %q", got)
	}
	if _, ok := tdef.Extensions["x-drop"]; ok {
		t.Error("the dropped entry is still there")
	}
	if tdef.Properties["q"].Extensions != nil {
		t.Errorf("q has extensions %v, want none", tdef.Properties["q"].Extensions)
	}
	for _, tt := range []struct{ schema, want string }{
		{`{"$defs":{"U":{"type":"string","x-other":1}}}`, `definition "U": json: unknown field "x-other"`},
		{`{"$defs":{"V":{"type":"array","items":{"type":"string","x-other":1}}}}`, `definition "V": json: unknown field "x-other"`},
		{`{"$defs":{"W":{"type":"string","x-fail":1}}}`, `definition "W": x-fail: planted`},
	} {
		if _, err := ParseSchema(context.Background(), []byte(tt.schema), ext); err == nil || err.Error() != tt.want {
			t.Errorf("ParseSchema(%s) = %v, want %q", tt.schema, err, tt.want)
		}
	}
}

// TestDefaultKeepsDigits pins row S50 at the loader: a default's numbers are
// json.Number with the schema's own digits, at every depth, and null is no
// default.
func TestDefaultKeepsDigits(t *testing.T) {
	t.Parallel()
	s, err := ParseSchema(context.Background(), []byte(`{"$defs":{"T":{"type":"object","properties":{
		"big":{"type":"integer","format":"uint64","default":9223372036854775808},
		"list":{"type":"array","items":{"type":"integer"},"default":[9007199254740993,1.5e300]},
		"null":{"type":["string","null"],"default":null}}}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	props := s.Defs["T"].Properties
	if got := props["big"].Default; got != json.Number("9223372036854775808") {
		t.Errorf("big's default = %#v", got)
	}
	if got := props["list"].Default; !reflect.DeepEqual(got, []any{json.Number("9007199254740993"), json.Number("1.5e300")}) {
		t.Errorf("list's default = %#v", got)
	}
	if got := props["null"].Default; got != nil {
		t.Errorf("null's default = %#v, want nil", got)
	}
	// "default": null is present and holds nil; an absent keyword is neither
	// (row F6 of the 0005 MADR).
	if !props["null"].HasDefault() {
		t.Error("null's default is reported absent; \"default\": null is present")
	}
	if props["big"].HasConst() || props["null"].HasConst() {
		t.Error("a property without const reports one")
	}
	bare := s.Defs["T"]
	if bare.HasDefault() || bare.HasConst() {
		t.Error("T has neither keyword")
	}
}

// TestConstPresence pins that "const": null is present with the value nil,
// beside an absent const and a const of another value, at every depth (row F5
// of the 0005 MADR), and that a copy keeps the presence (row F12).
func TestConstPresence(t *testing.T) {
	t.Parallel()
	s, err := ParseSchema(context.Background(), []byte(`{"$defs":{"U":{"anyOf":[
		{"title":"None","const":null},{"title":"Typed","type":"null","const":null},
		{"title":"Str","const":"a"},{"title":"Free","type":"string"}]}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ has, null bool }{{true, true}, {true, true}, {true, false}, {false, false}} {
		for name, d := range map[string]*Definition{"parsed": s.Defs["U"].AnyOf[i], "copied": DeepCopyDefinition(s.Defs["U"].AnyOf[i])} {
			if d.HasConst() != want.has || (d.HasConst() && d.Const == nil) != want.null {
				t.Errorf("member %d, %s: HasConst %v, Const %#v; want present %v, null %v", i, name, d.HasConst(), d.Const, want.has, want.null)
			}
		}
	}
	if s.Defs["U"].HasConst() {
		t.Error("U has no const")
	}
	d := DeepCopyDefinition(s.Defs["U"].AnyOf[0])
	d.Default, d.defaultSet = nil, true
	if !d.HasDefault() {
		t.Error("a default of null set by hand is reported absent")
	}
	d.ClearDefault()
	if d.HasDefault() {
		t.Error("ClearDefault left the default present")
	}
}

// TestPresenceEscapedKeys pins that a keyword written with a JSON escape is the
// same keyword: const and default presence, the default's number text (row
// S50) and a registered x- keyword read an escaped spelling exactly as the
// plain one (rows F5, F6 and F12 of the 0005 MADR; found in the review of EH1
// pass 1, the byte pre-check of splitNode read only the plain spelling).
func TestPresenceEscapedKeys(t *testing.T) {
	t.Parallel()
	ext := Extensions{"x-lenient": func(*Definition, json.RawMessage) error { return nil }}
	nullConst := func(d *Definition) string {
		if !d.HasConst() || d.Const != nil {
			return fmt.Sprintf("HasConst %v, Const %#v; want present and null", d.HasConst(), d.Const)
		}
		return ""
	}
	for _, tt := range []struct {
		name, plain, escaped string
		problem              func(d *Definition) string
	}{
		{"const null", `{"N":{"const":null}}`, `{"N":{"\u0063onst":null}}`, nullConst},
		{"const null, key escaped in the upper hex digits", `{"N":{"const":null}}`, `{"N":{"c\u006Fnst":null}}`, nullConst},
		{"default null", `{"N":{"type":"string","default":null}}`, `{"N":{"type":"string","\u0064efault":null}}`, func(d *Definition) string {
			if !d.HasDefault() || d.Default != nil {
				return fmt.Sprintf("HasDefault %v, Default %#v; want present and null", d.HasDefault(), d.Default)
			}
			return ""
		}},
		{"default number text", `{"N":{"type":"number","default":1.50}}`, `{"N":{"type":"number","\u0064efault":1.50}}`, func(d *Definition) string {
			if n, ok := d.Default.(json.Number); !ok || n != "1.50" {
				return fmt.Sprintf("Default %#v; want json.Number 1.50, the schema's own digits", d.Default)
			}
			return ""
		}},
		{"extension", `{"N":{"type":"string","x-lenient":[1, 2]}}`, `{"N":{"type":"string","\u0078-lenient":[1, 2]}}`, func(d *Definition) string {
			if got := string(d.Extensions["x-lenient"]); got != `[1,2]` {
				return fmt.Sprintf("Extensions[x-lenient] = %q; want the compacted [1,2]", got)
			}
			return ""
		}},
	} {
		for form, in := range map[string]string{"plain": tt.plain, "escaped": tt.escaped} {
			s, err := ParseSchema(context.Background(), []byte(`{"$defs":`+in+`}`), ext)
			if err != nil {
				t.Errorf("%s, %s: %v", tt.name, form, err)
				continue
			}
			if p := tt.problem(s.Defs["N"]); p != "" {
				t.Errorf("%s, %s: %s", tt.name, form, p)
			}
		}
	}
}

// TestDeepCopyDefinitionCoversEveryField fails when a field of Definition is
// left out of the fixture, or when deepCopyDefinition shares a pointer, map,
// or slice field with its input.
func TestDeepCopyDefinitionCoversEveryField(t *testing.T) {
	t.Parallel()
	lo, hi, n, b := json.Number("0"), json.Number("9"), 1, true
	child := func() *Definition { return &Definition{Type: "string"} }
	orig := &Definition{
		Description:           "d",
		Type:                  []any{"string", "null"},
		Properties:            map[string]*Definition{"p": child()},
		Required:              []string{"p"},
		Enum:                  []any{"a"},
		Items:                 child(),
		Ref:                   "#/$defs/X",
		AnyOf:                 []*Definition{child()},
		OneOf:                 []*Definition{child()},
		AllOf:                 []*Definition{child()},
		Title:                 "t",
		Const:                 "c",
		Default:               "x",
		Discriminator:         &Discriminator{PropertyName: "type"},
		Format:                "uint64",
		Minimum:               &lo,
		Maximum:               &hi,
		MinLength:             &n,
		MinItems:              &n,
		If:                    child(),
		Then:                  child(),
		AdditionalProperties:  child(),
		Not:                   child(),
		UnevaluatedProperties: child(),
		Deprecated:            true,
		XOpenEnum:             true,
		Extensions:            map[string]json.RawMessage{"x-k": json.RawMessage(`1`)},
		Decoding:              Decoding{DefaultOnError: true, SkipInvalidItems: true, DefaultOnNull: true},
		boolSchema:            &b,
		constSet:              true,
		defaultSet:            true,
	}
	ov := reflect.ValueOf(orig).Elem()
	for i := range ov.NumField() {
		if ov.Field(i).IsZero() {
			t.Errorf("the fixture leaves %s zero; set it so its copy is checked", ov.Type().Field(i).Name)
		}
	}
	cp := DeepCopyDefinition(orig)
	if !reflect.DeepEqual(orig, cp) {
		t.Fatal("the copy differs from the original")
	}
	cv := reflect.ValueOf(cp).Elem()
	for i := range ov.NumField() {
		switch ov.Field(i).Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice:
			if ov.Field(i).Pointer() == cv.Field(i).Pointer() {
				t.Errorf("%s is shared between the original and the copy", ov.Type().Field(i).Name)
			}
		}
	}
}

// TestDeepCopySharesNothing pins row S52: a change to any JSON value of the
// copy, Type, Const, Default, an Enum element or an extension's bytes, at any
// depth, leaves the original as it was.
func TestDeepCopySharesNothing(t *testing.T) {
	t.Parallel()
	orig := &Definition{
		Type:       []any{"object", "null"},
		Const:      map[string]any{"k": []any{"v"}},
		Default:    map[string]any{"list": []any{json.Number("1")}},
		Enum:       []any{map[string]any{"a": "b"}, []any{"c"}},
		Extensions: map[string]json.RawMessage{"x-k": json.RawMessage(`[1]`)},
	}
	want := &Definition{
		Type:       []any{"object", "null"},
		Const:      map[string]any{"k": []any{"v"}},
		Default:    map[string]any{"list": []any{json.Number("1")}},
		Enum:       []any{map[string]any{"a": "b"}, []any{"c"}},
		Extensions: map[string]json.RawMessage{"x-k": json.RawMessage(`[1]`)},
	}
	cp := DeepCopyDefinition(orig)
	cp.Type.([]any)[0] = "changed"
	cp.Const.(map[string]any)["k"].([]any)[0] = "changed"
	cp.Default.(map[string]any)["list"].([]any)[0] = json.Number("2")
	cp.Enum[0].(map[string]any)["a"] = "changed"
	cp.Enum[1].([]any)[0] = "changed"
	cp.Extensions["x-k"][1] = '2'
	if !reflect.DeepEqual(orig, want) {
		t.Errorf("a change to the copy reached the original: %+v", orig)
	}
}
