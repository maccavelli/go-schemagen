package acpemit

import (
	"go/ast"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
)

// constantsFile builds constants_gen.go: the version and method constants.
func constantsFile(m *acpmodel.Model) *emit.GoFile {
	f := newFile()
	f.Comment("ProtocolVersionNumber is the ACP protocol version supported by this SDK.")
	f.Add(emit.ConstDecl(false, emit.ConstSpec("ProtocolVersionNumber", nil, emit.IntLit(m.Version))))

	f.Comment("Agent method names")
	f.Add(methodConsts(f, m.AgentMethods))

	f.Comment("Client method names")
	f.Add(methodConsts(f, m.ClientMethods))

	if len(m.Protocol) > 0 {
		f.Comment("Protocol method names")
		f.Add(methodConsts(f, m.Protocol))
	}

	return f
}

// methodConsts declares <const> = "wire" for each method, in the model's
// order, sorted by meta key. The constant of a method the unstable manifest
// keeps carries its notice
// (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, item 1).
func methodConsts(f *emit.GoFile, methods []*acpmodel.Method) *ast.GenDecl {
	var specs []*ast.ValueSpec
	for _, mi := range methods {
		s := emit.ConstSpec(mi.Const, nil, emit.Str(mi.Wire))
		if d := mi.Deprecation; d != nil && d.Notice == acpmodel.FrozenNotice {
			s.Doc = emit.DocLines(methodNotice(f, nil, mi)...)
		}
		specs = append(specs, s)
	}
	return emit.ConstDecl(true, specs...)
}
