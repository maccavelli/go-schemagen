package model

import (
	"context"
	"encoding/json"
	"fmt"
	"go/token"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/util"
	"github.com/maccavelli/go-schemagen/load"
)

// testDecoding registers, for these tests only, one x- keyword per field of
// load.Decoding, as a plug-in's extensions would (SM16).
var testDecoding = load.Extensions{
	"x-default-on-error":   func(d *load.Definition, _ json.RawMessage) error { d.Decoding.DefaultOnError = true; return nil },
	"x-skip-invalid-items": func(d *load.Definition, _ json.RawMessage) error { d.Decoding.SkipInvalidItems = true; return nil },
	"x-default-on-null":    func(d *load.Definition, _ json.RawMessage) error { d.Decoding.DefaultOnNull = true; return nil },
}

// schemaOf decodes a JSON object of definitions into a schema, with the
// test's decoding keywords registered.
func schemaOf(t *testing.T, defs string) *load.Schema {
	t.Helper()
	s, err := load.ParseSchema(context.Background(), []byte(`{"$defs":`+defs+`}`), testDecoding)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestClassifyOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		def  string
		want Kind
	}{
		{`{"type":"string","enum":["a"]}`, KindEnum},
		{`{"oneOf":[{"const":"a"},{"const":"b"}]}`, KindStringConstUnion},
		{`{"anyOf":[{"type":"string","const":"a"},{"type":"string"}]}`, KindOpenEnum},
		{`{"anyOf":[{"type":"string"},{"type":"integer"}]}`, KindUnion},
		{`{"oneOf":[{"type":"string"},{"type":"integer"}]}`, KindUnion},
		{`{"type":"object","properties":{"a":{"type":"string"}}}`, KindObject},
		{`{"type":["integer","null"]}`, KindPrimitive},
		{`{"type":"object"}`, KindEmptyObject},
		{`{"type":"array","items":{"type":"string"}}`, KindAny},
		{`true`, KindAny},
	}
	for _, tt := range tests {
		var d load.Definition
		if err := json.Unmarshal([]byte(tt.def), &d); err != nil {
			t.Fatal(err)
		}
		if got := classify(&d); got != tt.want {
			t.Errorf("classify(%s) = %v, want %v", tt.def, got, tt.want)
		}
	}
	if got := classify(nil); got != KindNone {
		t.Errorf("classify(nil) = %v", got)
	}
}

// FuzzExportedName checks that a field name the model accepts is an exported
// identifier that a second pass leaves unchanged.
func FuzzExportedName(f *testing.F) {
	for _, s := range []string{"UX", "URLValue", "mcpServerHTTP", "aBC", "foo_bar", "a-b", "2fa", "_meta", "", "ü", "x1y2"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		name, err := fieldName("T", raw)
		if err != nil {
			return
		}
		if !token.IsIdentifier(name) || !token.IsExported(name) {
			t.Fatalf("fieldName(%q) = %q, not an exported identifier", raw, name)
		}
		if again := util.ToExportedField(name); again != name {
			t.Fatalf("fieldName(%q) = %q, but a second pass gives %q", raw, name, again)
		}
	})
}

// TestNestedNameExhausted requires a nested struct or an inline variant whose
// every candidate name is taken, up to the thousandth, to be refused by name.
func TestNestedNameExhausted(t *testing.T) {
	t.Parallel()
	taken := func(base string, defs map[string]*load.Definition) {
		defs[base] = &load.Definition{Type: "string"}
		defs[base+"Inline"] = &load.Definition{Type: "string"}
		for i := 2; i < 1000; i++ {
			defs[fmt.Sprintf("%sInline%d", base, i)] = &load.Definition{Type: "string"}
		}
	}
	inline := &load.Definition{Type: "object", Properties: map[string]*load.Definition{"x": {Type: "string"}}}
	tests := []struct {
		name string
		defs map[string]*load.Definition
		want string
	}{
		{"nested struct", map[string]*load.Definition{"Outer": {Type: "object", Properties: map[string]*load.Definition{"inner": inline}}},
			`Outer.properties.inner: Outer: no unique nested type name for "inner"`},
		{"inline variant", map[string]*load.Definition{"U": {AnyOf: []*load.Definition{
			{Title: "Box", Type: "object", Properties: map[string]*load.Definition{"x": {Type: "string"}}},
			{Title: "Bag", Type: "object", Properties: map[string]*load.Definition{"y": {Type: "string"}}}}}},
			`U: no unique nested type name for "Box"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := map[string]string{"nested struct": "OuterInner", "inline variant": "UBox"}[tt.name]
			taken(base, tt.defs)
			_, err := Build(context.Background(), Input{Schema: &load.Schema{Defs: tt.defs}})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %s", err, tt.want)
			}
		})
	}
}
