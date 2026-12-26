package emit

import (
	"go/ast"
	"go/token"
)

// RuntimeFile is the name of the validation runtime file Render adds to the
// root's files, unless the layout's adopter writes the runtime by hand (SM20).
const RuntimeFile = "validation_gen.go"

// runtimeRules are the rules of the generated Validate checks, each with its
// wire name and doc, in the order the runtime file declares them. Their
// names, with ValidationError and ValidationRule, are model.RuntimeNames.
var runtimeRules = []struct{ name, value, doc string }{
	{"RuleAbsolutePath", "absolutePath", "a path a rule requires to be absolute is not."},
	{"RuleEnum", "enum", "a closed enumeration's value is not one of its constants."},
	{"RuleExcludedValue", "excludedValue", "a union's catch-all holds a discriminator value that names another variant."},
	{"RuleMaximum", "maximum", "a number is greater than its maximum."},
	{"RuleMinItems", "minItems", "an array that must not be empty is."},
	{"RuleMinLength", "minLength", "a string is shorter, in characters, than its minLength."},
	{"RuleMinimum", "minimum", "a number is less than its minimum."},
	{"RuleOneMember", "oneMember", "an object with flattened members does not have exactly one member set."},
	{"RuleOneVariant", "oneVariant", "a union does not have exactly one variant set."},
}

// RuntimeFileBuild builds the validation runtime the generated Validate
// methods call, which names no protocol: ValidationRule and its rules,
// ValidationError with its Error method, and validate's parameter type
// (row S51). A file of a package under the root refers to the root's
// exported names and declares its own parameter type.
func RuntimeFileBuild() *GoFile {
	f := NewFile()
	f.Comment("ValidationRule names the rule a generated Validate check enforces.")
	f.Add(TypeDecl("ValidationRule", ID("string")))
	f.Line()
	var specs []*ast.ValueSpec
	for _, r := range runtimeRules {
		s := ConstSpec(r.name, ID("ValidationRule"), Str(r.value))
		s.Doc = DocLines(r.name + ": " + r.doc)
		specs = append(specs, s)
	}
	f.Comment("The rules of the generated Validate checks.")
	f.Add(ConstDecl(true, specs...))
	f.Line()
	var fields FieldSet
	for _, p := range []struct {
		name string
		typ  ast.Expr
	}{{"Type", ID("string")}, {"Field", ID("string")}, {"Value", ID("any")}, {"Rule", ID("ValidationRule")}, {"msg", ID("string")}} {
		fields.Add(Param(p.name, p.typ))
	}
	f.Comment("ValidationError is the error a generated Validate check returns. Type is the Go",
		"type checked; Field is the JSON key, with an index for an element, and is empty",
		"for a check of the whole value; Value is the offending value when it is a single",
		"value; Rule is the rule broken. A Validate error that wraps a nested type's error",
		"keeps this one reachable with errors.As.")
	f.Add(TypeDecl("ValidationError", fields.StructType(f)))
	f.Line()
	sprintf := func(format string, args ...ast.Expr) ast.Expr {
		return Call(f.Qual(PkgFmt, "Sprintf"), append([]ast.Expr{Str(format)}, args...)...)
	}
	f.Comment("Error returns the check's message.")
	f.Add(Method(Param("e", Star(ID("ValidationError"))), "Error", FuncType(nil, Param("", ID("string"))),
		IfStmt(nil, Binary(Dot("e", "msg"), token.NEQ, Str("")), Ret(Dot("e", "msg"))),
		IfStmt(nil, Binary(Dot("e", "Field"), token.EQL, Str("")), Ret(sprintf("%s: %s", Dot("e", "Type"), Dot("e", "Rule")))),
		Ret(sprintf("%s: %s: %s", Dot("e", "Type"), Dot("e", "Field"), Dot("e", "Rule"))),
	))
	emitValidationType(f)
	return f
}
