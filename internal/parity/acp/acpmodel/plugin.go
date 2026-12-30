package acpmodel

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/internal/util"
	"github.com/maccavelli/go-schemagen/load"
	"github.com/maccavelli/go-schemagen/model"
)

// Model is ACP's model: the engine's model of the schema's types, with the
// methods, interfaces and capability gates ACP's meta and protocol table
// add. Its methods are ACP's passes over the engine's model, declared on this
// type because Go allows methods on *model.Model only inside package model
// (0001-MADR, row S47 and SM04).
type Model struct {
	*model.Model

	// Version is the protocol version of the meta files.
	Version int
	// meta is the merged meta.
	meta *acpload.Meta

	// unstable are the marks of unstable origin, set by the Built hook.
	unstable unstableMarks

	// Gated lists, in type order, each type with a gates method and what it
	// checks (0017-MADR-remediate-acp-v1-conformance-violations.md, G1).
	Gated []*Gates

	// AgentMethodConsts, ClientMethodConsts, and ProtocolMethodConsts map a
	// meta method key to the name of its constant.
	AgentMethodConsts    map[string]string
	ClientMethodConsts   map[string]string
	ProtocolMethodConsts map[string]string

	// AgentMethods and ClientMethods hold the methods of each side, sorted by
	// meta key. Protocol holds the protocol methods, which have constants
	// and no interface.
	AgentMethods  []*Method
	ClientMethods []*Method
	Protocol      []*Method
	// Initialize is the agent method that negotiates the connection, from
	// the protocol table's initialize rule, or nil.
	Initialize *Method
	// Interfaces are the Go interfaces the methods are called through, in
	// binding order: the SDK's four and each protocol-table interface a
	// method binds to.
	Interfaces []Interface
}

// Input is what Build resolves: the merged meta and schema, the merge's
// provenance, which may be nil when there is no unstable schema, and the
// protocol table, which may be nil for none.
type Input struct {
	Meta       *acpload.Meta
	Schema     *load.Schema
	Provenance *acpload.Provenance
	Protocol   *Protocol
	// MaxRefHops is model.Input.MaxRefHops: zero is the default.
	MaxRefHops int
}

// fixedNames are package-level names the generator declares whatever the schema holds.
var fixedNames = []string{"ProtocolVersionNumber", "Agent", "AgentExperimental", "Client", "ClientExperimental"}

// Of returns ACP's model of m, which ACP's plug-in built, or nil.
func Of(m *model.Model) *Model {
	if am, ok := m.Ext.(*Model); ok {
		return am
	}
	return nil
}

// Build resolves in through the engine with ACP's plug-in, under ctx.
func Build(ctx context.Context, in Input) (*Model, error) {
	m, err := model.Build(ctx, model.Input{Schema: in.Schema, Provenance: in.Provenance.Engine(), File: acpload.StableSchemaFile, Plugin: Plugin(in.Meta, in.Provenance, in.Protocol), MaxRefHops: in.MaxRefHops})
	if err != nil {
		return nil, err
	}
	return Of(m), nil
}

// typeRules are the table's type rules, which the engine applies.
func (p *Protocol) typeRules() model.Rules {
	if p == nil {
		return model.Rules{}
	}
	return model.Rules{
		HandWrittenHelpers: p.HandWrittenHelpers,
		AbsolutePaths:      p.AbsolutePaths,
		PatchFields:        p.PatchFields,
		NullRetained:       p.NullRetained,
		KeyLessFallbacks:   p.KeyLessFallbacks,
		EmptyClears:        p.EmptyClears,
		NonEmptyArrays:     p.NonEmptyArrays,
		KeyOrders:          p.KeyOrders,
		DocNotes:           p.DocNotes,
		DeprecationNotes:   p.DeprecationNotes,
	}
}

