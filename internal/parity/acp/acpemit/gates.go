package acpemit

import (
	"go/ast"
	"go/token"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
	"github.com/maccavelli/go-schemagen/model"
)

// emitGater emits gater, the interface of a value with gates.
func emitGater(f *emit.GoFile) {
	f.Line()
	f.Comment("gater is a value that holds a property or variant the capabilities gate.")
	f.Add(emit.TypeDecl("gater", &ast.InterfaceType{Methods: emit.Fields(&ast.Field{
		Names: []*ast.Ident{emit.ID("gates")},
		Type:  emit.FuncType([]*ast.Field{emit.Param("n", emit.Star(emit.ID("Negotiation"))), emit.Param("method", emit.ID("string"))}, emit.Param("", emit.ID("error"))),
	})}))
}

// gateFuncLit is func(method string, result any) error { body }, a gate
// built where the dispatch has what it needs.
func gateFuncLit(body ...ast.Stmt) *ast.FuncLit {
	return &ast.FuncLit{
		Type: emit.FuncType([]*ast.Field{emit.Param("method", emit.ID("string")), emit.Param("result", emit.ID("any"))}, emit.Param("", emit.ID("error"))),
		Body: emit.Block(body...),
	}
}

// emitValueGates emits gates on each type of m.Gated: the property and
// variant gates of the protocol table checked against the record n, and a
// call into each value held that has gates
// (0017-MADR-remediate-acp-v1-conformance-violations.md, G1).
func emitValueGates(f *emit.GoFile, m *acpmodel.Model) {
	for _, g := range m.Gated {
		recv := "v"
		if g.Union {
			recv = "u"
		}
		var body []ast.Stmt
		for _, c := range g.Checks {
			if c.Kind == acpmodel.GateCheckAdvertisedAuth {
				emitAcceptedIDs(f, g.Type, c)
			}
			body = append(body, gateStmt(f, m, g.Type, recv, c))
		}
		body = append(body, emit.Ret(emit.NilExpr()))
		f.Line()
		f.Add(emit.Method(emit.Param(recv, emit.Star(emit.ID(g.Type))), "gates",
			emit.FuncType([]*ast.Field{emit.Param("n", emit.Star(emit.ID("Negotiation"))), emit.Param("method", emit.ID("string"))}, emit.Param("", emit.ID("error"))), body...))
	}
}

// markGateHelpers marks the decoding helpers the gates call, which
// typesFile emits before them: unknownKind, for a check that reads a raw
// Unknown's discriminator (0049-PLAN-surface-fixes.md, phase 4, deviation 4);
// for an advertised check, unknownString, which reads an Unknown's id with no
// fallback, and quotedIDs, which its refusal names the accepted ids with
// (0050-PLAN-auth-method-ids-and-the-prompt-result-for-issue-14.md, phase 1).
func markGateHelpers(f *emit.GoFile, m *acpmodel.Model) {
	for _, g := range m.Gated {
		for _, c := range g.Checks {
			switch {
			case c.Kind == acpmodel.GateCheckAdvertisedAuth:
				f.UseHelper(quotedIDs)
				if c.RawKey != "" {
					f.Uses[emit.HelperUnknownString] = true
				}
			case c.RawKey != "":
				f.Uses[emit.HelperUnknownKind] = true
			}
		}
	}
}

// acceptedIDsName is the name of the function that lists the ids the
// advertised check c of the gated type typ accepts: accepted, the type, the
// field and "s", AuthenticateRequest's MethodId giving
// acceptedAuthenticateRequestMethodIds.
func acceptedIDsName(typ string, c acpmodel.GateCheck) string {
	return "accepted" + typ + c.Field + "s"
}

