package acpemit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
)

// sessionKey is string(p.<field>), the session's key in sessionCancels.
func sessionKey(field string) ast.Expr { return emit.Call(emit.ID("string"), emit.Dot("p", field)) }

// lockCall is a.mu.Lock() or a.mu.Unlock().
func lockCall(name string) ast.Stmt { return emit.ExprStmt(emit.Call(emit.Dot("a", "mu", name))) }

// handleFunc is func (recv *recvType) handle(ctx, method, params) (any, *RequestError) { switch method { ... } }.
func handleFunc(f *emit.GoFile, recv, recvType string, cases []ast.Stmt) *ast.FuncDecl {
	cases = append(cases, emit.CaseOf(nil, methodNotFound()))
	return emit.Method(emit.Param(recv, emit.Star(emit.ID(recvType))), "handle",
		emit.FuncType(
			[]*ast.Field{emit.Param("ctx", f.Qual(emit.PkgContext, "Context")), emit.Param("method", emit.ID("string")), emit.Param("params", f.Qual(emit.PkgJSON, "RawMessage"))},
			emit.Param("", emit.ID("any")), emit.Param("", emit.Star(emit.ID("RequestError"))),
		),
		emit.SwitchStmt(emit.ID("method"), cases...),
	)
}

// promptCase runs a prompt turn under a context its session's cancel, a
// later prompt for the session, or $/cancel_request can cancel. storeTurn
// stores the turn as the prompt-overlap policy has it, or refuses it, which
// is answered at once without the handler. As the handler returns, the turn
// is removed and its context's cause read once, under the lock session/cancel
// takes: a turn cancelled by then is answered with the cancelled stop reason,
// keeping the rest of the handler's result, and a cancel that comes later
// finds no turn and changes nothing
// (0017-MADR-remediate-acp-v1-conformance-violations.md, P1;
// 0021-PLAN-resolve-issues-4-and-5-before-v1-14-0.md, step 3).
//
// The handler's context carries the turn's tool-call streams, and when the
// handler returns their unfinished state is written before anything else, on
// the request's context without its cancellation and with no lock held, so
// the answer never overtakes a call's last state and a session/cancel is
// handled meanwhile
// (0052-MADR-agent-tool-call-snapshot-stream-and-message-size-default.md,
// D3).
func promptCase(f *emit.GoFile, recv ast.Expr, mi *acpmodel.Method, gate ast.Expr) []ast.Stmt {
	field := mi.SessionField
	refused := emit.Call(emit.ID("NewInternalError"), emit.Composite(emit.RawMap(emit.ID("any")),
		emit.KV(emit.Str("error"), emit.Str("a prompt turn is already running for this session")),
		emit.KV(emit.Str(mi.SessionKey), emit.Dot("p", field))))
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID("r")), emit.Call(emit.ID("receiptOf"), emit.ID("ctx"))),
		emit.Define(emit.Exprs(emit.ID("reqCtx"), emit.ID("cancel")), emit.Call(f.Qual(emit.PkgContext, "WithCancelCause"), emit.ID("ctx"))),
		emit.Define(emit.Exprs(emit.ID("reqCtx"), emit.ID("streams")), emit.Call(emit.ID("withTurnStreams"), emit.ID("reqCtx"))),
		emit.Define(emit.Exprs(emit.ID("turn")), emit.Addr(emit.Composite(emit.ID("promptTurn"), emit.KV(emit.ID("cancel"), emit.ID("cancel")), emit.KV(emit.ID("receipt"), emit.ID("r"))))),
		lockCall("Lock"),
		emit.Define(emit.Exprs(emit.ID("stored")), emit.Call(emit.Dot("a", "storeTurn"), sessionKey(field), emit.ID("turn"))),
		lockCall("Unlock"),
		emit.IfStmt(nil, emit.Not(emit.ID("stored")),
			emit.ExprStmt(emit.Call(emit.ID("cancel"), emit.NilExpr())),
			emit.Ret(emit.NilExpr(), refused)),
		emit.Define(emit.Exprs(emit.ID("resp"), emit.ID("err")), emit.Call(emit.Sel(recv, mi.GoName), emit.ID("reqCtx"), emit.ID("p"))),
		emit.ExprStmt(emit.Call(emit.Dot("streams", "flush"), emit.Call(f.Qual(emit.PkgContext, "WithoutCancel"), emit.ID("ctx")))),
		lockCall("Lock"),
		emit.ExprStmt(emit.Call(emit.Dot("a", "removeTurn"), sessionKey(field), emit.ID("turn"))),
		emit.Define(emit.Exprs(emit.ID("cause")), emit.Call(f.Qual(emit.PkgContext, "Cause"), emit.ID("reqCtx"))),
		lockCall("Unlock"),
		emit.ExprStmt(emit.Call(emit.ID("cancel"), emit.NilExpr())),
		emit.IfStmt(nil, emit.Binary(emit.ID("promptReturned"), token.NEQ, emit.NilExpr()), emit.ExprStmt(emit.Call(emit.ID("promptReturned")))),
		emit.IfStmt(nil, emit.Binary(emit.ID("cause"), token.NEQ, emit.NilExpr()),
			emit.IfStmt(nil, emit.ErrNotNil(), emit.Assign(emit.Exprs(emit.ID("resp")), emit.Composite(emit.ID(mi.Resp)))),
			emit.Assign(emit.Exprs(emit.Dot("resp", mi.StopField), emit.ID("err")), emit.ID(mi.StopConst), emit.NilExpr()),
		),
		emit.IfStmt(nil, emit.ErrNotNil(), toRequestError()),
		checkedResult(emit.Dot("a", "conn"), gate),
	}
}

// cancelActivePrompt cancels the in-flight prompt-turn context of the session,
// if any, with ErrPromptCancelled as its cause.
//
// A turn received after the cancel is not its: a cancel the receive loop read
// before the prompt does not apply to it. Every cancel is kept in lateCancels,
// whether or not it found a turn, for a prompt received before it whose turn
// is not stored yet (0017-PLAN-remediate-acp-v1-conformance-violations.md,
// step 5 deviation; 0019-PLAN-behaviour-fixes.md, B5); keepCancel bounds what
// is kept (B7). A cancel with no receipt applies to the running turn.
func cancelActivePrompt(field string) []ast.Stmt {
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID("s")), emit.Call(emit.ID("receiptOf"), emit.ID("ctx"))),
		lockCall("Lock"),
		emit.ExprStmt(emit.Call(emit.Dot("a", "cancelTurns"), sessionKey(field), emit.ID("s"))),
		emit.ExprStmt(emit.Call(emit.Dot("a", "conn", "keepCancel"), emit.Dot("a", "lateCancels"), sessionKey(field), emit.ID("s"))),
		lockCall("Unlock"),
	}
}

// side is what tells the two side connections apart.
type side struct {
	// typeName, ctor and local name the type, its constructor and the
	// constructor's variable; field and iface the handler it dispatches to;
	// aware and setter the hand-written interface through which the
	// constructor hands the handler its connection, and its method.
	typeName, ctor, local, field, iface, aware, setter string
	// recv is the receiver name of the type's generated methods.
	recv string
	// doc and ctorDoc are the type's and the constructor's doc comments; peer
	// names the other side in Connection's.
	doc, ctorDoc []string
	peer         string
	// promptTurns is true when the side holds prompt-turn contexts, pending
	// when it answers requests itself on a prompt-turn cancel, and negotiated
	// when it records what initialize agreed. holds is true when it sends
	// initialize, and so holds a received message while its initialize is in
	// flight (0030-MADR-record-initialize-on-arrival.md, question 2).
	promptTurns, pending, negotiated, holds bool
	// guardsInitialize names initialize's constant when the side answers
	// initialize, and so refuses a receiving middleware that replaces the
	// answer it recorded; it is empty otherwise
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, R2).
	guardsInitialize string
}

