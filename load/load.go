// Package load reads a draft 2020-12 JSON Schema document into the
// definitions the model resolves, refusing a keyword it does not model. A
// plug-in registers its own x- keywords (SM16), and a protocol's own files are
// its plug-in's (docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md,
// SM12).
package load

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// Schema is a minimal view over schema/schema.json definitions used by the generator.
type Schema struct {
	Defs map[string]*Definition `json:"$defs"`
}

// Discriminator specifies which property distinguishes union variants.
// Part of JSON Schema discriminator object support.
type Discriminator struct {
	PropertyName string `json:"propertyName"`
}

// Definition is a partial JSON Schema node the generator cares about.
type Definition struct {
	Description string                 `json:"description"`
	Type        any                    `json:"type"`
	Properties  map[string]*Definition `json:"properties"`
	Required    []string               `json:"required"`
	Enum        []any                  `json:"enum"`
	Items       *Definition            `json:"items"`
	Ref         string                 `json:"$ref"`
	AnyOf       []*Definition          `json:"anyOf"`
	OneOf       []*Definition          `json:"oneOf"`
	AllOf       []*Definition          `json:"allOf"`
	Title       string                 `json:"title"`
	Const       any                    `json:"const"`
	// Default holds the JSON Schema default value, when present, with every
	// number in it a json.Number holding the schema's own digits, so no
	// default passes through float64 (row S50).
	Default any `json:"default"`
	// Discriminator specifies which property name distinguishes union variants.
	// Part of JSON Schema's discriminator object support.
	Discriminator *Discriminator `json:"discriminator,omitempty"`

	// Format, Minimum, Maximum, and MinLength are JSON Schema validation
	// keywords, such as format "uint64" with minimum 0.
	Format    string       `json:"format"`
	Minimum   *json.Number `json:"minimum"`
	Maximum   *json.Number `json:"maximum"`
	MinLength *int         `json:"minLength"`
	// MinItems is an array's least length: 1 is checked as a non-empty
	// array, and the model refuses any other bound (upstream 0059-MADR, D4).
	MinItems *int `json:"minItems"`
	// If and Then state a conditional requirement. They are read so a schema
	// that holds them parses; the model refuses them on any definition it
	// builds, where nothing would check the condition (0059-MADR, D4).
	If   *Definition `json:"if"`
	Then *Definition `json:"then"`
	// AdditionalProperties is the schema of the values of an object's other
	// keys; boolean true decodes as a boolean schema.
	AdditionalProperties *Definition `json:"additionalProperties"`
	// Not and UnevaluatedProperties constrain union variants.
	Not                   *Definition `json:"not"`
	UnevaluatedProperties *Definition `json:"unevaluatedProperties"`
	// Deprecated is JSON Schema 2020-12's annotation that applications should
	// refrain from using the node; false is the same as absent, and null is
	// refused (0024-PLAN-api-gate-and-deprecation.md).
	Deprecated bool `json:"deprecated"`
	// XOpenEnum marks a string enum open: Validate accepts a value outside
	// it, and decode keeps it (row S46 of
	// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md).
	XOpenEnum bool `json:"x-open-enum"`

	// Extensions holds the node's x- keywords that Definition does not
	// declare, each value compacted. ParseSchema refuses one no plug-in
	// registered, and gives each registered one to its Extension, which may
	// keep, drop or rewrite its entry (SM16).
	Extensions map[string]json.RawMessage `json:"-"`
	// Decoding is how the node's value is decoded beyond its type. Only a
	// plug-in's Extension sets it; the engine's decoders follow it (SM16).
	Decoding Decoding `json:"-"`

	// boolSchema records whether this definition was a boolean schema (true/false).
	// JSON Schema allows boolean schemas, where true matches anything and false
	// matches nothing. The loader keeps reading both; the model refuses false at
	// a value-schema position (row F2 of the 0005 MADR), so false is never
	// lowered to a permissive shape.
	boolSchema *bool `json:"-"`
	// constSet and defaultSet record that the keyword was present in the
	// input, which Const == nil and Default == nil cannot tell from an absent
	// keyword: "const": null and "default": null are present and hold nil
	// (rows F5, F6 and F12 of the 0005 MADR).
	constSet, defaultSet bool
}

// HasConst reports whether d has a const keyword, a const of null included.
func (d *Definition) HasConst() bool {
	return d != nil && (d.constSet || d.Const != nil)
}

// HasDefault reports whether d has a default keyword, a default of null
// included.
func (d *Definition) HasDefault() bool {
	return d != nil && (d.defaultSet || d.Default != nil)
}

// ClearDefault removes d's default keyword, its presence included.
func (d *Definition) ClearDefault() {
	d.Default, d.defaultSet = nil, false
}

// BoolSchema reports whether d was the boolean schema true or false, and
// which.
func (d *Definition) BoolSchema() (value, ok bool) {
	if d == nil || d.boolSchema == nil {
		return false, false
	}
	return *d.boolSchema, true
}

