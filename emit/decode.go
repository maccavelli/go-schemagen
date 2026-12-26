package emit

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// The unexported decoding helpers types_gen.go carries, each emitted once when
// the file's code calls it (0012-MADR-schema-fidelity-framework.md).
const (
	helperObjectKeys   = "objectKeys"
	helperRequireKeys  = "requireKeys"
	helperOrDefault    = "orDefault"
	helperOrZero       = "orZero"
	helperSkipInvalid  = "skipInvalid"
	helperAbsentIfNull = "absentIfNull"
	helperMergeObject  = "mergeObject"
	helperFoldKeys     = "foldKeys"
	helperLastKey      = "lastKey"
	helperPatchOf      = "patchOf"
	helperPatchItems   = "patchItems"
	// HelperUnknownKind reads a raw Unknown's key, for a plug-in's code and
	// for the adopter's hand-written code (0049-PLAN-surface-fixes.md, phase
	// 4, deviation 4); emitted whenever a union keeps an Unknown
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G30).
	HelperUnknownKind = "unknownKind"
	// HelperUnknownString reads a raw Unknown's key as a JSON string, for
	// unknownKind and for a plug-in's code (upstream 0050-PLAN, phase 1, D1).
	HelperUnknownString = "unknownString"
	// The helpers of a key-order rule
	// (0022-MADR-keep-elicitation-property-order-before-v1-15-0.md).
	helperKeyOrder      = "keyOrder"
	helperOrderedObject = "orderedObject"
	// helperValidation is validate's parameter, which the runtime file
	// declares, or the adopter by hand, and a file of a package under the
	// root declares for itself (0049-PLAN-surface-fixes.md, phase 3; row
	// S51).
	helperValidation = "validation"
)

// typePatch is the exported generic type of a property with patch semantics,
// emitted with the helpers that read it
// (0021-MADR-resolve-issues-4-and-5-before-v1-14-0.md, issue #5).
const typePatch = "Patch"

// DecodeHelperFuncs appends the helpers f uses.
func DecodeHelperFuncs(f *GoFile) {
	if f.Uses[helperPatchItems] {
		f.Uses[helperSkipInvalid] = true
		f.Uses[typePatch] = true
	}
	if f.Uses[helperPatchOf] {
		f.Uses[typePatch] = true
	}
	if f.Uses[typePatch] {
		emitPatchType(f)
	}
	f.pluginHelpers(typePatch)
	if f.Uses[helperObjectKeys] {
		emitObjectKeys(f)
	}
	f.pluginHelpers(helperObjectKeys)
	if f.Uses[helperRequireKeys] {
		emitRequireKeys(f)
		f.Uses[helperFoldKeys] = true
	}
	f.pluginHelpers(helperRequireKeys)
	if f.Uses[HelperUnknownKind] {
		emitUnknownKind(f)
		f.Uses[HelperUnknownString] = true
	}
	f.pluginHelpers(HelperUnknownKind)
	if f.Uses[HelperUnknownString] {
		emitUnknownString(f)
		f.Uses[helperFoldKeys] = true
	}
	f.pluginHelpers(HelperUnknownString)
	if f.Uses[helperFoldKeys] {
		emitFoldKeys(f)
	}
	f.pluginHelpers(helperFoldKeys)
	if f.Uses[helperOrZero] {
		emitOrZero(f)
	}
	f.pluginHelpers(helperOrZero)
	if f.Uses[helperOrDefault] {
		emitOrDefault(f)
	}
	f.pluginHelpers(helperOrDefault)
	if f.Uses[helperSkipInvalid] {
		emitSkipInvalid(f)
	}
	f.pluginHelpers(helperSkipInvalid)
	if f.Uses[helperPatchOf] {
		emitPatchOf(f)
	}
	f.pluginHelpers(helperPatchOf)
	if f.Uses[helperPatchItems] {
		emitPatchItems(f)
	}
	f.pluginHelpers(helperPatchItems)
	if f.Uses[helperAbsentIfNull] {
		emitAbsentIfNull(f)
	}
	f.pluginHelpers(helperAbsentIfNull)
	if f.Uses[helperMergeObject] {
		emitMergeObject(f)
	}
	f.pluginHelpers(helperMergeObject)
	if f.Uses[helperKeyOrder] {
		emitKeyOrder(f)
	}
	f.pluginHelpers(helperKeyOrder)
	if f.Uses[helperOrderedObject] {
		emitOrderedObject(f)
	}
	f.pluginHelpers(helperOrderedObject)
	if f.Uses[helperValidation] {
		emitValidationType(f)
	}
	f.pluginHelpers(helperValidation)
}

