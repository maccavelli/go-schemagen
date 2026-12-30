// Command generate reads the ACP JSON schemas and writes the Go bindings.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpemit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
	"github.com/maccavelli/go-schemagen/load"
	"github.com/maccavelli/go-schemagen/output"
)

// main is the process's one context root: every engine call below it takes
// the context run is given (row B4 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "generate:", err)
		os.Exit(1)
	}
}

// run generates the bindings. It loads the schema, builds the model, renders
// every file, and type-checks the files with the hand-written package of the
// output directory, which must exist, before it writes anything, so a schema
// the model refuses, a file that fails to render, or output that does not
// type-check leaves the output directory as it was. output.Write then stages
// every changed file before it replaces any. With -write-unstable-manifest it
// only freezes the manifest (acpload.WriteUnstableManifest). Every step runs
// under ctx.
func run(ctx context.Context, args []string) error {
	return runWith(ctx, args, &acpmodel.ACP)
}

// runWith is run with the protocol table p in place of acpmodel.ACP, so an
// engine case can state rules ACP's table does not hold
// (0049-PLAN-generator-fixes.md, phase 6, deviation 4).
func runWith(ctx context.Context, args []string, p *acpmodel.Protocol) error {
	return runLimited(ctx, args, p, load.Limits{})
}

// runLimited is runWith with the run's load limits, a zero field being its
// default: a test lowers them to cross a cap without writing 64 MiB (row B8 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
func runLimited(ctx context.Context, args []string, p *acpmodel.Protocol, limits load.Limits) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	schemaDir := fs.String("schema", "", "path to schema directory (defaults to <repo>/schema)")
	outDir := fs.String("out", "", "output directory for generated go files (defaults to <repo>)")
	writeManifest := fs.Bool("write-unstable-manifest", false, "freeze the unstable-origin API into <schema>/"+acpload.ManifestFile+", once, and generate nothing")
	promoteStable := fs.Bool("promote-stable", false, "drop from <schema>/"+acpload.ManifestFile+" what the stable schema now defines, keeping what it dropped, and generate nothing")
	// -h is a request for the usage, which flag has printed, not a failure
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G33).
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	// A positional argument is a mistake for -schema or -out: ignored, the
	// run would write to the default output directory (G11).
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q; use -schema and -out", fs.Arg(0))
	}

	if *schemaDir == "" || *outDir == "" {
		repoRoot, err := findRepoRoot()
		if err != nil {
			return err
		}
		if *schemaDir == "" {
			*schemaDir = filepath.Join(repoRoot, "schema")
		}
		if *outDir == "" {
			*outDir = repoRoot
		}
	}
	if *writeManifest && *promoteStable {
		return errors.New("-write-unstable-manifest and -promote-stable are two runs")
	}
	if *writeManifest {
		return acpload.WriteUnstableManifest(ctx, *schemaDir)
	}
	// A pin move narrows the manifest to what is still unstable
	// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D2).
	if *promoteStable {
		done, err := acpload.PromoteStable(ctx, *schemaDir)
		for _, line := range done {
			fmt.Fprintln(os.Stderr, "generate:", line)
		}
		return err
	}
	// One input object, so one load session, serves the whole run: the files
	// the committed load reads are not read, charged or walked again by the
	// unstable render (row B8).
	in, err := acpload.NewInputs(*schemaDir, limits)
	if err != nil {
		return err
	}
	meta, schema, prov, err := acpload.CommittedFrom(ctx, in)
	if err != nil {
		return err
	}
	// The model refuses a schema it cannot represent before any file is written.
	m, err := acpmodel.Build(ctx, acpmodel.Input{Meta: meta, Schema: schema, Provenance: prov, Protocol: p, MaxRefHops: in.MaxRefHops()})
	if err != nil {
		return err
	}
	files, err := acpemit.Render(ctx, m)
	if err != nil {
		return err
	}
	root, err := rootImportPath(*outDir)
	if err != nil {
		return err
	}
	unstable, skipped, err := renderUnstableFrom(ctx, in, root, meta, schema, prov, p)
	if err != nil {
		return err
	}
	// Each unstable value skipped is named, so none goes silently
	// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D10).
	for _, s := range skipped {
		fmt.Fprintln(os.Stderr, "generate: unstable:", s)
	}
	files = append(files, unstable...)
	if err := output.Check(ctx, *outDir, root, files, acpemit.Layout); err != nil {
		return err
	}
	// Each stale generated file removed is named, so none goes silently
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G16).
	removed, err := output.Write(ctx, *outDir, files, acpemit.Layout)
	for _, path := range removed {
		fmt.Fprintln(os.Stderr, "generate: removed", path)
	}
	return err
}

