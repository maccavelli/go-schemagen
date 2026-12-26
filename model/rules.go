package model

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/maccavelli/go-schemagen/load"
)

// OrderRule names a typed map property whose key order is kept, by the
// definition that declares it as the merged schema names it; Field is the Go
// name of the field that holds the order, and Source the reason.
type OrderRule struct {
	Definition, Property, Field, Source string
}

// DocNote is lines added, after a blank line, to the doc comment of the type
// built from Definition, as the merged schema names it, and of each type
// built from an inline variant of it. A note on a definition the schema
// lacks applies nothing, as every rule's does.
type DocNote struct {
	Definition string
	Lines      []string
}

// DeprecationNote names the replacement of a node the schema marks as
// deprecated, by Definition, as the merged schema names it, and by Property
// or Variant when the node is one of those. A variant is named by its
// discriminator value, else its field name; a flattened member by its field
// name; a constant variant by its value. Unlike a doc note, a note on a node
// the schema lacks or does not mark is refused.
type DeprecationNote struct {
	Definition, Property, Variant, Note string
}

// name is how an error names the note.
func (n DeprecationNote) name() string {
	s := "deprecation note " + n.Definition
	if n.Property != "" {
		s += "." + n.Property
	}
	if n.Variant != "" {
		s += " " + strconv.Quote(n.Variant)
	}
	return s
}

// PathRule names a property the protocol requires to be an absolute path,
// by the definition that declares it as the merged schema names it. Source
// is the specification sentence the rule follows.
type PathRule struct {
	Definition, Property, Source string
}

// PatchRule names a property with patch semantics, by the definition that
// declares it as the merged schema names it. Source is the specification
// sentence the rule follows.
type PatchRule struct {
	Definition, Property, Source string
}

// FallbackRule names a union, by its definition as the merged schema names
// it, whose key-less variant takes a payload whose discriminator names no
// variant. Source is the schema sentence that says so.
type FallbackRule struct {
	Definition, Source string
}

// checkFallbackRules checks the key-less fallback rules without the schema:
// each needs a definition and a source, and a definition has one rule
// (0049-PLAN-surface-fixes.md, phase 1, deviation 2).
func checkFallbackRules(rules []FallbackRule) error {
	seen := map[string]bool{}
	for _, rule := range rules {
		switch {
		case rule.Definition == "" || rule.Source == "":
			return fmt.Errorf("key-less fallback rule %q: it needs a definition and a source", rule.Definition)
		case seen[rule.Definition]:
			return fmt.Errorf("key-less fallback rule %s: two rules", rule.Definition)
		}
		seen[rule.Definition] = true
	}
	return nil
}

// checkPropertyRules checks a list of property rules, named kind in its
// errors, without the schema: each needs a definition, a property and a
// source, and a property has one rule.
func checkPropertyRules(kind string, rules []PatchRule) error {
	seen := map[[2]string]bool{}
	for _, rule := range rules {
		k := [2]string{rule.Definition, rule.Property}
		switch {
		case rule.Definition == "" || rule.Property == "" || rule.Source == "":
			return fmt.Errorf("%s rule %q.%q: it needs a definition, a property, and a source", kind, rule.Definition, rule.Property)
		case seen[k]:
			return fmt.Errorf("%s rule %s.%s: two rules", kind, rule.Definition, rule.Property)
		}
		seen[k] = true
	}
	return nil
}

// checkDocNotes refuses a doc note without a definition or lines, and two
// notes on one definition.
func checkDocNotes(notes []DocNote) error {
	noted := map[string]bool{}
	for _, note := range notes {
		switch {
		case note.Definition == "" || len(note.Lines) == 0:
			return fmt.Errorf("doc note %q: it needs a definition and lines", note.Definition)
		case noted[note.Definition]:
			return fmt.Errorf("doc note %s: two notes", note.Definition)
		}
		noted[note.Definition] = true
	}
	return nil
}

// checkDeprecationNotes refuses a deprecation note without a definition or a
// note, one that names both a property and a variant, and two notes on one
// node.
func checkDeprecationNotes(notes []DeprecationNote) error {
	noted := map[[3]string]bool{}
	for _, note := range notes {
		k := [3]string{note.Definition, note.Property, note.Variant}
		switch {
		case note.Definition == "" || note.Note == "":
			return fmt.Errorf("%s: it needs a definition and a note", note.name())
		case note.Property != "" && note.Variant != "":
			return fmt.Errorf("%s: it names both a property and a variant", note.name())
		case noted[k]:
			return fmt.Errorf("%s: two notes", note.name())
		}
		noted[k] = true
	}
	return nil
}

// applyDocNotes adds each doc note's lines to its type's doc comment, and to
// its inline variants' when it is a union, after a blank line when the
// comment has lines; a note on a definition the schema lacks applies
// nothing.
func (m *Model) applyDocNotes(r *rules) {
	if r.table == nil {
		return
	}
	add := func(doc, lines []string) []string {
		if len(doc) > 0 {
			doc = append(doc, "")
		}
		return append(doc, lines...)
	}
	for _, note := range r.table.DocNotes {
		t := m.Type(note.Definition)
		if t == nil {
			continue
		}
		t.Doc = add(t.Doc, note.Lines)
		for _, v := range t.Variants {
			if v.Inline != nil {
				v.Inline.Doc = add(v.Inline.Doc, note.Lines)
			}
		}
	}
}

