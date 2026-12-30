package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
	"github.com/maccavelli/go-schemagen/load"
)

// sessionFiles are the JSON files a run reads from the schema directory.
var sessionFiles = []string{"meta.json", "schema.json", "meta.unstable.json", "schema.unstable.json", acpload.ManifestFile}

// TestSharedSession requires one load session to serve a whole run (row B8): the
// files of the committed load and of the unstable render share one budget, each
// charged once, so a budget one byte short of their sum fails the run on the
// manifest, the last file read; a manifest or metadata input over the file cap
// fails it naming the file; and the exact sum succeeds with nothing charged
// twice. A run that gave the manifest a session of its own would pass the first.
func TestSharedSession(t *testing.T) {
	t.Parallel()
	src := filepath.Join(repoRoot, "schema")
	var sum int64
	for _, name := range sessionFiles {
		fi, err := os.Stat(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		sum += fi.Size()
	}
	args := func(dir string) []string { return []string{"-schema", dir, "-out", t.TempDir()} }

	t.Run("a budget one byte short fails on the manifest", func(t *testing.T) {
		t.Parallel()
		err := runLimited(context.Background(), args(src), &acpmodel.ACP, load.Limits{RunBytes: sum - 1})
		var le *load.LimitError
		if !errors.As(err, &le) || le.Limit != "RunBytes" || le.Source != acpload.ManifestFile {
			t.Errorf("run = %v, want the run budget refusing %s", err, acpload.ManifestFile)
		}
	})
	t.Run("the exact sum is enough for both reads", func(t *testing.T) {
		t.Parallel()
		in, err := acpload.NewInputs(src, load.Limits{RunBytes: sum})
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		meta, schema, prov, err := acpload.CommittedFrom(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := renderUnstableFrom(ctx, in, "acp", meta, schema, prov, &acpmodel.ACP); err != nil {
			t.Errorf("the unstable render re-read what the committed load had read: %v", err)
		}
	})
	for _, name := range []string{"meta.unstable.json", acpload.ManifestFile} {
		t.Run(name+" over the file cap", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			const fileCap = 450000 // above every file here, so only the padded one crosses it
			for _, f := range sessionFiles {
				b, err := os.ReadFile(filepath.Join(src, f))
				if err != nil {
					t.Fatal(err)
				}
				if f == name {
					b = append(b, strings.Repeat(" ", fileCap+1-len(b))...)
				}
				if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := runLimited(context.Background(), args(dir), &acpmodel.ACP, load.Limits{FileBytes: fileCap})
			var le *load.LimitError
			if !errors.As(err, &le) || le.Limit != "FileBytes" || le.Source != name {
				t.Errorf("run = %v, want the file cap refusing %s", err, name)
			}
		})
	}
	t.Run("MaxRefHops bounds the run's model", func(t *testing.T) {
		t.Parallel()
		err := runLimited(context.Background(), args(chainedSchemaDir(t, src, 6)), &acpmodel.ACP, load.Limits{MaxRefHops: 5})
		if err == nil || !strings.Contains(err.Error(), "6 local $ref hops") || !strings.Contains(err.Error(), "cap of 5") || strings.Contains(err.Error(), "unstable:") {
			t.Errorf("a 6-hop chain under MaxRefHops 5: %v, want it refused", err)
		}
	})
	t.Run("MaxRefHops bounds the unstable model", func(t *testing.T) {
		t.Parallel()
		in, err := acpload.NewInputs(src, load.Limits{MaxRefHops: 5})
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		meta, schema, prov, err := acpload.CommittedFrom(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		// The unstable model holds every definition of the committed one, so a
		// chain added to it here is refused by the unstable build alone.
		for i := range 6 {
			schema.Defs[fmt.Sprintf("ZzHop%d", i)] = &load.Definition{AnyOf: []*load.Definition{
				{Ref: fmt.Sprintf("#/$defs/ZzHop%d", i+1)}, {Type: "null"},
			}}
		}
		schema.Defs["ZzHop6"] = &load.Definition{Type: "string"}
		_, _, err = renderUnstableFrom(ctx, in, "acp", meta, schema, prov, &acpmodel.ACP)
		if err == nil || !strings.Contains(err.Error(), "unstable:") || !strings.Contains(err.Error(), "cap of 5") {
			t.Errorf("a 6-hop chain under MaxRefHops 5: %.200v, want the unstable build to refuse it", err)
		}
	})
	t.Run("an invalid limit fails before any read", func(t *testing.T) {
		t.Parallel()
		err := runLimited(context.Background(), args(t.TempDir()), &acpmodel.ACP, load.Limits{MaxDepth: load.DefaultMaxDepth + 1})
		if err == nil || !strings.Contains(err.Error(), "MaxDepth") {
			t.Errorf("run = %v, want the limit refused", err)
		}
	})
}

// chainedSchemaDir copies the run's inputs from src into a new directory and
// adds to schema.json a chain of hops local $ref hops.
func chainedSchemaDir(t *testing.T, src string, hops int) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range sessionFiles {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "schema.json" {
			b = addChain(t, b, hops)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// addChain returns the schema file b with a chain of hops $ref hops added to
// its $defs.
func addChain(t *testing.T, b []byte, hops int) []byte {
	t.Helper()
	var top, defs map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(top["$defs"], &defs); err != nil {
		t.Fatal(err)
	}
	for i := range hops {
		defs[fmt.Sprintf("ZzHop%d", i)] = json.RawMessage(fmt.Sprintf(`{"anyOf":[{"$ref":"#/$defs/ZzHop%d"},{"type":"null"}]}`, i+1))
	}
	defs[fmt.Sprintf("ZzHop%d", hops)] = json.RawMessage(`{"type":"string"}`)
	var err error
	if top["$defs"], err = json.Marshal(defs); err != nil {
		t.Fatal(err)
	}
	if b, err = json.Marshal(top); err != nil {
		t.Fatal(err)
	}
	return b
}