// initializeConst is the name of initialize's method constant, or empty when
// m has no initialize.
func initializeConst(m *acpmodel.Model) string {
	if m.Initialize == nil {
		return ""
	}
	return m.Initialize.Const
}

// agentSide and clientSide describe the two side connections of m
// (0017-MADR-remediate-acp-v1-conformance-violations.md, S1).
func agentSide(m *acpmodel.Model) side {
	return side{
		typeName: "AgentSideConnection", ctor: "NewAgentSideConnection", local: "asc", field: "agent", recv: "a",
		iface: m.InterfaceOf(acpmodel.BindAgent).Name, aware: "AgentConnAware", setter: "SetAgentConnection",
		doc: []string{"AgentSideConnection represents the agent's view of a connection to a client.",
			"",
			"Its methods are safe for concurrent use. Messages sent from several",
			"goroutines are written whole, one at a time, in the order they reach the",
			"connection's writer (0024-PLAN-documentation.md, A5).",
		},
		ctorDoc: []string{
			"NewAgentSideConnection creates a new agent-side connection bound to the",
			"provided Agent implementation. Optional ConnectionOption values configure",
			"the underlying connection (e.g., WithMaxQueuedNotifications).",
			"",
			"It panics, naming the argument, when agent, peerInput or peerOutput is nil",
			"(0024-PLAN-behaviour-fixes.md, A1).",
		},
		peer:             "client",
		negotiated:       m.Initialize != nil,
		guardsInitialize: initializeConst(m),
		promptTurns: slices.ContainsFunc(m.AgentMethods, func(mi *acpmodel.Method) bool {
			return mi.PromptTurn || mi.CancelsPromptTurn
		}),
	}
}

func clientSide(m *acpmodel.Model) side {
	return side{
		typeName: "ClientSideConnection", ctor: "NewClientSideConnection", local: "csc", field: "client", recv: "c",
		iface: m.InterfaceOf(acpmodel.BindClient).Name, aware: "ClientConnAware", setter: "SetClientConnection",
		doc: []string{"ClientSideConnection provides the client's view of the connection and implements Agent calls.",
			"",
			"Its methods are safe for concurrent use. Messages sent from several",
			"goroutines are written whole, one at a time, in the order they reach the",
			"connection's writer (0024-PLAN-documentation.md, A5).",
		},
		ctorDoc: []string{
			"NewClientSideConnection creates a new client-side connection bound to the",
			"provided Client implementation. Optional ConnectionOption values configure",
			"the underlying connection (e.g., WithMaxQueuedNotifications).",
			"",
			"It panics, naming the argument, when client, peerInput or peerOutput is nil",
			"(0024-PLAN-behaviour-fixes.md, A1).",
		},
		peer:       "agent",
		negotiated: m.Initialize != nil,
		holds:      m.Initialize != nil,
		pending: slices.ContainsFunc(m.ClientMethods, func(mi *acpmodel.Method) bool {
			return mi.CancelledByPromptCancel
		}),
	}
}