// applyDeprecations gives each deprecation note to the declarations built
// from its node, refusing a note whose node the schema lacks or does not
// mark (0024-PLAN-api-gate-and-deprecation.md). A plug-in's Finish hook marks
// what it builds from the marked definitions.
func (m *Model) applyDeprecations(r *rules) error {
	if r.table == nil {
		return nil
	}
	for _, note := range r.table.DeprecationNotes {
		marks := m.deprecationsOf(note)
		if len(marks) == 0 {
			return fmt.Errorf("%s: the schema does not mark it deprecated", note.name())
		}
		for _, d := range marks {
			d.Note = note.Note
		}
	}
	return nil
}

// deprecationsOf returns the marks of the declarations built from note's
// node, none when the schema lacks it or does not mark it.
func (m *Model) deprecationsOf(note DeprecationNote) []*Deprecation {
	t := m.Type(note.Definition)
	if t == nil {
		return nil
	}
	var out []*Deprecation
	add := func(d *Deprecation) {
		if d != nil {
			out = append(out, d)
		}
	}
	switch {
	case note.Property != "":
		// The property's copies, in nested structs and inline variants, carry
		// the note too (0049-MADR-remediate-the-2026-11-01-debugging-pass.md,
		// G25).
		for _, fld := range t.Fields {
			if fld.Key == note.Property {
				for _, c := range m.FieldsHolding(fld.Prop) {
					add(c.Deprecation)
				}
			}
		}
		for _, ns := range t.NestedStructs {
			if ns.Key == note.Property {
				add(ns.Deprecation)
			}
		}
	case note.Variant != "":
		for _, vi := range t.Variants {
			if !vi.Skip && (vi.DiscValue == note.Variant || (vi.DiscValue == "" && vi.FieldName == note.Variant)) {
				add(vi.Deprecation)
			}
		}
		for _, mb := range t.Members {
			if mb.Field == note.Variant {
				add(mb.Deprecation)
			}
		}
		for i := range t.Enum {
			if t.Enum[i].Value == note.Variant {
				add(t.Enum[i].Deprecation)
			}
		}
	default:
		add(t.Deprecation)
	}
	return out
}

// checkTypeRules refuses a hand-written-helpers type that is not a union; a
// type the schema lacks is skipped.
func (m *Model) checkTypeRules(r *rules) error {
	for _, name := range r.table.HandWrittenHelpers {
		if t := m.Type(name); t != nil && t.Kind != KindUnion {
			return fmt.Errorf("hand-written helpers for %s: it is not a union", name)
		}
	}
	return nil
}

// CollectionItems is the named type of the items of an inline variant that is
// a named slice or map, and the collection's kind, or "" for any other
// variant; deep is true when the items are not a named type.
func CollectionItems(vi *Variant) (name string, kind RefKind, deep bool) {
	in := vi.Inline
	if vi.Skip || in == nil || in.Kind != InlineNamed || (in.Type.Kind != RefSlice && in.Type.Kind != RefMap) || in.Type.Elem == nil {
		return "", 0, false
	}
	if in.Type.Elem.Kind != RefNamed {
		return "", in.Type.Kind, true
	}
	return in.Type.Elem.Name, in.Type.Kind, false
}

// RuleTypes returns the types a rule on definition def names: its
// definition's, and each copy a merge made of that definition from another
// file under another name, which the provenance's Origins record
// (0019-PLAN-behaviour-fixes.md, B6). It is empty when
// the schema has none.
func (m *Model) RuleTypes(def string) []*Type {
	var out []*Type
	if t := m.Type(def); t != nil {
		out = append(out, t)
	}
	for _, t := range m.Types {
		if t.Name != def && t.Origin.File != m.file && t.Origin.Key == def {
			out = append(out, t)
		}
	}
	return out
}

// FieldsHolding returns every generated field built from the property prop:
// a definition's own, and its copies in nested structs and inline variants.
func (m *Model) FieldsHolding(prop *load.Definition) []*Field {
	var out []*Field
	add := func(fields []*Field) {
		for _, f := range fields {
			if f.Prop == prop {
				out = append(out, f)
			}
		}
	}
	for _, t := range m.Types {
		add(t.Fields)
		for _, ns := range t.NestedStructs {
			add(ns.Fields)
		}
		for _, vi := range t.Variants {
			if vi.Inline != nil {
				add(vi.Inline.Fields)
			}
		}
	}
	return out
}

// CopiesOf names the generated structs, nested and inline variants included,
// with a field of the property prop, in sorted order.
func (m *Model) CopiesOf(prop *load.Definition) []string {
	var out []string
	add := func(owner string, fields []*Field) {
		if slices.ContainsFunc(fields, func(f *Field) bool { return f.Prop == prop }) {
			out = append(out, owner)
		}
	}
	for _, t := range m.Types {
		add(t.Name, t.Fields)
		for _, ns := range t.NestedStructs {
			add(ns.Name, ns.Fields)
		}
		for _, vi := range t.Variants {
			if vi.Inline != nil {
				add(vi.TypeName, vi.Inline.Fields)
			}
		}
	}
	slices.Sort(out)
	return out
}
