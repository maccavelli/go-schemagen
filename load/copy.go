package load

import (
	"encoding/json"
	"maps"
	"slices"
)

// DeepCopyDefinition returns a copy of d that shares no node, slice, map or
// JSON value with it: Type, Const, Default and the elements of Enum are
// copied to their leaves, and so are the registered extensions and the
// boolean-schema mark (row S52). The copy keeps which of const and default
// the input held, null values included: the struct copy below carries those
// marks, and TestDeepCopyDefinitionCoversEveryField fails when it does not
// (row F12 of the 0005 MADR).
func DeepCopyDefinition(d *Definition) *Definition {
	if d == nil {
		return nil
	}
	copyDef := *d

	copyDef.boolSchema = clonePtr(d.boolSchema)
	copyDef.Type = cloneJSON(d.Type)
	copyDef.Const = cloneJSON(d.Const)
	copyDef.Default = cloneJSON(d.Default)
	if d.Discriminator != nil {
		copyDef.Discriminator = &Discriminator{PropertyName: d.Discriminator.PropertyName}
	}
	if d.Required != nil {
		copyDef.Required = append([]string(nil), d.Required...)
	}
	if d.Enum != nil {
		copyDef.Enum = make([]any, len(d.Enum))
		for i, v := range d.Enum {
			copyDef.Enum[i] = cloneJSON(v)
		}
	}
	if d.Extensions != nil {
		copyDef.Extensions = make(map[string]json.RawMessage, len(d.Extensions))
		for k, v := range d.Extensions {
			copyDef.Extensions[k] = slices.Clone(v)
		}
	}
	if d.Properties != nil {
		copyDef.Properties = make(map[string]*Definition, len(d.Properties))
		for k, v := range d.Properties {
			copyDef.Properties[k] = DeepCopyDefinition(v)
		}
	}
	copyDef.Items = DeepCopyDefinition(d.Items)
	copyDef.AdditionalProperties = DeepCopyDefinition(d.AdditionalProperties)
	copyDef.Not = DeepCopyDefinition(d.Not)
	copyDef.UnevaluatedProperties = DeepCopyDefinition(d.UnevaluatedProperties)
	copyDef.Minimum = clonePtr(d.Minimum)
	copyDef.Maximum = clonePtr(d.Maximum)
	copyDef.MinLength = clonePtr(d.MinLength)
	copyDef.MinItems = clonePtr(d.MinItems)
	copyDef.If = DeepCopyDefinition(d.If)
	copyDef.Then = DeepCopyDefinition(d.Then)
	if d.AnyOf != nil {
		copyDef.AnyOf = make([]*Definition, len(d.AnyOf))
		for i, v := range d.AnyOf {
			copyDef.AnyOf[i] = DeepCopyDefinition(v)
		}
	}
	if d.OneOf != nil {
		copyDef.OneOf = make([]*Definition, len(d.OneOf))
		for i, v := range d.OneOf {
			copyDef.OneOf[i] = DeepCopyDefinition(v)
		}
	}
	if d.AllOf != nil {
		copyDef.AllOf = make([]*Definition, len(d.AllOf))
		for i, v := range d.AllOf {
			copyDef.AllOf[i] = DeepCopyDefinition(v)
		}
	}

	return &copyDef
}

// cloneJSON copies a decoded JSON value to its leaves: every array and object
// in it is a new one. Strings, numbers, booleans and null are values already.
func cloneJSON(v any) any {
	switch x := v.(type) {
	case []any:
		if x != nil {
			out := make([]any, len(x))
			for i, e := range x {
				out[i] = cloneJSON(e)
			}
			return out
		}
	case map[string]any:
		if x != nil {
			out := make(map[string]any, len(x))
			for _, k := range slices.Sorted(maps.Keys(x)) {
				out[k] = cloneJSON(x[k])
			}
			return out
		}
	}
	// A nil array or object stays the typed nil it was.
	return v
}

// clonePtr returns a pointer to a copy of *p, or nil.
func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