// pluginHelpers emits, once each, the plug-in's helpers whose place is after
// the engine helper named slot (SM19).
func (f *GoFile) pluginHelpers(slot string) {
	for _, h := range f.helpers {
		if h.After == slot && !f.Uses[h.Name] {
			f.Uses[h.Name] = true
			h.Emit(f)
		}
	}
}

// emitValidationType emits the parameter of the validate methods, for the
// runtime file and for a file of a package under the root:
//
//	type validation struct{ abs func(string) bool; closed bool }
func emitValidationType(f *GoFile) {
	abs := FuncType([]*ast.Field{Param("", ID("string"))}, Param("", ID("bool")))
	f.Line()
	f.Comment("validation is what validate checks: abs is the rule for an absolute path, and",
		"closed whether a closed enumeration's value must be one it lists.")
	f.Add(TypeDecl(helperValidation, &ast.StructType{Fields: Fields(Param("abs", abs), Param("closed", ID("bool")))}))
}

// emitKeyOrder emits
//
//	func keyOrder(raw json.RawMessage) []string
//
// which returns the keys of the JSON object raw in the order they appear, each
// once at its first appearance, or nil when raw is empty, null, or not an
// object (0022-MADR-keep-elicitation-property-order-before-v1-15-0.md).
func emitKeyOrder(f *GoFile) {
	delim := Call(f.Qual(PkgJSON, "Delim"), &ast.BasicLit{Kind: token.CHAR, Value: "'{'"})
	strs := func() ast.Expr { return SliceOf(ID("string")) }
	fn := Function(helperKeyOrder,
		FuncType([]*ast.Field{Param("raw", f.Qual(PkgJSON, "RawMessage"))}, Param("", strs())),
		Define(Exprs(ID("d")), Call(f.Qual(PkgJSON, "NewDecoder"), Call(f.Qual(pkgBytes, "NewReader"), ID("raw")))),
		IfStmt(Define(Exprs(ID("t"), ID("err")), Call(Dot("d", "Token"))),
			Binary(ErrNotNil(), token.LOR, Binary(ID("t"), token.NEQ, delim)), Ret(NilExpr())),
		VarStmt("keys", strs()),
		forCond(Call(Dot("d", "More")),
			Define(Exprs(ID("t"), ID("err")), Call(Dot("d", "Token"))),
			Define(Exprs(ID("k"), ID("ok")), TypeAssert(ID("t"), ID("string"))),
			VarStmt("x", f.Qual(PkgJSON, "RawMessage")),
			IfStmt(nil, Binary(Binary(ErrNotNil(), token.LOR, Not(ID("ok"))), token.LOR,
				Binary(Call(Dot("d", "Decode"), Addr(ID("x"))), token.NEQ, NilExpr())), Ret(ID("keys"))),
			IfStmt(nil, Not(Call(f.Qual("slices", "Contains"), ID("keys"), ID("k"))),
				Assign(Exprs(ID("keys")), Call(ID("append"), ID("keys"), ID("k")))),
		),
		Ret(ID("keys")),
	)
	f.Line()
	f.Comment("keyOrder returns the keys of the JSON object raw in the order they appear, each",
		"once at its first appearance, or nil when raw is empty, null, or not an object.")
	f.Add(fn)
}