// emitSideConnection emits a side connection: its struct, which holds the
// state its rules need, its constructor, and the methods that forward to its
// Connection.
func emitSideConnection(f *emit.GoFile, s side) {
	fs := []*ast.Field{emit.Param("conn", emit.Star(emit.ID("Connection"))), emit.Param(s.field, emit.ID(s.iface))}
	if s.promptTurns {
		fs = append(fs,
			emit.Param("mu", f.Qual(emit.PkgSync, "Mutex")),
			emit.Param("sessionCancels", emit.MapOf(emit.ID("string"), emit.SliceOf(emit.Star(emit.ID("promptTurn"))))),
			emit.Param("lateCancels", emit.MapOf(emit.ID("string"), emit.ID("uint64"))))
	}
	if s.pending {
		fs = append(fs, emit.Param("pending", emit.ID("pendingRequests")))
	}
	if s.negotiated {
		fs = append(fs, emit.Param("negotiation", emit.Index(f.Qual(emit.PkgAtomic, "Pointer"), emit.ID("Negotiation"))))
	}
	if s.holds {
		fs = append(fs, emit.Param("initializing", emit.Index(f.Qual(emit.PkgAtomic, "Pointer"), emit.ID("initializeAttempt"))))
	}
	f.Comment(s.doc...)
	f.Add(emit.TypeDecl(s.typeName, &ast.StructType{Fields: emit.Fields(fs...)}))

	// A nil argument panics before anything is built, naming it, as
	// http.Handle does for a nil handler (0024-PLAN-behaviour-fixes.md, A1).
	var body []ast.Stmt
	for _, arg := range []string{s.field, "peerInput", "peerOutput"} {
		body = append(body, emit.IfStmt(nil, emit.Binary(emit.ID(arg), token.EQL, emit.NilExpr()),
			emit.ExprStmt(emit.Call(emit.ID("panic"), emit.Str("acp: "+s.ctor+": nil "+arg)))))
	}
	body = append(body,
		emit.Define(emit.Exprs(emit.ID(s.local)), emit.Addr(emit.Composite(emit.ID(s.typeName)))),
		emit.Assign(emit.Exprs(emit.Dot(s.local, s.field)), emit.ID(s.field)))
	if s.promptTurns {
		body = append(body, emit.Assign(emit.Exprs(emit.Dot(s.local, "sessionCancels")),
			emit.Call(emit.ID("make"), emit.MapOf(emit.ID("string"), emit.SliceOf(emit.Star(emit.ID("promptTurn")))))),
			emit.Assign(emit.Exprs(emit.Dot(s.local, "lateCancels")), emit.Call(emit.ID("make"), emit.MapOf(emit.ID("string"), emit.ID("uint64")))))
	}
	// The connection is assigned before it starts reading, so a message that
	// is already waiting never reaches handle with conn unset
	// (0018-MADR-start-side-connections-after-assignment.md); the handler is
	// handed it in between, for the same reason
	// (0019-PLAN-api-decisions.md, B2).
	body = append(body,
		emit.Assign(emit.Exprs(emit.Dot(s.local, "conn")), &ast.CallExpr{
			Fun:      emit.ID("buildConnection"),
			Args:     emit.Exprs(emit.Dot(s.local, "handleWithExtensions"), emit.ID("peerInput"), emit.ID("peerOutput"), emit.ID("opts")),
			Ellipsis: emit.PlaceholderPos,
		}))
	// The side that answers initialize refuses a receiving middleware's
	// replacement of its answer, which its record would not hold
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, R2).
	if s.guardsInitialize != "" {
		body = append(body, emit.Assign(emit.Exprs(emit.Dot(s.local, "conn", "guardInitialize")), emit.ID(s.guardsInitialize)))
	}
	body = append(body,
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("aware"), emit.ID("ok")), emit.TypeAssert(emit.ID(s.field), emit.ID(s.aware))), emit.ID("ok"),
			emit.ExprStmt(emit.Call(emit.Dot("aware", s.setter), emit.ID(s.local)))),
		emit.ExprStmt(emit.Call(emit.Dot(s.local, "conn", "start"))),
		emit.Ret(emit.ID(s.local)),
	)
	f.Line()
	f.Comment(s.ctorDoc...)
	f.Add(emit.Function(s.ctor, emit.FuncType([]*ast.Field{
		emit.Param(s.field, emit.ID(s.iface)),
		emit.Param("peerInput", f.Qual(emit.PkgIO, "Writer")),
		emit.Param("peerOutput", f.Qual(emit.PkgIO, "Reader")),
		emit.Param("opts", &ast.Ellipsis{Elt: emit.ID("ConnectionOption")}),
	}, emit.Param("", emit.Star(emit.ID(s.typeName)))), body...))

	recv := func() *ast.Field { return emit.Param(s.recv, emit.Star(emit.ID(s.typeName))) }
	f.Line()
	f.Comment("DroppedNotifications reports how many inbound notifications the underlying",
		"connection has dropped under OverflowDropNewest.")
	f.Add(emit.Method(recv(), "DroppedNotifications", emit.FuncType(nil, emit.Param("", emit.ID("uint64"))),
		emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "DroppedNotifications")))))
	f.Line()
	f.Comment("Done exposes a channel that closes when the connection ends: the peer",
		"disconnects, or Close or the overflow policy closes it.")
	f.Add(emit.Method(recv(), "Done", emit.FuncType(nil, emit.Param("", &ast.ChanType{Dir: ast.RECV, Value: &ast.StructType{Fields: emit.Fields()}})),
		emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "Done")))))
	f.Line()
	f.Comment("Close closes the underlying connection; see Connection.Close",
		"(0019-PLAN-api-decisions.md, B17).")
	f.Add(emit.Method(recv(), "Close", emit.FuncType(nil, emit.Param("", emit.ID("error"))),
		emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "Close")))))
	f.Line()
	// Why the connection ended, and a wait for its goroutines
	// (0026-MADR-connection-end-cause-and-wait.md).
	f.Comment("Err returns nil until the connection ends, and then why it ended; see",
		"Connection.Err.")
	f.Add(emit.Method(recv(), "Err", emit.FuncType(nil, emit.Param("", emit.ID("error"))),
		emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "Err")))))
	f.Line()
	f.Comment("Wait blocks until the connection has ended and every goroutine it started",
		"has returned, and then returns Err; see Connection.Wait.")
	f.Add(emit.Method(recv(), "Wait", emit.FuncType(nil, emit.Param("", emit.ID("error"))),
		emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "Wait")))))
	f.Line()
	f.Comment("SetLogger directs connection diagnostics to the provided logger.")
	f.Add(emit.Method(recv(), "SetLogger", emit.FuncType([]*ast.Field{emit.Param("l", emit.Star(f.Qual(emit.PkgSlog, "Logger")))}),
		emit.ExprStmt(emit.Call(emit.Dot(s.recv, "conn", "SetLogger"), emit.ID("l")))))
	f.Line()
	f.Comment(
		"Connection returns the underlying JSON-RPC connection.",
		"",
		"It is for requests the typed methods cannot make: a method the "+s.peer,
		"implements that this SDK's schema does not carry, or one whose response has",
		"fields the generated type drops. CallExtension covers only \"_\"-prefixed",
		"methods; for anything else, use SendRequest or SendNotification on the",
		"returned connection. It is the same connection the typed methods use, not a",
		"copy. It holds no record of initialize, so what is sent through it is not",
		"checked against the negotiated capabilities.",
	)
	f.Add(emit.Method(recv(), "Connection", emit.FuncType(nil, emit.Param("", emit.Star(emit.ID("Connection")))), emit.Ret(emit.Dot(s.recv, "conn"))))
	f.Line()
	// The hand-written extension dispatch, compiled with every schema, takes
	// its gate from here (0019-PLAN-api-decisions.md, B14).
	var inbound ast.Expr = emit.NilExpr()
	inboundName := "gate"
	if s.holds {
		inboundName = "heldGate"
	}
	if s.negotiated {
		inbound = emit.Dot(s.recv, inboundName)
	}
	f.Comment("inboundGate is the gate of the received messages the generated dispatch",
		"does not decode, the extension messages: "+inboundName+", or nil when the schema has",
		"no initialize (0019-PLAN-api-decisions.md, B14).")
	f.Add(emit.Method(recv(), "inboundGate", emit.FuncType(nil, emit.Param("", emit.ID("gateFunc"))), emit.Ret(inbound)))
	f.Line()
	if s.holds {
		f.Comment("heldGate is gate for a received message: one that gate refuses only for",
			"want of a record, while this side's initialize is in flight, waits until",
			"the answer has been judged, and is judged again; the connection's end, or",
			"no initialize in flight, leaves the refusal as it is",
			"(0030-MADR-record-initialize-on-arrival.md, question 2).")
		f.Add(emit.Method(recv(), "heldGate", emit.FuncType([]*ast.Field{emit.Param("method", emit.ID("string")), emit.Param("params", emit.ID("any"))}, emit.Param("", emit.ID("error"))),
			emit.Ret(emit.Call(emit.ID("holdUntilInitialized"), emit.Dot(s.recv, "gate"), emit.Call(emit.Dot(s.recv, "initializing", "Load")),
				emit.Call(emit.Dot(s.recv, "conn", "Done")), emit.ID("method"), emit.ID("params")))))
		f.Line()
	}
	if s.negotiated {
		f.Comment("gate checks a message of this connection against what initialize agreed",
			"(0017-MADR-remediate-acp-v1-conformance-violations.md, G1).")
		f.Add(emit.Method(recv(), "gate", emit.FuncType([]*ast.Field{emit.Param("method", emit.ID("string")), emit.Param("params", emit.ID("any"))}, emit.Param("", emit.ID("error"))),
			emit.Ret(emit.Call(emit.ID("gateMessage"), emit.Call(emit.Dot(s.recv, "negotiation", "Load")), emit.ID("method"), emit.ID("params")))))
		f.Line()
		f.Comment("resultGate checks a result of this connection, sent or received, against",
			"what initialize agreed.")
		f.Add(emit.Method(recv(), "resultGate", emit.FuncType([]*ast.Field{emit.Param("method", emit.ID("string")), emit.Param("result", emit.ID("any"))}, emit.Param("", emit.ID("error"))),
			emit.Ret(emit.Call(emit.ID("gateResult"), emit.Call(emit.Dot(s.recv, "negotiation", "Load")), emit.ID("method"), emit.ID("result")))))
		f.Line()
		f.Comment("Negotiated returns what initialize agreed on this connection, the request",
			"and the response of its last successful initialize, and false before one",
			"(0017-MADR-remediate-acp-v1-conformance-violations.md, G1). The record is",
			"the JSON form of what was sent and received, and each call returns a copy",
			"of it that shares no memory with the connection's or the caller's values",
			"(0019-PLAN-behaviour-fixes.md, B13).")
		f.Add(emit.Method(recv(), "Negotiated", emit.FuncType(nil, emit.Param("", emit.ID("Negotiation")), emit.Param("", emit.ID("bool"))),
			emit.Define(emit.Exprs(emit.ID("n")), emit.Call(emit.Dot(s.recv, "negotiation", "Load"))),
			emit.IfStmt(nil, emit.Binary(emit.ID("n"), token.EQL, emit.NilExpr()), emit.Ret(emit.Composite(emit.ID("Negotiation")), emit.ID("false"))),
			emit.Define(emit.Exprs(emit.ID("rec"), emit.ID("err")), emit.Call(emit.ID("jsonCopy"), emit.Star(emit.ID("n")))),
			emit.IfStmt(nil, emit.ErrNotNil(), emit.Ret(emit.Composite(emit.ID("Negotiation")), emit.ID("false"))),
			emit.Ret(emit.ID("rec"), emit.ID("true")),
		))
		f.Line()
	}
	if s.promptTurns {
		f.Comment("promptTurn is one prompt turn: its cancel function and the receipt number",
			"of its request. sessionCancels holds the running turns of each session by",
			"pointer, so a turn removes only its own entry, and lateCancels the receipt of",
			"each session's latest cancel, for a prompt received before it and not stored",
			"yet (0017-MADR-remediate-acp-v1-conformance-violations.md, P1;",
			"0021-PLAN-resolve-issues-4-and-5-before-v1-14-0.md, step 3).")
		f.Add(emit.TypeDecl("promptTurn", &ast.StructType{Fields: emit.Fields(
			emit.Param("cancel", f.Qual(emit.PkgContext, "CancelCauseFunc")), emit.Param("receipt", emit.ID("uint64")))}))
		f.Line()
		f.Comment("promptReturned, when a test sets it, runs after a prompt turn's handler",
			"returns and the turn is removed, before its answer is decided. It is nil",
			"outside tests.")
		f.Add(&ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{
			Names: []*ast.Ident{emit.ID("promptReturned")}, Type: &ast.FuncType{Params: emit.Fields()}}}})
		f.Line()
		f.Comment("errSuperseded is the cause of a prompt turn that a newer prompt of its",
			"session superseded (0019-PLAN-idioms-performance.md, D7).")
		f.Add(&ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{
			Names:  []*ast.Ident{emit.ID("errSuperseded")},
			Values: emit.Exprs(emit.Call(f.Qual(emit.PkgFmt, "Errorf"), emit.Str("%w: superseded by a new prompt"), emit.ID("ErrPromptCancelled"))),
		}}})
		f.Line()
		emitTurnStore(f, s)
	}
}

