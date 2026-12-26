package main

// runtimeFiles are the hand-written files of the SDK that refer to generated
// code only through what every schema generates: Agent, Client,
// ProtocolMethodCancelRequest, AgentSideConnection and ClientSideConnection
// with their handle methods, so the code generated for a synthetic schema
// compiles with them. helpers.go uses ACP types and is not one of them
// (0017-MADR-remediate-acp-v1-conformance-violations.md, S1). middleware.go and
// observer.go hold code connection.go calls
// (0046-PLAN-sending-and-receiving-middleware.md, deviation 3). deepcopy.go
// uses no ACP type (0049-PLAN-surface-fixes.md, phase 5).
var runtimeFiles = []string{"connection.go", "deepcopy.go", "doc.go", "errors.go", "extensions.go", "middleware.go", "observer.go"}