// emitOrderedObject emits
//
//	func orderedObject[V any](m map[string]V, order []string) (json.RawMessage, error)
//
// which encodes m as a JSON object whose keys are the names of order that m
// holds, in that order and each once, then m's other keys, sorted
// (0022-MADR-keep-elicitation-property-order-before-v1-15-0.md).
func emitOrderedObject(f *GoFile) {
	marshal := func(x ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Marshal"), x) }
	add := func(x ast.Expr) ast.Stmt {
		return IfStmt(nil, Not(Call(f.Qual("slices", "Contains"), ID("keys"), ID("k"))),
			Assign(Exprs(ID("keys")), Call(ID("append"), ID("keys"), x)))
	}
	char := func(c string) ast.Expr { return &ast.BasicLit{Kind: token.CHAR, Value: "'" + c + "'"} }
	fn := Function(helperOrderedObject,
		FuncType([]*ast.Field{Param("m", MapOf(ID("string"), ID("V"))), Param("order", SliceOf(ID("string")))},
			Param("", f.Qual(PkgJSON, "RawMessage")), Param("", ID("error"))),
		Define(Exprs(ID("keys")), Call(ID("make"), SliceOf(ID("string")), IntLit(0), Call(ID("len"), ID("m")))),
		RangeStmt(ID("_"), ID("k"), ID("order"),
			IfStmt(Define(Exprs(ID("_"), ID("ok")), Index(ID("m"), ID("k"))), ID("ok"), add(ID("k")))),
		RangeStmt(ID("_"), ID("k"), Call(f.Qual("slices", "Sorted"), Call(f.Qual("maps", "Keys"), ID("m"))), add(ID("k"))),
		Define(Exprs(ID("b")), Call(byteSlice(), Str("{"))),
		RangeStmt(ID("i"), ID("k"), ID("keys"),
			IfStmt(nil, Binary(ID("i"), token.GTR, IntLit(0)), Assign(Exprs(ID("b")), Call(ID("append"), ID("b"), char(",")))),
			Define(Exprs(ID("kb"), ID("err")), marshal(ID("k"))),
			IfStmt(nil, ErrNotNil(), Ret(NilExpr(), ID("err"))),
			Define(Exprs(ID("vb"), ID("err")), marshal(Index(ID("m"), ID("k")))),
			IfStmt(nil, ErrNotNil(), Ret(NilExpr(), ID("err"))),
			Assign(Exprs(ID("b")), &ast.CallExpr{Fun: ID("append"), Args: Exprs(ID("b"), ID("kb")), Ellipsis: PlaceholderPos}),
			Assign(Exprs(ID("b")), Call(ID("append"), ID("b"), char(":"))),
			Assign(Exprs(ID("b")), &ast.CallExpr{Fun: ID("append"), Args: Exprs(ID("b"), ID("vb")), Ellipsis: PlaceholderPos}),
		),
		Ret(Call(ID("append"), ID("b"), char("}")), NilExpr()),
	)
	fn.Type.TypeParams = Fields(&ast.Field{Names: []*ast.Ident{ID("V")}, Type: ID("any")})
	f.Line()
	f.Comment("orderedObject encodes m as a JSON object whose keys are the names of order that",
		"m holds, in that order and each once, then m's other keys, sorted.")
	f.Add(fn)
}

// emitMergeObject emits
//
//	func mergeObject(b []byte, x any) ([]byte, error)
//
// which adds the keys of x's JSON object that b's object lacks, for a struct
// with flattened members (0011-MADR-harden-code-generator-engine.md, "Found in
// step 7 and decided"). Values are carried as raw JSON, so numbers keep their
// digits.
func emitMergeObject(f *GoFile) {
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }
	raw := func() ast.Expr { return RawMap(f.Qual(PkgJSON, "RawMessage")) }
	fn := Function(helperMergeObject,
		FuncType([]*ast.Field{Param("b", byteSlice()), Param("x", ID("any"))}, Param("", byteSlice()), Param("", ID("error"))),
		VarStmt("m", raw()),
		IfStmt(Define(Exprs(ID("err")), unmarshal(ID("b"), Addr(ID("m")))), ErrNotNil(), Ret(NilExpr(), ID("err"))),
		Define(Exprs(ID("xb"), ID("err")), Call(f.Qual(PkgJSON, "Marshal"), ID("x"))),
		IfStmt(nil, ErrNotNil(), Ret(NilExpr(), ID("err"))),
		VarStmt("xm", raw()),
		IfStmt(Define(Exprs(ID("err")), unmarshal(ID("xb"), Addr(ID("xm")))), ErrNotNil(), Ret(NilExpr(), ID("err"))),
		RangeStmt(ID("k"), ID("v"), ID("xm"),
			IfStmt(Define(Exprs(ID("_"), ID("ok")), Index(ID("m"), ID("k"))), Not(ID("ok")),
				Assign(Exprs(Index(ID("m"), ID("k"))), ID("v")))),
		Ret(Call(f.Qual(PkgJSON, "Marshal"), ID("m"))),
	)
	f.Line()
	f.Comment("mergeObject adds the keys of x's JSON object that b's object lacks: the keys of",
		"a flattened member. Values stay raw JSON, so numbers keep every digit.")
	f.Add(fn)
}

