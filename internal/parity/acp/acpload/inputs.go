package acpload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/maccavelli/go-schemagen/load"
)

// Inputs is one run's input object for a schema directory (rows B8 and B14 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
// Each JSON file of the directory is acquired once, through one load.Loader,
// which bounds its bytes, charges the run's budget and walks it once; the
// bounded bytes, or the file's absence, are kept. Each later reader decodes a
// fresh Meta, Schema or Manifest from those bytes, with no read, charge or
// walk, so no two readers share a mutable tree. The first failure of any kind
// is final: every later call returns it without reading. An Inputs is for one
// run and one goroutine at a time.
type Inputs struct {
	dir    string
	loader *load.Loader
	cache  map[string]*inputFile
	err    error
	// maxRefHops is the limits' MaxRefHops, which the Loader does not read.
	maxRefHops int
	// open opens a file of the directory; a test counts its calls.
	open func(path string) (io.ReadCloser, error)
}

// inputFile is a file read once: its bounded bytes, or its absence.
type inputFile struct {
	raw   []byte
	found bool
}

// NewInputs returns the run input object of schemaDir with limits, a zero
// field being its default. It refuses an invalid limit before any read.
func NewInputs(schemaDir string, limits load.Limits) (*Inputs, error) {
	l, err := load.NewLoader(limits)
	if err != nil {
		return nil, err
	}
	return &Inputs{
		dir: schemaDir, loader: l, cache: map[string]*inputFile{}, maxRefHops: limits.MaxRefHops,
		open: func(path string) (io.ReadCloser, error) { return os.Open(path) }, //nolint:gosec // schemaDir is the generator's explicit input.
	}, nil
}

// MaxRefHops is the run's cap on $ref hops, which the caller gives to
// model.Build: zero is the default.
func (in *Inputs) MaxRefHops() int { return in.maxRefHops }

// oneCall is the input object of a single call of a package function, which
// has the default limits.
func oneCall(schemaDir string) *Inputs {
	in, err := NewInputs(schemaDir, load.Limits{})
	if err != nil {
		panic(err) // unreachable: the default limits are valid.
	}
	return in
}

// fail records err as the run's first failure and returns it.
func (in *Inputs) fail(err error) error {
	if in.err == nil {
		in.err = err
	}
	return err
}

// file returns the bytes of the named file of the directory and whether it
// exists, reading it on the first call only. A missing file is an error unless
// optional.
func (in *Inputs) file(ctx context.Context, name string, optional bool) ([]byte, bool, error) {
	if in.err != nil {
		return nil, false, in.err
	}
	if f, ok := in.cache[name]; ok {
		if !f.found && !optional {
			return nil, false, in.fail(fmt.Errorf("read %s: file does not exist", name))
		}
		return f.raw, f.found, nil
	}
	rc, err := in.open(filepath.Join(in.dir, name))
	if err != nil {
		if optional && os.IsNotExist(err) {
			in.cache[name] = &inputFile{}
			return nil, false, nil
		}
		return nil, false, in.fail(fmt.Errorf("read %s: %w", name, err))
	}
	raw, err := in.loader.Acquire(ctx, name, rc)
	if cerr := rc.Close(); cerr != nil && err != nil {
		err = errors.Join(err, cerr)
	}
	if err != nil {
		return nil, true, in.fail(parseError(name, err))
	}
	in.cache[name] = &inputFile{raw: raw, found: true}
	return raw, true, nil
}

// parseError names the file in an error of its walk, as the decode of its
// bytes does; a read error and a limit refusal already name it.
func parseError(name string, err error) error {
	var le *load.LimitError
	if (errors.As(err, &le) && le.Source != "") || strings.HasPrefix(err.Error(), "read "+name+":") {
		return err
	}
	return fmt.Errorf("parse %s: %w", name, err)
}

// Meta decodes schema/meta.json.
func (in *Inputs) Meta(ctx context.Context) (*Meta, error) {
	raw, _, err := in.file(ctx, "meta.json", false)
	if err != nil {
		return nil, err
	}
	meta, err := decodeMeta(raw)
	if err == nil {
		err = refuseStableProxyMethods(meta)
	}
	if err != nil {
		return nil, in.fail(fmt.Errorf("parse meta.json: %w", err))
	}
	return meta, nil
}

// UnstableMeta decodes schema/meta.unstable.json when it is present; the
// boolean reports whether it was.
func (in *Inputs) UnstableMeta(ctx context.Context) (*Meta, bool, error) {
	raw, found, err := in.file(ctx, "meta.unstable.json", true)
	if err != nil || !found {
		return nil, found, err
	}
	meta, err := decodeMeta(raw)
	if err != nil {
		return nil, true, in.fail(fmt.Errorf("parse meta.unstable.json: %w", err))
	}
	return meta, true, nil
}

// Schema decodes schema/schema.json.
func (in *Inputs) Schema(ctx context.Context) (*load.Schema, error) {
	raw, _, err := in.file(ctx, "schema.json", false)
	if err != nil {
		return nil, err
	}
	schema, err := in.loader.DecodeSchema(ctx, raw, Extensions)
	if err != nil {
		return nil, in.fail(fmt.Errorf("parse schema.json: %w", err))
	}
	return schema, nil
}

// UnstableSchema decodes schema/schema.unstable.json when it is present; the
// boolean reports whether it was.
func (in *Inputs) UnstableSchema(ctx context.Context) (*load.Schema, bool, error) {
	raw, found, err := in.file(ctx, UnstableSchemaFile, true)
	if err != nil || !found {
		return nil, found, err
	}
	schema, err := in.loader.DecodeSchema(ctx, raw, Extensions)
	if err != nil {
		return nil, true, in.fail(fmt.Errorf("parse %s: %w", UnstableSchemaFile, err))
	}
	return schema, true, nil
}

// Manifest decodes the manifest when it is present; the boolean reports
// whether it was.
func (in *Inputs) Manifest(ctx context.Context) (*Manifest, bool, error) {
	raw, found, err := in.file(ctx, ManifestFile, true)
	if err != nil || !found {
		return nil, found, err
	}
	m, err := decodeManifest(raw)
	if err != nil {
		return nil, true, in.fail(fmt.Errorf("parse %s: %w", ManifestFile, err))
	}
	return m, true, nil
}

// rawDefs returns the $defs of schema.unstable.json, each as the file holds
// it, from the bytes already read.
func (in *Inputs) rawDefs(ctx context.Context) (map[string]json.RawMessage, error) {
	raw, _, err := in.file(ctx, UnstableSchemaFile, false)
	if err != nil {
		return nil, err
	}
	var top struct {
		Defs map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, in.fail(err)
	}
	return top.Defs, nil
}
