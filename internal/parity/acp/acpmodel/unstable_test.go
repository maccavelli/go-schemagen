package acpmodel

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
)

// TestUnstableEntries requires the fields and variants of a stable type that
// the merge's Changes name as added to be marked unstable, and no other: not
// a changed property's field, a changed entry's variant, nor the fields of a
// type the merge did not replace. Moved from the engine's model tests with
// the marks themselves (0001-MADR, SM14).
func TestUnstableEntries(t *testing.T) {
	t.Parallel()
	prov := &acpload.Provenance{Changes: map[string]*acpload.Changes{
		"Caps":   {AddedProperties: []string{"n"}, ChangedProperties: []string{"b"}},
		"Update": {AddedEntries: []int{1}, ChangedEntries: []int{2}},
	}}
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{
		"Caps":{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"},"n":{"type":"string"}}},
		"Other":{"type":"object","properties":{"n":{"type":"string"}}},
		"Update":{"discriminator":{"propertyName":"kind"},"oneOf":[
			{"type":"object","properties":{"kind":{"const":"one","type":"string"}}},
			{"type":"object","properties":{"kind":{"const":"new","type":"string"}}},
			{"type":"object","properties":{"kind":{"const":"two","type":"string"}}}]}}`), Provenance: prov})
	if err != nil {
		t.Fatal(err)
	}
	for _, ty := range []string{"Caps", "Other"} {
		for _, f := range m.Type(ty).Fields {
			if want := ty == "Caps" && f.Key == "n"; m.UnstableField(f) != want {
				t.Errorf("%s.%s: unstable = %v, want %v", ty, f.Key, m.UnstableField(f), want)
			}
		}
	}
	for i, v := range m.Type("Update").Variants {
		if want := i == 1; m.UnstableVariant(v) != want {
			t.Errorf("Update variant %d (%s): unstable = %v, want %v", i, v.DiscValue, m.UnstableVariant(v), want)
		}
	}
}

// TestHalfLinkedDefinitionIgnored requires a definition with x-method but no
// x-side, or the reverse, to link to no method, whatever its name. Moved from
// the engine's model tests with ACP's keywords (0001-MADR, SM16).
func TestHalfLinkedDefinitionIgnored(t *testing.T) {
	t.Parallel()
	for _, defs := range []string{`{"Thing":{"type":"object","x-method":"a/b"}}`, `{"Thing":{"type":"object","x-side":"agent"}}`} {
		if _, err := Build(context.Background(), Input{Schema: schemaOf(t, defs)}); err != nil {
			t.Errorf("%s: %v", defs, err)
		}
	}
}

func TestUnstableMarking(t *testing.T) {
	t.Parallel()
	notice := []string{"**UNSTABLE**", "", "This capability is not part of the spec yet, and may be removed or changed at any point."}
	prov := &acpload.Provenance{
		UnstableDefs:  map[string]bool{"Fresh": true, "Described": true, "Marked": true, "NewRequest": true, "NewResponse": true},
		UnstableWires: map[string]bool{"x/new": true},
	}
	m, err := Build(context.Background(), Input{
		Meta: &acpload.Meta{AgentMethods: map[string]string{"new": "x/new", "old": "x/old"}},
		Schema: schemaOf(t, `{
			"Fresh":{"type":"string"},
			"Described":{"type":"string","description":"Described."},
			"Marked":{"type":"string","description":"**UNSTABLE**\n\nAlready."},
			"Old":{"type":"string","description":"Old."},
			"NewRequest":{"type":"object","x-side":"agent","x-method":"x/new","description":"New."},
			"NewResponse":{"type":"object","x-side":"agent","x-method":"x/new"},
			"OldRequest":{"type":"object","x-side":"agent","x-method":"x/old","description":"Old method."},
			"OldResponse":{"type":"object","x-side":"agent","x-method":"x/old"}}`),
		Provenance: prov,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		doc  []string
	}{
		{"Fresh", notice},
		{"Described", append(slices.Clone(notice), "", "Described.")},
		{"Marked", []string{"**UNSTABLE**", "", "Already."}},
		{"Old", []string{"Old."}},
	} {
		ty := m.Type(tt.name)
		if !slices.Equal(ty.Doc, tt.doc) {
			t.Errorf("%s doc:\n got %q\nwant %q", tt.name, ty.Doc, tt.doc)
		}
		if m.UnstableType(ty) != prov.UnstableDefs[tt.name] {
			t.Errorf("%s: unstable = %v", tt.name, m.UnstableType(ty))
		}
	}
	byWire := map[string]*Method{}
	for _, mi := range m.AgentMethods {
		byWire[mi.Wire] = mi
	}
	if got, want := byWire["x/new"].Doc, append(slices.Clone(notice), "", "New."); !slices.Equal(got, want) {
		t.Errorf("x/new doc:\n got %q\nwant %q", got, want)
	}
	if got := byWire["x/old"].Doc; !slices.Equal(got, []string{"Old method."}) {
		t.Errorf("x/old doc: %q", got)
	}
}

// TestUnstableEntriesOfCommittedSchema pins, on the schema in the repository,
// what the unstable schema adds to or changes in the stable definitions the
// merge replaces (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, G2 and
// G10): ten fields, two properties whose default changes, and six variants;
// since 0059-MADR-promote-stable-subagents-and-plan-operations.md, D3 and the
// owner's second answer to its Q2, eight fields, two properties whose default
// changes, and one variant.
func TestUnstableEntriesOfCommittedSchema(t *testing.T) {
	t.Parallel()
	in := committedInput(t)
	m, err := Build(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	var replaced, changed, changedEntries, fields, variants []string
	for name, c := range in.Provenance.Changes {
		replaced = append(replaced, name)
		for _, key := range c.ChangedProperties {
			changed = append(changed, name+"."+key)
		}
		for _, i := range c.ChangedEntries {
			changedEntries = append(changedEntries, name+"["+strconv.Itoa(i)+"]")
		}
	}
	for _, ty := range m.Types {
		for _, f := range ty.Fields {
			if m.UnstableField(f) {
				fields = append(fields, ty.Name+"."+f.Name)
			}
		}
		for _, v := range ty.Variants {
			if m.UnstableVariant(v) {
				variants = append(variants, ty.Name+"."+v.FieldName+" "+v.TypeName)
			}
		}
	}
	for _, tt := range []struct {
		what      string
		got, want []string
	}{
		{"replaced definitions", replaced, []string{"AgentCapabilities", "ClientCapabilities", "InitializeResponse",
			"McpCapabilities", "McpServer", "PromptResponse", "SessionCapabilities"}},
		{"changed properties", changed, []string{"AgentCapabilities.mcpCapabilities", "InitializeResponse.agentCapabilities"}},
		{"changed union entries", changedEntries, nil},
		{"unstable fields", fields, []string{"AgentCapabilities.Nes", "AgentCapabilities.PositionEncoding", "AgentCapabilities.Providers",
			"ClientCapabilities.Nes", "ClientCapabilities.PositionEncodings", "McpCapabilities.Acp", "PromptResponse.Usage",
			"SessionCapabilities.Fork"}},
		{"unstable variants", variants, []string{"McpServer.Acp McpServerAcpInline"}},
	} {
		slices.Sort(tt.got)
		if !slices.Equal(tt.got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.what, tt.got, tt.want)
		}
	}
}