// emitAbsentIfNull emits
//
//	func absentIfNull(raw json.RawMessage) json.RawMessage
//
// which returns raw, or nil when raw is the JSON null, read as absent
// (0012-MADR-schema-fidelity-framework.md, amendment of 2026-10-11). Its doc is
// the file's text (SM18).
func emitAbsentIfNull(f *GoFile) {
	raw := func() ast.Expr { return f.Qual(PkgJSON, "RawMessage") }
	fn := Function(helperAbsentIfNull,
		FuncType([]*ast.Field{Param("raw", raw())}, Param("", raw())),
		IfStmt(nil, Binary(Call(ID("string"), ID("raw")), token.EQL, Str("null")), Ret(NilExpr())),
		Ret(ID("raw")),
	)
	f.Line()
	f.Comment(f.text.absentIfNull()...)
	f.Add(fn)
}

// TypeParamT is the type parameter list [T any].
func TypeParamT() *ast.FieldList {
	return Fields(&ast.Field{Names: []*ast.Ident{ID("T")}, Type: ID("any")})
}

// patchOfT is Patch[t].
func patchOfT(t ast.Expr) ast.Expr { return Index(ID(typePatch), t) }

// emitPatchType emits Patch[T], the three states of a property with patch
// semantics, its constructors, and its methods. Its state is unexported, so
// no value is both null and set, and its zero value is absent, which
// omitzero omits (0021-MADR-resolve-issues-4-and-5-before-v1-14-0.md).
func emitPatchType(f *GoFile) {
	pt := func() ast.Expr { return patchOfT(ID("T")) }
	recv := func() *ast.Field { return Param("p", pt()) }
	f.Line()
	f.Comment(
		"Patch is a property with patch semantics: absent leaves the stored value",
		"unchanged, null clears it, and a value replaces it. The zero value is absent.",
		"A field of this type is tagged omitzero, so an absent one is not sent; a null",
		"one is sent as null. A value is sent as T encodes, so a value holding a nil",
		"slice or map is sent as null: send an empty one for [] or {}. Where the schema",
		"says so, as for a compaction's summary, an empty value also clears.",
	)
	f.Add(&ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ID(typePatch), TypeParams: TypeParamT(),
		Type: &ast.StructType{Fields: Fields(Param("present", ID("bool")), Param("null", ID("bool")), Param("value", ID("T")))}}}})

	value := Function("PatchValue", FuncType([]*ast.Field{Param("v", ID("T"))}, Param("", pt())),
		Ret(Composite(pt(), KV(ID("present"), BoolLit(true)), KV(ID("value"), ID("v")))))
	value.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("PatchValue returns a Patch that replaces the stored value with v.")
	f.Add(value)

	null := Function("PatchNull", FuncType(nil, Param("", pt())),
		Ret(Composite(pt(), KV(ID("present"), BoolLit(true)), KV(ID("null"), BoolLit(true)))))
	null.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("PatchNull returns a Patch that clears the stored value: it is sent as null.")
	f.Add(null)

	f.Line()
	f.Comment("IsZero reports whether p is absent: the stored value is left unchanged.")
	f.Add(Method(recv(), "IsZero", FuncType(nil, Param("", ID("bool"))), Ret(Not(Dot("p", "present")))))
	f.Line()
	f.Comment("IsNull reports whether p is null: the stored value is cleared.")
	f.Add(Method(recv(), "IsNull", FuncType(nil, Param("", ID("bool"))),
		Ret(Binary(Dot("p", "present"), token.LAND, Dot("p", "null")))))
	f.Line()
	f.Comment("Value returns the value p replaces the stored value with, and whether it",
		"holds one.")
	f.Add(Method(recv(), "Value", FuncType(nil, Param("", ID("T")), Param("", ID("bool"))),
		Ret(Dot("p", "value"), Binary(Dot("p", "present"), token.LAND, Not(Dot("p", "null"))))))
	f.Line()
	f.Comment("MarshalJSON encodes p's value, or null when p is null or absent.")
	f.Add(Method(recv(), "MarshalJSON", FuncType(nil, Param("", byteSlice()), Param("", ID("error"))),
		IfStmt(nil, Binary(Not(Dot("p", "present")), token.LOR, Dot("p", "null")), Ret(bytesOf(schemaTypeNull), NilExpr())),
		Ret(Call(f.Qual(PkgJSON, "Marshal"), Dot("p", "value")))))
	f.Line()
	f.Comment("UnmarshalJSON decodes null as a null p and anything else as a value.")
	f.Add(Method(Param("p", Star(pt())), "UnmarshalJSON", FuncType([]*ast.Field{Param("b", byteSlice())}, Param("", ID("error"))),
		IfStmt(nil, Binary(Call(ID("string"), ID("b")), token.EQL, Str(schemaTypeNull)),
			Assign(Exprs(Star(ID("p"))), Call(Index(ID("PatchNull"), ID("T")))), Ret(NilExpr())),
		VarStmt("v", ID("T")),
		IfStmt(Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("v")))), ErrNotNil(), Ret(ID("err"))),
		Assign(Exprs(Star(ID("p"))), Call(ID("PatchValue"), ID("v"))),
		Ret(NilExpr())))
}

