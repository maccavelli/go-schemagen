package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maccavelli/go-schemagen/load"
)

// checkUnionSignatures refuses a union without a discriminator two of whose
// variants have the same signature: the same JSON type, the same const
// properties, the same required keys and, for arrays, the same required keys
// of their items. Its decoder could not tell such variants apart, and would
// take the first in schema order. A discriminated union is told apart by its
// discriminator. A plug-in whose rule accepts such variants skips the check
// (row S3 and seam row SM13 of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md).
func (m *Model) checkUnionSignatures() error {
	for _, t := range m.Types {
		if t.Kind != KindUnion || t.DiscKey != "" {
			continue
		}
		keyword := "anyOf"
		if t.ExactlyOne {
			keyword = "oneOf"
		}
		list := t.unionList()
		seen := map[string]int{}
		for i, vi := range t.Variants {
			if vi.Skip || i >= len(list) {
				continue
			}
			sig := m.signature(list[i], vi)
			if j, ok := seen[sig]; ok {
				return fmt.Errorf("#/$defs/%s/%s/%d: variants %d and %d cannot be told apart: the same JSON type, const properties and required keys",
					t.Name, keyword, i, j+1, i+1)
			}
			seen[sig] = i
		}
	}
	return nil
}

// signature is what a union's decoder tells variant vi, of union entry e, by.
func (m *Model) signature(e *load.Definition, vi *Variant) string {
	d := e
	if name, ok := strings.CutPrefix(e.Ref, RefPrefix); ok && m.schema.Defs[name] != nil {
		d = m.schema.Defs[name]
	}
	shape := primaryType(ExpandAllOf(m.schema, d))
	switch {
	case vi.IsObject:
		shape = schemaTypeObject
	case vi.IsArray:
		shape = "array"
	case vi.IsNull:
		shape = SchemaTypeNull
	}
	return fmt.Sprintf("%s|%q|%q|%q", shape, vi.ConstPairs, slices.Sorted(slices.Values(vi.Required)), vi.ArrayItemRequired)
}
