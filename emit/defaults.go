package emit

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"github.com/maccavelli/go-schemagen/model"
)

// valueExpr writes v, a schema default the model rendered as a Go value
// (0019-PLAN-idioms-performance.md, D3). An item of a slice or a map elides
// its composite type, as gofmt -s writes it. A ValueZero writes nothing, so
// it has no expression.
func valueExpr(f *GoFile, v model.Value, item bool) ast.Expr {
	switch v.Kind {
	case model.ValueNil:
		return NilExpr()
	case model.ValueBool, model.ValueConst:
		return ID(v.Text)
	case model.ValueString:
		return &ast.BasicLit{Kind: token.STRING, Value: v.Text}
	case model.ValueNumber:
		return numberLit(v.Text)
	case model.ValueStruct:
		return Composite(nil)
	case model.ValueSlice, model.ValueMap:
		var typ ast.Expr
		if !item {
			typ = TypeAST(f, v.Type)
		}
		var elts []ast.Expr
		for i, it := range v.Items {
			x := valueExpr(f, it, true)
			if v.Kind == model.ValueMap {
				x = KV(Str(v.Keys[i]), x)
			}
			elts = append(elts, x)
		}
		return Composite(typ, elts...)
	case model.ValuePointer:
		return Call(ID("new"), TypedExpr(f, v.Type, v.Items[0]))
	case model.ValueRaw:
		return Call(TypeAST(f, v.Type), Str(v.Text))
	}
	f.Fail(fmt.Errorf("a default of value kind %d has no Go expression", v.Kind))
	return NilExpr()
}

// TypedExpr writes v, a value of t, as an expression of type t, such as the
// operand of new: a composite of t's type, a typed constant as it is, and a
// literal converted to t unless it is already of t's default type.
func TypedExpr(f *GoFile, t model.TypeRef, v model.Value) ast.Expr {
	switch v.Kind {
	case model.ValueStruct:
		return Composite(TypeAST(f, t))
	case model.ValueSlice, model.ValueMap, model.ValuePointer, model.ValueRaw, model.ValueConst:
		return valueExpr(f, v, false)
	}
	x := valueExpr(f, v, true)
	if t.Kind == model.RefNamed && t.Name == untypedDefault(v) {
		return x
	}
	return Call(TypeAST(f, t), x)
}

// untypedDefault is the Go type an untyped constant of v takes by default.
func untypedDefault(v model.Value) string {
	switch v.Kind {
	case model.ValueBool:
		return "bool"
	case model.ValueString:
		return "string"
	case model.ValueNumber:
		if numberLit(v.Text).Kind == token.FLOAT {
			return "float64"
		}
		return "int"
	}
	return ""
}

// numberLit is the number literal text, an integer unless it has a fraction
// or an exponent.
func numberLit(text string) *ast.BasicLit {
	if strings.ContainsAny(text, ".eE") {
		return &ast.BasicLit{Kind: token.FLOAT, Value: text}
	}
	return &ast.BasicLit{Kind: token.INT, Value: text}
}