// emitPatchOf emits
//
//	func patchOf[T any](raw json.RawMessage) Patch[T]
//
// which reads a patch property's raw value: empty is absent, null is null, a
// value that decodes into a T is that value, and one that does not is absent,
// as default-on-error decoding has it.
func emitPatchOf(f *GoFile) {
	pt := func() ast.Expr { return patchOfT(ID("T")) }
	fn := Function(helperPatchOf,
		FuncType([]*ast.Field{Param("raw", f.Qual(PkgJSON, "RawMessage"))}, Param("", pt())),
		IfStmt(nil, Binary(Call(ID("len"), ID("raw")), token.EQL, IntLit(0)), Ret(Composite(pt()))),
		IfStmt(nil, Binary(Call(ID("string"), ID("raw")), token.EQL, Str(schemaTypeNull)), Ret(Call(Index(ID("PatchNull"), ID("T"))))),
		VarStmt("v", ID("T")),
		IfStmt(nil, Binary(Call(f.Qual(PkgJSON, "Unmarshal"), ID("raw"), Addr(ID("v"))), token.NEQ, NilExpr()), Ret(Composite(pt()))),
		Ret(Call(ID("PatchValue"), ID("v"))),
	)
	fn.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("patchOf reads a patch property's raw value: empty is absent, null is null, a",
		"value that decodes into a T is that value, and one that does not is absent.")
	f.Add(fn)
}

// emitPatchItems emits
//
//	func patchItems[T any](raw json.RawMessage) Patch[[]T]
//
// which is patchOf for an array with skip-invalid-items decoding: the
// items that do not decode into a T are dropped, as skipInvalid drops them.
func emitPatchItems(f *GoFile) {
	pt := func() ast.Expr { return patchOfT(SliceOf(ID("T"))) }
	fn := Function(helperPatchItems,
		FuncType([]*ast.Field{Param("raw", f.Qual(PkgJSON, "RawMessage"))}, Param("", pt())),
		IfStmt(nil, Binary(Call(ID("len"), ID("raw")), token.EQL, IntLit(0)), Ret(Composite(pt()))),
		IfStmt(nil, Binary(Call(ID("string"), ID("raw")), token.EQL, Str(schemaTypeNull)), Ret(Call(Index(ID("PatchNull"), SliceOf(ID("T")))))),
		Define(Exprs(ID("items"), ID("err")), Call(Index(ID(helperSkipInvalid), ID("T")), ID("raw"))),
		IfStmt(nil, ErrNotNil(), Ret(Composite(pt()))),
		Ret(Call(ID("PatchValue"), ID("items"))),
	)
	fn.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("patchItems is patchOf for an array, dropping the items that do not decode",
		"into a T, as skipInvalid does.")
	f.Add(fn)
}

// emitOrZero emits
//
//	func orZero[T any](raw json.RawMessage) T
//
// which decodes raw into a T, or returns the zero T when raw is empty or does
// not decode (0019-PLAN-idioms-performance.md, D3).
func emitOrZero(f *GoFile) {
	fn := Function(helperOrZero,
		FuncType([]*ast.Field{Param("raw", f.Qual(PkgJSON, "RawMessage"))}, Param("", ID("T"))),
		VarStmt("v", ID("T")),
		IfStmt(nil, decodes(f), Ret(ID("v"))),
		VarStmt("zero", ID("T")),
		Ret(ID("zero")),
	)
	fn.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("orZero decodes raw into a T, or returns the zero T when raw is empty or does",
		"not decode.")
	f.Add(fn)
}

// emitOrDefault emits
//
//	func orDefault[T any](raw json.RawMessage, def T) T
//
// which decodes raw into a T, or returns def, the schema default as a Go
// value, when raw is empty or does not decode
// (0019-PLAN-idioms-performance.md, D3).
func emitOrDefault(f *GoFile) {
	fn := Function(helperOrDefault,
		FuncType([]*ast.Field{Param("raw", f.Qual(PkgJSON, "RawMessage")), Param("def", ID("T"))}, Param("", ID("T"))),
		VarStmt("v", ID("T")),
		IfStmt(nil, decodes(f), Ret(ID("v"))),
		Ret(ID("def")),
	)
	fn.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("orDefault decodes raw into a T, or returns def, the schema default, when raw",
		"is empty or does not decode.")
	f.Add(fn)
}

