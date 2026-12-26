package acpemit

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
	"github.com/maccavelli/go-schemagen/model"
)

// registryFile builds schema_gen_test.go: data about the generated code that
// the SDK's own tests iterate over, and peers that record every call
// (0011-MADR-harden-code-generator-engine.md, phase 6 amendment, D3). It is a
// test file, so nothing in it reaches a dependent's build.
func registryFile(m *acpmodel.Model) *emit.GoFile {
	f := newFile()
	field := func(name string, typ ast.Expr) *ast.Field {
		return &ast.Field{Names: []*ast.Ident{emit.ID(name)}, Type: typ}
	}
	newFunc := &ast.FuncType{Params: emit.Fields(), Results: emit.Results(emit.Param("", emit.ID("any")))}
	structDecl := func(name string, doc []string, list ...*ast.Field) {
		var s emit.FieldSet
		for _, fld := range list {
			s.Add(fld)
		}
		f.Comment(doc...)
		f.Add(emit.TypeDecl(name, s.StructType(f)))
		f.Line()
	}

	structDecl("schemaType", []string{
		"schemaType is a generated type and the schema definition it was built from:",
		"the definition's key in File, a file of the schema directory.",
	}, field("Type", emit.ID("string")), field("Def", emit.ID("string")), field("File", emit.ID("string")), field("New", newFunc))
	structDecl("schemaVariant", []string{
		"schemaVariant is a union's field for one variant, and the variant's",
		"discriminator value, empty for a variant without one.",
	}, field("Field", emit.ID("string")), field("Value", emit.ID("string")))
	structDecl("schemaUnion", []string{
		"schemaUnion is a union: its discriminator, empty for none, its variants, whether",
		"it keeps an unknown value in Unknown, and its catch-all variant's field, if any.",
	}, field("Type", emit.ID("string")), field("Key", emit.ID("string")), field("Variants", emit.SliceOf(emit.ID("schemaVariant"))),
		field("Unknown", emit.ID("bool")), field("CatchAll", emit.ID("string")))
	structDecl("schemaMethod", []string{
		"schemaMethod is a wire method: the side that handles it, its parameters, and its",
		"result, nil for a notification or a request without one.",
	}, field("Side", emit.ID("string")), field("Wire", emit.ID("string")), field("Params", newFunc), field("Result", newFunc),
		field("Notification", emit.ID("bool")))
	structDecl("schemaAbsolutePath", []string{
		"schemaAbsolutePath is a property the protocol requires to be an absolute path: the Go",
		"type of its definition, the definition's key in File, and the property.",
	}, field("Type", emit.ID("string")), field("Def", emit.ID("string")), field("File", emit.ID("string")), field("Property", emit.ID("string")))
	structDecl("schemaDefault", []string{
		"schemaDefault is a field with a schema default: its struct, the field, the default's",
		"JSON, New, which returns a pointer to a new value of the field's type, and Value,",
		"which returns the default as the generated code writes it",
		"(0019-PLAN-idioms-performance.md, D3).",
	}, field("Type", emit.ID("string")), field("Field", emit.ID("string")), field("JSON", emit.ID("string")), field("New", newFunc),
		field("Value", newFunc))
	structDecl("schemaHelper", []string{
		"schemaHelper is a union constructor of helpers_gen.go: the union, the variant field",
		"it sets, and New, which calls it with each argument's zero value.",
	}, field("Union", emit.ID("string")), field("Field", emit.ID("string")), field("New", newFunc))

	f.Comment("newOf returns a new zero T.")
	newOf := emit.Function("newOf", emit.FuncType(nil, emit.Param("", emit.ID("any"))), emit.Ret(emit.Call(emit.ID("new"), emit.ID("T"))))
	newOf.Type.TypeParams = emit.TypeParamT()
	f.Add(newOf)
	f.Line()
	newOfType := func(name string) ast.Expr { return emit.Index(emit.ID("newOf"), emit.ID(name)) }

	var types []ast.Expr
	var unions []ast.Expr
	for _, t := range m.Types {
		if t.Kind == model.KindNone {
			continue
		}
		types = append(types, emit.Composite(nil,
			emit.KV(emit.ID("Type"), emit.Str(t.Name)), emit.KV(emit.ID("Def"), emit.Str(t.Origin.Key)), emit.KV(emit.ID("File"), emit.Str(t.Origin.File)),
			emit.KV(emit.ID("New"), newOfType(t.Name))))
		if t.Kind == model.KindUnion {
			unions = append(unions, unionEntry(t))
		}
	}
	listFunc(f, "schemaTypes", "schemaType", types,
		"schemaTypes returns every generated type, in the order of types_gen.go.")
	listFunc(f, "schemaUnions", "schemaUnion", unions,
		"schemaUnions returns every generated union, in the order of types_gen.go.")

	var methods []ast.Expr
	for _, mi := range slices.Concat(m.AgentMethods, m.ClientMethods, m.Protocol) {
		elts := []ast.Expr{emit.KV(emit.ID("Side"), emit.Str(mi.Side)), emit.KV(emit.ID("Wire"), emit.Str(mi.Wire))}
		if mi.Notif != "" {
			elts = append(elts, emit.KV(emit.ID("Params"), newOfType(mi.Notif)))
		} else {
			elts = append(elts, emit.KV(emit.ID("Params"), newOfType(mi.Req)))
			if mi.HasResult {
				elts = append(elts, emit.KV(emit.ID("Result"), newOfType(mi.Resp)))
			}
		}
		methods = append(methods, emit.Composite(nil, append(elts, emit.KV(emit.ID("Notification"), emit.BoolLit(mi.Notif != "")))...))
	}
	listFunc(f, "schemaMethods", "schemaMethod", methods,
		"schemaMethods returns every wire method: the agent's, the client's, then the protocol's.")
	listFunc(f, "schemaDefaults", "schemaDefault", defaultEntries(f, m, newFunc),
		"schemaDefaults returns every field with a schema default, in the order of types_gen.go.")
	listFunc(f, "schemaHelpers", "schemaHelper", helperEntries(f, m, newFunc),
		"schemaHelpers returns every union constructor, in the order of helpers_gen.go.")
	var paths []ast.Expr
	for _, pp := range m.AbsolutePaths {
		paths = append(paths, emit.Composite(nil, emit.KV(emit.ID("Type"), emit.Str(pp.Type)), emit.KV(emit.ID("Def"), emit.Str(pp.Origin.Key)),
			emit.KV(emit.ID("File"), emit.Str(pp.Origin.File)), emit.KV(emit.ID("Property"), emit.Str(pp.Property))))
	}
	listFunc(f, "schemaAbsolutePaths", "schemaAbsolutePath", paths,
		"schemaAbsolutePaths returns every absolute-path rule of the protocol table that applies to the schema.")

	recorder(f, "recordingAgent", "a", m.AgentMethods, "agent")
	recorder(f, "recordingClient", "c", m.ClientMethods, "client")

	// Each interface is asserted, so the type check of the output proves the
	// recorders implement them.
	var specs []ast.Spec
	for _, in := range m.Interfaces {
		rec := "recordingClient"
		if in.Binding == acpmodel.BindAgent || in.Binding == acpmodel.BindAgentOptional || in.Binding == acpmodel.BindAgentExperimental {
			rec = "recordingAgent"
		}
		specs = append(specs, &ast.ValueSpec{Names: []*ast.Ident{emit.ID("_")}, Type: emit.ID(in.Name), Values: []ast.Expr{emit.Composite(emit.ID(rec))}})
	}
	if len(specs) > 0 {
		f.Comment("The recorders implement every interface.")
		f.Add(&ast.GenDecl{Tok: token.VAR, Lparen: 1, Specs: specs})
	}
	return f
}

