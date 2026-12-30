package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpemit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
)

// The benchmarks E1 and E2 of docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md
// ("Efficiency"), run through the split engine with ACP as its plug-in. Sets
// run -count=11 on the benchmark host, the first run discarded (row S43).

// copySDK copies the SDK test data into a new directory, so a run can write
// into it.
func copySDK(tb testing.TB) string {
	tb.Helper()
	dst := tb.TempDir()
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o750)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o600)
	})
	if err != nil {
		tb.Fatal(err)
	}
	return dst
}

// BenchmarkRegenerateACP is E1: one end-to-end regeneration of acp-go-sdk2,
// as `generate -schema schema -out .` runs it: load, model, emit, the
// go/types check and the write, which leaves every file unchanged.
func BenchmarkRegenerateACP(b *testing.B) {
	dir := copySDK(b)
	args := []string{"-schema", filepath.Join(dir, "schema"), "-out", dir}
	for b.Loop() {
		if err := run(context.Background(), args); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGeneratePerDefinition is E2: load, model and emit of acp-go-sdk2's
// committed schema, with no go/types check and no write, reported per
// definition as ns/def.
func BenchmarkGeneratePerDefinition(b *testing.B) {
	dir := filepath.Join(repoRoot, "schema")
	defs := 0
	for b.Loop() {
		meta, schema, prov, err := acpload.Committed(context.Background(), dir)
		if err != nil {
			b.Fatal(err)
		}
		m, err := acpmodel.Build(context.Background(), acpmodel.Input{Meta: meta, Schema: schema, Provenance: prov, Protocol: &acpmodel.ACP})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := acpemit.Render(context.Background(), m); err != nil {
			b.Fatal(err)
		}
		defs = len(schema.Defs)
	}
	if defs > 0 {
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(defs), "ns/def")
	}
}
