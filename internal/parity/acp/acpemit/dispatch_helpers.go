package acpemit

import (
	"go/ast"
	"go/token"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
)

// invalidParams returns nil, NewInvalidParams(map[string]any{"error": err.Error()}).
func invalidParams() ast.Stmt {
	return emit.Ret(emit.NilExpr(), emit.Call(emit.ID("NewInvalidParams"),
		emit.Composite(emit.RawMap(emit.ID("any")), emit.KV(emit.Str("error"), emit.Call(emit.Dot("err", "Error")))),
	))
}

// toRequestError returns nil, toReqErr(err).
func toRequestError() ast.Stmt {
	return emit.Ret(emit.NilExpr(), emit.Call(emit.ID("toReqErr"), emit.ID("err")))
}

// methodNotFound returns nil, NewMethodNotFound(method).
func methodNotFound() ast.Stmt {
	return emit.Ret(emit.NilExpr(), emit.Call(emit.ID("NewMethodNotFound"), emit.ID("method")))
}

// kindCheck refuses a method received as the other kind: a request sent
// without an id is not handled, and nothing answers it; a notification sent
// with an id is answered method not found, as no request of that name exists
// (0019-PLAN-behaviour-fixes.md, B12).
func kindCheck(notification bool) ast.Stmt {
	if notification {
		return emit.IfStmt(nil, emit.Call(emit.ID("sentAsRequest"), emit.ID("ctx")), methodNotFound())
	}
	return emit.IfStmt(nil, emit.Call(emit.ID("sentAsNotification"), emit.ID("ctx")),
		emit.Ret(emit.NilExpr(), emit.Call(emit.ID("NewInvalidRequest"), emit.Composite(emit.RawMap(emit.ID("any")),
			emit.KV(emit.Str("error"), emit.Binary(emit.ID("method"), token.ADD, emit.Str(" is a request, and it was sent without an id")))))))
}

// unmarshalValidate decodes params into p and validates it. Params left out
// decode as an empty object (0019-PLAN-behaviour-fixes.md, B3).
func unmarshalValidate(conn ast.Expr, typeName string, gate ast.Expr) []ast.Stmt {
	return []ast.Stmt{
		emit.VarStmt("p", emit.ID(typeName)),
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(emit.ID("decodeParams"), emit.ID("params"), emit.Addr(emit.ID("p")))), emit.ErrNotNil(),
			invalidParams()),
		// The receiving order: the consumer's rewrite hook, validation, the
		// validation hook (0015-MADR-validate-absolute-protocol-paths.md, H1).
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(emit.Sel(conn, "checkInbound"), emit.ID("ctx"), emit.ID("method"), emit.Addr(emit.ID("p")), gate)), emit.ErrNotNil(),
			emit.Ret(emit.NilExpr(), emit.Call(emit.ID("inboundError"), emit.ID("err")))),
	}
}

// agentAssert returns the interface assertion prelude for the interface a
// method is called through and the receiver the method is called on.
func agentAssert(f *emit.GoFile, in acpmodel.Interface, methodName, paramType, respType string, hasResponse bool) ([]ast.Stmt, ast.Expr) {
	switch in.Binding {
	case acpmodel.BindAgentOptional:
		return namedAssert(emit.Dot("a", "agent"), in.Var, in.Name), emit.ID(in.Var)
	case acpmodel.BindAgentExperimental:
		return singleMethodAssert(f, emit.Dot("a", "agent"), in.Var, methodName, paramType, respType, hasResponse), emit.ID(in.Var)
	default:
		return nil, emit.Dot("a", "agent")
	}
}

// clientAssert returns the interface assertion prelude for the interface a
// method is called through and the receiver the method is called on.
func clientAssert(f *emit.GoFile, in acpmodel.Interface, methodName, paramType, respType string, hasResponse bool) ([]ast.Stmt, ast.Expr) {
	switch in.Binding {
	case acpmodel.BindClientExperimental:
		return singleMethodAssert(f, emit.Dot("c", "client"), in.Var, methodName, paramType, respType, hasResponse), emit.ID(in.Var)
	default:
		return nil, emit.Dot("c", "client")
	}
}

// namedAssert is name, ok := receiver.(iface); if !ok { return method not found }.
func namedAssert(receiver ast.Expr, name, iface string) []ast.Stmt {
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID(name), emit.ID("ok")), emit.TypeAssert(receiver, emit.ID(iface))),
		emit.IfStmt(nil, emit.Not(emit.ID("ok")), methodNotFound()),
	}
}

// singleMethodAssert asserts receiver to an anonymous one-method interface.
func singleMethodAssert(f *emit.GoFile, receiver ast.Expr, name, methodName, paramType, respType string, hasResponse bool) []ast.Stmt {
	res := []*ast.Field{emit.Param("", emit.ID("error"))}
	if hasResponse {
		res = []*ast.Field{emit.Param("", emit.ID(respType)), emit.Param("", emit.ID("error"))}
	}
	iface := &ast.InterfaceType{Methods: emit.Fields(&ast.Field{
		Names: []*ast.Ident{emit.ID(methodName)},
		Type:  emit.FuncType([]*ast.Field{emit.Param("", f.Qual(emit.PkgContext, "Context")), emit.Param("", emit.ID(paramType))}, res...),
	})}
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID(name), emit.ID("ok")), emit.TypeAssert(receiver, iface)),
		emit.IfStmt(nil, emit.Not(emit.ID("ok")), methodNotFound()),
	}
}

// recvCall is recv.method(ctx, p).
func recvCall(recv ast.Expr, methodName string) *ast.CallExpr {
	return emit.Call(emit.Sel(recv, methodName), emit.ID("ctx"), emit.ID("p"))
}

// callNoResult calls a method that returns only an error.
func callNoResult(recv ast.Expr, methodName string) []ast.Stmt {
	return []ast.Stmt{
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), recvCall(recv, methodName)), emit.ErrNotNil(), toRequestError()),
		emit.Ret(emit.NilExpr(), emit.NilExpr()),
	}
}

// callWithResult calls a method that returns a response and an error, and
// returns the response through checkedResult.
func callWithResult(conn, recv ast.Expr, methodName string, gate ast.Expr) []ast.Stmt {
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID("resp"), emit.ID("err")), recvCall(recv, methodName)),
		emit.IfStmt(nil, emit.ErrNotNil(), toRequestError()),
		checkedResult(conn, gate),
	}
}

// checkedResult is return conn.checkResult(method, &p, &resp): a result that
// fails validation as sent is answered -32603 instead
// (0015-MADR-validate-absolute-protocol-paths.md, E1), and so is one the
// connection's result check for the method refuses against the params
// (0040-MADR-check-elicitation-forms-answers-and-urls.md, item 6). Pointers,
// so nothing is copied (0019-PLAN-idioms-performance.md, D6).
func checkedResult(conn, gate ast.Expr) ast.Stmt {
	return emit.Ret(emit.Call(emit.Sel(conn, "checkResult"), emit.ID("method"), emit.Addr(emit.ID("p")), emit.Addr(emit.ID("resp")), gate))
}
