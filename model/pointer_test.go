package model

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// TestRefusalPointers: the refusals of rows F2, F4 to F6 and F11 to F13 name
// the position as a JSON Pointer from the top of the schema, prefixed with the
// source name (Input.File) when one is supplied, and by "#" alone when not
// (docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md,
// "Issue #1": the error format). A key with a slash or a tilde is escaped as
// the pointer syntax requires.
func TestRefusalPointers(t *testing.T) {
	t.Parallel()
	closed := `{"type":"object","additionalProperties":false}`
	other := `{"title":"other","type":"object","required":["type"],"properties":{"type":{"type":"string"}},"not":%s}`
	catch := `{"title":"other","type":"object","required":["type"],"properties":{"type":{"type":"string"}},"not":` + fmt.Sprintf(catchNot, "") +
		`,"unevaluatedProperties":false}`
	cases := []struct{ name, defs, ptr, text string }{
		// F2: the boolean schema false at each value-schema position.
		{"F2 definition", `{"B":false}`, "/$defs/B", "boolean schema false"},
		{"F2 property", `{"S":{"type":"object","properties":{"v":false}}}`, "/$defs/S/properties/v", "boolean schema false"},
		{"F2 property with a slash and a tilde", `{"S":{"type":"object","properties":{"a/b~c":false}}}`, "/$defs/S/properties/a~1b~0c", "boolean schema false"},
		{"F2 items", `{"S":{"type":"object","properties":{"v":{"type":"array","items":false}}}}`, "/$defs/S/properties/v/items", "boolean schema false"},
		{"F2 anyOf member", `{"U":{"anyOf":[{"title":"A","type":"string"},false]}}`, "/$defs/U/anyOf/1", "boolean schema false"},
		{"F2 oneOf member", `{"U":{"oneOf":[false,{"title":"A","type":"string"}]}}`, "/$defs/U/oneOf/0", "boolean schema false"},
		{"F2 allOf member", `{"S":{"type":"object","properties":{"v":{"allOf":[false]}}}}`, "/$defs/S/properties/v/allOf/0", "boolean schema false"},
		{"F2 under additionalProperties", `{"S":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"type":"object","properties":{"v":false}}}}}}`,
			"/$defs/S/properties/m/additionalProperties/properties/v", "boolean schema false"},
		// F4: not false.
		{"F4 definition", `{"D":{"type":"object","properties":{"a":{"type":"string"}},"not":false}}`, "/$defs/D/not", "not: false"},
		{"F4 catch-all", `{"U":{"anyOf":[` + catchKnown + `,` + fmt.Sprintf(other, "false") + `]}}`, "/$defs/U/anyOf/1/not", "not: false"},
		// F5 and F12: const null.
		{"F5 standalone", `{"N":{"const":null}}`, "/$defs/N", "const null"},
		{"F5 property", `{"S":{"type":"object","properties":{"v":{"const":null}}}}`, "/$defs/S/properties/v", "const null"},
		{"F5 beside $ref", `{"X":{"type":"string"},"U":{"anyOf":[{"title":"N","const":null,"$ref":"#/$defs/X"},{"type":"integer","title":"I"}]}}`, "/$defs/U/anyOf/0", "const null"},
		{"F5 beside a type", `{"U":{"anyOf":[{"title":"N","const":null,"type":"string"},{"type":"integer","title":"I"}]}}`, "/$defs/U/anyOf/0", "const null"},
		{"F5 beside an enum", `{"U":{"anyOf":[{"title":"N","const":null,"enum":["a"]},{"type":"integer","title":"I"}]}}`, "/$defs/U/anyOf/0", "const null"},
		{"F5 overlap", `{"Opt":{"anyOf":[{"title":"None","const":null},{"title":"Nil","type":"null"},{"title":"Text","type":"string"}]}}`, "/$defs/Opt/anyOf/0", "/$defs/Opt/anyOf/1"},
		{"F5 overlap in oneOf", `{"Opt":{"oneOf":[{"title":"Text","type":"string"},{"title":"Any"},{"title":"None","const":null}]}}`, "/$defs/Opt/oneOf/2", "/$defs/Opt/oneOf/1"},
		// F6 and F12: default null.
		{"F6 non-nullable", `{"O":{"type":"object","properties":{"s":{"type":"string","default":null}}}}`, "/$defs/O/properties/s", "default null"},
		{"F6 required", `{"O":{"type":"object","properties":{"s":{"type":["string","null"],"default":null}},"required":["s"]}}`, "/$defs/O/properties/s", "default null"},
		{"F6 definition", `{"D":{"type":["string","null"],"default":null}}`, "/$defs/D", "default null"},
		{"F6 nested", `{"O":{"type":"object","properties":{"n":{"type":"object","properties":{"s":{"type":["string","null"],"default":null}}}}}}`,
			"/$defs/O/properties/n/properties/s", "default null"},
		// F11: unevaluatedProperties false.
		{"F11 catch-all", `{"U":{"anyOf":[` + catchKnown + `,` + catch + `]}}`, "/$defs/U/anyOf/1/unevaluatedProperties", "unevaluatedProperties: false"},
		{"F11 definition", `{"D":{"type":"object","properties":{"a":{"type":"string"}},"unevaluatedProperties":false}}`, "/$defs/D/unevaluatedProperties", "unevaluatedProperties: false"},
		// F13: a closed object with no properties where it would type as a map.
		{"F13 property", `{"S":{"type":"object","properties":{"v":` + closed + `}}}`, "/$defs/S/properties/v", "additionalProperties: false"},
		{"F13 items", `{"S":{"type":"object","properties":{"v":{"type":"array","items":` + closed + `}}}}`, "/$defs/S/properties/v/items", "additionalProperties: false"},
		{"F13 map value", `{"S":{"type":"object","properties":{"v":{"type":"object","additionalProperties":` + closed + `}}}}`,
			"/$defs/S/properties/v/additionalProperties", "additionalProperties: false"},
	}
	for _, tt := range cases {
		for _, file := range []string{"", "api/schema.json"} {
			in := Input{Schema: schemaOf(t, tt.defs), File: file}
			_, err := Build(context.Background(), in)
			want := file + "#" + tt.ptr + ": "
			if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), tt.text) {
				t.Errorf("%s, file %q: Build = %v, want %q and %q", tt.name, file, err, want, tt.text)
			}
			if err != nil && file == "" && strings.Contains(err.Error(), "api/schema.json") {
				t.Errorf("%s: an error with no source names one: %v", tt.name, err)
			}
		}
	}
}

