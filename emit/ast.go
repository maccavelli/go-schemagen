package emit

import (
	"go/ast"
	"go/token"
	"strconv"
)

// Small constructors for go/ast nodes. They keep the emitters readable and
// return fresh nodes on every call, so no node is shared between two places
// in a tree.

// PlaceholderPos marks a position whose only job is to be valid, such as the
// '=' of a type alias or the '(' of a grouped declaration. The file layout
// replaces it with a real position.
const PlaceholderPos token.Pos = 1

// ID is the identifier name.
func ID(name string) *ast.Ident { return ast.NewIdent(name) }

// Sel builds x.name1.name2...
func Sel(x ast.Expr, names ...string) ast.Expr {
	for _, n := range names {
		x = &ast.SelectorExpr{X: x, Sel: ID(n)}
	}
	return x
}

// Dot builds name.names[0].names[1]...
func Dot(name string, names ...string) ast.Expr { return Sel(ID(name), names...) }

// Call is the call fun(args...).
func Call(fun ast.Expr, args ...ast.Expr) *ast.CallExpr { return &ast.CallExpr{Fun: fun, Args: args} }

// Str is the string literal of s.
func Str(s string) *ast.BasicLit { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }

// IntLit is the decimal literal of n.
func IntLit(n int) *ast.BasicLit { return &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(n)} }

// BoolLit is true or false.
func BoolLit(b bool) *ast.Ident { return ID(strconv.FormatBool(b)) }

// NilExpr is nil.
func NilExpr() *ast.Ident { return ID("nil") }

// Star is *x, a pointer type or a dereference.
func Star(x ast.Expr) *ast.StarExpr { return &ast.StarExpr{X: x} }

// Addr is &x.
func Addr(x ast.Expr) *ast.UnaryExpr { return &ast.UnaryExpr{Op: token.AND, X: x} }

// Not is !x.
func Not(x ast.Expr) *ast.UnaryExpr { return &ast.UnaryExpr{Op: token.NOT, X: x} }

// Binary is x op y.
func Binary(x ast.Expr, op token.Token, y ast.Expr) *ast.BinaryExpr {
	return &ast.BinaryExpr{X: x, Op: op, Y: y}
}

// Paren is (x).
func Paren(x ast.Expr) *ast.ParenExpr { return &ast.ParenExpr{X: x} }

// Index is x[i].
func Index(x, i ast.Expr) *ast.IndexExpr { return &ast.IndexExpr{X: x, Index: i} }

// TypeAssert is x.(typ).
func TypeAssert(x, typ ast.Expr) *ast.TypeAssertExpr { return &ast.TypeAssertExpr{X: x, Type: typ} }

// SliceOf is the type []elem.
func SliceOf(elt ast.Expr) *ast.ArrayType { return &ast.ArrayType{Elt: elt} }

// MapOf is the type map[key]value.
func MapOf(key, value ast.Expr) *ast.MapType { return &ast.MapType{Key: key, Value: value} }

// byteSlice is []byte.
func byteSlice() *ast.ArrayType { return SliceOf(ID("byte")) }

// bytesOf is []byte("s").
func bytesOf(s string) *ast.CallExpr { return Call(byteSlice(), Str(s)) }

// emptyBytes is []byte{}.
func emptyBytes() *ast.CompositeLit { return Composite(byteSlice()) }

// RawMap is map[string]<value>.
func RawMap(value ast.Expr) *ast.MapType { return MapOf(ID("string"), value) }

// Composite is the composite literal typ{elts...}.
func Composite(typ ast.Expr, elts ...ast.Expr) *ast.CompositeLit {
	return &ast.CompositeLit{Type: typ, Elts: elts}
}

// KV is the key-value element key: value.
func KV(key, value ast.Expr) *ast.KeyValueExpr { return &ast.KeyValueExpr{Key: key, Value: value} }

// Exprs returns its arguments as a list.
func Exprs(xs ...ast.Expr) []ast.Expr { return xs }

