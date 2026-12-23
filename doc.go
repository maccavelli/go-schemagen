// Package schemagen is the root of the go-schemagen module: the fleet's shared
// JSON Schema generator, written against the Go standard library alone.
//
// The module will generate Go types, Validate methods and strict decoders from
// draft 2020-12 JSON Schema, and JSON Schema from Go types, at build time and
// at run time, under one keyword policy. Protocol tables are plug-ins, passed
// as Go values by each adopter's own generator command.
//
// This package holds no code. The engine packages (load, model, codec, emit,
// output, reflector, toolschema and cli) arrive in later phases of
// docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md, which also
// records why the module exists. The module stays at v0 until its parity gate
// holds for its first two adopters.
package schemagen