// TestRefusalPointerDirectFragment: a fragment built without ParseSchema takes
// the same pointer, with the source name.
func TestRefusalPointerDirectFragment(t *testing.T) {
	t.Parallel()
	frag := fragmentOf(t, map[string]string{"S": `{"type":"object","properties":{"v":false}}`})
	_, err := Build(context.Background(), Input{Schema: frag, File: "frag.json"})
	if want := "frag.json#/$defs/S/properties/v: "; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("fragment: Build = %v, want %q", err, want)
	}
}

// TestOnlyConstReadsEveryField: onlyConst accepts exactly {"const": value}
// and refuses a schema that adds any one annotation or keyword, so removing
// one of its comparisons fails here, not only a new field of load.Definition
// (TestDefinitionFieldsCovered). The one exception is the boolean-schema
// comparison (!isBool): it is unobservable, because a boolean schema cannot
// carry a const, so Const == value already refuses it.
func TestOnlyConstReadsEveryField(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, def string
		value     string
		want      bool
	}{
		{"bare const", `{"const":"a"}`, "a", true},
		{"another value", `{"const":"b"}`, "a", false},
		{"description", `{"const":"a","description":"d"}`, "a", false},
		{"title", `{"const":"a","title":"T"}`, "a", false},
		{"deprecated", `{"const":"a","deprecated":true}`, "a", false},
		{"x-open-enum", `{"const":"a","x-open-enum":true}`, "a", false},
		{"decoding", `{"const":"a","x-default-on-error":true}`, "a", false},
		{"$ref", `{"const":"a","$ref":"#/$defs/X"}`, "a", false},
		{"type", `{"const":"a","type":"string"}`, "a", false},
		{"enum", `{"const":"a","enum":["a"]}`, "a", false},
	} {
		s := schemaOf(t, `{"X":{"type":"string"},"S":{"type":"object","properties":{"k":`+tt.def+`}}}`)
		p := s.Defs["S"].Properties["k"]
		if got := onlyConst(p, tt.value); got != tt.want {
			t.Errorf("%s: onlyConst = %v, want %v", tt.name, got, tt.want)
		}
	}

	// A plug-in extension may set Decoding and drop its own x- key, so that
	// refSiblings reports no kept keyword and only the Decoding comparison
	// can refuse the schema.
	dropping := load.Extensions{
		"x-default-on-error": func(d *load.Definition, _ json.RawMessage) error {
			d.Decoding.DefaultOnError = true
			delete(d.Extensions, "x-default-on-error")
			return nil
		},
	}
	s, err := load.ParseSchema(context.Background(), []byte(`{"$defs":{"S":{"type":"object","properties":{"k":{"const":"a","x-default-on-error":true}}}}}`), dropping)
	if err != nil {
		t.Fatal(err)
	}
	p := s.Defs["S"].Properties["k"]
	if p.Decoding == (load.Decoding{}) || len(p.Extensions) != 0 {
		t.Fatalf("setup: decoding %+v, extensions %v: want Decoding set and no kept key", p.Decoding, p.Extensions)
	}
	if onlyConst(p, "a") {
		t.Errorf("decoding set by an extension that drops its key: onlyConst = true, want false")
	}
}