// emitTurnStore emits the side's prompt-turn store: storeTurn, removeTurn
// and cancelTurns, each called under a.mu, which keep sessionCancels by the
// connection's prompt-overlap policy
// (0021-PLAN-resolve-issues-4-and-5-before-v1-14-0.md, step 3).
func emitTurnStore(f *emit.GoFile, s side) {
	recv := func() *ast.Field { return emit.Param("a", emit.Star(emit.ID(s.typeName))) }
	turns := func() ast.Expr { return emit.Index(emit.Dot("a", "sessionCancels"), emit.ID("key")) }
	single := func() ast.Expr {
		return emit.Composite(emit.SliceOf(emit.Star(emit.ID("promptTurn"))), emit.ID("turn"))
	}
	keyTurn := func() []*ast.Field {
		return []*ast.Field{emit.Param("key", emit.ID("string")), emit.Param("turn", emit.Star(emit.ID("promptTurn")))}
	}
	late := emit.Binary(emit.Binary(emit.Dot("turn", "receipt"), token.NEQ, emit.IntLit(0)), token.LAND,
		emit.Binary(emit.Index(emit.Dot("a", "lateCancels"), emit.ID("key")), token.GTR, emit.Dot("turn", "receipt")))
	f.Comment("storeTurn stores turn, a prompt turn of the session key, as the connection's",
		"prompt-overlap policy has it, and reports false when the policy refuses it.",
		"Supersede, the default, cancels the stored turns, or this one when a stored",
		"turn was received after it; refuse refuses it while a turn is stored;",
		"concurrent adds it. A kept cancel received after the prompt cancels it, and",
		"under supersede a prompt newer than the kept cancel ends it, a prompt stored",
		"after a newer one being superseded anyway (0019-PLAN-behaviour-fixes.md, B5).",
		"The caller holds a.mu.")
	f.Add(emit.Method(recv(), "storeTurn", emit.FuncType(keyTurn(), emit.Param("", emit.ID("bool"))),
		emit.Define(emit.Exprs(emit.ID("supersedes")), emit.BoolLit(false)),
		emit.SwitchStmt(emit.Dot("a", "conn", "promptOverlap"),
			emit.CaseOf(emit.Exprs(emit.ID("PromptOverlapRefuse")),
				emit.IfStmt(nil, emit.Binary(emit.Call(emit.ID("len"), turns()), token.GTR, emit.IntLit(0)), emit.Ret(emit.BoolLit(false))),
				emit.Assign(emit.Exprs(turns()), single())),
			emit.CaseOf(emit.Exprs(emit.ID("PromptOverlapConcurrent")),
				emit.Assign(emit.Exprs(turns()), emit.Call(emit.ID("append"), turns(), emit.ID("turn")))),
			emit.CaseOf(nil,
				emit.RangeStmt(emit.ID("_"), emit.ID("prev"), turns(),
					emit.IfStmt(nil, emit.Binary(emit.Dot("prev", "receipt"), token.GTR, emit.Dot("turn", "receipt")),
						emit.ExprStmt(emit.Call(emit.Dot("turn", "cancel"), emit.ID("errSuperseded"))), emit.Ret(emit.BoolLit(true)))),
				emit.RangeStmt(emit.ID("_"), emit.ID("prev"), turns(), emit.ExprStmt(emit.Call(emit.Dot("prev", "cancel"), emit.ID("errSuperseded")))),
				emit.Assign(emit.Exprs(turns()), single()),
				emit.Assign(emit.Exprs(emit.ID("supersedes")), emit.BoolLit(true))),
		),
		emit.ElseIf(emit.IfStmt(nil, late, emit.ExprStmt(emit.Call(emit.Dot("turn", "cancel"), emit.ID("ErrPromptCancelled")))),
			emit.IfStmt(nil, emit.ID("supersedes"), emit.ExprStmt(emit.Call(emit.ID("delete"), emit.Dot("a", "lateCancels"), emit.ID("key"))))),
		emit.Ret(emit.BoolLit(true)),
	))
	f.Line()
	keep := func(body ast.Stmt) []ast.Stmt {
		return []ast.Stmt{
			emit.VarStmt("kept", emit.SliceOf(emit.Star(emit.ID("promptTurn")))),
			emit.RangeStmt(emit.ID("_"), emit.ID("t"), turns(), body),
			emit.IfElse(nil, emit.Binary(emit.Call(emit.ID("len"), emit.ID("kept")), token.EQL, emit.IntLit(0)),
				[]ast.Stmt{emit.ExprStmt(emit.Call(emit.ID("delete"), emit.Dot("a", "sessionCancels"), emit.ID("key")))},
				[]ast.Stmt{emit.Assign(emit.Exprs(turns()), emit.ID("kept"))}),
		}
	}
	appendKept := emit.Assign(emit.Exprs(emit.ID("kept")), emit.Call(emit.ID("append"), emit.ID("kept"), emit.ID("t")))
	f.Comment("removeTurn removes turn from the turns of the session key. The caller holds a.mu.")
	f.Add(emit.Method(recv(), "removeTurn", emit.FuncType(keyTurn()),
		keep(emit.IfStmt(nil, emit.Binary(emit.ID("t"), token.NEQ, emit.ID("turn")), appendKept))...))
	f.Line()
	applies := emit.Binary(emit.Binary(emit.ID("s"), token.EQL, emit.IntLit(0)), token.LOR, emit.Binary(emit.Dot("t", "receipt"), token.LSS, emit.ID("s")))
	f.Comment("cancelTurns cancels and removes every turn of the session key received before",
		"the cancel whose receipt is s, or every one when s is 0. The caller holds a.mu.")
	f.Add(emit.Method(recv(), "cancelTurns", emit.FuncType([]*ast.Field{emit.Param("key", emit.ID("string")), emit.Param("s", emit.ID("uint64"))}),
		keep(emit.IfElse(nil, applies,
			[]ast.Stmt{emit.ExprStmt(emit.Call(emit.Dot("t", "cancel"), emit.ID("ErrPromptCancelled")))},
			[]ast.Stmt{emit.Assign(emit.Exprs(emit.ID("kept")), emit.Call(emit.ID("append"), emit.ID("kept"), emit.ID("t")))}))...))
	f.Line()
}

// gateOf returns, for each use, a new expression of the side's gate called
// name: recv.<name> when the model has an initialize rule, nil otherwise.
func gateOf(m *acpmodel.Model, recv, name string) func() ast.Expr {
	return func() ast.Expr {
		if m.Initialize == nil {
			return emit.NilExpr()
		}
		return emit.Dot(recv, name)
	}
}

// capabilityMissing is the expression over n, a Negotiation, that is true when
// a capability is not advertised: root is the side's capabilities in n, and
// steps the fields of the path from it. A pointer on the path is missing when
// nil, and a final bool when false.
func capabilityMissing(root func() ast.Expr, steps []acpmodel.CapabilityStep) ast.Expr {
	upTo := func(k int) ast.Expr {
		x := root()
		for _, st := range steps[:k+1] {
			x = emit.Sel(x, st.Field)
		}
		return x
	}
	var cond ast.Expr
	or := func(e ast.Expr) {
		if cond == nil {
			cond = e
			return
		}
		cond = emit.Binary(cond, token.LOR, e)
	}
	for i, st := range steps {
		switch {
		case st.Pointer:
			or(emit.Binary(upTo(i), token.EQL, emit.NilExpr()))
		case i == len(steps)-1:
			or(emit.Not(upTo(i)))
		}
	}
	return cond
}