// helperEntries are the schemaHelper elements of m's constructors: New calls
// each with *new(T) for every argument and returns a pointer to the union.
func helperEntries(f *emit.GoFile, m *acpmodel.Model, newFunc *ast.FuncType) []ast.Expr {
	var out []ast.Expr
	for _, t := range m.Types {
		for _, h := range t.Helpers {
			var args []ast.Expr
			for _, p := range h.Params {
				args = append(args, emit.Star(emit.Call(emit.ID("new"), emit.TypeAST(f, p.Type))))
			}
			body := emit.Block(emit.Define(emit.Exprs(emit.ID("v")), emit.Call(emit.ID(h.Name), args...)), emit.Ret(emit.Addr(emit.ID("v"))))
			out = append(out, emit.Composite(nil,
				emit.KV(emit.ID("Union"), emit.Str(t.Name)), emit.KV(emit.ID("Field"), emit.Str(t.Variants[h.Variant].FieldName)),
				emit.KV(emit.ID("New"), &ast.FuncLit{Type: newFunc, Body: body})))
		}
	}
	return out
}

// defaultEntries are the schemaDefault elements of m's fields with a default.
// New is newOf the field's type; Value returns the default as an expression
// of that type, or a variable of it holding its zero value.
func defaultEntries(f *emit.GoFile, m *acpmodel.Model, newFunc *ast.FuncType) []ast.Expr {
	var out []ast.Expr
	add := func(owner string, fields []*model.Field) {
		for _, fld := range fields {
			if fld.Default == nil {
				continue
			}
			body := emit.Block(emit.VarStmt("v", emit.TypeAST(f, fld.Type)), emit.Ret(emit.ID("v")))
			if fld.Default.Value.Kind != model.ValueZero {
				body = emit.Block(emit.Ret(emit.TypedExpr(f, fld.Type, fld.Default.Value)))
			}
			out = append(out, emit.Composite(nil,
				emit.KV(emit.ID("Type"), emit.Str(owner)), emit.KV(emit.ID("Field"), emit.Str(fld.Name)), emit.KV(emit.ID("JSON"), emit.Str(fld.Default.JSON)),
				emit.KV(emit.ID("New"), emit.Index(emit.ID("newOf"), emit.TypeAST(f, fld.Type))),
				emit.KV(emit.ID("Value"), &ast.FuncLit{Type: newFunc, Body: body})))
		}
	}
	for _, t := range m.Types {
		add(t.Name, t.Fields)
		for _, ns := range t.NestedStructs {
			add(ns.Name, ns.Fields)
		}
		for _, vi := range t.Variants {
			if in := vi.Inline; in != nil && in.Kind == model.InlineStruct {
				add(vi.TypeName, in.Fields)
			}
		}
	}
	return out
}