// decodes is len(raw) > 0 && json.Unmarshal(raw, &v) == nil.
func decodes(f *GoFile) ast.Expr {
	return Binary(Binary(Call(ID("len"), ID("raw")), token.GTR, IntLit(0)), token.LAND,
		Binary(Call(f.Qual(PkgJSON, "Unmarshal"), ID("raw"), Addr(ID("v"))), token.EQL, NilExpr()))
}

// emitSkipInvalid emits
//
//	func skipInvalid[T any](raw json.RawMessage) ([]T, error)
//
// which decodes raw as a JSON array, dropping the items that are null or do
// not decode into a T. An empty raw value or null is no items. A null item is
// dropped by its raw value, since encoding/json decodes null into a T as no
// change, which would keep the zero value; the model refuses skip-invalid
// items that admit null
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G14).
func emitSkipInvalid(f *GoFile) {
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }
	fn := Function(helperSkipInvalid,
		FuncType([]*ast.Field{Param("raw", f.Qual(PkgJSON, "RawMessage"))}, Param("", SliceOf(ID("T"))), Param("", ID("error"))),
		IfStmt(nil, Binary(Call(ID("len"), ID("raw")), token.EQL, IntLit(0)), Ret(NilExpr(), NilExpr())),
		VarStmt("items", SliceOf(f.Qual(PkgJSON, "RawMessage"))),
		IfStmt(Define(Exprs(ID("err")), unmarshal(ID("raw"), Addr(ID("items")))), ErrNotNil(), Ret(NilExpr(), ID("err"))),
		IfStmt(nil, Binary(ID("items"), token.EQL, NilExpr()), Ret(NilExpr(), NilExpr())),
		Define(Exprs(ID("out")), Call(ID("make"), SliceOf(ID("T")), IntLit(0), Call(ID("len"), ID("items")))),
		RangeStmt(ID("_"), ID("it"), ID("items"),
			IfStmt(nil, Binary(Call(ID("string"), ID("it")), token.EQL, Str(schemaTypeNull)), ContinueStmt()),
			VarStmt("v", ID("T")),
			IfStmt(nil, Binary(unmarshal(ID("it"), Addr(ID("v"))), token.EQL, NilExpr()),
				Assign(Exprs(ID("out")), Call(ID("append"), ID("out"), ID("v"))))),
		Ret(ID("out"), NilExpr()),
	)
	fn.Type.TypeParams = TypeParamT()
	f.Line()
	f.Comment("skipInvalid decodes raw as a JSON array, dropping the items that are null or",
		"do not decode into a T. An empty raw value or null is no items.")
	f.Add(fn)
}

// emitObjectKeys emits
//
//	func objectKeys(b []byte, typ string) (map[string]json.RawMessage, error)
//
// which decodes b as a JSON object, failing with typ named. JSON null is an
// object without keys.
func emitObjectKeys(f *GoFile) {
	raw := func() ast.Expr { return RawMap(f.Qual(PkgJSON, "RawMessage")) }
	f.Line()
	f.Comment("objectKeys decodes b as a JSON object, failing with typ named. JSON null is",
		"an object without keys.")
	f.Add(Function(helperObjectKeys,
		FuncType([]*ast.Field{
			Param("b", byteSlice()),
			Param("typ", ID("string")),
		}, Param("", raw()), Param("", ID("error"))),
		VarStmt("m", raw()),
		IfStmt(Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("m")))), ErrNotNil(),
			Ret(NilExpr(), Call(f.Qual(PkgFmt, "Errorf"), Str("%s: %w"), ID("typ"), ID("err")))),
		Ret(ID("m"), NilExpr()),
	))
}