// emitGates emits Negotiation.Allows, the method gates of the protocol table,
// and gateMessage, which every typed message goes through
// (0017-MADR-remediate-acp-v1-conformance-violations.md, G1). Methods gated by
// one capability share a case.
func emitGates(f *emit.GoFile, m *acpmodel.Model) {
	type gate struct {
		root    func() ast.Expr
		mi      *acpmodel.Method
		methods []ast.Expr
	}
	var gates []*gate
	byCapability := map[string]*gate{}
	collect := func(methods []*acpmodel.Method, root func() ast.Expr) {
		for _, mi := range methods {
			if mi.Capability == "" {
				continue
			}
			key := mi.Side + " " + mi.Capability
			g := byCapability[key]
			if g == nil {
				g = &gate{root: root, mi: mi}
				byCapability[key] = g
				gates = append(gates, g)
			}
			g.methods = append(g.methods, emit.ID(mi.Const))
		}
	}
	collect(m.AgentMethods, func() ast.Expr { return emit.Dot("n", "Response", m.Initialize.RespCapsField) })
	collect(m.ClientMethods, func() ast.Expr { return emit.Dot("n", "Request", m.Initialize.ReqCapsField) })
	var cases []ast.Stmt
	for _, g := range gates {
		cases = append(cases, emit.CaseOf(g.methods,
			emit.IfStmt(nil, capabilityMissing(g.root, g.mi.CapabilitySteps),
				emit.Ret(emit.Addr(emit.Composite(emit.ID("CapabilityError"), emit.KV(emit.ID("Method"), emit.ID("method")), emit.KV(emit.ID("Capability"), emit.Str(g.mi.Capability))))))))
	}
	body := []ast.Stmt{}
	if len(cases) > 0 {
		body = append(body, emit.SwitchStmt(emit.ID("method"), cases...))
	}
	body = append(body, emit.Ret(emit.NilExpr()))
	f.Line()
	f.Comment("Allows reports whether the capabilities n records let method be sent: nil,",
		"or a *CapabilityError naming the capability that is not advertised",
		"(0017-MADR-remediate-acp-v1-conformance-violations.md, G1).")
	f.Add(emit.Method(emit.Param("n", emit.ID("Negotiation")), "Allows", emit.FuncType([]*ast.Field{emit.Param("method", emit.ID("string"))}, emit.Param("", emit.ID("error"))), body...))
	emitGater(f)
	f.Line()
	f.Comment("gateMessage checks a typed message against the record n of initialize:",
		"initialize itself passes; before it, nothing does; after it, a method the",
		"record does not allow does not, nor a property or variant it does not.")
	f.Add(emit.Function("gateMessage", emit.FuncType([]*ast.Field{
		emit.Param("n", emit.Star(emit.ID("Negotiation"))), emit.Param("method", emit.ID("string")), emit.Param("params", emit.ID("any")),
	}, emit.Param("", emit.ID("error"))),
		emit.IfStmt(nil, emit.Binary(emit.ID("method"), token.EQL, emit.ID(m.Initialize.Const)), emit.Ret(emit.NilExpr())),
		emit.IfStmt(nil, emit.Binary(emit.ID("n"), token.EQL, emit.NilExpr()),
			emit.Ret(emit.Call(f.Qual(emit.PkgFmt, "Errorf"), emit.Str("%s: %w"), emit.ID("method"), emit.ID("ErrNotInitialized")))),
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(emit.Dot("n", "Allows"), emit.ID("method"))), emit.ErrNotNil(), emit.Ret(emit.ID("err"))),
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("g"), emit.ID("ok")), emit.TypeAssert(emit.ID("params"), emit.ID("gater"))), emit.ID("ok"),
			emit.Ret(emit.Call(emit.Dot("g", "gates"), emit.ID("n"), emit.ID("method")))),
		emit.Ret(emit.NilExpr()),
	))
	f.Line()
	f.Comment("gateResult checks a result of method against the property and variant",
		"gates of the record n; the method itself was checked when the request was",
		"sent or received (0017-MADR-remediate-acp-v1-conformance-violations.md, G1).")
	f.Add(emit.Function("gateResult", emit.FuncType([]*ast.Field{
		emit.Param("n", emit.Star(emit.ID("Negotiation"))), emit.Param("method", emit.ID("string")), emit.Param("result", emit.ID("any")),
	}, emit.Param("", emit.ID("error"))),
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("g"), emit.ID("ok")), emit.TypeAssert(emit.ID("result"), emit.ID("gater"))), emit.Binary(emit.ID("ok"), token.LAND, emit.Binary(emit.ID("n"), token.NEQ, emit.NilExpr())),
			emit.Ret(emit.Call(emit.Dot("g", "gates"), emit.ID("n"), emit.ID("method")))),
		emit.Ret(emit.NilExpr()),
	))
	emitValueGates(f, m)
}

// agentFile builds agent_gen.go: the agent's handler and its outbound wrappers.
func agentFile(m *acpmodel.Model) *emit.GoFile {
	f := newFile()
	emitSideConnection(f, agentSide(m))
	gate, resultGate := gateOf(m, "a", "gate"), gateOf(m, "a", "resultGate")

	var cases []ast.Stmt
	for _, mi := range m.AgentMethods {
		var body []ast.Stmt
		if mi.Notif != "" {
			body = append(body, kindCheck(true))
			body = append(body, unmarshalValidate(emit.Dot("a", "conn"), mi.Notif, gate())...)
			// A prompt turn's cancel first cancels the session's in-flight prompt context.
			if mi.CancelsPromptTurn {
				body = append(body, cancelActivePrompt(mi.SessionField)...)
			}
			pre, recv := agentAssert(f, m.InterfaceOf(mi.Binding), mi.GoName, mi.Notif, "", false)
			body = append(body, pre...)
			body = append(body, callNoResult(recv, mi.GoName)...)
		} else {
			body = append(body, kindCheck(false))
			body = append(body, unmarshalValidate(emit.Dot("a", "conn"), mi.Req, gate())...)
			pre, recv := agentAssert(f, m.InterfaceOf(mi.Binding), mi.GoName, mi.Req, mi.Resp, mi.HasResult)
			body = append(body, pre...)
			// A session close first does what the prompt-turn cancel does
			// (0019-PLAN-behaviour-fixes.md, B4).
			if mi.ClosesSession {
				body = append(body, cancelActivePrompt(mi.SessionField)...)
			}
			switch {
			case mi.Initializes:
				body = append(body, initializeCase(recv, mi)...)
			case mi.PromptTurn:
				body = append(body, promptCase(f, recv, mi, resultGate())...)
			case !mi.HasResult:
				body = append(body, callNoResult(recv, mi.GoName)...)
			default:
				body = append(body, callWithResult(emit.Dot("a", "conn"), recv, mi.GoName, resultGate())...)
			}
		}
		cases = append(cases, emit.CaseOf(emit.Exprs(emit.ID(mi.Const)), body...))
	}
	f.Add(handleFunc(f, "a", "AgentSideConnection", cases))

	// Agent outbound wrappers (agent -> client).
	emitOutbound(f, agentSide(m), m.ClientMethods, m.Initialize != nil, authGateTypes(m))

	return f
}

