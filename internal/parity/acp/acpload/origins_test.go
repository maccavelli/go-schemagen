package acpload

import (
	"maps"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// TestMergeOrigins requires Provenance.Origins to name, for each merged
// definition that is not the stable one as it is, the file and key it was
// copied from: a stable definition the unstable schema changed, a definition
// only the unstable schema has, and a copy renamed with the Unstable prefix.
func TestMergeOrigins(t *testing.T) {
	t.Parallel()
	str := func() *load.Definition { return &load.Definition{Type: "string"} }
	obj := func(props map[string]*load.Definition) *load.Definition {
		return &load.Definition{Type: "object", Properties: props}
	}
	stableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"old": "x/old"}}
	stableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"OldRequest":  {Type: "object", Extensions: Link("agent", "x/old"), Properties: map[string]*load.Definition{"s": ref("Shared")}},
		"OldResponse": {Type: "object", Extensions: Link("agent", "x/old")},
		"Shared":      obj(map[string]*load.Definition{"a": str()}),
		"Kept":        str(),
	}}
	unstableMeta := &Meta{Version: 1, AgentMethods: map[string]string{"old": "x/old", "new": "x/new"}}
	unstableSchema := &load.Schema{Defs: map[string]*load.Definition{
		"OldRequest":  {Type: "object", Extensions: Link("agent", "x/old"), Properties: map[string]*load.Definition{"s": ref("Shared")}},
		"OldResponse": {Type: "object", Extensions: Link("agent", "x/old")},
		"Shared":      obj(map[string]*load.Definition{"a": str(), "b": str()}),
		"Kept":        str(),
		"NewRequest":  {Type: "object", Extensions: Link("agent", "x/new"), Properties: map[string]*load.Definition{"e": ref("Extra")}},
		"NewResponse": {Type: "object", Extensions: Link("agent", "x/new")},
		"Extra":       obj(map[string]*load.Definition{"z": str()}),
	}}
	_, schema, prov, err := MergeStableAndUnstable(stableMeta, stableSchema, unstableMeta, unstableSchema)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]load.Origin{
		"Shared":              {File: UnstableSchemaFile, Key: "Shared"},
		"UnstableNewRequest":  {File: UnstableSchemaFile, Key: "NewRequest"},
		"UnstableNewResponse": {File: UnstableSchemaFile, Key: "NewResponse"},
		"UnstableExtra":       {File: UnstableSchemaFile, Key: "Extra"},
	}
	if !maps.Equal(prov.Origins, want) {
		t.Errorf("Origins = %v, want %v", prov.Origins, want)
	}
	for name := range schema.Defs {
		if _, ok := want[name]; !ok && schema.Defs[name] != stableSchema.Defs[name] {
			t.Errorf("%s has no origin but is not the stable definition", name)
		}
	}
}
