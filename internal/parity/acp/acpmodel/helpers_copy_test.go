package acpmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/load"
	"github.com/maccavelli/go-schemagen/model"
)

// schemaOf decodes a JSON object of definitions into a schema, with ACP's
// keywords registered, as acpload reads the schema files (0001-MADR, SM16).
func schemaOf(t *testing.T, defs string) *load.Schema {
	t.Helper()
	s, err := load.ParseSchema(context.Background(), []byte(`{"$defs":`+defs+`}`), acpload.Extensions)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func pathRule(def, prop string) model.PathRule {
	return model.PathRule{Definition: def, Property: prop, Source: "s"}
}

// wordingIndex is what p's rules answer, for wordingGaps.
type wordingIndex struct {
	m                     *Model
	methodGated, defRuled map[string]bool
	payload               map[string]bool
	paths, propRuled      map[[2]string]bool
	variantRuled          map[string]map[string]bool
}

// structValueFields lists, as owner.key, every field of m tagged omitempty
// whose Go type is a struct value: a named object, a union, or a nested struct.
func structValueFields(m *Model) []string {
	nested := map[string]bool{}
	for _, ty := range m.Types {
		for _, ns := range ty.NestedStructs {
			nested[ns.Name] = true
		}
	}
	var out []string
	visit := func(owner string, fields []*model.Field) {
		for _, f := range fields {
			if f.Type.Kind != model.RefNamed || !strings.HasSuffix(f.Tag, ",omitempty") {
				continue
			}
			if ty := m.Type(f.Type.Name); (ty != nil && (ty.Kind == model.KindObject || ty.Kind == model.KindUnion)) || nested[f.Type.Name] {
				out = append(out, owner+"."+f.Key)
			}
		}
	}
	for _, ty := range m.Types {
		visit(ty.Name, ty.Fields)
		for _, ns := range ty.NestedStructs {
			visit(ns.Name, ns.Fields)
		}
		for _, v := range ty.Variants {
			if v.Inline != nil {
				visit(v.TypeName, v.Inline.Fields)
			}
		}
	}
	return out
}

// retainedWording is how the schema says that an explicit null is kept apart
// from omission (0019-PLAN-generator-hardening.md, G3).
var retainedWording = regexp.MustCompile("(?i)explicit [`']?null[`']? is (retained|preserved)")

// pathDefs has a property of each shape an absolute-path rule takes, a
// definition an inline union variant merges through allOf, and a property
// of each shape a rule refuses.
const pathDefs = `{
	"Req":{"type":"object","properties":{"cwd":{"type":"string"},"dirs":{"type":"array","items":{"type":"string"}},
		"opt":{"type":["string","null"]},"n":{"type":"integer"},"e":{"type":"string","enum":["a"]},"ns":{"type":"array","items":{"type":"integer"}}},
		"required":["cwd"]},
	"Diff":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]},
	"Content":{"oneOf":[
		{"type":"object","properties":{"type":{"const":"diff","type":"string"}},"required":["type"],"allOf":[{"$ref":"#/$defs/Diff"}]},
		{"type":"object","properties":{"type":{"const":"x","type":"string"}},"required":["type"]}]}}`

const methodDefs = `{
	"NewSessionRequest":{"type":"object","x-side":"agent","x-method":"session/new","description":"Creates a session."},
	"NewSessionResponse":{"type":"object","x-side":"agent","x-method":"session/new"},
	"LoadSessionRequest":{"type":"object","x-side":"agent","x-method":"session/load"},
	"LoadSessionResponse":{"type":"object","x-side":"agent","x-method":"session/load"},
	"CancelNotification":{"type":"object","x-side":"agent","x-method":"session/cancel","description":"Cancel."},
	"FooRequest":{"type":"object","x-side":"agent","x-method":"unstable/foo"},
	"FooResponse":{"type":"object","x-side":"agent","x-method":"unstable/foo","description":"Foo result."},
	"SessionNotification":{"type":"object","x-side":"client","x-method":"session/update"},
	"WriteRequest":{"type":"object","x-side":"client","x-method":"fs/write","description":"Write."},
	"WriteResponse":{"type":"null","x-side":"client","x-method":"fs/write","x-docs-ignore":true},
	"CancelRequestNotification":{"type":"object","x-side":"protocol","x-method":"$/cancel_request"}}`

// fieldByKey returns the field of fields with JSON name key.
func fieldByKey(t *testing.T, fields []*model.Field, key string) *model.Field {
	t.Helper()
	for _, f := range fields {
		if f.Key == key {
			return f
		}
	}
	t.Fatalf("no field %q", key)
	return nil
}

// deprecationMarks holds the marks TestDeprecationNotes reads: the marked
// node of each kind, and the unmarked one beside it.
type deprecationMarks struct {
	gone, holdA, holdB, pickX, pickY, lvlLo, lvlHi, first, second, closeReq, closeResp, method *model.Deprecation
}

// absolutePathChecks returns, by struct, the fields Validate checks as
// absolute paths and their shapes.
func absolutePathChecks(m *Model) map[string][]string {
	out := map[string][]string{}
	add := func(name string, v *model.Validation) {
		if v == nil {
			return
		}
		for _, c := range v.Checks {
			if c.Kind == model.CheckAbsolutePath {
				out[name] = append(out[name], c.Field+"/"+map[model.RefKind]string{model.RefNamed: "value", model.RefPointer: "pointer", model.RefSlice: "slice"}[c.Shape])
			}
		}
	}
	for _, t := range m.Types {
		add(t.Name, t.Validation)
		for _, vi := range t.Variants {
			if vi.Inline != nil {
				add(vi.TypeName, vi.Inline.Validation)
			}
		}
	}
	return out
}

// unionOf names the union a capability rule's variant belongs to: its
// definition, or the union its property holds, through items, an allOf of
// one and a $ref.
func unionOf(m *Model, definition, property string) string {
	if property == "" {
		return definition
	}
	def := m.Schema().Defs[definition]
	if def == nil {
		return ""
	}
	d := model.ExpandAllOf(m.Schema(), def).Properties[property]
	for d != nil {
		switch {
		case d.Ref != "":
			return strings.TrimPrefix(d.Ref, model.RefPrefix)
		case d.Items != nil:
			d = d.Items
		case len(d.AllOf) == 1:
			d = d.AllOf[0]
		default:
			return ""
		}
	}
	return ""
}

// spaces is a run of whitespace, which a schema description may break a
// sentence across.
var spaces = regexp.MustCompile(`\s+`)

// replaceWording is how the schema says an array property replaces its
// collection.
var replaceWording = regexp.MustCompile(`(?i)^replace the \w+ collection`)

// patchExceptions are the properties the patch wording matches whose text
// says null and omission are the same, by the names of the merged schema. A
// property a null-retained rule names is not a patch field either.
var patchExceptions = [][2]string{
	{"SessionMessage", "recipientSessionId"}, {"SessionMessage", "senderSessionId"},
	{"SessionMessageChunk", "recipientSessionId"}, {"SessionMessageChunk", "senderSessionId"},
}

func flatFixture(a, e string) string { return flatFixtureX(a, e, "") }

// flatE is ErrorStopReason, whose error is lenient, as every gated property
// must be (row S32).
const flatE = `{"type":"object","properties":{"err":{"type":["string","null"],"x-deserialize-default-on-error":true}}}`

// committedDescriptions returns every description in the committed schema
// files, each with its whitespace collapsed to one space. The manifest is one
// of them: a frozen rule quotes the fragment its type is built from, which
// the live unstable schema may have dropped, as schema 1.26.0 dropped NES
// (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D8).
func committedDescriptions(t *testing.T) []string {
	t.Helper()
	var out []string
	var walk func(any)
	walk = func(n any) {
		switch n := n.(type) {
		case map[string]any:
			for k, v := range n {
				if s, ok := v.(string); ok && k == "description" {
					out = append(out, spaces.ReplaceAllString(s, " "))
					continue
				}
				walk(v)
			}
		case []any:
			for _, v := range n {
				walk(v)
			}
		}
	}
	for _, file := range []string{acpload.StableSchemaFile, acpload.UnstableSchemaFile, acpload.ManifestFile} {
		b, err := os.ReadFile(filepath.Join("..", "testdata", "sdk", "schema", file))
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		walk(doc)
	}
	return out
}

// checkCommittedKeyLessFallbacks requires every key-less variant of the
// committed schemas whose description says it takes unknown values to be one a
// key-less fallback rule marks, and those to be the only ones marked
// (0049-PLAN-surface-fixes.md, phase 1, deviation 2).
func checkCommittedKeyLessFallbacks(t *testing.T, m *Model) {
	t.Helper()
	var said, marked []string
	for _, ty := range m.Types {
		for _, vi := range ty.Variants {
			if vi.KeyLess && fallbackWording.MatchString(strings.Join(strings.Fields(vi.Description), " ")) {
				said = append(said, ty.Name+"."+vi.FieldName)
			}
			if vi.Fallback {
				marked = append(marked, ty.Name+"."+vi.FieldName)
			}
		}
	}
	if !slices.Equal(said, marked) || !slices.Equal(marked, []string{"SetSessionConfigOptionRequest.ValueId"}) {
		t.Errorf("key-less variants that say they take unknown values: %v; marked by a rule: %v; want both [SetSessionConfigOptionRequest.ValueId]", said, marked)
	}
}

// checkCommittedClosedEnums requires the closed enumerations of the committed
// schemas to be the fourteen the surface PLAN names, so a new one is noticed
// (0049-PLAN-surface-fixes.md, phase 3).
func checkCommittedClosedEnums(t *testing.T, m *Model) {
	t.Helper()
	var got []string
	for _, ty := range m.Types {
		if m.IsClosedEnum(ty.Name) {
			got = append(got, ty.Name)
		}
	}
	slices.Sort(got)
	want := []string{"ElicitationSchemaType", "PermissionOptionKind", "PlanEntryPriority", "PlanEntryStatus", "PositionEncodingKind",
		"Role", "StopReason", "StringFormat", "TextDocumentSyncKind", "ToolCallStatus", "ToolKind",
		"UnstableNesDiagnosticSeverity", "UnstableNesRejectReason", "UnstableNesTriggerKind"}
	if !slices.Equal(got, want) {
		t.Errorf("closed enumerations: %v, want %v", got, want)
	}
}

// capabilityDoc returns the doc comment of the capability a path names,
// from the side's capabilities type.
func capabilityDoc(t *testing.T, m *Model, side, path string) string {
	t.Helper()
	ty := m.Type(map[string]string{"agent": "AgentCapabilities", "client": "ClientCapabilities"}[side])
	segs := strings.Split(path, ".")
	for i, seg := range segs {
		var f *model.Field
		for _, c := range ty.Fields {
			if c.Key == seg {
				f = c
			}
		}
		if f == nil {
			t.Fatalf("%s: no %q in %s", path, seg, ty.Name)
		}
		if i == len(segs)-1 {
			return strings.Join(f.Doc, " ")
		}
		r := f.Type
		for r.Kind == model.RefPointer {
			r = *r.Elem
		}
		ty = m.Type(r.Name)
	}
	return ""
}

func buildDefs(t *testing.T, defs string) (*Model, error) {
	t.Helper()
	return Build(context.Background(), Input{Schema: schemaOf(t, defs)})
}

// patchWording is how the schema says that null differs from omission, and
// sameWording how it says that they do not
// (0021-MADR-resolve-issues-4-and-5-before-v1-14-0.md, issue #5).
var (
	patchWording = regexp.MustCompile(`(?i)\bclears?\b|unchanged|patch semantics|retain|preserv`)
	sameWording  = regexp.MustCompile(`(?i)are equivalent|both mean`)
)

// variantGated reports whether a capability rule names the variant v of union
// by its discriminator value.
func (w *wordingIndex) variantGated(union string, v *load.Definition, members []*load.Definition) bool {
	key, _ := model.DiscriminatorKey(w.m.Schema(), w.m.Schema().Defs[union], members)
	value, _ := model.DiscConst(model.ExpandAllOf(w.m.Schema(), v).Properties[key]).(string)
	return value != "" && w.variantRuled[union][value]
}

// gapsOf lists the gaps of the definition name: its own description, its
// properties', and its variants'.
func (w *wordingIndex) gapsOf(name string, def *load.Definition) []string {
	asks := func(text string) bool { return capabilityWording.MatchString(text) || sendWording.MatchString(text) }
	gated := w.defRuled[name] || w.payload[name] || (acpload.Method(def) != "" && w.methodGated[acpload.Method(def)])
	var gaps []string
	if asks(def.Description) && !gated {
		gaps = append(gaps, name+": its description asks for a gate, and no rule gates it")
	}
	props := model.ExpandAllOf(w.m.Schema(), def).Properties
	for _, key := range slices.Sorted(maps.Keys(props)) {
		prop := props[key]
		if prop == nil {
			continue
		}
		if asks(prop.Description) && !gated && !w.propRuled[[2]string{name, key}] {
			gaps = append(gaps, name+"."+key+": its description asks for a gate, and no rule gates it")
		}
		if absPathWording.MatchString(prop.Description) && !w.paths[[2]string{name, key}] {
			gaps = append(gaps, name+"."+key+": its description asks for an absolute path, and no path rule names it")
		}
	}
	members := slices.Concat(def.AnyOf, def.OneOf)
	for i, v := range members {
		if v != nil && asks(v.Description) && !gated && !w.variantGated(name, v, members) {
			gaps = append(gaps, fmt.Sprintf("%s variant %d: its description asks for a gate, and no rule gates it", name, i+1))
		}
	}
	return gaps
}

// flatFixtureX adds x, a member of B, after the none member.
func flatFixtureX(a, e, x string) string { return flatFixtureAll(a, e, x, "", "") }

// fallbackWording is how the schema says a key-less variant takes an unknown
// discriminator's payload.
var fallbackWording = regexp.MustCompile("(?i)unknown .{0,40}values? .{0,60}deserialize into this variant")

// flatFixtureAll fills every placeholder of flatDefs.
func flatFixtureAll(a, e, x, n, s string) string {
	return strings.NewReplacer("%A", a, "%E", e, "%X", x, "%N", n, "%S", s).Replace(flatDefs)
}

// flatDefs is StateUpdate's idle variant over IdleStateUpdate at schema
// 1.35.0, cut down: union S's "idle" variant is an allOf of union B, keyed by
// k, whose members are a plain value, an allOf of E that adds err, a
// catch-all that keeps its keys, and a none. %A replaces member a's
// properties after its k, %N the none member's after its k, %E is E's
// definition, %X adds a member to B and %S a variant to S.
const flatDefs = `{
 "B":{"type":"object","properties":{"_meta":{"type":["object","null"]},"k":{"type":["string","null"]}},"anyOf":[
  {"type":"object","properties":{"k":{"const":"a","type":"string"}%A},"required":["k"]},
  {"type":"object","allOf":[{"$ref":"#/$defs/E"}],"properties":{"k":{"const":"e","type":"string"}},"required":["k"]},
  {"title":"other","type":"object","additionalProperties":true,"properties":{"k":{"type":"string"}},"required":["k"],
   "not":{"anyOf":[{"properties":{"k":{"const":"a","type":"string"}},"required":["k"],"type":"object"},
                   {"properties":{"k":{"const":"e","type":"string"}},"required":["k"],"type":"object"}]}},
  {"title":"none","type":"object","properties":{"k":{"type":"null"}%N}}%X]},
 "E":%E,
 "S":{"anyOf":[
  {"type":"object","allOf":[{"$ref":"#/$defs/B"}],"properties":{"s":{"const":"idle","type":"string"}},"required":["s"]},
  {"type":"object","properties":{"s":{"const":"run","type":"string"}},"required":["s"]}%S]}}`

// The schema's wordings that ask for a gate or a path rule
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G29): a method or a
// property available only with a capability; an update a side may send only
// when the peer advertised one; and a path that must be absolute.
var (
	capabilityWording = regexp.MustCompile("(?i)only available if the (agent|client) supports the")
	sendWording       = regexp.MustCompile("(?i)MUST only send this (update|notification|request)")
	absPathWording    = regexp.MustCompile("(?i)must be an absolute path")
)