// Define is lhs := rhs.
func Define(lhs []ast.Expr, rhs ...ast.Expr) *ast.AssignStmt {
	return &ast.AssignStmt{Lhs: lhs, Tok: token.DEFINE, Rhs: rhs}
}

// Assign is lhs = rhs.
func Assign(lhs []ast.Expr, rhs ...ast.Expr) *ast.AssignStmt {
	return &ast.AssignStmt{Lhs: lhs, Tok: token.ASSIGN, Rhs: rhs}
}

// ExprStmt is the expression x as a statement.
func ExprStmt(x ast.Expr) *ast.ExprStmt { return &ast.ExprStmt{X: x} }

// Ret is return results....
func Ret(results ...ast.Expr) *ast.ReturnStmt { return &ast.ReturnStmt{Results: results} }

// Block is { stmts... }.
func Block(stmts ...ast.Stmt) *ast.BlockStmt { return &ast.BlockStmt{List: stmts} }

// IfStmt is if init; cond { body... }.
func IfStmt(init ast.Stmt, cond ast.Expr, body ...ast.Stmt) *ast.IfStmt {
	return &ast.IfStmt{Init: init, Cond: cond, Body: Block(body...)}
}

// IfElse is if cond { then... } else { els... }.
func IfElse(init ast.Stmt, cond ast.Expr, then, els []ast.Stmt) *ast.IfStmt {
	s := IfStmt(init, cond, then...)
	s.Else = Block(els...)
	return s
}

// ElseIf is s with next as its else-if branch.
func ElseIf(s, next *ast.IfStmt) *ast.IfStmt {
	s.Else = next
	return s
}

func incr(x ast.Expr) *ast.IncDecStmt { return &ast.IncDecStmt{X: x, Tok: token.INC} }

// RangeStmt is for key, value := range x { body... }.
func RangeStmt(key, value, x ast.Expr, body ...ast.Stmt) *ast.RangeStmt {
	return &ast.RangeStmt{Key: key, Value: value, Tok: token.DEFINE, X: x, Body: Block(body...)}
}

// forCond is for cond { body }.
func forCond(cond ast.Expr, body ...ast.Stmt) *ast.ForStmt {
	return &ast.ForStmt{Cond: cond, Body: Block(body...)}
}

// ContinueStmt is continue.
func ContinueStmt() *ast.BranchStmt { return &ast.BranchStmt{Tok: token.CONTINUE} }

// BreakStmt is break.
func BreakStmt() *ast.BranchStmt { return &ast.BranchStmt{Tok: token.BREAK} }

// SwitchStmt is switch tag { cases... }.
func SwitchStmt(tag ast.Expr, clauses ...ast.Stmt) *ast.SwitchStmt {
	return &ast.SwitchStmt{Tag: tag, Body: Block(clauses...)}
}

// SwitchOrIf is switchStmt, or if tag == value { body } when the switch would
// have one case of one value, as gocritic's singleCaseSwitch asks. A case
// whose body breaks out of the switch stays a switch, since the break would
// then leave an enclosing loop instead.
func SwitchOrIf(tag ast.Expr, clauses ...ast.Stmt) ast.Stmt {
	if len(clauses) == 1 {
		if cc, ok := clauses[0].(*ast.CaseClause); ok && len(cc.List) == 1 && !breaksOut(cc.Body) {
			return IfStmt(nil, Binary(tag, token.EQL, cc.List[0]), cc.Body...)
		}
	}
	return SwitchStmt(tag, clauses...)
}

// breaksOut reports whether body holds an unlabelled break that is not inside
// a loop, switch or select of its own.
func breaksOut(body []ast.Stmt) bool {
	found := false
	for _, s := range body {
		ast.Inspect(s, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.FuncLit:
				return false
			case *ast.BranchStmt:
				found = found || (n.Tok == token.BREAK && n.Label == nil)
			}
			return !found
		})
	}
	return found
}

// CaseOf is a case clause. A nil list is the default clause.
func CaseOf(list []ast.Expr, body ...ast.Stmt) *ast.CaseClause {
	return &ast.CaseClause{List: list, Body: body}
}

