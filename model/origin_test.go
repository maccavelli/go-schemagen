package model

import (
	"context"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// TestTypeOrigin requires each type to name the file and key of its
// definition: the merge's origin when it has one, else the schema file under
// the type's own name.
func TestTypeOrigin(t *testing.T) {
	t.Parallel()
	prov := &load.Provenance{Origins: map[string]load.Origin{"CopiedFresh": {File: "extra.json", Key: "Fresh"}}}
	m, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"CopiedFresh":{"type":"string"},"Old":{"type":"string"}}`), Provenance: prov, File: "schema.json"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.Type("CopiedFresh").Origin, (load.Origin{File: "extra.json", Key: "Fresh"}); got != want {
		t.Errorf("CopiedFresh: origin %+v, want %+v", got, want)
	}
	if got, want := m.Type("Old").Origin, (load.Origin{File: "schema.json", Key: "Old"}); got != want {
		t.Errorf("Old: origin %+v, want %+v", got, want)
	}
	plain, err := Build(context.Background(), Input{Schema: schemaOf(t, `{"Old":{"type":"string"}}`), File: "schema.json"})
	if err != nil {
		t.Fatal(err)
	}
	if got := plain.Type("Old").Origin; got.File != "schema.json" || got.Key != "Old" {
		t.Errorf("Old without provenance: origin %+v", got)
	}
}
