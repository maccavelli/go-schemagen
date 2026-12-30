package acpmodel

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/model"
)

// committedInput is the schema in the repository as the generator reads it,
// by acpload.Committed, with its provenance and the ACP protocol table: the
// manifest's model, which the SDK ships, not the live unstable schema's
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G18).
func committedInput(t *testing.T) Input {
	t.Helper()
	meta, schema, prov, err := acpload.Committed(context.Background(), filepath.Join("..", "testdata", "sdk", "schema"))
	if err != nil {
		t.Fatal(err)
	}
	return Input{Meta: meta, Schema: schema, Provenance: prov, Protocol: &ACP}
}

// committedModel builds the model of the schema in the repository.
func committedModel(t *testing.T) *Model {
	t.Helper()
	in := committedInput(t)
	m, err := Build(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestUnionClassesOfCommittedSchema checks the classes of
// 0011-PLAN-wire-fixes.md, W1, against the schema in the repository.
func TestUnionClassesOfCommittedSchema(t *testing.T) {
	t.Parallel()
	m := committedModel(t)
	var closed, catchAll, defaulted, keyLess, withUnknown []string
	catchAllTypes := map[string]string{}
	for _, ty := range m.Types {
		if ty.Kind != model.KindUnion {
			continue
		}
		if ty.DiscKey == "" {
			if ty.CatchAll != -1 || ty.HasUnknown {
				t.Errorf("%s has no discriminator but CatchAll %d HasUnknown %v", ty.Name, ty.CatchAll, ty.HasUnknown)
			}
			continue
		}
		hasKeyLess := false
		for _, v := range ty.Variants {
			if v.KeyLess {
				hasKeyLess = true
				keyLess = append(keyLess, ty.Name+"."+v.TypeName)
			}
		}
		switch {
		case ty.CatchAll >= 0:
			catchAll = append(catchAll, ty.Name)
			v := ty.Variants[ty.CatchAll]
			catchAllTypes[ty.Name] = v.TypeName
			if v.Inline == nil || !v.Inline.KeepExtra {
				t.Errorf("%s: catch-all %s does not keep extra keys", ty.Name, v.TypeName)
			}
		case hasKeyLess:
			defaulted = append(defaulted, ty.Name)
		default:
			closed = append(closed, ty.Name)
		}
		if ty.HasUnknown {
			withUnknown = append(withUnknown, ty.Name)
		}
	}
	check := func(what string, got, want []string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", what, got, want)
		}
	}
	check("closed", closed, []string{"ContentBlock", "PlanUpdateContent", "RequestPermissionOutcome", "SessionConfigOption", "SessionUpdate",
		"ToolCallContent", "UnstableNesSuggestion"})
	check("with a catch-all", catchAll, []string{"CreateElicitationRequest", "CreateElicitationResponse", "ElicitationPropertySchema",
		"IdleStateUpdate", "MultiSelectItems", "StateUpdate"})
	check("defaulted", defaulted, []string{"AuthMethod", "McpServer", "SetSessionConfigOptionRequest", "UnstableMcpServer"})
	check("key-less variants", keyLess, []string{"AuthMethod.AuthMethodAgent", "IdleStateUpdate.IdleStateUpdateNone", "McpServer.McpServerStdio",
		"MultiSelectItems.TitledMultiSelectItems", "SetSessionConfigOptionRequest.SetSessionConfigOptionValueId", "UnstableMcpServer.McpServerStdio"})
	check("with Unknown", withUnknown, slices.Sorted(slices.Values(append(slices.Clone(closed), defaulted...))))
	for union, other := range catchAllTypes {
		if !strings.HasSuffix(other, "Other") {
			t.Errorf("%s: catch-all is %s", union, other)
		}
	}
}

// TestFitKeysOfCommittedSchema requires each variant of a discriminated union
// to list its required keys other than the discriminator, in schema order,
// and no variant of another union to list any.
func TestFitKeysOfCommittedSchema(t *testing.T) {
	t.Parallel()
	m := committedModel(t)
	want := map[string][]string{
		"ContentBlock.Text":                     {"text"},
		"ContentBlock.Image":                    {"data", "mimeType"},
		"SessionUpdate.SessionInfoUpdate":       nil,
		"SessionUpdate.ToolCallUpdate":          {"toolCallId"},
		"RequestPermissionOutcome.Cancelled":    nil,
		"RequestPermissionOutcome.Selected":     {"optionId"},
		"AuthMethod.Agent":                      {"id", "name"},
		"IdleStateUpdate.None":                  nil,
		"IdleStateUpdate.Other":                 nil,
		"CreateElicitationRequest.Url":          {"elicitationId", "url"},
		"SetSessionConfigOptionRequest.ValueId": {"value"},
	}
	seen := 0
	for _, ty := range m.Types {
		if ty.Kind != model.KindUnion {
			continue
		}
		for _, v := range ty.Variants {
			if v.Skip {
				continue
			}
			if ty.DiscKey == "" {
				if v.FitKeys != nil {
					t.Errorf("%s.%s: FitKeys %v in a union without a discriminator", ty.Name, v.FieldName, v.FitKeys)
				}
				continue
			}
			rest := slices.DeleteFunc(slices.Clone(v.Required), func(k string) bool { return k == ty.DiscKey })
			if !slices.Equal(v.FitKeys, rest) {
				t.Errorf("%s.%s: FitKeys %v, want %v", ty.Name, v.FieldName, v.FitKeys, rest)
			}
			if w, ok := want[ty.Name+"."+v.FieldName]; ok {
				seen++
				if !slices.Equal(v.FitKeys, w) {
					t.Errorf("%s.%s: FitKeys %v, want %v", ty.Name, v.FieldName, v.FitKeys, w)
				}
			}
		}
	}
	if seen != len(want) {
		t.Errorf("found %d of the %d listed variants", seen, len(want))
	}
}

// TestDiscriminatorExemptOnDecode requires every inline variant of a
// discriminated union to exempt the discriminator from its required keys, and
// no $ref variant's own type to require it, since a payload placed without
// the discriminator decodes through the variant's type.
func TestDiscriminatorExemptOnDecode(t *testing.T) {
	t.Parallel()
	m := committedModel(t)
	inline, named := 0, 0
	for _, ty := range m.Types {
		if ty.Kind != model.KindUnion {
			continue
		}
		for _, v := range ty.Variants {
			if v.Skip {
				continue
			}
			switch {
			case v.Inline != nil:
				inline++
				if v.Inline.Exempt != ty.DiscKey {
					t.Errorf("%s.%s: Exempt %q, want %q", ty.Name, v.FieldName, v.Inline.Exempt, ty.DiscKey)
				}
			case ty.DiscKey != "":
				named++
				for _, f := range m.Type(v.TypeName).Fields {
					if f.Key == ty.DiscKey && f.Required {
						t.Errorf("%s: variant type %s requires the discriminator %q", ty.Name, v.TypeName, ty.DiscKey)
					}
				}
			}
		}
	}
	if inline == 0 || named == 0 {
		t.Errorf("checked %d inline and %d named variants", inline, named)
	}
}