// UnmarshalJSON allows Definition to decode both object and boolean JSON
// Schema forms. A keyword Definition does not model is an error, so a schema
// update that adds one fails here rather than being ignored.
func (d *Definition) UnmarshalJSON(b []byte) error {
	// Trim whitespace for simple equality checks
	tb := bytes.TrimSpace(b)
	if bytes.Equal(tb, []byte("true")) || bytes.Equal(tb, []byte("false")) {
		v := bytes.Equal(tb, []byte("true"))
		// Reset to zero-value and record that this was a boolean schema.
		*d = Definition{}
		d.boolSchema = &v
		return nil
	}
	// Fallback to normal object decoding
	rest, ext, def, has, err := splitNode(b)
	if err != nil {
		return err
	}
	type alias Definition
	var a alias
	if err := DecodeStrict(rest, &a); err != nil {
		return err
	}
	if err := refuseNull(rest, "deprecated"); err != nil {
		return err
	}
	a.Extensions, a.Default = ext, def
	a.constSet, a.defaultSet = has.constSet, has.defaultSet
	*d = Definition(a)
	return nil
}

// declaredKeys are the JSON keys Definition declares.
var declaredKeys = sync.OnceValue(func() map[string]bool {
	keys := map[string]bool{}
	for f := range reflect.TypeFor[Definition]().Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			keys[name] = true
		}
	}
	return keys
})

// presence records which of a node's const and default keywords the input
// held, null values included.
type presence struct{ constSet, defaultSet bool }

// splitNode takes out of the JSON object b the x- keywords Definition does
// not declare, compacted, and its default, decoded with every number a
// json.Number (row S50), and returns b without them, with which of const and
// default b held, whatever their value (rows F5 and F6 of the 0005 MADR). A b
// that is not an object, or that holds none of them, is returned as it is.
func splitNode(b []byte) (rest []byte, ext map[string]json.RawMessage, def any, has presence, err error) {
	// Presence is read from the decoded keys, never from the bytes: a key may
	// be written with a JSON escape ("\u0063onst" is const), which no byte
	// search for the plain spelling finds.
	if !bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
		return b, nil, nil, presence{}, nil
	}
	var obj map[string]json.RawMessage
	if jerr := json.Unmarshal(b, &obj); jerr != nil {
		return b, nil, nil, presence{}, nil //nolint:nilerr // left to the strict decoder, which reports it with its context.
	}
	_, has.constSet = obj["const"]
	changed := false
	for key, raw := range obj {
		if !strings.HasPrefix(key, "x-") || declaredKeys()[key] {
			continue
		}
		var c bytes.Buffer
		if err := json.Compact(&c, raw); err != nil {
			return nil, nil, nil, presence{}, err
		}
		if ext == nil {
			ext = map[string]json.RawMessage{}
		}
		ext[key] = c.Bytes()
		delete(obj, key)
		changed = true
	}
	if raw, ok := obj["default"]; ok {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&def); err != nil {
			return nil, nil, nil, presence{}, fmt.Errorf("default: %w", err)
		}
		delete(obj, "default")
		has.defaultSet = true
		changed = true
	}
	if !changed {
		return b, nil, nil, has, nil
	}
	rest, err = json.Marshal(obj)
	return rest, ext, def, has, err
}

// refuseNull fails when the JSON object b holds key with the value null,
// which decoding into a bool takes as false where JSON Schema requires a
// boolean (0024-PLAN-api-gate-and-deprecation.md).
func refuseNull(b []byte, key string) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	if v, ok := obj[key]; ok && bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
		return fmt.Errorf("%s is null; it must be true or false", key)
	}
	return nil
}

// DecodeStrict decodes b into v, a pointer to a struct, and fails on a key v
// does not declare, and on one that names a field in another letter case,
// which encoding/json would match (0019-PLAN-generator-hardening.md, G13).
func DecodeStrict(b []byte, v any) error {
	if err := exactKeys(b, reflect.TypeOf(v).Elem()); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// exactKeys fails when a key of the JSON object b differs only in letter case
// from the JSON name of a field of the struct type t. A b that is not an
// object is left to the decoder.
func exactKeys(b []byte, t reflect.Type) error {
	if !bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	var names []string
	for f := range t.Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(obj)) {
		if slices.Contains(names, key) {
			continue
		}
		if i := slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, key) }); i >= 0 {
			return fmt.Errorf("unknown field %q: keywords are matched exactly, and this is %q in another case", key, names[i])
		}
	}
	return nil
}

// UnmarshalJSON decodes a discriminator strictly.
func (d *Discriminator) UnmarshalJSON(b []byte) error {
	type alias Discriminator
	var a alias
	if err := DecodeStrict(b, &a); err != nil {
		return err
	}
	*d = Discriminator(a)
	return nil
}