// unionEntry is the schemaUnion element of t.
func unionEntry(t *model.Type) ast.Expr {
	var variants []ast.Expr
	for _, vi := range t.Variants {
		if !vi.Skip {
			variants = append(variants, emit.Composite(nil, emit.KV(emit.ID("Field"), emit.Str(vi.FieldName)), emit.KV(emit.ID("Value"), emit.Str(vi.DiscValue))))
		}
	}
	catchAll := ""
	if t.CatchAll >= 0 {
		catchAll = t.Variants[t.CatchAll].FieldName
	}
	return emit.Composite(nil,
		emit.KV(emit.ID("Type"), emit.Str(t.Name)), emit.KV(emit.ID("Key"), emit.Str(t.DiscKey)),
		emit.KV(emit.ID("Variants"), emit.Composite(emit.SliceOf(emit.ID("schemaVariant")), variants...)),
		emit.KV(emit.ID("Unknown"), emit.BoolLit(t.HasUnknown)), emit.KV(emit.ID("CatchAll"), emit.Str(catchAll)))
}

// listFunc adds func name() []elem { return []elem{elts...} }.
func listFunc(f *emit.GoFile, name, elem string, elts []ast.Expr, doc string) {
	f.Comment(doc)
	f.Add(emit.Function(name, emit.FuncType(nil, emit.Param("", emit.SliceOf(emit.ID(elem)))), emit.Ret(emit.Composite(emit.SliceOf(emit.ID(elem)), elts...))))
	f.Line()
}

// recorder adds a type that implements every method of one side: each sends
// its parameters on calls and returns the zero result, or, when reply is set,
// what reply fills the result with and its error.
func recorder(f *emit.GoFile, name, recvName string, methods []*acpmodel.Method, side string) {
	f.Comment(name+" implements every "+side+" interface. Each method sends its parameters on calls",
		"and returns the zero result, or, when reply is set, the result reply fills, nil for a method",
		"without one, and reply's error.")
	var s emit.FieldSet
	s.Add(&ast.Field{Names: []*ast.Ident{emit.ID("calls")}, Type: &ast.ChanType{Dir: ast.SEND | ast.RECV, Value: emit.ID("any")}})
	s.Add(&ast.Field{Names: []*ast.Ident{emit.ID("reply")}, Type: emit.FuncType([]*ast.Field{emit.Param("result", emit.ID("any"))}, emit.Param("", emit.ID("error")))})
	f.Add(emit.TypeDecl(name, s.StructType(f)))
	f.Line()
	for _, mi := range methods {
		paramType := mi.Req
		if mi.Notif != "" {
			paramType = mi.Notif
		}
		send := &ast.SendStmt{Chan: emit.Dot(recvName, "calls"), Arrow: token.NoPos, Value: emit.ID("params")}
		sig := []*ast.Field{emit.Param("_", f.Qual(emit.PkgContext, "Context")), emit.Param("params", emit.ID(paramType))}
		var fn *ast.FuncDecl
		if mi.Notif == "" && mi.HasResult {
			fn = emit.Method(emit.Param(recvName, emit.ID(name)), mi.GoName, emit.FuncType(sig, emit.Param("", emit.ID(mi.Resp)), emit.Param("", emit.ID("error"))),
				send, emit.VarStmt("r", emit.ID(mi.Resp)),
				emit.IfStmt(nil, emit.Binary(emit.Dot(recvName, "reply"), token.NEQ, emit.NilExpr()), emit.Ret(emit.ID("r"), emit.Call(emit.Dot(recvName, "reply"), emit.Addr(emit.ID("r"))))),
				emit.Ret(emit.ID("r"), emit.NilExpr()))
		} else {
			fn = emit.Method(emit.Param(recvName, emit.ID(name)), mi.GoName, emit.FuncType(sig, emit.Param("", emit.ID("error"))), send,
				emit.IfStmt(nil, emit.Binary(emit.Dot(recvName, "reply"), token.NEQ, emit.NilExpr()), emit.Ret(emit.Call(emit.Dot(recvName, "reply"), emit.NilExpr()))),
				emit.Ret(emit.NilExpr()))
		}
		f.Add(fn)
		f.Line()
	}
}
