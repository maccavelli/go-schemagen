package model

import (
	"context"
	"strings"
	"testing"
)

// TestCatchAllNeedsNot requires the schema's not before a value-less variant
// counts as the catch-all.
func TestCatchAllNeedsNot(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"U":{"anyOf":[
		{"type":"object","required":["type"],"properties":{"type":{"const":"a","type":"string"}}},
		{"title":"loose","type":"object","required":["type"],"properties":{"type":{"type":"string"}}}]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	u := m.Type("U")
	if u.CatchAll != -1 || !u.HasUnknown || !u.Variants[1].KeyLess {
		t.Errorf("CatchAll %d HasUnknown %v KeyLess %v; want -1 true true", u.CatchAll, u.HasUnknown, u.Variants[1].KeyLess)
	}
}

func TestUnionClassRefusals(t *testing.T) {
	t.Parallel()
	const known = `{"type":"object","required":["type"],"properties":{"type":{"const":"a","type":"string"}}}`
	const other = `{"title":"other","type":"object","required":["type"],"properties":{"type":{"type":"string"}},"not":{"anyOf":[{"type":"object","properties":{"type":{"type":"string","const":"a"}},"required":["type"]}]}}`
	tests := []struct {
		name, defs string
		want       []string
	}{
		{"two catch-alls", `{"U":{"anyOf":[` + known + `,` + other + `,` + strings.Replace(other, `"other"`, `"other2"`, 1) + `]}}`, []string{"U variant 3", "variant 2 is already the catch-all"}},
		{"array variant in a discriminated union", `{"U":{"anyOf":[` + known + `,{"title":"list","type":"array","items":{"type":"string"}}]}}`,
			[]string{"U variant 2", `discriminated by "type" must be an object`}},
		{"variant field named Unknown", `{"U":{"oneOf":[{"type":"object","required":["type"],"properties":{"type":{"const":"unknown","type":"string"}}},` + known + `]}}`,
			[]string{"U:", "takes the field Unknown"}},
		{"catch-all property named extra", `{"U":{"anyOf":[` + known + `,{"title":"other","type":"object","required":["type"],
			"properties":{"type":{"type":"string"},"extra":{"type":"string"}},"not":{"anyOf":[{"type":"object","properties":{"type":{"type":"string","const":"a"}},"required":["type"]}]}}]}}`, []string{"U variant 2", `property "extra" becomes field Extra`}},
		{"catch-all excluding no value", `{"U":{"anyOf":[` + known + `,` + strings.Replace(other, `"not":{"anyOf":[{"type":"object","properties":{"type":{"type":"string","const":"a"}},"required":["type"]}]}`, `"not":{"required":["type"]}`, 1) + `]}}`,
			[]string{"U variant 2", `the catch-all's not excludes no value of "type"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Build(context.Background(), Input{Schema: schemaOf(t, tt.defs)})
			if err == nil {
				t.Fatal("Build accepted the schema")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}