// clientFile builds client_gen.go: the client's handler and its outbound wrappers.
func clientFile(m *acpmodel.Model) *emit.GoFile {
	f := newFile()
	emitSideConnection(f, clientSide(m))
	// A received message passes the gate that holds it while initialize is
	// in flight (0030-MADR-record-initialize-on-arrival.md, question 2).
	gate, resultGate := gateOf(m, "c", "heldGate"), gateOf(m, "c", "resultGate")

	var cases []ast.Stmt
	for _, mi := range m.ClientMethods {
		var body []ast.Stmt
		if mi.Notif != "" {
			body = append(body, kindCheck(true))
			body = append(body, unmarshalValidate(emit.Dot("c", "conn"), mi.Notif, gate())...)
			pre, recv := clientAssert(f, m.InterfaceOf(mi.Binding), mi.GoName, mi.Notif, "", false)
			body = append(body, pre...)
			body = append(body, callNoResult(recv, mi.GoName)...)
		} else {
			body = append(body, kindCheck(false))
			body = append(body, unmarshalValidate(emit.Dot("c", "conn"), mi.Req, gate())...)
			pre, recv := clientAssert(f, m.InterfaceOf(mi.Binding), mi.GoName, mi.Req, mi.Resp, mi.HasResult)
			body = append(body, pre...)
			switch {
			case mi.CancelledByPromptCancel:
				body = append(body, cancelledOnPromptCancel(f, recv, mi, resultGate())...)
			case mi.HasResult:
				body = append(body, callWithResult(emit.Dot("c", "conn"), recv, mi.GoName, resultGate())...)
			default:
				body = append(body, callNoResult(recv, mi.GoName)...)
			}
		}
		cases = append(cases, emit.CaseOf(emit.Exprs(emit.ID(mi.Const)), body...))
	}
	f.Add(handleFunc(f, "c", "ClientSideConnection", cases))

	// Client outbound wrappers (client -> agent).
	emitOutbound(f, clientSide(m), m.AgentMethods, m.Initialize != nil, authGateTypes(m))

	return f
}

// cancelledOnPromptCancel calls the method under a context its session's
// prompt-turn cancel ends, and answers with the cancelled variant at once
// when it does (0017-MADR-remediate-acp-v1-conformance-violations.md, Q1).
func cancelledOnPromptCancel(f *emit.GoFile, recv ast.Expr, mi *acpmodel.Method, gate ast.Expr) []ast.Stmt {
	callFn := &ast.FuncLit{
		Type: emit.FuncType([]*ast.Field{emit.Param("ctx", f.Qual(emit.PkgContext, "Context"))}, emit.Param("", emit.ID(mi.Resp)), emit.Param("", emit.ID("error"))),
		Body: emit.Block(emit.Ret(recvCall(recv, mi.GoName))),
	}
	answer := emit.Composite(emit.ID(mi.Resp), emit.KV(emit.ID(mi.CancelledField), emit.Call(emit.ID(mi.CancelledHelper))))
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID("pctx"), emit.ID("done")), emit.Call(emit.Dot("c", "pending", "track"), emit.ID("ctx"), sessionKey(mi.SessionField))),
		&ast.DeferStmt{Call: emit.Call(emit.ID("done"))},
		emit.Define(emit.Exprs(emit.ID("resp"), emit.ID("err")), emit.Call(emit.ID("answerUnlessCancelled"), emit.Dot("c", "conn"), emit.ID("pctx"), emit.ID("method"), callFn, answer)),
		emit.IfStmt(nil, emit.ErrNotNil(), toRequestError()),
		checkedResult(emit.Dot("c", "conn"), gate),
	}
}

// initializeCase answers initialize: a version the handler leaves zero is
// ProtocolVersionNumber, and any other is refused with -32603, as this SDK
// speaks that version only; the record of the request and the answer is
// stored before the answer is written; the answer's gates are checked
// against that record, there being none before it
// (0017-MADR-remediate-acp-v1-conformance-violations.md, N1 and G1).
func initializeCase(recv ast.Expr, mi *acpmodel.Method) []ast.Stmt {
	gate := gateFuncLit(emit.Ret(emit.Call(emit.ID("gateResult"),
		emit.Addr(emit.Composite(emit.ID("Negotiation"), emit.KV(emit.ID("Request"), emit.ID("p")), emit.KV(emit.ID("Response"), emit.ID("resp")))), emit.ID("method"), emit.ID("result"))))
	version := emit.Dot("resp", mi.RespVersionField)
	verr := emit.Addr(emit.Composite(emit.ID("ProtocolVersionError"),
		emit.KV(emit.ID("Requested"), emit.Call(emit.ID("int"), emit.Dot("p", mi.ReqVersionField))),
		emit.KV(emit.ID("Answered"), emit.Call(emit.ID("int"), emit.Dot("resp", mi.RespVersionField)))))
	return []ast.Stmt{
		emit.Define(emit.Exprs(emit.ID("resp"), emit.ID("err")), recvCall(recv, mi.GoName)),
		emit.IfStmt(nil, emit.ErrNotNil(), toRequestError()),
		emit.IfStmt(nil, emit.Binary(version, token.EQL, emit.IntLit(0)), emit.Assign(emit.Exprs(emit.Dot("resp", mi.RespVersionField)), emit.ID("ProtocolVersionNumber"))),
		emit.IfStmt(nil, emit.Binary(emit.Dot("resp", mi.RespVersionField), token.NEQ, emit.ID("ProtocolVersionNumber")),
			emit.Define(emit.Exprs(emit.ID("verr")), verr),
			emit.ExprStmt(emit.Call(emit.Sel(emit.Call(emit.Dot("a", "conn", "loggerOrDefault")), "Error"), emit.Str("initialize answer not sent"), emit.Str("method"), emit.ID("method"), emit.Str("err"), emit.ID("verr"))),
			emit.Ret(emit.NilExpr(), emit.Call(emit.ID("NewInternalError"), emit.Composite(emit.RawMap(emit.ID("any")), emit.KV(emit.Str("error"), emit.Call(emit.Dot("verr", "Error")))))),
		),
		emit.Define(emit.Exprs(emit.ID("result"), emit.ID("rerr")), emit.Call(emit.Dot("a", "conn", "checkResult"), emit.ID("method"), emit.Addr(emit.ID("p")), emit.Addr(emit.ID("resp")), gate)),
		emit.IfStmt(nil, emit.Binary(emit.ID("rerr"), token.NEQ, emit.NilExpr()), emit.Ret(emit.NilExpr(), emit.ID("rerr"))),
		// The record is the JSON form of the request and the answer, sharing
		// no memory with the handler's values (0019-PLAN-behaviour-fixes.md, B13).
		emit.Define(emit.Exprs(emit.ID("rec"), emit.ID("cerr")), emit.Call(emit.ID("jsonCopy"),
			emit.Composite(emit.ID("Negotiation"), emit.KV(emit.ID("Request"), emit.ID("p")), emit.KV(emit.ID("Response"), emit.ID("resp"))))),
		emit.IfStmt(nil, emit.Binary(emit.ID("cerr"), token.NEQ, emit.NilExpr()),
			emit.ExprStmt(emit.Call(emit.Sel(emit.Call(emit.Dot("a", "conn", "loggerOrDefault")), "Error"), emit.Str("initialize answer not sent"), emit.Str("method"), emit.ID("method"), emit.Str("err"), emit.ID("cerr"))),
			emit.Ret(emit.NilExpr(), emit.Call(emit.ID("NewInternalError"), emit.Composite(emit.RawMap(emit.ID("any")), emit.KV(emit.Str("error"), emit.Call(emit.Dot("cerr", "Error")))))),
		),
		emit.ExprStmt(emit.Call(emit.Dot("a", "negotiation", "Store"), emit.Addr(emit.ID("rec")))),
		emit.Ret(emit.ID("result"), emit.NilExpr()),
	}
}

