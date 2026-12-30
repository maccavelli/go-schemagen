package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// The tests of the plug-in seam: rows S47 and SM01 to SM05 of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md.

// TestBuildWithoutPlugin builds a schema with no plug-in: every type is
// built, no rule applies, an object named like a message gets no Validate
// of its own, and every type's origin cites Input.File (SM01).
func TestBuildWithoutPlugin(t *testing.T) {
	t.Parallel()
	m, err := Build(context.Background(), Input{File: "types.json", Schema: schemaOf(t, `{
"PingMessage":{"type":"object","properties":{"id":{"type":"string"}}},
"Color":{"type":"string","enum":["red","blue"]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Types) != 2 || m.Type("PingMessage").Kind != KindObject || m.Type("Color").Kind != KindEnum {
		t.Fatalf("types = %v, want PingMessage an object and Color an enum", m.Types)
	}
	if m.Validates("PingMessage") {
		t.Error("PingMessage validates with no plug-in; only a plug-in's ValidateAlways gives it a Validate")
	}
	for _, ty := range m.Types {
		if ty.Origin != (load.Origin{File: "types.json", Key: ty.Name}) {
			t.Errorf("%s: origin %+v, want types.json and its own name", ty.Name, ty.Origin)
		}
	}
	if m.Ext != nil {
		t.Errorf("Ext = %v with no plug-in, want nil", m.Ext)
	}
}

// TestValidateAlways gives the object types the plug-in names a Validate
// method with nothing to check, and no other (SM02).
func TestValidateAlways(t *testing.T) {
	t.Parallel()
	p := &Plugin{ValidateAlways: func(name string) bool { return strings.HasSuffix(name, "Message") }}
	m, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{
"PingMessage":{"type":"object","properties":{"id":{"type":"string"}}},
"Pong":{"type":"object","properties":{"id":{"type":"string"}}}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !m.Validates("PingMessage") || m.Validates("Pong") {
		t.Errorf("Validates(PingMessage) = %v, Validates(Pong) = %v; want true, false", m.Validates("PingMessage"), m.Validates("Pong"))
	}
}

// TestPluginHookOrder requires Resolve to run after the engine has built the
// types and before the doc and deprecation notes, and Finish after them
// (SM02).
func TestPluginHookOrder(t *testing.T) {
	t.Parallel()
	var order []string
	p := &Plugin{
		Rules: Rules{
			DocNotes:         []DocNote{{Definition: "A", Lines: []string{"A note."}}},
			DeprecationNotes: []DeprecationNote{{Definition: "A", Note: "Use B."}},
		},
		Resolve: func(m *Model, _ *Namer) error {
			a := m.Type("A")
			order = append(order, "resolve")
			if a == nil || slices.Contains(a.Doc, "A note.") || a.Deprecation.Note != "" {
				t.Errorf("Resolve: A = %+v; want it built, without the doc note and the deprecation note", a)
			}
			return nil
		},
		Finish: func(m *Model, _ *Namer) error {
			a := m.Type("A")
			order = append(order, "finish")
			if !slices.Contains(a.Doc, "A note.") || a.Deprecation.Note != "Use B." {
				t.Errorf("Finish: A doc %q, deprecation %+v; want both notes applied", a.Doc, a.Deprecation)
			}
			return nil
		},
	}
	if _, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"A":{"type":"string","deprecated":true}}`)}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"resolve", "finish"}) {
		t.Errorf("hooks ran %v, want resolve then finish", order)
	}
}

// TestPluginReservedClash fails Build when a definition takes a name the
// plug-in reserves, naming both owners (SM02, SM05).
func TestPluginReservedClash(t *testing.T) {
	t.Parallel()
	p := &Plugin{Reserved: []string{"Widget"}}
	_, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"Widget":{"type":"string"}}`)})
	if err == nil || !strings.Contains(err.Error(), "Widget is already declared by definition Widget") {
		t.Errorf("Build = %v, want the reserved name refused naming the definition", err)
	}
	if _, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"Gadget":{"type":"string"}}`)}); err != nil {
		t.Errorf("Build without a clash = %v", err)
	}
}

