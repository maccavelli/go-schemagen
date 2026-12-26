package acpemit

import (
	"go/ast"
	"go/token"

	"github.com/maccavelli/go-schemagen/emit"
)

// helperQuotedIDs quotes the list of ids an advertised check accepts, for the
// refusal's text (0050-PLAN-auth-method-ids-and-the-prompt-result-for-issue-14.md,
// phase 1, D4).
const helperQuotedIDs = "quotedIDs"

// quotedIDs is ACP's helper as a plug-in helper of the engine, emitted after
// unknownString, where acp-go-sdk2's engine emitted it (0001-MADR, SM19).
var quotedIDs = emit.Helper{Name: helperQuotedIDs, After: emit.HelperUnknownString, Emit: emitQuotedIDs}

// emitQuotedIDs emits
//
//	func quotedIDs[T ~string](ids []T) string
//
// which quotes each of ids and joins them with ", ", or returns "none" for
// none: the list a refusal of an unadvertised id names
// (0050-MADR-auth-method-ids-and-the-prompt-result-for-issue-14.md, D4).
func emitQuotedIDs(f *emit.GoFile) {
	fn := emit.Function(helperQuotedIDs,
		emit.FuncType([]*ast.Field{emit.Param("ids", emit.SliceOf(emit.ID("T")))}, emit.Param("", emit.ID("string"))),
		emit.IfStmt(nil, emit.Binary(emit.Call(emit.ID("len"), emit.ID("ids")), token.EQL, emit.IntLit(0)), emit.Ret(emit.Str("none"))),
		emit.Define(emit.Exprs(emit.ID("quoted")), emit.Call(emit.ID("make"), emit.SliceOf(emit.ID("string")), emit.IntLit(0), emit.Call(emit.ID("len"), emit.ID("ids")))),
		emit.RangeStmt(emit.ID("_"), emit.ID("s"), emit.ID("ids"),
			emit.Assign(emit.Exprs(emit.ID("quoted")), emit.Call(emit.ID("append"), emit.ID("quoted"), emit.Call(f.Qual(emit.PkgFmt, "Sprintf"), emit.Str("%q"), emit.ID("s"))))),
		emit.Ret(emit.Call(f.Qual("strings", "Join"), emit.ID("quoted"), emit.Str(", "))),
	)
	fn.Type.TypeParams = emit.Fields(emit.Param("T", &ast.UnaryExpr{Op: token.TILDE, X: emit.ID("string")}))
	f.Line()
	f.Comment("quotedIDs quotes each of ids and joins them with \", \", or returns \"none\"",
		"for none.")
	f.Add(fn)
}
