package model

import (
	"errors"
	"fmt"

	"github.com/maccavelli/go-schemagen/load"
)

// errNoSchema is Build's refusal of an Input without a schema (row S52).
var errNoSchema = errors.New("no schema")

// RuntimeNames are the exported package-level names of the validation
// runtime the generated Validate methods call, which the engine renders or
// the adopter declares by hand: no definition may take one (row S51).
var RuntimeNames = []string{
	"ValidationError", "ValidationRule", "RuleAbsolutePath", "RuleEnum", "RuleExcludedValue",
	"RuleMaximum", "RuleMinItems", "RuleMinLength", "RuleMinimum", "RuleOneMember", "RuleOneVariant",
}

// Plugin is a protocol plug-in: what a protocol adds to the schema's types
// that the schema does not express. The engine applies Rules to the types,
// declares Reserved, and calls Built, Resolve and Finish, so a plug-in adds
// its own declarations and passes without the engine knowing them (row S47
// and the "Plug-in seam" table of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, SM02).
//
// A plug-in adds behaviour to the model by declaring its own type that
// embeds *Model, with its methods on that type, and keeping the value in
// Model.Ext, where its file builders find it (SM04).
type Plugin struct {
	// Rules are the type rules the engine applies.
	Rules Rules
	// Reserved are package-level names the plug-in declares whatever the
	// schema holds; a definition or a constant that takes one fails Build.
	Reserved []string
	// Built runs once every definition's type is built and its origin set,
	// before the engine's passes across types (SM14).
	Built func(m *Model) error
	// NameSuffixes are the suffixes a definition's name sheds, in order,
	// when the engine names the type of one of its inline properties or
	// titled variants; none by default (SM15).
	NameSuffixes []string
	// SkipConstructors reports whether the union named name, built from d,
	// gets no constructors, as one the hand-written-helpers rule names; nil
	// is none (SM17).
	SkipConstructors func(name string, d *load.Definition) bool
	// Resolve runs after the engine has built every type and applied the
	// type rules, defaults and validations.
	Resolve func(m *Model, n *Namer) error
	// Finish runs after the engine has checked the hand-written-helpers rule
	// and applied the doc notes and the deprecation notes.
	Finish func(m *Model, n *Namer) error
	// ValidateAlways reports whether the object type named name has a
	// Validate method even when nothing in it is checked, as a plug-in may
	// give every message type one; nil is none.
	ValidateAlways func(name string) bool
	// AcceptIndistinguishableVariants accepts a union without a
	// discriminator two of whose variants the engine cannot tell apart, which
	// then decode in schema order; false, the default, refuses it with the
	// later variant's pointer (row S3, SM13).
	AcceptIndistinguishableVariants bool
}

// validateAlways is the plug-in's ValidateAlways for name.
func (m *Model) validateAlways(name string) bool {
	return m.alwaysValidates != nil && m.alwaysValidates(name)
}

// Rules are the type rules of a plug-in, each checked without the schema
// and applied only where the schema carries its subject (SM03).
type Rules struct {
	// HandWrittenHelpers lists the unions whose constructors the adopter
	// writes by hand; the generator emits none for them.
	HandWrittenHelpers []string
	// AbsolutePaths lists the properties the protocol requires to be absolute
	// paths, which Validate checks (upstream 0015-MADR, W1).
	AbsolutePaths []PathRule
	// PatchFields lists the properties with patch semantics: omitted leaves
	// the stored value unchanged, null clears it, and a value replaces it.
	// Each becomes a Patch of its type
	// (0021-MADR-resolve-issues-4-and-5-before-v1-14-0.md, issue #5).
	PatchFields []PatchRule
	// NullRetained lists the optional raw properties whose explicit null the
	// schema keeps apart from omission. Each keeps null when decoded, where
	// another optional raw value reads null as absent; Source must be in the
	// property's description (0019-PLAN-generator-hardening.md, G3).
	NullRetained []PatchRule
	// KeyLessFallbacks lists the unions without a catch-all whose key-less
	// variant also takes a payload whose discriminator names no variant, when
	// the payload carries its keys and decodes as it, which the schema states
	// only in prose. Elsewhere such a payload goes to Unknown
	// (0011-MADR-harden-code-generator-engine.md, F1). Source must be in the
	// key-less variant's description (0049-PLAN-surface-fixes.md, phase 1,
	// deviation 2).
	KeyLessFallbacks []FallbackRule
	// EmptyClears lists the optional array properties whose empty value
	// replaces the collection, clearing it, which the schema states only in
	// prose. Each field built from one is tagged omitzero, so a nil slice is
	// omitted and an empty one is sent as []; Source must be in the property's
	// description (0049-PLAN-surface-fixes.md, phase 2).
	EmptyClears []PatchRule
	// NonEmptyArrays lists the array properties the protocol forbids to be
	// empty, which the schema states only in prose: Validate refuses an empty
	// one with RuleMinItems, on what is sent and on what is received. Source
	// must be in the property's description (upstream 0054-MADR, D6).
	NonEmptyArrays []PatchRule
	// KeyOrders lists the typed map properties whose key order the protocol
	// gives meaning, which the schema does not state: each struct gains
	// Field, the order of the map's keys, read when decoded and written when
	// encoded (0022-MADR-keep-elicitation-property-order-before-v1-15-0.md).
	KeyOrders []OrderRule
	// DocNotes adds lines to the doc comment of the type a definition becomes,
	// and of its inline variants' types when it is a union, for what its schema
	// description cannot say (0024-PLAN-documentation.md, A11).
	DocNotes []DocNote
	// DeprecationNotes name the replacement of nodes the schema marks
	// deprecated, after the notice's sentence
	// (0024-PLAN-api-gate-and-deprecation.md).
	DeprecationNotes []DeprecationNote
}

