package acpload

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/walkcount"
	"github.com/maccavelli/go-schemagen/load"
)

// countingInputs returns the run input object of dir with limits, and the
// number of times each file was opened.
func countingInputs(t *testing.T, dir string, limits load.Limits) (*Inputs, map[string]int) {
	t.Helper()
	in, err := NewInputs(dir, limits)
	if err != nil {
		t.Fatal(err)
	}
	opens := map[string]int{}
	inner := in.open
	in.open = func(path string) (io.ReadCloser, error) {
		opens[filepath.Base(path)]++
		return inner(path)
	}
	return in, opens
}

// acpSchemaDir is the committed ACP schema directory, which has every file the
// run object reads.
var acpSchemaDir = filepath.Join("..", "testdata", "sdk", "schema")

// TestInputsReadEachFileOnce requires a run to open, acquire and walk each
// physical file once, however many readers ask for it, and to give each
// reader a tree of its own (rows B8 and B14). The ACP files are the fixture.
func TestInputsReadEachFileOnce(t *testing.T) {
	ctx := context.Background()
	in, opens := countingInputs(t, acpSchemaDir, load.Limits{})
	walks := walkcount.Load()
	var metas []*Meta
	var schemas []*load.Schema
	for range 2 {
		m, err := in.Meta(ctx)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Schema(ctx)
		if err != nil {
			t.Fatal(err)
		}
		metas, schemas = append(metas, m), append(schemas, s)
		if _, found, err := in.UnstableMeta(ctx); err != nil || !found {
			t.Fatalf("unstable meta: %v, found %v", err, found)
		}
		if _, found, err := in.UnstableSchema(ctx); err != nil || !found {
			t.Fatalf("unstable schema: %v, found %v", err, found)
		}
		if _, found, err := in.Manifest(ctx); err != nil || !found {
			t.Fatalf("manifest: %v, found %v", err, found)
		}
		if _, err := in.rawDefs(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"meta.json", "schema.json", "meta.unstable.json", "schema.unstable.json", ManifestFile} {
		if opens[name] != 1 {
			t.Errorf("%s was opened %d times, want 1", name, opens[name])
		}
	}
	if got := walkcount.Load() - walks; got != 5 {
		t.Errorf("the run walked %d inputs, want 5, one per file", got)
	}
	if metas[0] == metas[1] || schemas[0] == schemas[1] {
		t.Error("two readers got the same Meta or Schema")
	}
	for name, d := range schemas[0].Defs {
		if d == schemas[1].Defs[name] {
			t.Fatalf("two readers share the definition %s", name)
		}
	}
}

// TestBuildManifestReadsEachFileOnce requires a manifest-writing run, which
// builds the manifest and checks that it reproduces the merge, to read the
// four files it needs once each, and to walk none of its own encoder output
// (rows B8 and B14).
func TestBuildManifestReadsEachFileOnce(t *testing.T) {
	dir := writeSchemaDir(t, manifestInputs)
	in, opens := countingInputs(t, dir, load.Limits{})
	walks := walkcount.Load()
	if _, err := buildManifest(context.Background(), in, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"meta.json", "schema.json", "meta.unstable.json", "schema.unstable.json"} {
		if opens[name] != 1 {
			t.Errorf("%s was opened %d times, want 1", name, opens[name])
		}
	}
	if got := walkcount.Load() - walks; len(opens) != 4 || got != 4 {
		t.Errorf("opens %v, walks %d; want four files and four walks", opens, got)
	}
}

// TestInputsAbsentOptionalFile requires an absent optional file to be asked
// for once and to charge nothing, and an absent required one to fail.
func TestInputsAbsentOptionalFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const meta = `{"version":1,"agentMethods":{},"clientMethods":{}}`
	dir := t.TempDir()
	// The budget is exactly the meta file: an absent file charged anything
	// would leave it short.
	in, opens := countingInputs(t, dir, load.Limits{RunBytes: int64(len(meta))})
	for range 2 {
		if m, found, err := in.Manifest(ctx); m != nil || found || err != nil {
			t.Errorf("Manifest = %v, %v, %v; want absent", m, found, err)
		}
	}
	if opens[ManifestFile] != 1 {
		t.Errorf("opened %d times, want 1", opens[ManifestFile])
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Meta(ctx); err != nil {
		t.Errorf("Meta after two absent reads: %v, want the whole budget left", err)
	}
	in, _ = countingInputs(t, t.TempDir(), load.Limits{})
	if _, err := in.Meta(ctx); err == nil || !strings.Contains(err.Error(), "read meta.json") {
		t.Errorf("a missing required file: %v, want a read error naming it", err)
	}
}

// TestInputsFailureIsFinal requires the first failure to be every later call's
// result, with no further I/O, cached files included (row 36 of the EH3 table).
func TestInputsFailureIsFinal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	for name, data := range map[string]string{
		"meta.json":   `{"version":0,"agentMethods":{},"clientMethods":{}}`,
		"schema.json": `{"$defs":{"A":{"type":"string"}}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	in, opens := countingInputs(t, dir, load.Limits{})
	if _, err := in.Schema(ctx); err != nil {
		t.Fatal(err)
	}
	_, first := in.Meta(ctx)
	if first == nil || !strings.Contains(first.Error(), "want 1 or more") {
		t.Fatalf("Meta = %v, want the version refusal", first)
	}
	before := len(opens)
	if _, err := in.Schema(ctx); !errors.Is(err, first) {
		t.Errorf("a later read of a cached file = %v, want the first error", err)
	}
	if _, _, err := in.UnstableMeta(ctx); !errors.Is(err, first) {
		t.Errorf("a later read of another file = %v, want the first error", err)
	}
	if len(opens) != before {
		t.Errorf("opens %v after the failure, want none new", opens)
	}
}

// TestInputsCapsAreTheLoaders requires a file over the run's limits to fail
// naming it, and a duplicate key in a file to be refused with its file named.
func TestInputsCapsAreTheLoaders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	in, _ := countingInputs(t, acpSchemaDir, load.Limits{FileBytes: 1000})
	_, err := in.Schema(ctx)
	var le *load.LimitError
	if !errors.As(err, &le) || le.Source != "schema.json" || le.Limit != "FileBytes" {
		t.Errorf("Schema under a file cap of 1000 = %v, want the cap naming schema.json", err)
	}
	// A limit refusal names the file itself, so it is not wrapped in "parse".
	for name, limits := range map[string]load.Limits{"bytes": {FileBytes: 1000}, "depth": {MaxDepth: 2}} {
		in, _ := countingInputs(t, acpSchemaDir, limits)
		_, err := in.Schema(ctx)
		if err == nil || !strings.HasPrefix(err.Error(), "schema.json") {
			t.Errorf("%s: %v, want the refusal to start with its own source name", name, err)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"version":1,"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	in, _ = countingInputs(t, dir, load.Limits{})
	if _, err := in.Meta(ctx); err == nil || !strings.HasPrefix(err.Error(), "parse meta.json: version: key") {
		t.Errorf("a repeated key = %v, want a parse error naming meta.json", err)
	}
	if _, err := NewInputs(dir, load.Limits{MaxDepth: -1}); err == nil {
		t.Error("NewInputs accepted a negative limit")
	}
}