// DuplicateKey fails on a key that one JSON object of b holds twice, naming
// where, since decoding would keep the last and drop the others silently
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G5 g). JSON that
// does not parse is left to the decoder, which reports it.
func DuplicateKey(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	err := duplicateIn(dec, "")
	if errors.Is(err, errNotJSON) {
		return nil
	}
	return err
}

// errNotJSON stops duplicateIn at input the decoder will refuse.
var errNotJSON = errors.New("not JSON")

// duplicateIn reads one value from dec, failing on a repeated key in any
// object of it; path is where the value is, by its keys.
func duplicateIn(dec *json.Decoder, path string) error {
	tok, err := dec.Token()
	if err != nil {
		return errNotJSON
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return errNotJSON
			}
			key, ok := kt.(string)
			if !ok {
				return errNotJSON
			}
			at := key
			if path != "" {
				at = path + "." + key
			}
			if seen[key] {
				return fmt.Errorf("%s: key %q appears twice in one object; decoding would keep the last", at, key)
			}
			seen[key] = true
			if err := duplicateIn(dec, at); err != nil {
				return err
			}
		}
	case '[':
		for i := 0; dec.More(); i++ {
			if err := duplicateIn(dec, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	if _, err := dec.Token(); err != nil {
		return errNotJSON
	}
	return nil
}

// Decoding is how a node's value is decoded beyond its type (SM16):
// DefaultOnError uses the property's default, or its zero value, when the
// value fails to decode; SkipInvalidItems drops the array items that fail to
// decode; DefaultOnNull reads null as the empty array or object, which the
// decoders already do, so no emitter reads it.
type Decoding struct {
	DefaultOnError   bool
	SkipInvalidItems bool
	DefaultOnNull    bool
}

// Extension handles one registered x- keyword of a node: raw is its compacted
// value. It may keep, drop or rewrite d.Extensions' entry and may set
// d.Decoding; an error refuses the schema (SM16).
type Extension func(d *Definition, raw json.RawMessage) error

// Extensions are a plug-in's registered x- keywords, by keyword.
type Extensions map[string]Extension

// SetExtension sets d's entry for the x- keyword key to raw.
func (d *Definition) SetExtension(key string, raw json.RawMessage) {
	if d.Extensions == nil {
		d.Extensions = map[string]json.RawMessage{}
	}
	d.Extensions[key] = raw
}

// ApplyExtensions gives each x- keyword of d and of its subschemas to its
// registered Extension, in key order, and refuses an unregistered one, naming
// the definition name. ParseSchema applies it to every definition; a plug-in
// that decodes a Definition itself applies it so (SM16).
func ApplyExtensions(name string, d *Definition, ext Extensions) error {
	if d == nil {
		return nil
	}
	for _, key := range slices.Sorted(maps.Keys(d.Extensions)) {
		handle := ext[key]
		if handle == nil {
			return fmt.Errorf("definition %q: json: unknown field %q", name, key)
		}
		if err := handle(d, d.Extensions[key]); err != nil {
			return fmt.Errorf("definition %q: %s: %w", name, key, err)
		}
	}
	if len(d.Extensions) == 0 {
		d.Extensions = nil
	}
	children := []*Definition{d.Items, d.AdditionalProperties, d.Not, d.UnevaluatedProperties, d.If, d.Then}
	for _, key := range slices.Sorted(maps.Keys(d.Properties)) {
		children = append(children, d.Properties[key])
	}
	children = slices.Concat(children, d.AnyOf, d.OneOf, d.AllOf)
	for _, c := range children {
		if err := ApplyExtensions(name, c, ext); err != nil {
			return err
		}
	}
	return nil
}

// ParseSchema decodes the definitions of a schema file one by one, so an
// error names the definition it came from, and gives every x- keyword to the
// plug-in's Extension of it, refusing one ext does not register (SM16). Other
// top-level keys are ignored.
func ParseSchema(b []byte, ext Extensions) (*Schema, error) {
	if err := DuplicateKey(b); err != nil {
		return nil, err
	}
	var top struct {
		Defs map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, err
	}
	if err := exactKeys(b, reflect.TypeOf(top)); err != nil {
		return nil, err
	}
	schema := &Schema{Defs: make(map[string]*Definition, len(top.Defs))}
	for _, name := range slices.Sorted(maps.Keys(top.Defs)) {
		raw := top.Defs[name]
		// A null definition is no schema: it was dropped, and a $ref to it
		// reported that it names none
		// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G32).
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return nil, fmt.Errorf("definition %q is null, not a schema", name)
		}
		var d Definition
		if err := json.Unmarshal(raw, &d); err != nil {
			return nil, fmt.Errorf("definition %q: %w", name, err)
		}
		if err := ApplyExtensions(name, &d, ext); err != nil {
			return nil, err
		}
		schema.Defs[name] = &d
	}
	return schema, nil
}
