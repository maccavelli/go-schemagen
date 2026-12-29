package acpload

import (
	"encoding/json"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

func defOf(t *testing.T, text string) *load.Definition {
	t.Helper()
	var d load.Definition
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

// TestChangeKeepsNullPresence requires a change to carry a frozen property's
// const and default through the merge with their presence, a null included
// (row F12 of the 0005 MADR): the copy applyChange makes is
// load.DeepCopyDefinition's.
func TestChangeKeepsNullPresence(t *testing.T) {
	t.Parallel()
	stable := defOf(t, `{"type":"object","properties":{"kind":{"type":"string"}}}`)
	frozen := defOf(t, `{"type":"object","properties":{"kind":{"type":"string"},
		"note":{"type":["string","null"],"default":null},"gate":{"const":null}}}`)
	d, err := applyChange(stable, frozen, &ManifestChange{Properties: []string{"note", "gate"}})
	if err != nil {
		t.Fatal(err)
	}
	if note := d.Properties["note"]; note == nil || !note.HasDefault() || note.Default != nil {
		t.Errorf("note after the change: %+v, want a present default holding null", note)
	}
	if gate := d.Properties["gate"]; gate == nil || !gate.HasConst() || gate.Const != nil {
		t.Errorf("gate after the change: %+v, want a present const holding null", gate)
	}
	if d.Properties["kind"].HasDefault() || d.Properties["kind"].HasConst() {
		t.Error("kind gained a keyword")
	}
}

// TestSameShapeSeesNullPresence requires a default of null to count as a
// default: two schemas that differ only by one are the same shape when
// defaults are ignored, and different when they are not, as for any other
// default.
func TestSameShapeSeesNullPresence(t *testing.T) {
	t.Parallel()
	with := defOf(t, `{"type":["string","null"],"default":null}`)
	without := defOf(t, `{"type":["string","null"]}`)
	if sameShape(with, without, false) {
		t.Error("a default of null is not a difference when defaults count")
	}
	if !sameShape(with, without, true) {
		t.Error("a default of null is a difference when defaults are ignored")
	}
}
