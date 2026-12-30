package acpload

import (
	"context"
	"fmt"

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

// parseMeta decodes a meta file strictly, walking it first for a repeated key,
// for a caller that passes raw bytes. Its version must be 1 or more: a
// missing one would make ProtocolVersionNumber 0
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G8).
func parseMeta(b []byte) (*Meta, error) {
	if err := load.DuplicateKey(b); err != nil {
		return nil, err
	}
	return decodeMeta(b)
}

// decodeMeta decodes a meta file strictly. The bytes have been walked: a run's
// Inputs acquired them through its loader.
func decodeMeta(b []byte) (*Meta, error) {
	var meta Meta
	if err := load.DecodeStrict(b, &meta); err != nil {
		return nil, err
	}
	if meta.Version < 1 {
		return nil, fmt.Errorf("version %d; want 1 or more", meta.Version)
	}
	return &meta, nil
}

// ReadMeta loads schema/meta.json. Like every function of this package that
// reads, it takes the caller's context and passes it to the run's loader.
func ReadMeta(ctx context.Context, schemaDir string) (*Meta, error) {
	return oneCall(schemaDir).Meta(ctx)
}

// ReadSchema loads schema/schema.json.
func ReadSchema(ctx context.Context, schemaDir string) (*load.Schema, error) {
	return oneCall(schemaDir).Schema(ctx)
}

// ReadMetaUnstable loads schema/meta.unstable.json when present.
// The returned boolean indicates whether the file was found.
func ReadMetaUnstable(ctx context.Context, schemaDir string) (*Meta, bool, error) {
	return oneCall(schemaDir).UnstableMeta(ctx)
}

// ReadSchemaUnstable loads schema/schema.unstable.json when present.
// The returned boolean indicates whether the file was found.
func ReadSchemaUnstable(ctx context.Context, schemaDir string) (*load.Schema, bool, error) {
	return oneCall(schemaDir).UnstableSchema(ctx)
}

// Committed reads the inputs the generator builds the SDK from in schemaDir:
// the stable schema, merged with the manifest when there is one, else with
// the live unstable schema when there is one. The provenance is nil when
// there is neither. The generator and the tests of the protocol table both
// read the schema through it, so the tests check the model the SDK ships
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G18).
func Committed(ctx context.Context, schemaDir string) (*Meta, *load.Schema, *Provenance, error) {
	return CommittedFrom(ctx, oneCall(schemaDir))
}

// CommittedFrom is Committed over the run input object in, so a run that reads
// the same files again reads them once.
func CommittedFrom(ctx context.Context, in *Inputs) (*Meta, *load.Schema, *Provenance, error) {
	meta, err := in.Meta(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	schema, err := in.Schema(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	unstableMeta, unstableMetaFound, err := in.UnstableMeta(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	unstableSchema, unstableSchemaFound, err := in.UnstableSchema(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if unstableMetaFound != unstableSchemaFound {
		return nil, nil, nil, fmt.Errorf("unstable schema/meta mismatch: meta found=%v schema found=%v", unstableMetaFound, unstableSchemaFound)
	}
	// The manifest, when present, is the unstable-origin API, frozen; the live
	// unstable files have no part in it
	// (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, item 1).
	manifest, manifestFound, err := in.Manifest(ctx)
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