// Plugin is ACP as a plug-in of the engine: meta's methods and the protocol
// table p's method, interface and capability rules, over the merge's
// provenance prov. Built marks what is of unstable origin, Resolve builds the
// methods and gates, and Finish marks deprecated methods, builds the
// interfaces and applies the frozen marks, in the order acp-go-sdk2's
// generator ran them. The name suffixes and the constructors skipped for an
// x-docs-ignore union are those acp-go-sdk2's engine applied to every schema
// (0001-MADR, SM14, SM15 and SM17).
func Plugin(meta *acpload.Meta, prov *acpload.Provenance, p *Protocol) *model.Plugin {
	var (
		r  *rules
		am *Model
	)
	if meta == nil {
		meta = &acpload.Meta{}
	}
	return &model.Plugin{
		Rules:          p.typeRules(),
		Reserved:       fixedNames,
		ValidateAlways: isRPCTypeName,
		// acp-go-sdk2's engine accepts union variants it cannot tell apart,
		// by design, and decodes them in schema order
		// (0014-MADR-union-constructors-take-every-required-key.md, V3), so
		// ACP's plug-in accepts them whatever its table holds (0001-MADR, S3,
		// SM13).
		AcceptIndistinguishableVariants: true,
		NameSuffixes:                    []string{"Request", "Response", "Notification"},
		SkipConstructors:                func(_ string, d *load.Definition) bool { return acpload.DocsIgnored(d) },
		Built: func(m *model.Model) error {
			am = &Model{Model: m}
			m.Ext = am
			am.markUnstable(prov)
			return nil
		},
		Resolve: func(m *model.Model, n *model.Namer) error {
			var err error
			if r, err = newRules(p); err != nil {
				return fmt.Errorf(tablePrefix+"%w", err)
			}
			am.Version = meta.Version
			am.meta = meta
			am.AgentMethodConsts = map[string]string{}
			am.ClientMethodConsts = map[string]string{}
			am.ProtocolMethodConsts = map[string]string{}
			for _, side := range []struct {
				prefix  string
				methods map[string]string
				consts  map[string]string
			}{
				{"AgentMethod", meta.AgentMethods, am.AgentMethodConsts},
				{"ClientMethod", meta.ClientMethods, am.ClientMethodConsts},
				{"ProtocolMethod", meta.ProtocolMethods, am.ProtocolMethodConsts},
			} {
				for _, key := range slices.Sorted(maps.Keys(side.methods)) {
					c := side.prefix + util.ToExportedField(key)
					if err := n.Declare(c, fmt.Sprintf("method %q", side.methods[key])); err != nil {
						return err
					}
					side.consts[key] = c
				}
			}
			if err := buildMethods(am, prov, r); err != nil {
				return err
			}
			return steps(
				func() error { return am.linkPromptTurns(r) },
				func() error { return am.linkCancelledRequests(r) },
				func() error { return am.linkInitialize(r) },
				func() error { return am.checkCapabilities(r) },
				func() error { return am.resolveGates(r) },
			)
		},
		Finish: func(_ *model.Model, n *model.Namer) error {
			am.markMethodDeprecations()
			return steps(
				func() error { return am.buildInterfaces(n, r) },
				func() error { am.applyFrozenDeprecations(); return nil },
			)
		},
	}
}

// steps runs each step in order, stopping at the first error, which it
// prefixes as acp-go-sdk2's generator did.
func steps(list ...func() error) error {
	for _, step := range list {
		if err := step(); err != nil {
			return fmt.Errorf(tablePrefix+"%w", err)
		}
	}
	return nil
}

// markMethodDeprecations marks each method whose notification or request
// definition is marked (0024-PLAN-api-gate-and-deprecation.md), after the
// engine has applied the deprecation notes.
func (m *Model) markMethodDeprecations() {
	for _, mi := range slices.Concat(m.AgentMethods, m.ClientMethods) {
		for _, name := range []string{mi.Notif, mi.Req} {
			if t := m.Type(name); name != "" && t != nil && t.Deprecation != nil {
				mi.Deprecation = &model.Deprecation{Note: t.Deprecation.Note, Definition: t.Origin.Key}
				break
			}
		}
	}
}

// isRPCTypeName reports whether name is a request, response, or notification
// type: each has a Validate method, even with nothing to check.
func isRPCTypeName(name string) bool {
	return strings.HasSuffix(name, "Request") || strings.HasSuffix(name, "Response") || strings.HasSuffix(name, "Notification")
}
