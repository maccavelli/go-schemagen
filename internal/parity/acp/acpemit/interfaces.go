package acpemit

import (
	"go/ast"
	"slices"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
)

// interfaceMethod is name(ctx context.Context, params paramType) error, or
// (respType, error) when respType is set.
func interfaceMethod(f *emit.GoFile, name, paramType, respType string) *ast.Field {
	res := []*ast.Field{emit.Param("", emit.ID("error"))}
	if respType != "" {
		res = []*ast.Field{emit.Param("", emit.ID(respType)), emit.Param("", emit.ID("error"))}
	}
	return &ast.Field{
		Names: []*ast.Ident{emit.ID(name)},
		Type:  emit.FuncType([]*ast.Field{emit.Param("ctx", f.Qual(emit.PkgContext, "Context")), emit.Param("params", emit.ID(paramType))}, res...),
	}
}

// addRPCMethod adds the interface method for mi to target.
func addRPCMethod(f *emit.GoFile, target *emit.FieldSet, mi *acpmodel.Method) {
	target.Comment(methodNotice(f, mi.Doc, mi)...)
	if mi.Notif != "" {
		target.Add(interfaceMethod(f, mi.GoName, mi.Notif, ""))
		return
	}
	resp := ""
	if mi.HasResult {
		resp = mi.Resp
	}
	target.Add(interfaceMethod(f, mi.GoName, mi.Req, resp))
}

// emitRPCInterfaces emits each interface of the model, in its order, with the
// methods bound to it; an interface with no methods is still emitted.
func emitRPCInterfaces(f *emit.GoFile, m *acpmodel.Model) {
	sets := map[acpmodel.Binding]*emit.FieldSet{}
	for _, in := range m.Interfaces {
		sets[in.Binding] = &emit.FieldSet{}
	}
	for _, mi := range slices.Concat(m.AgentMethods, m.ClientMethods) {
		addRPCMethod(f, sets[mi.Binding], mi)
	}
	for _, in := range m.Interfaces {
		f.Comment(f.WithNotice(in.Doc, "", in.Deprecation)...)
		f.Add(emit.TypeDecl(in.Name, sets[in.Binding].InterfaceType(f)))
	}
}

// methodNotice is withNotice for a method's doc: its notice names the
// request or notification definition whose mark it carries.
func methodNotice(f *emit.GoFile, doc []string, mi *acpmodel.Method) []string {
	if mi.Deprecation == nil {
		return doc
	}
	return f.WithNotice(doc, "the "+mi.Deprecation.Definition+" schema definition", mi.Deprecation)
}
