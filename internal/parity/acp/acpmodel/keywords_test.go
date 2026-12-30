package acpmodel

import (
	"context"
	"testing"
)

// TestNoOmitemptyOnStructValues requires no struct-valued field to carry
// omitempty, which encoding/json never applies to a struct.
func TestNoOmitemptyOnStructValues(t *testing.T) {
	t.Parallel()
	if got := structValueFields(committedModel(t)); len(got) != 0 {
		t.Errorf("struct-valued fields with omitempty: %v", got)
	}
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{
		"Obj":{"type":"object","properties":{"a":{"type":"string"}}},
		"Uni":{"oneOf":[{"title":"S","type":"string"},{"title":"I","type":"integer"}]},
		"T":{"type":"object","properties":{
			"obj":{"allOf":[{"$ref":"#/$defs/Obj"}]},
			"uni":{"allOf":[{"$ref":"#/$defs/Uni"}]},
			"inner":{"type":"object","properties":{"b":{"type":"string"}}},
			"s":{"type":"string"}}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if got := structValueFields(m); len(got) != 0 {
		t.Errorf("synthetic struct-valued fields with omitempty: %v", got)
	}
	for _, f := range m.Type("T").Fields {
		if f.Key == "s" && f.Tag != "s,omitempty" {
			t.Errorf("optional string tag %q", f.Tag)
		}
	}
}
