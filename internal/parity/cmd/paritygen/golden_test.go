package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestGoldenDeterministic renders acp-go-sdk2's committed schema three times
// through the split engine and requires the same bytes each time, equal to
// the committed generated files, with no carriage return (row S11 of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md). G-3os runs it
// on macOS, Linux and native Windows before each push and tag.
func TestGoldenDeterministic(t *testing.T) {
	t.Parallel()
	first, _ := repositoryFiles(t)
	for run := 2; run <= 3; run++ {
		again, _ := repositoryFiles(t)
		if len(again) != len(first) {
			t.Fatalf("run %d: %d files, want %d", run, len(again), len(first))
		}
		for i, f := range again {
			if f.Path() != first[i].Path() || !bytes.Equal(f.Src, first[i].Src) {
				t.Errorf("run %d: %s differs from run 1's %s", run, f.Path(), first[i].Path())
			}
		}
	}
	for _, f := range first {
		want, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(f.Path())))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(f.Src, want) {
			t.Errorf("%s differs from the committed file at line %d", f.Path(), firstDiffLine(f.Src, want))
		}
		if bytes.ContainsRune(f.Src, '\r') {
			t.Errorf("%s holds a carriage return", f.Path())
		}
	}
}