// emitAcceptedIDs emits, for the advertised check c of the gated type typ,
//
//	func acceptedAuthenticateRequestMethodIds(list []AuthMethod) []AuthMethodId
//
// which returns the ids of list, an initialize answer's, that the check
// accepts, in list's order, each once: every advertised variant's id but the
// terminal one's, and an Unknown entry's id when it is a JSON string; and no
// id a terminal entry names, even one another variant holds, since the
// terminal check refuses it first. The gate and helpers.go's
// AuthenticateMethodIDs both read it, so the two cannot differ
// (0050-MADR-auth-method-ids-and-the-prompt-result-for-issue-14.md, D1 and D2).
func emitAcceptedIDs(f *emit.GoFile, typ string, c acpmodel.GateCheck) {
	idType := func() ast.Expr { return emit.ID(c.IDType) }
	var body []ast.Stmt
	if c.Terminal != "" {
		for _, a := range c.Advertised {
			if a.Variant != c.Terminal {
				continue
			}
			body = append(body, emit.VarStmt("terminal", emit.SliceOf(idType())),
				emit.RangeStmt(emit.ID("_"), emit.ID("a"), emit.ID("list"),
					emit.IfStmt(nil, emit.Binary(emit.Dot("a", a.Variant), token.NEQ, emit.NilExpr()),
						emit.Assign(emit.Exprs(emit.ID("terminal")), emit.Call(emit.ID("append"), emit.ID("terminal"), emit.Dot("a", a.Variant, a.Field))))))
		}
	}
	var cases []ast.Stmt
	for _, a := range c.Advertised {
		if a.Variant == c.Terminal {
			continue
		}
		cases = append(cases, emit.CaseOf(emit.Exprs(emit.Binary(emit.Dot("a", a.Variant), token.NEQ, emit.NilExpr())),
			emit.Assign(emit.Exprs(emit.ID("x")), emit.Dot("a", a.Variant, a.Field))))
	}
	if c.RawKey != "" {
		var conv ast.Expr = emit.ID("s")
		if c.IDType != "string" {
			conv = emit.Call(idType(), emit.ID("s"))
		}
		cases = append(cases, emit.CaseOf(emit.Exprs(emit.Binary(emit.Dot("a", "Unknown"), token.NEQ, emit.NilExpr())),
			emit.Define(emit.Exprs(emit.ID("s"), emit.ID("ok")), emit.Call(emit.ID(emit.HelperUnknownString), emit.Dot("a", "Unknown"), emit.Str(c.RawKey))),
			emit.IfStmt(nil, emit.Not(emit.ID("ok")), emit.ContinueStmt()),
			emit.Assign(emit.Exprs(emit.ID("x")), conv)))
	}
	cases = append(cases, emit.CaseOf(nil, emit.ContinueStmt()))
	var keep ast.Expr = emit.Not(emit.Call(f.Qual("slices", "Contains"), emit.ID("ids"), emit.ID("x")))
	if c.Terminal != "" {
		keep = emit.Binary(emit.Not(emit.Call(f.Qual("slices", "Contains"), emit.ID("terminal"), emit.ID("x"))), token.LAND, keep)
	}
	body = append(body, emit.VarStmt("ids", emit.SliceOf(idType())),
		emit.RangeStmt(emit.ID("_"), emit.ID("a"), emit.ID("list"),
			emit.VarStmt("x", idType()),
			emit.SwitchStmt(nil, cases...),
			emit.IfStmt(nil, keep, emit.Assign(emit.Exprs(emit.ID("ids")), emit.Call(emit.ID("append"), emit.ID("ids"), emit.ID("x"))))),
		emit.Ret(emit.ID("ids")))
	name := acceptedIDsName(typ, c)
	f.Line()
	f.Comment(name+" returns the ids of list, an initialize",
		"answer's, that "+typ+"'s "+c.Field+" may name, in list's order, each",
		"once: no id a terminal entry names, and an Unknown entry's only when it is a",
		"JSON string.")
	f.Add(emit.Function(name, emit.FuncType([]*ast.Field{emit.Param("list", emit.SliceOf(emit.ID(c.Elem)))}, emit.Param("", emit.SliceOf(idType()))), body...))
}