// VarStmt is var name typ.
func VarStmt(name string, typ ast.Expr) *ast.DeclStmt {
	spec := &ast.ValueSpec{Names: []*ast.Ident{ID(name)}, Type: typ}
	return &ast.DeclStmt{Decl: &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}}}
}

// typeStmt is a local type declaration, type name typ.
func typeStmt(name string, typ ast.Expr) *ast.DeclStmt {
	return &ast.DeclStmt{Decl: &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ID(name), Type: typ}}}}
}

// Param is one parameter or result. An empty name leaves it unnamed.
func Param(name string, typ ast.Expr) *ast.Field {
	f := &ast.Field{Type: typ}
	if name != "" {
		f.Names = []*ast.Ident{ID(name)}
	}
	return f
}

// Fields is a field list of fields.
func Fields(list ...*ast.Field) *ast.FieldList { return &ast.FieldList{List: list} }

// Results is nil for no Results, so the printer omits the list.
func Results(list ...*ast.Field) *ast.FieldList {
	if len(list) == 0 {
		return nil
	}
	return Fields(list...)
}

// FuncType is the function type with params and results.
func FuncType(params []*ast.Field, res ...*ast.Field) *ast.FuncType {
	return &ast.FuncType{Params: Fields(params...), Results: Results(res...)}
}

// Method is func (recv) name(params) results { body }.
func Method(recv *ast.Field, name string, typ *ast.FuncType, body ...ast.Stmt) *ast.FuncDecl {
	return &ast.FuncDecl{Recv: Fields(recv), Name: ID(name), Type: typ, Body: Block(body...)}
}

// Function is func name(params) results { body }.
func Function(name string, typ *ast.FuncType, body ...ast.Stmt) *ast.FuncDecl {
	return &ast.FuncDecl{Name: ID(name), Type: typ, Body: Block(body...)}
}

// TypeDecl is type name typ.
func TypeDecl(name string, typ ast.Expr) *ast.GenDecl {
	return &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ID(name), Type: typ}}}
}

// aliasDecl is type name = typ.
func aliasDecl(name string, typ ast.Expr) *ast.GenDecl {
	return &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ID(name), Assign: PlaceholderPos, Type: typ}}}
}

// ConstSpec is name [typ] = value.
func ConstSpec(name string, typ ast.Expr, value ast.Expr) *ast.ValueSpec {
	return &ast.ValueSpec{Names: []*ast.Ident{ID(name)}, Type: typ, Values: []ast.Expr{value}}
}

// ConstDecl is a const declaration. A grouped declaration prints in
// parentheses even when it holds one spec.
func ConstDecl(grouped bool, specs ...*ast.ValueSpec) *ast.GenDecl {
	d := &ast.GenDecl{Tok: token.CONST}
	for _, s := range specs {
		d.Specs = append(d.Specs, s)
	}
	if grouped {
		d.Lparen = PlaceholderPos
	}
	return d
}

// structTag is a json struct tag literal, `json:"name"`.
func structTag(name string) *ast.BasicLit {
	s := jsonStructTag + ":" + strconv.Quote(name)
	if strconv.CanBackquote(s) {
		s = "`" + s + "`"
	} else {
		s = strconv.Quote(s)
	}
	return &ast.BasicLit{Kind: token.STRING, Value: s}
}

// DocLines turns comment text into // lines. Text that already starts with
// a comment marker is kept as written.
func DocLines(lines ...string) *ast.CommentGroup {
	if len(lines) == 0 {
		return nil
	}
	g := &ast.CommentGroup{}
	for _, line := range lines {
		g.List = append(g.List, &ast.Comment{Text: CommentText(line)})
	}
	return g
}

// CommentText is one line of a comment as Go source. Every line, a schema
// description's included, is a line comment: a line that starts with "//" or
// "/*" stays text inside it, so a description cannot become code or a
// directive (0019-PLAN-behaviour-fixes.md, G1).
func CommentText(line string) string {
	if line == "" {
		return "//"
	}
	return "// " + line
}