// TestPluginHookError returns a hook's error unchanged inside Build's prefix
// and stops the build there (SM02).
func TestPluginHookError(t *testing.T) {
	t.Parallel()
	boom := errors.New("plug-in: boom")
	for _, tt := range []struct {
		name string
		p    *Plugin
	}{
		{"resolve", &Plugin{Resolve: func(*Model, *Namer) error { return boom },
			Finish: func(*Model, *Namer) error { t.Error("Finish ran after Resolve failed"); return nil }}},
		{"finish", &Plugin{Finish: func(*Model, *Namer) error { return boom }}},
	} {
		m, err := Build(context.Background(), Input{Plugin: tt.p, Schema: schemaOf(t, `{"A":{"type":"string"}}`)})
		if !errors.Is(err, boom) || err.Error() != "model: plug-in: boom" || m != nil {
			t.Errorf("%s: Build = %v, %v; want nil and model: plug-in: boom", tt.name, m, err)
		}
	}
}

// pluginModel is a plug-in's own model: it embeds the engine's and adds
// behaviour as methods on its own type (SM04).
type pluginModel struct {
	*Model
	names []string
}

func (p *pluginModel) typeNames() []string {
	var out []string
	for _, ty := range p.Types {
		out = append(out, ty.Name)
	}
	return out
}

