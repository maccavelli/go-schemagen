// Package acpmodel is ACP as a plug-in of the engine's model: the protocol
// table, the methods and interfaces of each side, and the capability gates,
// built over the engine's model by the Resolve and Finish hooks of Plugin.
// Model embeds *model.Model, so ACP's passes are methods of its own type
// (docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, S47, SM04).
// It is a test-only copy, kept to prove parity until acp-go-sdk2 owns it.
package acpmodel