// emitRequireKeys emits
//
//	func requireKeys(b []byte, m map[string]json.RawMessage, typ string, required ...string) error
//
// which folds the required keys of m, the keys of the JSON object b, as
// foldKeys does, and fails, naming typ and the key, when one is absent
// (0019-PLAN-idioms-performance.md, D2).
func emitRequireKeys(f *GoFile) {
	f.Line()
	f.Comment("requireKeys folds the required keys of m, the keys of the JSON object b, as",
		"foldKeys does, and fails, naming typ and the key, when one is absent.")
	f.Add(Function(helperRequireKeys,
		FuncType([]*ast.Field{
			Param("b", byteSlice()),
			Param("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
			Param("typ", ID("string")),
			Param("required", &ast.Ellipsis{Elt: ID("string")}),
		}, Param("", ID("error"))),
		ExprStmt(&ast.CallExpr{Fun: ID(helperFoldKeys), Args: Exprs(ID("b"), ID("m"), ID("required")), Ellipsis: 1}),
		RangeStmt(ID("_"), ID("k"), ID("required"),
			IfStmt(Define(Exprs(ID("_"), ID("ok")), Index(ID("m"), ID("k"))), Not(ID("ok")),
				Ret(Call(f.Qual(PkgFmt, "Errorf"), Str("%s: missing required property %q"), ID("typ"), ID("k"))))),
		Ret(NilExpr()),
	))
}

// emitUnknownKind emits
//
//	func unknownKind(b json.RawMessage, key string) string
//
// which reads key of the JSON object b as a union's UnmarshalJSON reads it,
// folding keys, the last match winning, and returns "unknown" when that is
// not a non-empty string. Hand-written helpers.go calls it too
// (0049-PLAN-surface-fixes.md, phase 4, deviation 4). It reads through
// unknownString, which an id needs without the fallback
// (0050-PLAN-auth-method-ids-and-the-prompt-result-for-issue-14.md, phase 1).
func emitUnknownKind(f *GoFile) {
	fn := Function(HelperUnknownKind,
		FuncType([]*ast.Field{Param("b", f.Qual(PkgJSON, "RawMessage")), Param("key", ID("string"))}, Param("", ID("string"))),
		IfStmt(Define(Exprs(ID("kind"), ID("ok")), Call(ID(HelperUnknownString), ID("b"), ID("key"))),
			Binary(ID("ok"), token.LAND, Binary(ID("kind"), token.NEQ, Str(""))), Ret(ID("kind"))),
		Ret(Str("unknown")),
	)
	f.Line()
	f.Comment("unknownKind reads key of the JSON object b as a union's UnmarshalJSON reads",
		"it, folding keys, the last match winning, and returns \"unknown\" when that is",
		"not a non-empty string.")
	f.Add(fn)
}

// emitUnknownString emits
//
//	func unknownString(b json.RawMessage, key string) (string, bool)
//
// which reads key of the JSON object b as unknownKind does, and reports
// whether its value is a JSON string, the empty string included. An id is
// read so: one that is absent, or not a string, names nothing
// (0050-MADR-auth-method-ids-and-the-prompt-result-for-issue-14.md, D1).
func emitUnknownString(f *GoFile) {
	unmarshal := func(src ast.Expr, dst string) ast.Stmt {
		return Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), src, Addr(ID(dst))))
	}
	fn := Function(HelperUnknownString,
		FuncType([]*ast.Field{Param("b", f.Qual(PkgJSON, "RawMessage")), Param("key", ID("string"))},
			Param("", ID("string")), Param("", ID("bool"))),
		VarStmt("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
		IfStmt(unmarshal(ID("b"), "m"), ErrNotNil(), Ret(Str(""), BoolLit(false))),
		ExprStmt(Call(ID(helperFoldKeys), ID("b"), ID("m"), ID("key"))),
		Define(Exprs(ID("v"), ID("ok")), Index(ID("m"), ID("key"))),
		IfStmt(nil, Binary(Not(ID("ok")), token.LOR, Binary(Call(ID("string"), ID("v")), token.EQL, Str("null"))),
			Ret(Str(""), BoolLit(false))),
		VarStmt("s", ID("string")),
		IfStmt(unmarshal(ID("v"), "s"), ErrNotNil(), Ret(Str(""), BoolLit(false))),
		Ret(ID("s"), BoolLit(true)),
	)
	f.Line()
	f.Comment("unknownString reads key of the JSON object b as unknownKind does, and",
		"reports whether its value is a JSON string, the empty string included.")
	f.Add(fn)
}

