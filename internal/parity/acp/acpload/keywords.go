package acpload

import (
	"encoding/json"
	"fmt"

	"github.com/maccavelli/go-schemagen/load"
)

// ACP's own schema keywords, which its plug-in registers with the engine's
// loader (0001-MADR, rows S6 and S47, SM16).
const (
	keySide             = "x-side"
	keyMethod           = "x-method"
	keyDocsIgnore       = "x-docs-ignore"
	keyDefaultOnError   = "x-deserialize-default-on-error"
	keySkipInvalidItems = "x-deserialize-skip-invalid-items"
	keyDefaultOnNull    = "x-deserialize-default-on-null"
)

// Extensions are ACP's keywords as acp-go-sdk2's loader read them: x-side and
// x-method are strings and x-docs-ignore a boolean, kept on the node when set;
// the x-deserialize keywords are booleans that set the node's decoding. A
// false boolean, an empty string or null is the keyword absent, as it was.
var Extensions = load.Extensions{
	keySide:             keepString(keySide),
	keyMethod:           keepString(keyMethod),
	keyDocsIgnore:       keepTrue(keyDocsIgnore, nil),
	keyDefaultOnError:   keepTrue(keyDefaultOnError, func(d *load.Decoding) { d.DefaultOnError = true }),
	keySkipInvalidItems: keepTrue(keySkipInvalidItems, func(d *load.Decoding) { d.SkipInvalidItems = true }),
	keyDefaultOnNull:    keepTrue(keyDefaultOnNull, func(d *load.Decoding) { d.DefaultOnNull = true }),
}

// keepString keeps the string keyword key when it is not empty.
func keepString(key string) load.Extension {
	return func(d *load.Definition, raw json.RawMessage) error {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return fmt.Errorf("%s is not a string", raw)
		}
		if s == "" {
			dropKeyword(d, key)
		}
		return nil
	}
}

// keepTrue keeps the boolean keyword key when it is true, and sets the node's
// decoding by set, when there is one.
func keepTrue(key string, set func(*load.Decoding)) load.Extension {
	return func(d *load.Definition, raw json.RawMessage) error {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return fmt.Errorf("%s is not a boolean", raw)
		}
		if !b {
			dropKeyword(d, key)
			return nil
		}
		if set != nil {
			set(&d.Decoding)
		}
		return nil
	}
}

// dropKeyword removes keyword key from d, leaving no empty map behind, so a
// node without ACP keywords compares equal to one never given any.
func dropKeyword(d *load.Definition, key string) {
	delete(d.Extensions, key)
	if len(d.Extensions) == 0 {
		d.Extensions = nil
	}
}

// stringKeyword is d's string keyword key, or "".
func stringKeyword(d *load.Definition, key string) string {
	var s string
	if d != nil {
		if raw, ok := d.Extensions[key]; ok && json.Unmarshal(raw, &s) != nil {
			return ""
		}
	}
	return s
}

// Side is d's x-side, or "".
func Side(d *load.Definition) string { return stringKeyword(d, keySide) }

// Method is d's x-method, or "".
func Method(d *load.Definition) string { return stringKeyword(d, keyMethod) }

// DocsIgnored reports whether d is marked x-docs-ignore.
func DocsIgnored(d *load.Definition) bool {
	if d == nil {
		return false
	}
	_, ok := d.Extensions[keyDocsIgnore]
	return ok
}

// Unlink clears d's x-side and x-method, which link it to a method.
func Unlink(d *load.Definition) {
	dropKeyword(d, keySide)
	dropKeyword(d, keyMethod)
}

// DropDocsIgnore clears d's x-docs-ignore.
func DropDocsIgnore(d *load.Definition) { dropKeyword(d, keyDocsIgnore) }

// Link is the keywords that link a definition to the method on side, for a
// definition written as a Go value.
func Link(side, method string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range map[string]string{keySide: side, keyMethod: method} {
		if b, err := json.Marshal(v); v != "" && err == nil {
			out[k] = b
		}
	}
	return out
}

// Provenance is what ACP's merge of the stable, unstable and manifest schema
// files records: the engine's origins, the definitions and wire methods only
// the unstable files have, and what the unstable version of a stable
// definition changes (0001-MADR, SM12 as amended 2026-12-26).
type Provenance struct {
	load.Provenance
	// UnstableDefs names the merged definitions that the stable schema does
	// not have.
	UnstableDefs map[string]bool
	// UnstableWires names the wire methods of the unstable meta that the
	// stable meta has in none of its agent, client, or protocol methods.
	UnstableWires map[string]bool
	// Changes names, for each stable definition the merge replaced with its
	// unstable version, what that version adds to it or changes in it. A
	// definition not listed was not replaced.
	Changes map[string]*Changes
}

// Engine is the part of p the engine reads, or nil for a nil p.
func (p *Provenance) Engine() *load.Provenance {
	if p == nil {
		return nil
	}
	return &p.Provenance
}

// newProvenance is an empty provenance.
func newProvenance() *Provenance {
	return &Provenance{Origins: map[string]load.Origin{}, UnstableDefs: map[string]bool{},
		UnstableWires: map[string]bool{}, Changes: map[string]*Changes{}}
}

// Changes is what the unstable version of a stable definition adds to it or
// changes in it: properties by key, in key order, and the entries of its
// anyOf, or its oneOf when it has no anyOf, by index in the unstable
// version's list. An entry is matched to the stable one it changes by
// UnionEntryKey. What the unstable version removes is not recorded.
type Changes struct {
	AddedProperties   []string
	ChangedProperties []string
	AddedEntries      []int
	ChangedEntries    []int
}