// rootImportPath is the import path of the package in outDir: the module path
// of the go.mod that holds it, joined with outDir's directory relative to
// that go.mod's, or, with no go.mod, the package's name, acp. Package
// unstable imports the root by it
// (0039-PLAN-five-adopter-additions-on-schema-1-25-0.md, 2f). The go.mod is
// output.FindGoMod's, the one output.Check reads the language version from
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G28).
func rootImportPath(outDir string) (string, error) {
	abs, err := filepath.Abs(outDir)
	if err != nil {
		return "", err
	}
	path, b, err := output.FindGoMod(abs)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "acp", nil
	}
	module, err := modulePath(b)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	rel, err := filepath.Rel(filepath.Dir(path), abs)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return module, nil
	}
	return module + "/" + filepath.ToSlash(rel), nil
}

// modulePath returns the module path of the go.mod file b.
func modulePath(b []byte) (string, error) {
	for line := range strings.Lines(string(b)) {
		line, _, _ = strings.Cut(line, "//")
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", errors.New("no module line")
}

// renderUnstable renders package unstable: what the live unstable files add
// beyond the manifest (acpload.NewUnstable). It renders nothing without a
// manifest or without the live files, and when they add nothing. It returns,
// besides, the values of stable open enums it skips (acpemit.SkipOpenEnumValues).
func renderUnstable(ctx context.Context, schemaDir, root string, acpMeta *acpload.Meta, acpSchema *load.Schema, acpProv *acpload.Provenance, p *acpmodel.Protocol) ([]emit.File, []string, error) {
	in, err := acpload.NewInputs(schemaDir, load.Limits{})
	if err != nil {
		return nil, nil, err
	}
	return renderUnstableFrom(ctx, in, root, acpMeta, acpSchema, acpProv, p)
}

// renderUnstableFrom is renderUnstable over the run input object in, which the
// committed load has already read from.
func renderUnstableFrom(ctx context.Context, in *acpload.Inputs, root string, acpMeta *acpload.Meta, acpSchema *load.Schema, acpProv *acpload.Provenance, p *acpmodel.Protocol) ([]emit.File, []string, error) {
	manifest, found, err := in.Manifest(ctx)
	if err != nil || !found {
		return nil, nil, err
	}
	liveMeta, metaFound, err := in.UnstableMeta(ctx)
	if err != nil {
		return nil, nil, err
	}
	liveSchema, schemaFound, err := in.UnstableSchema(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !metaFound || !schemaFound {
		return nil, nil, nil
	}
	stableMeta, err := in.Meta(ctx)
	if err != nil {
		return nil, nil, err
	}
	stableSchema, err := in.Schema(ctx)
	if err != nil {
		return nil, nil, err
	}
	u, err := acpload.NewUnstable(stableMeta, stableSchema, liveMeta, liveSchema, manifest, acpMeta, acpSchema, acpProv)
	if err != nil || u.Empty() {
		return nil, nil, err
	}
	m, err := acpmodel.Build(ctx, acpmodel.Input{Meta: u.Meta, Schema: u.Schema, Provenance: u.Provenance, Protocol: p, MaxRefHops: in.MaxRefHops()})
	if err != nil {
		return nil, nil, fmt.Errorf("unstable: %w", err)
	}
	eu := acpemit.Unstable{Root: root, Local: u.Local, Variants: u.Variants, Wires: u.Wires}
	skipped := acpemit.SkipOpenEnumValues(m, &eu)
	files, err := acpemit.RenderUnstable(ctx, m, eu)
	return files, skipped, err
}

// loadSchema reads the generator's inputs in schemaDir, by acpload.Committed,
// which the tests of the protocol table read them by too
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G18).
func loadSchema(ctx context.Context, schemaDir string) (*acpload.Meta, *load.Schema, *acpload.Provenance, error) {
	return acpload.Committed(ctx, schemaDir)
}

// findRepoRoot walks up from the working directory to the first directory
// with schema/meta.json and schema/schema.json.
func findRepoRoot() (string, error) { return findRepoRootFrom(os.Getwd) }

// findRepoRootFrom is findRepoRoot with the function that returns the working
// directory, so a test can make it fail.
func findRepoRootFrom(getwd func() (string, error)) (string, error) {
	cwd, err := getwd()
	if err != nil {
		return "", err
	}
	for dir := cwd; ; {
		if hasSchema(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not locate repository root from %q; ensure schema files exist", cwd)
		}
		dir = parent
	}
}

func hasSchema(dir string) bool {
	for _, name := range []string{"meta.json", "schema.json"} {
		if _, err := os.Stat(filepath.Join(dir, "schema", name)); err != nil {
			return false
		}
	}
	return true
}
