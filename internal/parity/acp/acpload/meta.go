package acpload

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/maccavelli/go-schemagen/load"
)

// Meta mirrors schema/meta.json for method maps and version.
type Meta struct {
	Version int `json:"version"`

	AgentMethods    map[string]string `json:"agentMethods"`
	ClientMethods   map[string]string `json:"clientMethods"`
	ProtocolMethods map[string]string `json:"protocolMethods,omitempty"`
	// ProxyMethods are the proxy-chain methods a conductor and its proxies
	// exchange. The generator reads them and emits nothing for them: their
	// definitions are allOf aliases and a wire with both a request and a
	// notification, which it cannot type, so they are merged into no side and
	// reach neither acp nor package unstable. A stable meta that lists one is
	// refused
	// (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md,
	// "Amendment 2026-11-10: the proxy methods emit nothing").
	ProxyMethods map[string]string `json:"proxyMethods,omitempty"`
}

// parseMeta decodes a meta file strictly. Its version must be 1 or more: a
// missing one would make ProtocolVersionNumber 0
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G8).
func parseMeta(b []byte) (*Meta, error) {
	if err := load.DuplicateKey(b); err != nil {
		return nil, err
	}
	var meta Meta
	if err := load.DecodeStrict(b, &meta); err != nil {
		return nil, err
	}
	if meta.Version < 1 {
		return nil, fmt.Errorf("version %d; want 1 or more", meta.Version)
	}
	return &meta, nil
}

// ReadMeta loads schema/meta.json.
func ReadMeta(schemaDir string) (*Meta, error) {
	metaBytes, err := os.ReadFile(filepath.Join(schemaDir, "meta.json")) //nolint:gosec // schemaDir is the generator's explicit input.
	if err != nil {
		return nil, fmt.Errorf("read meta.json: %w", err)
	}
	meta, err := parseMeta(metaBytes)
	if err != nil {
		return nil, fmt.Errorf("parse meta.json: %w", err)
	}
	if err := refuseStableProxyMethods(meta); err != nil {
		return nil, fmt.Errorf("parse meta.json: %w", err)
	}
	return meta, nil
}

// ReadSchema loads schema/schema.json.
func ReadSchema(schemaDir string) (*load.Schema, error) {
	schemaBytes, err := os.ReadFile(filepath.Join(schemaDir, "schema.json")) //nolint:gosec // schemaDir is the generator's explicit input.
	if err != nil {
		return nil, fmt.Errorf("read schema.json: %w", err)
	}
	schema, err := load.ParseSchema(schemaBytes, Extensions)
	if err != nil {
		return nil, fmt.Errorf("parse schema.json: %w", err)
	}
	return schema, nil
}

// ReadMetaUnstable loads schema/meta.unstable.json when present.
// The returned boolean indicates whether the file was found.
func ReadMetaUnstable(schemaDir string) (*Meta, bool, error) {
	metaBytes, err := os.ReadFile(filepath.Join(schemaDir, "meta.unstable.json")) //nolint:gosec // schemaDir is the generator's explicit input.
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read meta.unstable.json: %w", err)
	}
	meta, err := parseMeta(metaBytes)
	if err != nil {
		return nil, true, fmt.Errorf("parse meta.unstable.json: %w", err)
	}
	return meta, true, nil
}

// ReadSchemaUnstable loads schema/schema.unstable.json when present.
// The returned boolean indicates whether the file was found.
func ReadSchemaUnstable(schemaDir string) (*load.Schema, bool, error) {
	schemaBytes, err := os.ReadFile(filepath.Join(schemaDir, "schema.unstable.json")) //nolint:gosec // schemaDir is the generator's explicit input.
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read schema.unstable.json: %w", err)
	}
	schema, err := load.ParseSchema(schemaBytes, Extensions)
	if err != nil {
		return nil, true, fmt.Errorf("parse schema.unstable.json: %w", err)
	}
	return schema, true, nil
}

// Committed reads the inputs the generator builds the SDK from in schemaDir:
// the stable schema, merged with the manifest when there is one, else with
// the live unstable schema when there is one. The provenance is nil when
// there is neither. The generator and the tests of the protocol table both
// read the schema through it, so the tests check the model the SDK ships
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G18).
func Committed(schemaDir string) (*Meta, *load.Schema, *Provenance, error) {
	meta, err := ReadMeta(schemaDir)
	if err != nil {
		return nil, nil, nil, err
	}
	schema, err := ReadSchema(schemaDir)
	if err != nil {
		return nil, nil, nil, err
	}
	unstableMeta, unstableMetaFound, err := ReadMetaUnstable(schemaDir)
	if err != nil {
		return nil, nil, nil, err
	}
	unstableSchema, unstableSchemaFound, err := ReadSchemaUnstable(schemaDir)
	if err != nil {
		return nil, nil, nil, err
	}
	if unstableMetaFound != unstableSchemaFound {
		return nil, nil, nil, fmt.Errorf("unstable schema/meta mismatch: meta found=%v schema found=%v", unstableMetaFound, unstableSchemaFound)
	}
	// The manifest, when present, is the unstable-origin API, frozen; the live
	// unstable files have no part in it
	// (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, item 1).
	manifest, manifestFound, err := ReadUnstableManifest(schemaDir)
	if err != nil {
		return nil, nil, nil, err
	}
	if manifestFound {
		return MergeManifest(meta, schema, manifest)
	}
	if !unstableMetaFound {
		return meta, schema, nil, nil
	}
	return MergeStableAndUnstable(meta, schema, unstableMeta, unstableSchema)
}
