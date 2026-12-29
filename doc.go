// Package schemagen is the root of the go-schemagen module: the fleet's shared
// JSON Schema generator, written against the Go standard library alone.
//
// The module generates Go types, Validate methods and decoders from draft
// 2020-12 JSON Schema. Strict decoders, JSON Schema from Go types, at build
// time and at run time, and one keyword policy over both are planned. Protocol
// tables are plug-ins, passed as Go values by each adopter's own generator
// command.
//
// This package holds no code. The engine is in load, model, emit and output,
// with enginetest for its tests. The codec, reflector, toolschema and cli
// packages arrive in later phases of
// docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md, which also
// records why the module exists. The module stays at v0 until its parity gate
// holds for its first two adopters.
package schemagen
