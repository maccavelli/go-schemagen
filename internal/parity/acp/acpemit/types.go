package acpemit

import (
	"go/ast"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
)

// typesFile builds types_gen.go: all types and the Agent/Client interfaces.
func typesFile(m *acpmodel.Model) *emit.GoFile {
	f := newFile()
	emit.TypeDecls(f, m.Model)
	emitRPCInterfaces(f, m)
	markGateHelpers(f, m)
	emit.DecodeHelpers(f, m.Model)
	if mi := m.Initialize; mi != nil {
		f.Line()
		f.Comment("Negotiation is what initialize agreed on a connection: the request the",
			"client sent and the response the agent answered",
			"(0017-MADR-remediate-acp-v1-conformance-violations.md, G1 and N1).",
			"",
			// Each field is named as a word, so its type's comment documents it
			// (0056-PLAN-bring-the-docs-current-and-keep-them-current.md, phase 4b).
			"Request holds the request the client sent, and Response the response the",
			"agent answered.")
		f.Add(emit.TypeDecl("Negotiation", &ast.StructType{Fields: emit.Fields(emit.Param("Request", emit.ID(mi.Req)), emit.Param("Response", emit.ID(mi.Resp)))}))
		emitGates(f, m)
	}

	return f
}