// gateStmt renders one check of a gates method of the gated type typ.
func gateStmt(f *emit.GoFile, m *acpmodel.Model, typ, recv string, c acpmodel.GateCheck) ast.Stmt {
	field := func() ast.Expr { return emit.Dot(recv, c.Field) }
	switch c.Kind {
	case acpmodel.GateCheckNested:
		return nestedGate(f, field, c)
	case acpmodel.GateCheckUndeclaredVariant:
		return undeclaredGate(f, recv, c)
	case acpmodel.GateCheckAdvertisedAuth:
		return advertisedGate(f, field, acceptedIDsName(typ, c), c)
	case acpmodel.GateCheckTerminalAuth:
		a := func() ast.Expr { return emit.Dot("a", c.Variant) }
		return emit.RangeStmt(emit.ID("_"), emit.ID("a"), emit.Dot("n", "Response", c.List),
			emit.IfStmt(nil, emit.Binary(emit.Binary(a(), token.NEQ, emit.NilExpr()), token.LAND, emit.Binary(emit.Sel(a(), c.ID), token.EQL, field())),
				emit.Ret(emit.Call(f.Qual(emit.PkgFmt, "Errorf"), emit.Str("%s: "+c.Key+" %q: %w"), emit.ID("method"), field(), emit.ID("ErrTerminalAuthMethod")))))
	case acpmodel.GateCheckUndeclaredValue:
		return undeclaredValueGate(field, c)
	case acpmodel.GateCheckOnlyVariants:
		return onlyVariantsGate(f, recv, c)
	}
	root := func() ast.Expr { return emit.Dot("n", "Response", m.Initialize.RespCapsField) }
	if c.FromRequest {
		root = func() ast.Expr { return emit.Dot("n", "Request", m.Initialize.ReqCapsField) }
	}
	missing := func() ast.Expr {
		x := capabilityMissing(root, c.Steps)
		if b, ok := x.(*ast.BinaryExpr); ok && b.Op == token.LOR {
			return emit.Paren(x)
		}
		return x
	}
	refuse := func(fieldName ast.Expr) ast.Stmt {
		elts := []ast.Expr{emit.KV(emit.ID("Method"), emit.ID("method")), emit.KV(emit.ID("Capability"), emit.Str(c.Capability))}
		if fieldName != nil {
			elts = append(elts, emit.KV(emit.ID("Field"), fieldName))
		}
		if c.Value != "" {
			elts = append(elts, emit.KV(emit.ID("Variant"), emit.Str(c.Value)))
		}
		return emit.Ret(emit.Addr(emit.Composite(emit.ID("CapabilityError"), elts...)))
	}
	if c.Kind == acpmodel.GateCheckNonEmpty {
		return emit.IfStmt(nil, emit.Binary(emit.Binary(emit.Call(emit.ID("len"), field()), token.GTR, emit.IntLit(0)), token.LAND, missing()), refuse(emit.Str(c.Key)))
	}
	// A set optional property, and an enumeration's value, each without its
	// capability (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D5).
	if c.Kind == acpmodel.GateCheckPresent {
		return emit.IfStmt(nil, emit.Binary(emit.Binary(field(), token.NEQ, emit.NilExpr()), token.LAND, missing()), refuse(emit.Str(c.Key)))
	}
	if c.Kind == acpmodel.GateCheckValue {
		return emit.IfStmt(nil, emit.Binary(emit.Binary(field(), token.EQL, emit.Str(c.Value)), token.LAND, missing()), refuse(emit.Str(c.Key)))
	}
	// A variant: of the union itself, or of the union a field holds.
	set := func(x func() ast.Expr) ast.Expr {
		return emit.Binary(emit.Binary(emit.Sel(x(), c.Variant), token.NEQ, emit.NilExpr()), token.LAND, missing())
	}
	return eachUnion(f, recv, c, set, func(_ func() ast.Expr, name ast.Expr) []ast.Stmt { return []ast.Stmt{refuse(name)} })
}

// eachUnion checks the union a gate reads, recv itself or the one field c
// names, held by value, pointer or array: where cond(x) holds of it, body(x,
// name) runs, with name the field's JSON key, indexed for an array, or nil
// for recv.
func eachUnion(f *emit.GoFile, recv string, c acpmodel.GateCheck, cond func(x func() ast.Expr) ast.Expr,
	body func(x func() ast.Expr, name ast.Expr) []ast.Stmt,
) ast.Stmt {
	field := func() ast.Expr { return emit.Dot(recv, c.Field) }
	switch {
	case c.Field == "":
		self := func() ast.Expr { return emit.ID(recv) }
		return emit.IfStmt(nil, cond(self), body(self, nil)...)
	case c.Shape == model.RefSlice:
		elem := func() ast.Expr { return emit.Index(field(), emit.ID("i")) }
		name := emit.Call(f.Qual(emit.PkgFmt, "Sprintf"), emit.Str(c.Key+"[%d]"), emit.ID("i"))
		return emit.RangeStmt(emit.ID("i"), nil, field(), emit.IfStmt(nil, cond(elem), body(elem, name)...))
	case c.Shape == model.RefPointer:
		return emit.IfStmt(nil, emit.Binary(emit.Binary(field(), token.NEQ, emit.NilExpr()), token.LAND, cond(field)), body(field, emit.Str(c.Key))...)
	default:
		return emit.IfStmt(nil, cond(field), body(field, emit.Str(c.Key))...)
	}
}

