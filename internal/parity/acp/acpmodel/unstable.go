package acpmodel

import (
	"slices"
	"strings"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/model"
)

// unstableNotice is the schema's own notice on unstable capabilities.
var unstableNotice = []string{"**UNSTABLE**", "", "This capability is not part of the spec yet, and may be removed or changed at any point."}

// MarkUnstable puts the unstable notice at the head of doc, separated from it
// by a blank line, unless doc already carries the notice.
func MarkUnstable(doc []string) []string {
	for _, line := range doc {
		if strings.Contains(line, unstableNotice[0]) {
			return doc
		}
	}
	out := slices.Clone(unstableNotice)
	if len(doc) > 0 {
		out = append(append(out, ""), doc...)
	}
	return out
}

// FrozenNotice is the deprecation notice of a declaration the unstable
// manifest keeps: it names no replacement, since there is none
// (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, item 1). It is the
// whole notice of each such mark (0001-MADR, SM18).
const FrozenNotice = "Deprecated: this declaration comes from the unstable ACP schema; it stays under v1 for " +
	"compatibility only (0039-MADR-five-adopter-additions-on-schema-1-25-0.md)."

// unstableMarks are the types, fields and variants of unstable origin, which
// the plug-in's Built hook marks once every type is built (0001-MADR, SM14).
type unstableMarks struct {
	types    map[string]bool
	fields   map[*model.Field]bool
	variants map[*model.Variant]bool
}

// UnstableType reports whether t is built from a definition the stable schema
// does not have.
func (m *Model) UnstableType(t *model.Type) bool { return m.unstable.types[t.Name] }

// UnstableField reports whether f is a field of a stable definition whose
// property only the definition's unstable version has (acpload.Changes).
func (m *Model) UnstableField(f *model.Field) bool { return m.unstable.fields[f] }

// UnstableVariant reports whether v is a variant of a stable union whose
// entry only the union's unstable version has (acpload.Changes).
func (m *Model) UnstableVariant(v *model.Variant) bool { return m.unstable.variants[v] }

// markUnstable marks, in every type in name order, what the merge's
// provenance prov records as of unstable origin, and puts the unstable notice
// at the head of each unstable type's doc, as acp-go-sdk2's engine did while
// it built the types.
func (m *Model) markUnstable(prov *acpload.Provenance) {
	m.unstable = unstableMarks{types: map[string]bool{}, fields: map[*model.Field]bool{}, variants: map[*model.Variant]bool{}}
	for _, t := range m.Types {
		name := t.Name
		m.unstable.types[name] = prov != nil && prov.UnstableDefs[name]
		if prov != nil {
			if c := prov.Changes[name]; c != nil {
				m.markUnstableEntries(t, c)
			}
		}
		if m.unstable.types[name] && t.Kind != model.KindNone {
			t.Doc = MarkUnstable(t.Doc)
		}
	}
}

// markUnstableEntries marks the fields and variants of the stable type t that
// only its definition's unstable version has. Variants hold one entry per
// union entry, so an entry's index is its variant's.
func (m *Model) markUnstableEntries(t *model.Type, c *acpload.Changes) {
	for _, f := range t.Fields {
		m.unstable.fields[f] = slices.Contains(c.AddedProperties, f.Key)
	}
	for _, i := range c.AddedEntries {
		if i < len(t.Variants) {
			m.unstable.variants[t.Variants[i]] = true
		}
	}
}