// TestPluginExtension keeps the plug-in's own model in Ext, set by Resolve
// and found by what reads the model after Build (SM04).
func TestPluginExtension(t *testing.T) {
	t.Parallel()
	p := &Plugin{Resolve: func(m *Model, _ *Namer) error {
		pm := &pluginModel{Model: m}
		pm.names = pm.typeNames()
		m.Ext = pm
		return nil
	}}
	m, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"A":{"type":"string"},"B":{"type":"integer"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	pm, ok := m.Ext.(*pluginModel)
	if !ok || pm.Model != m || !slices.Equal(pm.names, []string{"A", "B"}) {
		t.Errorf("Ext = %#v, want the plug-in's model of m holding A and B", m.Ext)
	}
}

// TestEmptyTableRulePassesReturnNil pins what the removed guards
// `if r.table == nil { return nil }` and newRules' `if p == nil` returned,
// which Build cannot reach since it always passes a table (owner ruling
// 2026-12-26, G-mutate triage of
// docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md): with an
// empty table, newRules indexes no helper, and each rule pass returns nil
// and changes nothing, on an empty model and on a built one.
func TestEmptyTableRulePassesReturnNil(t *testing.T) {
	t.Parallel()
	r, err := newRules(&Rules{})
	if err != nil || r == nil || r.table == nil || len(r.helpers) != 0 {
		t.Fatalf("newRules(empty) = %+v, %v; want a rules value holding the table, no helpers, no error", r, err)
	}
	built, err := Build(context.Background(), Input{File: "types.json", Schema: schemaOf(t, `{
"Item":{"type":"object","required":["id"],"properties":{"id":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}},"extra":{},"opts":{"type":"object","additionalProperties":{"type":"string"}}}},
"Pick":{"oneOf":[{"type":"object","properties":{"kind":{"const":"a"}}},{"type":"object","properties":{"kind":{"const":"b"}}}]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func(m *Model) []string {
		var out []string
		for _, ty := range m.Types {
			out = append(out, fmt.Sprintf("%s orders=%d doc=%d", ty.Name, len(ty.KeyOrders), len(ty.Doc)))
			for _, f := range ty.Fields {
				out = append(out, fmt.Sprintf("%s.%s %s %q null-absent=%v patch=%v doc=%d", ty.Name, f.Name, f.Type, f.Tag,
					f.NullIsAbsent, f.Patch, len(f.Doc)))
			}
			for _, vi := range ty.Variants {
				out = append(out, fmt.Sprintf("%s variant %s fallback=%v", ty.Name, vi.FieldName, vi.Fallback))
			}
		}
		return out
	}
	for _, m := range []*Model{{}, built} {
		before := snapshot(m)
		passes := []struct {
			name string
			run  func(*rules) error
		}{
			{"resolveAbsolutePaths", m.resolveAbsolutePaths},
			{"resolvePatchFields", m.resolvePatchFields},
			{"resolveNullRetained", m.resolveNullRetained},
			{"resolveKeyLessFallbacks", m.resolveKeyLessFallbacks},
			{"resolveEmptyClears", m.resolveEmptyClears},
			{"resolveNonEmptyArrays", m.resolveNonEmptyArrays},
			{"resolveKeyOrders", m.resolveKeyOrders},
			{"checkTypeRules", m.checkTypeRules},
		}
		for _, p := range passes {
			if err := p.run(r); err != nil {
				t.Errorf("%d types: %s with an empty table = %v, want nil", len(m.Types), p.name, err)
			}
		}
		if len(m.AbsolutePaths) != 0 || len(m.absProps) != 0 || len(m.patchProps) != 0 || len(m.nonEmptyProps) != 0 {
			t.Errorf("%d types: an empty table recorded rules: paths %v, absolute %d, patch %d, non-empty %d",
				len(m.Types), m.AbsolutePaths, len(m.absProps), len(m.patchProps), len(m.nonEmptyProps))
		}
		if after := snapshot(m); !slices.Equal(before, after) {
			t.Errorf("%d types: an empty table changed the model:\nbefore %q\nafter  %q", len(m.Types), before, after)
		}
	}
	// Build ran the same passes with the same empty table, so the built model
	// is also checked against fixed values: no rule applied anywhere.
	var raw, variants int
	for _, ty := range built.Types {
		if len(ty.KeyOrders) != 0 {
			t.Errorf("%s: key orders %v with an empty table, want none", ty.Name, ty.KeyOrders)
		}
		for _, f := range ty.Fields {
			if f.Patch || f.Type.Kind == RefPatch {
				t.Errorf("%s.%s: a patch field (%s) with an empty table", ty.Name, f.Name, f.Type)
			}
			if want := f.Type.Kind == RefRaw && !f.Required; f.NullIsAbsent != want {
				t.Errorf("%s.%s: NullIsAbsent = %v with an empty table, want %v", ty.Name, f.Name, f.NullIsAbsent, want)
			}
			if f.Type.Kind == RefRaw && !f.Required {
				raw++
			}
			if slices.Contains(f.Doc, EmptyClearsDoc) {
				t.Errorf("%s.%s: the empty-clears doc line with an empty table", ty.Name, f.Name)
			}
		}
		for _, vi := range ty.Variants {
			variants++
			if vi.Fallback {
				t.Errorf("%s variant %s: a key-less fallback with an empty table", ty.Name, vi.FieldName)
			}
		}
	}
	if raw == 0 || variants == 0 {
		t.Fatalf("the built model has %d optional raw fields and %d variants; the schema must give each", raw, variants)
	}
}

// TestNamerDeclare declares a name once; a second owner fails naming both,
// and a name that is not an exported Go identifier fails (SM05).
func TestNamerDeclare(t *testing.T) {
	t.Parallel()
	var got []string
	p := &Plugin{Resolve: func(_ *Model, n *Namer) error {
		for _, try := range []struct{ name, owner string }{
			{"MethodPing", "method ping"},
			{"MethodPing", "method other"},
			{"A", "method a"},
			{"lower", "method lower"},
		} {
			if err := n.Declare(try.name, try.owner); err != nil {
				got = append(got, err.Error())
			} else {
				got = append(got, "ok")
			}
		}
		return nil
	}}
	if _, err := Build(context.Background(), Input{Plugin: p, Schema: schemaOf(t, `{"A":{"type":"string"}}`)}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0] != "ok" || got[1] != "method other: MethodPing is already declared by method ping" ||
		got[2] != "method a: A is already declared by definition A" || !strings.HasPrefix(got[3], "method lower: ") {
		t.Errorf("Declare = %q", got)
	}
}