// TestDefinitionFieldsCovered: every field of load.Definition is either read
// by onlyConst, which decides that a schema is exactly {"const": value}, or
// listed here as ignored with the reason. A field added to Definition fails
// this test until it is placed, so onlyConst cannot silently accept a schema
// that carries a new keyword.
func TestDefinitionFieldsCovered(t *testing.T) {
	t.Parallel()
	checked := map[string]string{
		"Ref": "onlyConst: p.Ref", "Const": "onlyConst: p.Const", "constSet": "onlyConst: refSiblings reports the const keyword",
		"Description": "onlyConst: p.Description", "Title": "onlyConst: p.Title", "Deprecated": "onlyConst: p.Deprecated",
		"XOpenEnum": "onlyConst: p.XOpenEnum", "Decoding": "onlyConst: p.Decoding",
		"Type": "onlyConst: refSiblings", "Properties": "onlyConst: refSiblings", "Required": "onlyConst: refSiblings",
		"Enum": "onlyConst: refSiblings", "Items": "onlyConst: refSiblings", "AnyOf": "onlyConst: refSiblings",
		"OneOf": "onlyConst: refSiblings", "AllOf": "onlyConst: refSiblings", "Default": "onlyConst: refSiblings",
		"defaultSet": "onlyConst: refSiblings reports the default keyword", "Discriminator": "onlyConst: refSiblings",
		"Format": "onlyConst: refSiblings", "Minimum": "onlyConst: refSiblings", "Maximum": "onlyConst: refSiblings",
		"MinLength": "onlyConst: refSiblings", "MinItems": "onlyConst: refSiblings", "If": "onlyConst: refSiblings",
		"Then": "onlyConst: refSiblings", "AdditionalProperties": "onlyConst: refSiblings", "Not": "onlyConst: refSiblings",
		"UnevaluatedProperties": "onlyConst: refSiblings", "Extensions": "onlyConst: refSiblings reports a kept x- keyword",
		"boolSchema": "onlyConst: BoolSchema",
	}
	// Fields onlyConst deliberately does not read, each with its reason. None
	// today.
	ignored := map[string]string{}
	seen := map[string]bool{}
	for f := range reflect.TypeFor[load.Definition]().Fields() {
		seen[f.Name] = true
		_, isChecked := checked[f.Name]
		_, isIgnored := ignored[f.Name]
		if !isChecked && !isIgnored {
			t.Errorf("load.Definition.%s is neither read by onlyConst nor listed as ignored: place it in this test, and in onlyConst if it is a keyword", f.Name)
		}
		if isChecked && isIgnored {
			t.Errorf("load.Definition.%s is listed as both checked and ignored", f.Name)
		}
	}
	for name := range checked {
		if !seen[name] {
			t.Errorf("%s is listed as checked but load.Definition has no such field", name)
		}
	}
	for name := range ignored {
		if !seen[name] {
			t.Errorf("%s is listed as ignored but load.Definition has no such field", name)
		}
	}
}