// capabilityRefusal is &CapabilityError{Method: method, Capability: capability,
// Field: field, Variant: variant}.
func capabilityRefusal(capability, field, variant ast.Expr) ast.Expr {
	return emit.Addr(emit.Composite(emit.ID("CapabilityError"), emit.KV(emit.ID("Method"), emit.ID("method")), emit.KV(emit.ID("Capability"), capability),
		emit.KV(emit.ID("Field"), field), emit.KV(emit.ID("Variant"), variant)))
}

// undeclaredValueGate refuses an enumeration's value the schema does not
// list, the empty string included: no capability advertises one. The refusal
// names the capability prefix followed by "." and the value, the field, and
// the value as its variant, so a received one is answered -32602
// (0054-MADR-adopt-acp-schema-1-31-0-and-client-system-prompts.md, D5).
func undeclaredValueGate(field func() ast.Expr, c acpmodel.GateCheck) ast.Stmt {
	value := emit.Call(emit.ID("string"), field())
	var cond ast.Expr = emit.ID("true")
	for i, v := range c.Values {
		ne := emit.Binary(field(), token.NEQ, emit.Str(v))
		if i == 0 {
			cond = ne
			continue
		}
		cond = emit.Binary(cond, token.LAND, ne)
	}
	return emit.IfStmt(nil, cond, emit.Ret(capabilityRefusal(emit.Binary(emit.Str(c.Capability+"."), token.ADD, value), emit.Str(c.Key), value)))
}

// onlyVariantsGate refuses, in the union a field holds, any set variant but
// the allowed one, c.Variant: each other declared variant, by its
// discriminator value; the raw Unknown, whose value unknownKind reads; and the
// catch-all, by its discriminator field (D5).
func onlyVariantsGate(f *emit.GoFile, recv string, c acpmodel.GateCheck) ast.Stmt {
	cond := func(x func() ast.Expr) ast.Expr {
		return emit.Binary(emit.Sel(x(), c.Variant), token.EQL, emit.NilExpr())
	}
	return eachUnion(f, recv, c, cond, func(x func() ast.Expr, name ast.Expr) []ast.Stmt {
		var cases []ast.Stmt
		for _, o := range c.Others {
			cases = append(cases, emit.CaseOf(emit.Exprs(emit.Binary(emit.Sel(x(), o.Variant), token.NEQ, emit.NilExpr())),
				emit.Ret(capabilityRefusal(emit.Str(c.Capability+"."+o.Value), name, emit.Str(o.Value)))))
		}
		if c.RawKey != "" {
			kind := emit.ID("kind")
			cases = append(cases, emit.CaseOf(emit.Exprs(emit.Binary(emit.Sel(x(), "Unknown"), token.NEQ, emit.NilExpr())),
				emit.Define(emit.Exprs(kind), emit.Call(emit.ID(emit.HelperUnknownKind), emit.Sel(x(), "Unknown"), emit.Str(c.RawKey))),
				emit.Ret(capabilityRefusal(emit.Binary(emit.Str(c.Capability+"."), token.ADD, kind), name, kind))))
		}
		if c.CatchAll != "" {
			value := emit.Sel(x(), c.CatchAll, c.CatchDisc)
			cases = append(cases, emit.CaseOf(emit.Exprs(emit.Binary(emit.Sel(x(), c.CatchAll), token.NEQ, emit.NilExpr())),
				emit.Ret(capabilityRefusal(emit.Binary(emit.Str(c.Capability+"."), token.ADD, value), name, value))))
		}
		return []ast.Stmt{emit.SwitchStmt(nil, cases...)}
	})
}