// TablePrefix starts the error of a rule the plug-in's table holds.
const TablePrefix = "protocol table: "

// rules is a plug-in's Rules checked on their own and indexed for Build.
type rules struct {
	helpers map[string]bool
	table   *Rules
	// skip is the plug-in's SkipConstructors, or nil.
	skip func(string, *load.Definition) bool
}

// skipConstructors reports whether the union name, built from d, gets no
// constructors by the plug-in's SkipConstructors (SM17).
func (r *rules) skipConstructors(name string, d *load.Definition) bool {
	return r.skip != nil && r.skip(name, d)
}

// newRules checks what a table says without the schema. p is never nil:
// resolve passes the plug-in's own table.
func newRules(p *Rules) (*rules, error) {
	r := &rules{helpers: map[string]bool{}, table: p}
	for _, name := range p.HandWrittenHelpers {
		r.helpers[name] = true
	}
	seen := map[[2]string]bool{}
	for _, rule := range p.AbsolutePaths {
		k := [2]string{rule.Definition, rule.Property}
		switch {
		case rule.Definition == "" || rule.Property == "" || rule.Source == "":
			return nil, fmt.Errorf("absolute-path rule %q.%q: it needs a definition, a property, and a source", rule.Definition, rule.Property)
		case seen[k]:
			return nil, fmt.Errorf("absolute-path rule %s.%s: two rules", rule.Definition, rule.Property)
		}
		seen[k] = true
	}
	if err := checkPropertyRules("patch", p.PatchFields); err != nil {
		return nil, err
	}
	if err := checkPropertyRules("null-retained", p.NullRetained); err != nil {
		return nil, err
	}
	if err := checkFallbackRules(p.KeyLessFallbacks); err != nil {
		return nil, err
	}
	if err := checkPropertyRules("empty-clears", p.EmptyClears); err != nil {
		return nil, err
	}
	if err := checkPropertyRules("non-empty", p.NonEmptyArrays); err != nil {
		return nil, err
	}
	ordered := map[[2]string]bool{}
	orderFields := map[[2]string]string{}
	for _, rule := range p.KeyOrders {
		k := [2]string{rule.Definition, rule.Property}
		switch {
		case rule.Definition == "" || rule.Property == "" || rule.Field == "" || rule.Source == "":
			return nil, fmt.Errorf("key-order rule %q.%q: it needs a definition, a property, a field, and a source", rule.Definition, rule.Property)
		case CheckExported(rule.Field) != nil:
			return nil, fmt.Errorf("key-order rule %s.%s: field %q is not an exported Go identifier", rule.Definition, rule.Property, rule.Field)
		case ordered[k]:
			return nil, fmt.Errorf("key-order rule %s.%s: two rules", rule.Definition, rule.Property)
		case checkNotMethod(rule.Field) != nil:
			// The field is the struct's, beside its generated methods and the
			// other rules' fields (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G26).
			return nil, fmt.Errorf("key-order rule %s.%s: %w", rule.Definition, rule.Property, checkNotMethod(rule.Field))
		case orderFields[[2]string{rule.Definition, rule.Field}] != "":
			return nil, fmt.Errorf("key-order rule %s.%s: field %s is also the field of the rule on %s.%s", rule.Definition, rule.Property,
				rule.Field, rule.Definition, orderFields[[2]string{rule.Definition, rule.Field}])
		}
		ordered[k] = true
		orderFields[[2]string{rule.Definition, rule.Field}] = rule.Property
	}
	if err := checkDocNotes(p.DocNotes); err != nil {
		return nil, err
	}
	return r, checkDeprecationNotes(p.DeprecationNotes)
}

// Schema is the merged schema the model was built from.
func (m *Model) Schema() *load.Schema { return m.schema }

// Validates reports whether the Go type name has a Validate method, which a
// plug-in's emitted code calls (SM06).
func (m *Model) Validates(name string) bool { return m.validates[name] }
