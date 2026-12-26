package emit

import (
	"go/ast"
	"go/token"

	"github.com/maccavelli/go-schemagen/model"
)

// gatedFields names the Go fields flat decodes only under some
// discriminator values.
func gatedFields(flat *model.Flat) map[string]bool {
	out := map[string]bool{}
	if flat == nil {
		return out
	}
	for _, g := range flat.Gates {
		out[g.Field] = true
	}
	return out
}

// flatDecode returns the statements of a Flat variant's decodeKeys that
// follow the decode of its fields into a: read the union's discriminator
// from the folded map m, as the union's own decoder reads it; leave each
// gated field nil unless the discriminator holds one of its values; and run
// keep, which keeps the undeclared keys in Extra, only when the
// discriminator is present, not null, a string, and a value no member names,
// the union's catch-all case
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D5, D6).
func flatDecode(f *GoFile, fields []*model.Field, flat *model.Flat, keep []ast.Stmt) []ast.Stmt {
	zero := map[string]ast.Expr{}
	for _, fld := range fields {
		switch fld.Type.Kind {
		case model.RefPointer, model.RefSlice, model.RefMap, model.RefRaw:
			zero[fld.Name] = NilExpr()
		default:
			zero[fld.Name] = Star(Call(ID("new"), TypeAST(f, fld.Type)))
		}
	}
	unmarshal := Call(f.Qual(PkgJSON, "Unmarshal"), ID("_raw"), Addr(ID("_disc")))
	body := []ast.Stmt{
		Define(Exprs(ID("_disc"), ID("_set")), Str(""), BoolLit(false)),
		IfStmt(Define(Exprs(ID("_raw"), ID("_ok")), Index(ID("m"), Str(flat.Disc))),
			Binary(ID("_ok"), token.LAND, Binary(Call(ID("string"), ID("_raw")), token.NEQ, Str(schemaTypeNull))),
			Assign(Exprs(ID("_set")), Binary(unmarshal, token.EQL, NilExpr()))),
	}
	for _, g := range flat.Gates {
		var other ast.Expr
		for _, v := range g.Values {
			c := Binary(ID("_disc"), token.NEQ, Str(v))
			if other == nil {
				other = c
			} else {
				other = Binary(other, token.LAND, c)
			}
		}
		if len(g.Values) > 1 {
			other = Paren(other)
		}
		body = append(body, IfStmt(nil, Binary(Not(ID("_set")), token.LOR, other),
			Assign(Exprs(Dot("a", g.Field)), zero[g.Field])))
	}
	if len(keep) == 0 {
		if len(flat.Gates) == 0 {
			body = append(body, Assign(Exprs(ID("_")), ID("_disc")))
		}
		return body
	}
	body = append(body, Define(Exprs(ID("_keep")), ID("_set")))
	if len(flat.Named) > 0 {
		var named []ast.Expr
		for _, v := range flat.Named {
			named = append(named, Str(v))
		}
		body = append(body, SwitchStmt(ID("_disc"), CaseOf(named, Assign(Exprs(ID("_keep")), BoolLit(false)))))
	}
	return append(body, IfStmt(nil, ID("_keep"), keep...))
}