// undeclaredGate refuses a union's catch-all, set, whose value no capability
// advertises: a variant whose Disc field holds the value, or the raw Unknown,
// from which unknownKind reads it (0019-PLAN-api-decisions.md, B20;
// 0049-PLAN-surface-fixes.md, phase 4, S9).
func undeclaredGate(f *emit.GoFile, recv string, c acpmodel.GateCheck) ast.Stmt {
	set := func(x func() ast.Expr) ast.Expr {
		return emit.Binary(emit.Sel(x(), c.Variant), token.NEQ, emit.NilExpr())
	}
	return eachUnion(f, recv, c, set, func(x func() ast.Expr, name ast.Expr) []ast.Stmt {
		var body []ast.Stmt
		value := func() ast.Expr { return emit.Sel(x(), c.Variant, c.Disc) }
		if c.RawKey != "" {
			body = append(body, emit.Define(emit.Exprs(emit.ID("kind")), emit.Call(emit.ID(emit.HelperUnknownKind), emit.Sel(x(), c.Variant), emit.Str(c.RawKey))))
			value = func() ast.Expr { return emit.ID("kind") }
		}
		elts := []ast.Expr{emit.KV(emit.ID("Method"), emit.ID("method")), emit.KV(emit.ID("Capability"), emit.Binary(emit.Str(c.Capability+"."), token.ADD, value()))}
		if name != nil {
			elts = append(elts, emit.KV(emit.ID("Field"), name))
		}
		elts = append(elts, emit.KV(emit.ID("Variant"), value()))
		return append(body, emit.Ret(emit.Addr(emit.Composite(emit.ID("CapabilityError"), elts...))))
	})
}

// advertisedGate refuses an id that names no entry of the initialize
// response's list (0049-PLAN-surface-fixes.md, phase 4, S8): one the list
// function accepted, emitted by emitAcceptedIDs, does not hold. Its refusal
// names the ids that function accepts, "none" for none
// (0050-MADR-auth-method-ids-and-the-prompt-result-for-issue-14.md, D2 and
// D4). The terminal check runs before it, so a terminal id keeps its own
// refusal.
func advertisedGate(f *emit.GoFile, field func() ast.Expr, accepted string, c acpmodel.GateCheck) ast.Stmt {
	return emit.IfStmt(emit.Define(emit.Exprs(emit.ID("ids")), emit.Call(emit.ID(accepted), emit.Dot("n", "Response", c.List))),
		emit.Not(emit.Call(f.Qual("slices", "Contains"), emit.ID("ids"), field())),
		emit.Ret(emit.Call(f.Qual(emit.PkgFmt, "Errorf"), emit.Str("%s: "+c.Key+" %q: %w; %s accepts %s"), emit.ID("method"), field(),
			emit.ID("ErrUnadvertisedAuthMethod"), emit.ID("method"), emit.Call(emit.ID(helperQuotedIDs), emit.ID("ids")))))
}

// nestedGate is the call into the gates of a held value, by its shape.
func nestedGate(f *emit.GoFile, field func() ast.Expr, c acpmodel.GateCheck) ast.Stmt {
	check := func(x ast.Expr) ast.Stmt {
		return emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(emit.Sel(x, "gates"), emit.ID("n"), emit.ID("method"))), emit.ErrNotNil(), emit.Ret(emit.ID("err")))
	}
	if c.Items {
		// A union's variant that is a named slice or map: each item's gates,
		// when the variant is set (0049-MADR-remediate-the-2026-11-01-
		// debugging-pass.md, G19).
		inner := c
		inner.Items = false
		return emit.IfStmt(nil, emit.Binary(field(), token.NEQ, emit.NilExpr()), nestedGate(f, func() ast.Expr { return emit.Paren(emit.Star(field())) }, inner))
	}
	switch c.Shape {
	case model.RefPointer:
		return emit.IfStmt(nil, emit.Binary(field(), token.NEQ, emit.NilExpr()), check(field()))
	case model.RefSlice:
		return emit.RangeStmt(emit.ID("i"), nil, field(), check(emit.Index(field(), emit.ID("i"))))
	case model.RefMap:
		keys := emit.Call(f.Qual("slices", "Sorted"), emit.Call(f.Qual("maps", "Keys"), field()))
		return emit.RangeStmt(emit.ID("_"), emit.ID("k"), keys, emit.Define(emit.Exprs(emit.ID("x")), emit.Index(field(), emit.ID("k"))), check(emit.ID("x")))
	default:
		return check(field())
	}
}