// initializeWrapper sends initialize: a version the request leaves zero is
// ProtocolVersionNumber, another is refused before sending, and an answer
// with another version is a *ProtocolVersionError and records nothing; the
// answer's gates are checked against the record it would make, through the
// validation hook as any response is
// (0017-MADR-remediate-acp-v1-conformance-violations.md, N1 and G1). The
// connection's reader checks and records the answer as it reads it, before it
// reads the next message, through sendRequestCommit
// (0030-MADR-record-initialize-on-arrival.md, O1).
func initializeWrapper(mi *acpmodel.Method) []ast.Stmt {
	req, resp := emit.Dot("params", mi.ReqVersionField), emit.Dot("resp", mi.RespVersionField)
	// typedGate checks the result's type, so the gate reads *result without an
	// assertion (0019-PLAN-idioms-performance.md, D12).
	gate := emit.Call(emit.ID("typedGate"), &ast.FuncLit{
		Type: emit.FuncType([]*ast.Field{emit.Param("method", emit.ID("string")), emit.Param("result", emit.Star(emit.ID(mi.Resp)))}, emit.Param("", emit.ID("error"))),
		Body: emit.Block(emit.Ret(emit.Call(emit.ID("gateResult"),
			emit.Addr(emit.Composite(emit.ID("Negotiation"), emit.KV(emit.ID("Request"), emit.ID("params")), emit.KV(emit.ID("Response"), emit.Star(emit.ID("result"))))),
			emit.ID("method"), emit.ID("result")))),
	})
	// The commit runs on the reader once the answer has been decoded and
	// checked; its error is Initialize's, and it records the answer only when
	// it returns nil.
	commit := &ast.FuncLit{
		Type: emit.FuncType([]*ast.Field{emit.Param("resp", emit.Star(emit.ID(mi.Resp)))}, emit.Param("", emit.ID("error"))),
		Body: emit.Block(
			emit.IfStmt(nil, emit.Binary(resp, token.NEQ, emit.ID("ProtocolVersionNumber")),
				emit.Ret(emit.Addr(emit.Composite(emit.ID("ProtocolVersionError"),
					emit.KV(emit.ID("Requested"), emit.Call(emit.ID("int"), emit.Dot("params", mi.ReqVersionField))),
					emit.KV(emit.ID("Answered"), emit.Call(emit.ID("int"), emit.Dot("resp", mi.RespVersionField))))))),
			// The record is the JSON form of what was sent and received, sharing
			// no memory with the caller's values (0019-PLAN-behaviour-fixes.md, B13).
			emit.Define(emit.Exprs(emit.ID("rec"), emit.ID("err")), emit.Call(emit.ID("jsonCopy"),
				emit.Composite(emit.ID("Negotiation"), emit.KV(emit.ID("Request"), emit.ID("params")), emit.KV(emit.ID("Response"), emit.Star(emit.ID("resp")))))),
			emit.IfStmt(nil, emit.ErrNotNil(), emit.Ret(emit.ID("err"))),
			emit.ExprStmt(emit.Call(emit.Dot("c", "negotiation", "Store"), emit.Addr(emit.ID("rec")))),
			emit.Ret(emit.NilExpr()),
		),
	}
	return []ast.Stmt{
		emit.IfStmt(nil, emit.Binary(req, token.EQL, emit.IntLit(0)), emit.Assign(emit.Exprs(emit.Dot("params", mi.ReqVersionField)), emit.ID("ProtocolVersionNumber"))),
		emit.IfStmt(nil, emit.Binary(emit.Dot("params", mi.ReqVersionField), token.NEQ, emit.ID("ProtocolVersionNumber")),
			emit.Ret(emit.Composite(emit.ID(mi.Resp)), emit.Addr(emit.Composite(emit.ID("ProtocolVersionError"),
				emit.KV(emit.ID("Requested"), emit.Call(emit.ID("int"), emit.Dot("params", mi.ReqVersionField))))))),
		// From here until the answer has been judged, a received message
		// refused only for want of a record is held
		// (0030-MADR-record-initialize-on-arrival.md, question 2).
		emit.Define(emit.Exprs(emit.ID("attempt")), emit.Call(emit.ID("newInitializeAttempt"))),
		emit.ExprStmt(emit.Call(emit.Dot("c", "initializing", "Store"), emit.ID("attempt"))),
		emit.Ret(emit.Call(emit.Index(emit.ID("sendRequestCommit"), emit.ID(mi.Resp)), emit.Dot("c", "conn"), emit.ID("ctx"), emit.ID(mi.Const), emit.Addr(emit.ID("params")), gate, commit,
			emit.Dot("attempt", "end"))),
	}
}

// outboundDoc is a typed outbound method's doc: what it sends to peer, then
// the interface method's doc (0019-PLAN-examples-docs-tests-tooling.md, I12),
// then the errors it returns (0024-PLAN-documentation.md, A6).
func outboundDoc(mi *acpmodel.Method, peer string, gated bool, auth authGates) []string {
	first := mi.GoName + " sends the " + mi.Wire + " request to the " + peer + " and returns its response."
	switch {
	case mi.Notif != "":
		first = mi.GoName + " sends the " + mi.Wire + " notification to the " + peer + "."
	case !mi.HasResult:
		first = mi.GoName + " sends the " + mi.Wire + " request to the " + peer + " and returns the error it is answered with, or nil."
	}
	lines := []string{first}
	if len(mi.Doc) > 0 {
		lines = append(append(lines, ""), mi.Doc...)
	}
	if mi.Initializes {
		// 0030-MADR-record-initialize-on-arrival.md, O1.
		lines = append(append(lines, ""), emit.WrapDoc("The connection's reader checks and records the answer as it reads it, "+
			"before it reads the next message, so that a message the "+peer+" sends after its answer is judged by what "+
			"the answer agreed.")...)
	}
	return append(append(lines, ""), outboundErrors(mi, gated, auth)...)
}

// outboundErrors is the paragraph of a typed outbound method's doc that names
// the errors it returns, as sendRequest, SendNotification, the gates and the
// checks of a response return them (0024-PLAN-documentation.md, A6). gated is
// false for a protocol with no initialize, whose messages nothing gates;
// auth names the auth method gates that check its params.
func outboundErrors(mi *acpmodel.Method, gated bool, auth authGates) []string {
	var before []string
	if gated && !mi.Initializes {
		before = append(before, "an error wrapping ErrNotInitialized until initialize completes",
			"a *CapabilityError when what initialize agreed does not allow the method or a property or variant of params")
	}
	if auth.terminal {
		before = append(before, "an error wrapping ErrTerminalAuthMethod when params name a terminal auth method of the agent's initialize answer")
	}
	if auth.advertised {
		before = append(before, "an error wrapping ErrUnadvertisedAuthMethod when params name no auth method of the agent's initialize answer")
	}
	if mi.Initializes {
		before = append(before, "a *ProtocolVersionError when params ask for a version this SDK does not speak")
	}
	before = append(before, "a *ValidationError when params break the schema")
	text := "Before anything is sent, it returns " + listOf(before) + ". It returns a *RequestError " +
		"wrapping context.Cause(ctx) when ctx ends, ErrPeerDisconnected or ErrConnectionClosed when the " +
		"connection ends, or the write's error when writing fails"
	if mi.Notif != "" {
		return emit.WrapDoc(text + ".")
	}
	text += "; and the peer's error answer as a *RequestError."
	if mi.HasResult {
		if gated {
			text += " A response that breaks the schema or what initialize agreed returns an error wrapping " +
				"*ValidationError or *CapabilityError"
		} else {
			text += " A response that breaks the schema returns an error wrapping *ValidationError"
		}
		text += ", and one that does not decode a *RequestError."
	}
	if mi.Initializes {
		text += " An answer with another protocol version returns a *ProtocolVersionError."
	}
	return emit.WrapDoc(text)
}

// listOf joins items as "a", "a; and b" or "a; b; and c": the clauses are
// long, and some hold an "or" of their own.
func listOf(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], "; ") + "; and " + items[len(items)-1]
}

