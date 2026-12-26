package emit

import (
	"fmt"
	"go/ast"
	"maps"
	"slices"

	"github.com/maccavelli/go-schemagen/model"
)

// HelperConstructors emits func New<Union><Field>(...) <Union> for each
// constructor the model lists for t: one that takes the variant's required
// keys, or, for a Value constructor, one that takes the variant's value.
func HelperConstructors(f *GoFile, t *model.Type) {
	if len(t.Helpers) == 0 {
		return
	}
	for _, h := range t.Helpers {
		vi := t.Variants[h.Variant]
		var params []*ast.Field
		for _, p := range h.Params {
			params = append(params, Param(p.Name, TypeAST(f, p.Type)))
		}
		var body []ast.Stmt
		if h.Value {
			// The parameter is the variant's type, or the type it is declared
			// with, which converts to it.
			value := ast.Expr(ID(h.Params[0].Name))
			if h.Params[0].Type.String() != vi.TypeName {
				body = append(body, Define(Exprs(ID("v")), Call(f.TypeName(vi.TypeName), value)))
				value = ID("v")
			}
			body = append(body, Ret(Composite(ID(t.Name), KV(ID(vi.FieldName), Addr(value)))))
		} else {
			// Parameters: the required keys of the variant's Go type, except
			// the discriminator the constructor writes (model.Helper.Params).
			assigns := map[string]ast.Expr{}
			for _, p := range h.Params {
				assigns[p.Field] = ID(p.Name)
			}
			if t.DiscKey != "" && vi.DiscValue != "" {
				assigns[t.DiscField] = Str(vi.DiscValue)
			}
			var elts []ast.Expr
			for _, field := range slices.Sorted(maps.Keys(assigns)) {
				elts = append(elts, KV(ID(field), assigns[field]))
			}
			body = append(body, Ret(Composite(ID(t.Name), KV(ID(vi.FieldName), Addr(Composite(f.TypeName(vi.TypeName), elts...))))))
		}

		f.Comment(f.WithNotice(helperDoc(h, t, vi), schemaVariantPlace(t, vi), vi.Deprecation)...)
		f.Add(Function(h.Name, FuncType(params, Param("", ID(t.Name))), body...))
		f.Line()
	}
}

// helperDoc is a constructor's doc comment: the variant by its discriminator
// value where it has one, else by its field; for a catch-all, where the keys
// it does not declare go.
func helperDoc(h *model.Helper, t *model.Type, vi *model.Variant) []string {
	doc := []string{fmt.Sprintf("%s constructs a %s using its %s variant.", h.Name, t.Name, vi.FieldName)}
	if vi.DiscValue != "" {
		doc[0] = fmt.Sprintf("%s constructs a %s using the '%s' variant.", h.Name, t.Name, vi.DiscValue)
	}
	if t.CatchAll == h.Variant {
		doc = append(doc,
			"Keys the variant does not declare go in its Extra field, which MarshalJSON writes",
			"after the declared ones; a key a declared field writes is not taken from Extra.")
	}
	return doc
}

// HelpersFile builds the helpers file: the constructors of every union's
// variants (SM09).
func HelpersFile(m *model.Model) *GoFile {
	f := NewFile()
	HelperDecls(f, m)
	return f
}

// HelperDecls adds the constructors of every union's variants to f, for a
// plug-in that builds the helpers file with its own text (SM09, SM18).
func HelperDecls(f *GoFile, m *model.Model) {
	for _, t := range m.Types {
		HelperConstructors(f, t)
	}
}