// emitFoldKeys emits
//
//	func foldKeys(b []byte, m map[string]json.RawMessage, names ...string)
//	func lastKey(b []byte, name string) string
//
// foldKeys makes m, the keys of the JSON object b, hold for each of names the
// value encoding/json gives a struct field of that name: the value of the last
// key of b that matches it under Unicode case folding. It removes the other
// matching keys and keeps every key no name matches
// (0011-MADR-harden-code-generator-engine.md, "Found in step 8 and decided").
// lastKey finds that key when several match.
func emitFoldKeys(f *GoFile) {
	raw := func() ast.Expr { return RawMap(f.Qual(PkgJSON, "RawMessage")) }
	fold := func(k string) ast.Expr { return Call(f.Qual(pkgStrings, "EqualFold"), ID(k), ID("name")) }
	f.Line()
	f.Comment("foldKeys makes m, the keys of the JSON object b, hold for each of names the",
		"value encoding/json gives a struct field of that name: the value of the last key",
		"of b that matches it under Unicode case folding. It removes the other matching",
		"keys and keeps every key no name matches.")
	f.Add(Function(helperFoldKeys,
		FuncType([]*ast.Field{
			Param("b", byteSlice()),
			Param("m", raw()),
			Param("names", &ast.Ellipsis{Elt: ID("string")}),
		}),
		RangeStmt(ID("_"), ID("name"), ID("names"),
			VarStmt("keys", SliceOf(ID("string"))),
			RangeStmt(ID("k"), nil, ID("m"),
				IfStmt(nil, fold("k"), Assign(Exprs(ID("keys")), Call(ID("append"), ID("keys"), ID("k"))))),
			IfStmt(nil, Binary(
				Binary(Call(ID("len"), ID("keys")), token.EQL, IntLit(0)),
				token.LOR,
				Binary(Binary(Call(ID("len"), ID("keys")), token.EQL, IntLit(1)), token.LAND,
					Binary(Index(ID("keys"), IntLit(0)), token.EQL, ID("name")))),
				ContinueStmt()),
			Define(Exprs(ID("last")), Index(ID("keys"), IntLit(0))),
			IfStmt(nil, Binary(Call(ID("len"), ID("keys")), token.GTR, IntLit(1)),
				Assign(Exprs(ID("last")), Call(ID(helperLastKey), ID("b"), ID("name")))),
			Define(Exprs(ID("v")), Index(ID("m"), ID("last"))),
			RangeStmt(ID("_"), ID("k"), ID("keys"), ExprStmt(Call(ID("delete"), ID("m"), ID("k")))),
			Assign(Exprs(Index(ID("m"), ID("name"))), ID("v")),
		),
	))
	f.Line()
	f.Comment("lastKey returns the last key of the JSON object b that matches name under",
		"Unicode case folding. b has decoded as an object already.")
	f.Add(Function(helperLastKey,
		FuncType([]*ast.Field{Param("b", byteSlice()), Param("name", ID("string"))}, Param("", ID("string"))),
		Define(Exprs(ID("d")), Call(f.Qual(PkgJSON, "NewDecoder"), Call(f.Qual(pkgBytes, "NewReader"), ID("b")))),
		VarStmt("last", ID("string")),
		IfStmt(Define(Exprs(ID("_"), ID("err")), Call(Dot("d", "Token"))), ErrNotNil(), Ret(ID("last"))),
		forCond(Call(Dot("d", "More")),
			Define(Exprs(ID("t"), ID("err")), Call(Dot("d", "Token"))),
			IfStmt(nil, ErrNotNil(), Ret(ID("last"))),
			IfStmt(Define(Exprs(ID("k"), ID("ok")), TypeAssert(ID("t"), ID("string"))), Binary(ID("ok"), token.LAND, fold("k")),
				Assign(Exprs(ID("last")), ID("k"))),
			VarStmt("v", f.Qual(PkgJSON, "RawMessage")),
			IfStmt(Define(Exprs(ID("err")), Call(Dot("d", "Decode"), Addr(ID("v")))), ErrNotNil(), Ret(ID("last"))),
		),
		Ret(ID("last")),
	))
}

// foldNames returns names, the keys a decoder of owner reads, each once in the
// order given. Two names that differ only in case would be read as one, so it
// records a failure instead.
func foldNames(f *GoFile, owner string, names []string) []string {
	var out []string
	for _, n := range names {
		if slices.Contains(out, n) {
			continue
		}
		for _, o := range out {
			if strings.EqualFold(o, n) {
				f.Fail(fmt.Errorf("%s: the keys %q and %q differ only in case, and would be read as one", owner, o, n))
			}
		}
		out = append(out, n)
	}
	return out
}

// foldCall is foldKeys(raw, m, names...), or nil when names is empty.
func foldCall(f *GoFile, raw, m string, names []string) ast.Stmt {
	if len(names) == 0 {
		return nil
	}
	f.Uses[helperFoldKeys] = true
	args := []ast.Expr{ID(raw), ID(m)}
	for _, n := range names {
		args = append(args, Str(n))
	}
	return ExprStmt(Call(ID(helperFoldKeys), args...))
}