// authGates is which auth method gates check a request type's params: the
// terminal one, and the advertised one (0049-PLAN-surface-fixes.md, phase 4,
// S8).
type authGates struct {
	terminal, advertised bool
}

// authGateTypes is the auth method gates of each request type of m whose
// params one checks.
func authGateTypes(m *acpmodel.Model) map[string]authGates {
	set := map[string]authGates{}
	for _, g := range m.Gated {
		for _, c := range g.Checks {
			a := set[g.Type]
			switch c.Kind {
			case acpmodel.GateCheckTerminalAuth:
				a.terminal = true
			case acpmodel.GateCheckAdvertisedAuth:
				a.advertised = true
			default:
				continue
			}
			set[g.Type] = a
		}
	}
	return set
}

// emitOutbound emits one method per peer method on recvType that sends the
// request or notification over c.conn to peer.
func emitOutbound(f *emit.GoFile, s side, methods []*acpmodel.Method, gated bool, auth map[string]authGates) {
	recv := func() *ast.Field { return emit.Param(s.recv, emit.Star(emit.ID(s.typeName))) }
	params := func(typeName string) []*ast.Field {
		return []*ast.Field{emit.Param("ctx", f.Qual(emit.PkgContext, "Context")), emit.Param("params", emit.ID(typeName))}
	}
	// gateFirst is if err := c.gate(<const>, &params); err != nil { return [zero,] err }:
	// a message the record does not allow is not written
	// (0017-MADR-remediate-acp-v1-conformance-violations.md, G1).
	gateFirst := func(mi *acpmodel.Method, zero ast.Expr) []ast.Stmt {
		if !gated {
			return nil
		}
		fail := emit.Ret(emit.ID("err"))
		if zero != nil {
			fail = emit.Ret(zero, emit.ID("err"))
		}
		return []ast.Stmt{emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(emit.Dot(s.recv, "gate"), emit.ID(mi.Const), emit.Addr(emit.ID("params")))), emit.ErrNotNil(), fail)}
	}
	// resultArg is the gate the response is checked by.
	resultArg := func() ast.Expr {
		if gated {
			return emit.Dot(s.recv, "resultGate")
		}
		return emit.NilExpr()
	}

	for _, mi := range methods {
		// A blank line separates each wrapper from the declaration before it.
		f.Line()
		f.Comment(methodNotice(f, outboundDoc(mi, s.peer, gated, auth[mi.Req]), mi)...)
		if mi.Notif != "" && mi.CancelsPending {
			// The cancel is written before the pending requests are answered
			// (0017-MADR-remediate-acp-v1-conformance-violations.md, Q1).
			f.Add(emit.Method(recv(), mi.GoName, emit.FuncType(params(mi.Notif), emit.Param("", emit.ID("error"))),
				append(gateFirst(mi, nil),
					emit.Define(emit.Exprs(emit.ID("err")), emit.Call(emit.Dot(s.recv, "conn", "SendNotification"), emit.ID("ctx"), emit.ID(mi.Const), emit.Addr(emit.ID("params")))),
					emit.ExprStmt(emit.Call(emit.Dot(s.recv, "pending", "cancel"), emit.Call(emit.ID("string"), emit.Dot("params", mi.SessionField)))),
					emit.Ret(emit.ID("err")),
				)...,
			))
			continue
		}
		if mi.Notif != "" {
			f.Add(emit.Method(recv(), mi.GoName, emit.FuncType(params(mi.Notif), emit.Param("", emit.ID("error"))),
				append(gateFirst(mi, nil), emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "SendNotification"), emit.ID("ctx"), emit.ID(mi.Const), emit.Addr(emit.ID("params")))))...,
			))
			continue
		}
		if !mi.HasResult {
			f.Add(emit.Method(recv(), mi.GoName, emit.FuncType(params(mi.Req), emit.Param("", emit.ID("error"))),
				append(gateFirst(mi, nil), emit.Ret(emit.Call(emit.Dot(s.recv, "conn", "SendRequestNoResult"), emit.ID("ctx"), emit.ID(mi.Const), emit.Addr(emit.ID("params")))))...,
			))
			continue
		}
		if mi.Initializes {
			f.Add(emit.Method(recv(), mi.GoName, emit.FuncType(params(mi.Req), emit.Param("", emit.ID(mi.Resp)), emit.Param("", emit.ID("error"))),
				initializeWrapper(mi)...))
			continue
		}
		// A prompt turn learns whether its request was handed to the writer,
		// so it cancels only a turn the peer may have received
		// (0019-PLAN-issue-fixes.md, B22).
		canceller := mi.Canceller
		if !mi.PromptTurn {
			canceller = nil
		}
		send, results := "sendRequest", emit.Exprs(emit.ID("resp"), emit.ID("err"))
		if canceller != nil {
			send, results = "sendRequestSent", emit.Exprs(emit.ID("resp"), emit.ID("sent"), emit.ID("err"))
		}
		sendCall := emit.Call(emit.Index(emit.ID(send), emit.ID(mi.Resp)), emit.Dot(s.recv, "conn"), emit.ID("ctx"), emit.ID(mi.Const), emit.Addr(emit.ID("params")), resultArg())
		sig := emit.FuncType(params(mi.Req), emit.Param("", emit.ID(mi.Resp)), emit.Param("", emit.ID("error")))
		// A wrapper with nothing to do after the call returns it.
		if canceller == nil && !mi.CancelsPending {
			f.Add(emit.Method(recv(), mi.GoName, sig, append(gateFirst(mi, emit.Composite(emit.ID(mi.Resp))), emit.Ret(sendCall))...))
			continue
		}
		body := append(gateFirst(mi, emit.Composite(emit.ID(mi.Resp))), emit.Define(results, sendCall))
		// A session close the agent accepted has ended the session's turn, so
		// its pending requests are answered as on the prompt-turn cancel
		// (0019-PLAN-behaviour-fixes.md, B4).
		if mi.CancelsPending {
			body = append(body, emit.IfStmt(nil, emit.Binary(emit.ID("err"), token.EQL, emit.NilExpr()),
				emit.ExprStmt(emit.Call(emit.Dot(s.recv, "pending", "cancel"), emit.Call(emit.ID("string"), emit.Dot("params", mi.SessionField))))))
		}
		// A prompt turn whose context ended after its request was handed to
		// the writer sends its cancel, best effort, under a context that keeps
		// the caller's values without its end (I10). A cancel that fails is
		// logged at Debug, as the connection logs other best-effort work that
		// fails (0019-PLAN-idioms-performance.md, deviation during step 3).
		if cn := canceller; cn != nil {
			body = append(body, emit.IfStmt(nil, emit.ErrNotNil(),
				emit.IfStmt(nil, emit.Binary(emit.ID("sent"), token.LAND, emit.Binary(emit.Call(emit.Dot("ctx", "Err")), token.NEQ, emit.NilExpr())),
					emit.IfStmt(emit.Define(emit.Exprs(emit.ID("cerr")), emit.Call(emit.Dot(s.recv, cn.GoName),
						emit.Call(f.Qual(emit.PkgContext, "WithoutCancel"), emit.ID("ctx")),
						emit.Composite(emit.ID(cn.Notif), emit.KV(emit.ID(cn.SessionField), emit.Dot("params", mi.SessionField))),
					)), emit.Binary(emit.ID("cerr"), token.NEQ, emit.NilExpr()),
						emit.ExprStmt(emit.Call(emit.Sel(emit.Call(emit.Dot(s.recv, "conn", "loggerOrDefault")), "Debug"),
							emit.Str("failed to send the cancel of a prompt turn"), emit.Str("method"), emit.ID(cn.Const), emit.Str("err"), emit.ID("cerr"))),
					),
				),
			))
		}
		body = append(body, emit.Ret(emit.ID("resp"), emit.ID("err")))
		f.Add(emit.Method(recv(), mi.GoName, sig, body...))
	}
}
