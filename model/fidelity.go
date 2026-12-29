package model

import (
	"fmt"
	"slices"

	"github.com/maccavelli/go-schemagen/load"
)

// checkFidelity refuses, for the definition at and everything below it, the
// value schemas the model would otherwise widen or drop silently (rows F2,
// F4, F5, F6 and F11 to F13 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md):
//
//   - the boolean schema false at a value-schema position: a definition, a
//     property, items, or a member of anyOf, oneOf or allOf, at any depth and
//     under not (F2);
//   - not: false, which is not a closed-object form (F4), and
//     unevaluatedProperties: false, which nothing generated checks until P4
//     builds the applicator (F11);
//   - an object with no properties and additionalProperties false as a
//     property, an items schema or a map value, which would type as
//     map[string]any and accept every object (F13). additionalProperties
//     false itself is a closed object (F3);
//   - const null anywhere but as a bare direct anyOf or oneOf member of a
//     definition, the null variant of a union (F5, F12), and such a member
//     beside one that is not proven to reject null (F5);
//   - default null anywhere but on an optional direct nullable pointer field
//     of a named object, whose schema admits null (F6, F12).
//
// Every refusal names the position as a JSON Pointer, with the source name
// when there is one (site). Refusals come in sorted definition order and, in a
// definition, in subschemas order, then the overlap of a union's null member
// after its members' own checks, so the one reported is the same on every run
// and every OS (F14). The other checks of checkRefs follow in each
// definition's turn: a definition that fails here and in checkKeywords reports
// the refusal of this function.
func checkFidelity(schema *load.Schema, at site, d *load.Definition, place placement, keyword string, required bool) error {
	if d == nil {
		return nil
	}
	if v, ok := d.BoolSchema(); ok {
		return checkBoolSchema(at, v, keyword)
	}
	if (keyword == kwProperties || keyword == kwItems || keyword == kwAdditional) && closedEmptyObject(d) {
		return fmt.Errorf("%s: an object with no properties and additionalProperties: false would be typed as a map that accepts every object; "+
			"declare it as a definition, whose empty struct drops every key", at)
	}
	if d.HasConst() && d.Const == nil {
		if err := checkNullConst(at, d, place); err != nil {
			return err
		}
	}
	if d.HasDefault() && d.Default == nil {
		if err := checkNullDefault(schema, at, d, place, required); err != nil {
			return err
		}
	}
	isUnion := len(d.AnyOf) > 0 || len(d.OneOf) > 0
	for _, c := range subschemas("", d) {
		req := c.keyword == kwProperties && slices.Contains(d.Required, c.key)
		if err := checkFidelity(schema, at.at(c), c.def, childPlace(place, c.keyword, isUnion), c.keyword, req); err != nil {
			return err
		}
	}
	if place == placeDefinition {
		return checkNullBranches(schema, at, d)
	}
	return nil
}

// checkBoolSchema refuses the boolean schema false where the keyword holds a
// schema. The schema true is permissive and stands (row F1).
// additionalProperties false is a closed object (rows F3 and F13).
func checkBoolSchema(at site, v bool, keyword string) error {
	if v {
		return nil
	}
	switch keyword {
	case kwAdditional:
		return nil
	case kwNot:
		return fmt.Errorf("%s: not: false is not supported; it is not a closed-object form, and nothing generated implements \"not nothing\"", at)
	case kwUnevaluated:
		return fmt.Errorf("%s: unevaluatedProperties: false is not supported; nothing generated checks it, and "+
			"additionalProperties: false is a different set of keys", at)
	}
	return fmt.Errorf("%s: the boolean schema false matches no value and has no Go type; it is not supported here "+
		"(additionalProperties: false closes an object)", at)
}

// closedEmptyObject reports whether d is an object with no properties whose
// additionalProperties is the boolean schema false.
func closedEmptyObject(d *load.Definition) bool {
	if d.Ref != "" || len(d.Properties) > 0 || primaryType(d) != schemaTypeObject {
		return false
	}
	v, ok := d.AdditionalProperties.BoolSchema()
	return ok && !v
}

// nullConst reports whether d holds const null: the keyword present, its value
// null.
func nullConst(d *load.Definition) bool {
	return d != nil && d.HasConst() && d.Const == nil
}

// checkNullConst accepts const null only on the null variant of a union: a
// direct anyOf or oneOf member of a definition that is bare apart from its
// annotations and, optionally, type null.
func checkNullConst(at site, d *load.Definition, place placement) error {
	if place != placeVariant {
		return fmt.Errorf("%s: const null is supported only as a direct anyOf or oneOf member of a definition, "+
			"where it is the union's null variant; here nothing would check it", at)
	}
	if d.Ref != "" {
		return fmt.Errorf("%s: const null beside $ref is not read", at)
	}
	if t, ok := d.Type.(string); d.Type != nil && (!ok || t != SchemaTypeNull) {
		return fmt.Errorf("%s: const null beside type %v is not read; a null member has type null or none", at, schemaValue(d.Type))
	}
	for _, k := range refSiblings(d) {
		if k != kwConst && k != kwType {
			return fmt.Errorf("%s: const null beside %s is not read; a null member holds nothing else", at, k)
		}
	}
	return nil
}

// checkNullDefault accepts default null only on an optional field of a
// definition's own struct whose Go type is a pointer and whose complete schema
// admits null: there the decoder's nil for an absent key is the default, so
// none is generated or documented.
func checkNullDefault(schema *load.Schema, at site, d *load.Definition, place placement, required bool) error {
	if place != placeProperty {
		return fmt.Errorf("%s: default null is supported only on an optional property of a definition's object; "+
			"here no generated code applies it", at)
	}
	if required {
		return fmt.Errorf("%s: default null on a required property is never applied", at)
	}
	if err := admits(schema, at.String(), d, nil); err != nil {
		return err
	}
	if optionalTypeRef(d).Kind != RefPointer {
		return fmt.Errorf("%s: default null needs a pointer field, which holds null apart from absent; this property is typed %s",
			at, optionalTypeRef(d))
	}
	return nil
}

// checkNullBranches refuses a union whose const null member overlaps another:
// every other member must be proven to reject null, so that null selects the
// null branch alone and no other member would also match it (a null that fits
// two oneOf members is wrong, and the generated code would pick one). It runs
// on a definition's anyOf and oneOf, the only places checkNullConst accepts a
// null const member.
func checkNullBranches(schema *load.Schema, at site, d *load.Definition) error {
	for _, kw := range []struct {
		name string
		list []*load.Definition
	}{{kwAnyOf, d.AnyOf}, {kwOneOf, d.OneOf}} {
		for i, v := range kw.list {
			if !nullConst(v) {
				continue
			}
			for j, w := range kw.list {
				if j == i || w == nil || rejectsNull(schema, w) {
					continue
				}
				return fmt.Errorf("%s/%s/%d: const null overlaps the member at %s/%s/%d, which admits null or is not proven to reject it",
					at, kw.name, i, at.ptr, kw.name, j)
			}
		}
	}
	return nil
}

// rejectsNull reports whether w is proven to reject null: its type, or that of
// the definition it references, excludes it, or an enum or a const does. A
// schema with no type admits null whatever else it says: under JSON Schema
// 2020-12 properties and required constrain only an object, so a typeless
// member with properties accepts null (row F5: refuse overlapping or unproven
// null branches).
func rejectsNull(schema *load.Schema, w *load.Definition) bool {
	return !admitsNull(schema, w, map[string]bool{})
}
