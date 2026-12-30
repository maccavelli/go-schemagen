package acpload

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
	"github.com/maccavelli/go-schemagen/model"
)

// schemaChildren lists the subschemas of a raw schema node: property values,
// items, additionalProperties, not, unevaluatedProperties, and the members of
// anyOf, oneOf, and allOf. Keyword values that are not schemas are skipped.
func schemaChildren(node map[string]any) []map[string]any {
	var out []map[string]any
	add := func(v any) {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	if props, ok := node["properties"].(map[string]any); ok {
		for _, k := range slices.Sorted(maps.Keys(props)) {
			add(props[k])
		}
	}
	for _, k := range []string{"items", "additionalProperties", "not", "unevaluatedProperties"} {
		add(node[k])
	}
	for _, k := range []string{"anyOf", "oneOf", "allOf"} {
		if list, ok := node[k].([]any); ok {
			for _, v := range list {
				add(v)
			}
		}
	}
	return out
}

// primaryTypeOf is the first non-null type of a raw schema node.
func primaryTypeOf(node map[string]any) string {
	switch v := node["type"].(type) {
	case string:
		return v
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && s != model.SchemaTypeNull {
				return s
			}
		}
	}
	return ""
}

// TestCommittedSchemaKeywordsRegistered requires every keyword used by a
// schema node of the committed schema files to be one the engine's loader
// declares or one of ACP's registered keywords, every format on an integer or
// number node to have a Go type, and both files to parse with ACP's keywords.
// Moved from the engine's model tests with ACP's keywords (0001-MADR, SM16).
func TestCommittedSchemaKeywordsRegistered(t *testing.T) {
	t.Parallel()
	declared := map[string]bool{}
	for f := range reflect.TypeFor[load.Definition]().Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			declared[name] = true
		}
	}
	numberFormats := map[string]bool{"": true, "float": true, "double": true}
	used := map[string]int{}
	for _, file := range []string{StableSchemaFile, UnstableSchemaFile} {
		b, err := os.ReadFile(filepath.Join("..", "testdata", "sdk", "schema", file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := load.ParseSchema(context.Background(), b, Extensions); err != nil {
			t.Errorf("%s does not parse with ACP's keywords: %v", file, err)
		}
		var doc struct {
			Defs map[string]map[string]any `json:"$defs"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		var walk func(path string, node map[string]any)
		walk = func(path string, node map[string]any) {
			for k := range node {
				used[k]++
				if !declared[k] && Extensions[k] == nil {
					t.Errorf("%s %s: keyword %q is not registered", file, path, k)
				}
			}
			if f, ok := node["format"].(string); ok {
				switch primaryTypeOf(node) {
				case "integer":
					if model.IntegerFormats[f] == "" {
						t.Errorf("%s %s: format %q has no Go type", file, path, f)
					}
				case "number":
					if !numberFormats[f] {
						t.Errorf("%s %s: format %q has no Go type", file, path, f)
					}
				}
			}
			for _, c := range schemaChildren(node) {
				walk(path+".", c)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(doc.Defs)) {
			walk(name, doc.Defs[name])
		}
	}
	for _, k := range []string{"x-side", "x-method", "x-docs-ignore"} {
		if used[k] == 0 {
			t.Errorf("no node uses %s; the case no longer reaches ACP's keywords", k)
		}
	}
}
