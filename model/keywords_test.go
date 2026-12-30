package model

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// TestKeywordRegistryMatchesLoader requires the registry to give a treatment
// to exactly the keywords load.Definition declares.
func TestKeywordRegistryMatchesLoader(t *testing.T) {
	t.Parallel()
	var declared []string
	rt := reflect.TypeFor[load.Definition]()
	for field := range rt.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name != "" && name != "-" {
			declared = append(declared, name)
		}
	}
	slices.Sort(declared)
	if got := slices.Sorted(maps.Keys(keywords)); !slices.Equal(got, declared) {
		t.Errorf("registry:\n%v\nload.Definition:\n%v", got, declared)
	}
	for k, tr := range keywords {
		if tr == 0 {
			t.Errorf("keyword %q has no treatment", k)
		}
	}
}

func TestUnknownNumericFormat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, prop string
		want       string
	}{
		{"integer", `{"type":"integer","format":"int128"}`, `T.properties.n: format "int128" on integer has no Go type`},
		{"number", `{"type":["number","null"],"format":"decimal"}`, `T.properties.n: format "decimal" on number has no Go type`},
		{"array item", `{"type":"array","items":{"type":"integer","format":"u64"}}`, `T.properties.n.items: format "u64" on integer has no Go type`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"T":{"type":"object","properties":{"n":`+tt.prop+`}}}`)})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want one containing %q", err, tt.want)
			}
		})
	}
	// A string format is an annotation.
	if _, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"T":{"type":"object","properties":{"n":{"type":"string","format":"email"}}}}`)}); err != nil {
		t.Errorf("string format refused: %v", err)
	}
}

// TestNumericFormatTypes requires each numeric format to give its Go type, to
// a required property, an optional one, an array item, a named primitive, and
// a union variant.
func TestNumericFormatTypes(t *testing.T) {
	t.Parallel()
	cases := []struct{ typ, format, want string }{
		{"integer", "", "int64"}, {"integer", "int", "int64"}, {"integer", "int8", "int8"}, {"integer", "int16", "int16"},
		{"integer", "int32", "int32"}, {"integer", "int64", "int64"}, {"integer", "uint", "uint64"}, {"integer", "uint8", "uint8"},
		{"integer", "uint16", "uint16"}, {"integer", "uint32", "uint32"}, {"integer", "uint64", "uint64"},
		{"number", "", "float64"}, {"number", "float", "float32"}, {"number", "double", "float64"},
	}
	for _, c := range cases {
		node := `{"type":"` + c.typ + `"`
		if c.format != "" {
			node += `,"format":"` + c.format + `"`
		}
		node += "}"
		m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{
			"N":`+node+`,
			"T":{"type":"object","required":["r"],"properties":{"r":`+node+`,"o":`+node+`,
				"n":{"type":["`+c.typ+`","null"]`+strings.TrimPrefix(strings.TrimSuffix(node, "}"), `{"type":"`+c.typ+`"`)+`},
				"m":{"anyOf":[`+node+`,{"type":"null"}]},
				"a":{"type":"array","items":`+node+`}}},
			"U":{"anyOf":[{"title":"num",`+strings.TrimPrefix(node, "{")+`,{"type":"string","title":"str"}]}}`)})
		if err != nil {
			t.Fatalf("%s %q: %v", c.typ, c.format, err)
		}
		got := map[string]string{}
		for _, f := range m.Type("T").Fields {
			got[f.Key] = f.Type.String()
		}
		// An optional property is a value with omitempty; only a nullable one is a pointer.
		want := map[string]string{"r": c.want, "o": c.want, "n": "*" + c.want, "m": "*" + c.want, "a": "[]" + c.want}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %q: property %s is %s, want %s", c.typ, c.format, k, got[k], w)
			}
		}
		if u := m.Type("N").Underlying; u == nil || u.String() != c.want {
			t.Errorf("%s %q: named primitive is %v, want %s", c.typ, c.format, u, c.want)
		}
		if in := m.Type("U").Variants[0].Inline; in == nil || in.Type.String() != c.want {
			t.Errorf("%s %q: variant is %+v, want %s", c.typ, c.format, in, c.want)
		}
	}
}

// TestSkipInvalidItemsNeedsAnArray requires skip-invalid-items decoding on a
// node that is not an array to be refused.
func TestSkipInvalidItemsNeedsAnArray(t *testing.T) {
	t.Parallel()
	_, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"T":{"type":"object","properties":{
		"n":{"type":"string","x-skip-invalid-items":true}}}}`)})
	if want := `T.properties.n: skip-invalid-items decoding on string, not an array`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want one containing %q", err, want)
	}
	if _, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"T":{"type":"object","properties":{
		"n":{"type":["array","null"],"items":{"type":"string"},"x-skip-invalid-items":true}}}}`)}); err != nil {
		t.Errorf("nullable array refused: %v", err)
	}
}
