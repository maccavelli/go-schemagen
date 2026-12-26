package emit

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/maccavelli/go-schemagen/model"
)

// FieldSet collects struct fields or interface methods, each with the doc
// comment lines added before it.
type FieldSet struct {
	list []*ast.Field
	doc  []string
}

// Comment adds the lines of desc as doc for the next field.
func (s *FieldSet) Comment(lines ...string) { s.doc = append(s.doc, lines...) }

// Add appends fld, with the doc comment collected since the last field.
func (s *FieldSet) Add(fld *ast.Field) {
	fld.Doc = DocLines(s.doc...)
	s.doc = nil
	s.list = append(s.list, fld)
}

// FieldList returns the fields. A doc comment with no field after it is
// dropped and recorded as an error on f.
func (s *FieldSet) FieldList(f *GoFile) *ast.FieldList {
	if len(s.doc) > 0 {
		f.Fail(fmt.Errorf("doc comment %q has no field after it", s.doc[0]))
		s.doc = nil
	}
	return Fields(s.list...)
}

// StructType is the struct type of the fields.
func (s *FieldSet) StructType(f *GoFile) *ast.StructType {
	return &ast.StructType{Fields: s.FieldList(f)}
}

// InterfaceType is the interface type of the fields, as methods.
func (s *FieldSet) InterfaceType(f *GoFile) *ast.InterfaceType {
	return &ast.InterfaceType{Methods: s.FieldList(f)}
}

// StructField is name typ `json:"tag"`.
func StructField(name string, typ ast.Expr, tag string) *ast.Field {
	return &ast.Field{Names: []*ast.Ident{ID(name)}, Type: typ, Tag: structTag(tag)}
}

// TypesFile builds the types file of a plug-in with nothing to add to it:
// every type of the model, then the decode helpers they use (SM09).
func TypesFile(m *model.Model) *GoFile {
	f := NewFile()
	TypeDecls(f, m)
	DecodeHelpers(f, m)
	return f
}

// TypeDecls adds every type of the model to f, in the model's order. A
// plug-in that adds declarations to the types file calls it first, then
// adds its own, then DecodeHelpers (SM09).
func TypeDecls(f *GoFile, m *model.Model) {
	f.KeyDecoders = KeyDecoders(m)
	for _, t := range m.Types {
		SchemaDef(f, t)
	}
}

// DecodeHelpers adds the unexported decode helpers the code of f uses, each
// once, after every declaration that uses them (SM09).
func DecodeHelpers(f *GoFile, m *model.Model) {
	// An adopter's hand-written code reads a raw Unknown's key by
	// unknownKind, so it is emitted whenever a union keeps one, not only for
	// a plug-in's code that reads one
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G30).
	if slices.ContainsFunc(m.Types, func(t *model.Type) bool { return t.HasUnknown }) {
		f.Uses[HelperUnknownKind] = true
	}
	DecodeHelperFuncs(f)
}

// integerLit is the literal of a decimal integer, a negative one as a unary
// minus.
func integerLit(v string) ast.Expr {
	if digits, ok := strings.CutPrefix(v, "-"); ok {
		return &ast.UnaryExpr{Op: token.SUB, X: &ast.BasicLit{Kind: token.INT, Value: digits}}
	}
	return &ast.BasicLit{Kind: token.INT, Value: v}
}

// enumConsts declares <Const> name = "value" for each value of t.
func enumConsts(f *GoFile, t *model.Type) {
	if len(t.Enum) == 0 {
		return
	}
	var specs []*ast.ValueSpec
	for _, v := range t.Enum {
		specs = append(specs, enumSpec(f, v, ID(t.Name), Str(v.Value), strconv.Quote(v.Value), defPlace(t)))
	}
	f.Add(ConstDecl(true, specs...))
}

// closedEnumDoc is the doc paragraph of a closed enumeration's type.
var closedEnumDoc = []string{
	"Its values are the constants below: Validate, and every message the SDK sends,",
	"refuses another. One received is kept as it was, or read as absent where the",
	"schema lets a malformed value default.",
}

// emitKnown emits known, which reports whether a closed enumeration's value is
// one of its constants (0049-PLAN-surface-fixes.md, phase 3).
func emitKnown(f *GoFile, t *model.Type) {
	var values []ast.Expr
	for _, v := range t.Enum {
		values = append(values, ID(v.Const))
	}
	f.Comment("known reports whether v is one of " + t.Name + "'s values.")
	f.Add(Method(Param("v", ID(t.Name)), "known", FuncType(nil, Param("", ID("bool"))),
		SwitchOrIf(ID("v"), CaseOf(values, Ret(BoolLit(true)))),
		Ret(BoolLit(false))))
	f.Line()
}

// enumSpec is <Const> typ = value, documented as the value shown, then the
// value's schema description (0019-PLAN-examples-docs-tests-tooling.md, I12),
// then its deprecation notice, naming it a variant of owner.
func enumSpec(f *GoFile, v model.EnumValue, typ, value ast.Expr, shown, owner string) *ast.ValueSpec {
	s := ConstSpec(v.Const, typ, value)
	lines := []string{v.Const + " is the " + shown + " value."}
	if len(v.Doc) > 0 {
		lines = append(append(lines, ""), v.Doc...)
	}
	s.Doc = DocLines(f.WithNotice(lines, "the "+shown+" variant of "+owner, v.Deprecation)...)
	return s
}

// defPlace names the schema definition t was built from, by its own key, in
// the docs of the methods emitted for it; a variant or a nested struct is
// named by where it sits in it (0019-PLAN-examples-docs-tests-tooling.md,
// I12, and its deviation of 2026-10-17).
func defPlace(t *model.Type) string { return "the " + t.Origin.Key + " schema definition" }

// typeDoc is a generated type's doc comment: "<name> is <place>.", then the
// schema's description after a blank line, unless the description already
// starts with the name (0024-PLAN-documentation.md, A7).
func typeDoc(name, place string, doc []string) []string {
	if len(doc) > 0 && strings.HasPrefix(doc[0], name+" ") {
		return doc
	}
	lines := []string{name + " is " + place + "."}
	if len(doc) > 0 {
		lines = append(append(lines, ""), doc...)
	}
	return lines
}

// WithNotice returns doc with the deprecation notice of the node at place as
// its last paragraph, after a blank line, when d marks the node; doc
// otherwise. The notice is a fixed sentence naming the schema as f's text
// does, then the protocol table's note when there is one
// (0024-PLAN-api-gate-and-deprecation.md), or a plug-in's mark's own Notice
// (SM18). doc is not changed.
func (f *GoFile) WithNotice(doc []string, place string, d *model.Deprecation) []string {
	if d == nil {
		return doc
	}
	text := d.Notice
	if text == "" {
		text = "Deprecated: " + f.text.schema() + " marks " + place + " deprecated."
		if d.Note != "" {
			text += " " + d.Note
		}
	}
	out := slices.Clone(doc)
	if len(out) > 0 {
		out = append(out, "")
	}
	return append(out, WrapDoc(text)...)
}

// schemaVariantPlace names variant vi of union t: by its discriminator value,
// else by its field name.
func schemaVariantPlace(t *model.Type, vi *model.Variant) string {
	which := vi.FieldName
	if vi.DiscValue != "" {
		which = strconv.Quote(vi.DiscValue)
	}
	return "the " + which + " variant of " + defPlace(t)
}

// SchemaDef adds the declarations of type t to f: its type, and its
// constants, methods and inline types (0001-MADR, SM10).
func SchemaDef(f *GoFile, t *model.Type) {
	name := t.Name
	if t.Kind == model.KindNone {
		return
	}

	// A union emits its variant types first, so emitUnion places its
	// description; every other case starts with the type it documents.
	closed := t.Kind == model.KindEnum || t.Kind == model.KindStringConstUnion
	if t.Kind != model.KindUnion {
		doc := typeDoc(name, defPlace(t), t.Doc)
		if closed {
			// A closed enumeration's values are checked on what is sent
			// (0049-PLAN-surface-fixes.md, phase 3).
			doc = append(append(doc, ""), closedEnumDoc...)
		}
		f.Comment(f.WithNotice(doc, defPlace(t), t.Deprecation)...)
	}

	switch t.Kind {
	case model.KindEnum, model.KindStringConstUnion, model.KindOpenEnum:
		// An open enum's unknown values are still representable as strings,
		// matching the schema's extensibility.
		f.Add(TypeDecl(name, ID("string")))
		enumConsts(f, t)
		f.Line()
		if closed {
			emitKnown(f, t)
		}
	case model.KindUnion:
		Union(f, t)
	case model.KindObject:
		ObjectSchema(f, t)
	case model.KindPrimitive:
		f.Add(TypeDecl(name, TypeAST(f, *t.Underlying)))
		f.Line()
	case model.KindIntegerEnum:
		f.Add(TypeDecl(name, TypeAST(f, *t.Underlying)))
		var specs []*ast.ValueSpec
		for _, v := range t.Enum {
			specs = append(specs, enumSpec(f, v, ID(name), integerLit(v.Value), v.Value, defPlace(t)))
		}
		f.Add(ConstDecl(true, specs...))
		f.Line()
	case model.KindEmptyObject:
		// Empty object shape: emit a concrete empty struct so methods can be defined
		// and the wire encoding is consistently {} rather than null.
		f.Add(TypeDecl(name, &ast.StructType{Fields: Fields()}))
		f.Line()
		if t.Validation != nil {
			emitValidate(f, name, defPlace(t), t.Validation)
		}
	default:
		// A definition the model gives no Go type is raw JSON, kept byte for
		// byte. An alias keeps json.RawMessage's methods; a defined type would
		// encode as base64.
		f.Add(aliasDecl(name, f.Qual(PkgJSON, "RawMessage")))
		f.Line()
	}
}

// ObjectSchema adds object type t's struct, its nested structs and its
// methods to f.
func ObjectSchema(f *GoFile, t *model.Type) {
	// Nested struct types for inline object properties come first.
	for _, ns := range t.NestedStructs {
		place := fmt.Sprintf("the %q property of %s", ns.Key, defPlace(t))
		f.Comment(f.WithNotice(typeDoc(ns.Name, place, ns.Doc), place, ns.Deprecation)...)
		emitStruct(f, ns.Name, place, ns.Fields, nil, false, nil, "", nil, ns.Validation)
	}
	emitStruct(f, t.Name, defPlace(t), t.Fields, t.Members, t.KeepExtra, t.KeyOrders, "", nil, t.Validation)
}

// emitStruct emits type name struct { fields } and the methods its required
// keys, defaults, fills, flattened members, kept keys, key orders, and
// validation need; exempt is a required key decoding does not check; flat is
// set on a variant that holds the members of the union it is an allOf of.
// place names where the struct's schema sits, for its methods' docs.
func emitStruct(f *GoFile, name, place string, fields []*model.Field, members []*model.Member, keepExtra bool, orders []*model.KeyOrder,
	exempt string, flat *model.Flat, val *model.Validation) {
	var st FieldSet
	for _, fld := range fields {
		st.Comment(f.WithNotice(fld.Doc, fmt.Sprintf("the %q property of %s", fld.Key, place), fld.Deprecation)...)
		st.Add(StructField(fld.Name, TypeAST(f, fld.Type), fld.Tag))
	}
	for _, mb := range members {
		doc := slices.Clone(mb.Doc)
		if len(doc) > 0 {
			doc = append(doc, "")
		}
		doc = append(doc, "Its keys share this struct's JSON object; exactly one member is set.")
		st.Comment(f.WithNotice(doc, "the "+mb.Field+" member of "+place, mb.Deprecation)...)
		st.Add(StructField(mb.Field, Star(f.TypeName(mb.Type)), "-"))
	}
	switch {
	case keepExtra && flat != nil:
		st.Comment("Extra holds, as received, the keys of the payload that its fields other than those a",
			"member of "+flat.Base+" adds do not declare, when "+flat.Disc+" holds a value no member names, as",
			flat.Base+"'s catch-all keeps them; the added fields' own keys are among them then.",
			"UnmarshalJSON leaves it nil otherwise. MarshalJSON writes them back.")
		st.Add(StructField(extraField, RawMap(f.Qual(PkgJSON, "RawMessage")), "-"))
	case keepExtra:
		st.Comment("Extra holds the keys of the payload this struct does not declare, as received.",
			"MarshalJSON writes them back.")
		st.Add(StructField(extraField, RawMap(f.Qual(PkgJSON, "RawMessage")), "-"))
	}
	for _, o := range orders {
		st.Comment(o.Field+" is the order of the keys of "+o.Map+": UnmarshalJSON fills it in the order",
			"they appear, and MarshalJSON writes the keys it names first, in its order, then",
			"the others, sorted; a name with no entry is skipped. Nil keeps the sorted order.")
		st.Add(StructField(o.Field, SliceOf(ID("string")), "-"))
	}
	f.Add(TypeDecl(name, st.StructType(f)))
	f.Line()
	emitObjectCodec(f, name, place, fields, members, keepExtra, orders, exempt, flat)
	if val != nil {
		emitValidate(f, name, place, val)
	}
}

// TypeAST renders a model type as a Go type expression, adding to f the import
// a qualified type needs. Each call builds new nodes, so no node is shared
// between two places in a file.
func TypeAST(f *GoFile, r model.TypeRef) ast.Expr {
	switch r.Kind {
	case model.RefPointer:
		return Star(TypeAST(f, *r.Elem))
	case model.RefSlice:
		return SliceOf(TypeAST(f, *r.Elem))
	case model.RefMap:
		return RawMap(TypeAST(f, *r.Elem))
	case model.RefRaw:
		return f.Qual(PkgJSON, "RawMessage")
	case model.RefPatch:
		return Index(ID(typePatch), TypeAST(f, *r.Elem))
	default:
		return f.TypeName(r.Name)
	}
}

// KeyDecoders returns the structs of m whose decoder starts with objectKeys
// and keeps no Extra, by the rule emitObjectCodec emits them by.
func KeyDecoders(m *model.Model) map[string]bool {
	out := map[string]bool{}
	add := func(name string, fields []*model.Field, members []*model.Member, keepExtra bool, orders []*model.KeyOrder, exempt string) {
		if !keepExtra && decodesKeys(fields, members, keepExtra, orders, exempt) {
			out[name] = true
		}
	}
	for _, t := range m.Types {
		if t.Kind == model.KindObject {
			for _, ns := range t.NestedStructs {
				add(ns.Name, ns.Fields, nil, false, nil, "")
			}
			add(t.Name, t.Fields, t.Members, t.KeepExtra, t.KeyOrders, "")
		}
		for _, vi := range t.Variants {
			if in := vi.Inline; in != nil && in.Kind == model.InlineStruct {
				if in.Flat != nil && !in.KeepExtra {
					out[vi.TypeName] = true
					continue
				}
				add(vi.TypeName, in.Fields, in.Members, in.KeepExtra, nil, in.Exempt)
			}
		}
	}
	return out
}

// decodesKeys reports whether a struct of these fields gets an UnmarshalJSON
// that starts with objectKeys: one with required keys, defaults, lenient or
// optional raw fields, flattened members, kept keys, or a key order.
func decodesKeys(fields []*model.Field, members []*model.Member, keepExtra bool, orders []*model.KeyOrder, exempt string) bool {
	for _, fld := range fields {
		if fld.Default != nil || fld.Facts.DefaultOnError || fld.Facts.SkipInvalidItems || fld.Patch || fld.NullIsAbsent ||
			(fld.Required && fld.Key != exempt) {
			return true
		}
	}
	return keepExtra || len(members) > 0 || len(orders) > 0
}

// emitObjectCodec synthesizes MarshalJSON for structs with fields whose
// schema defaults it injects or that are required slices or maps, an Extra
// (a catch-all's, or an object's whose additionalProperties is true), or
// flattened members, and UnmarshalJSON for structs with required keys,
// defaults, lenient fields, optional raw fields, flattened members, or an
// Extra.
func emitObjectCodec(f *GoFile, name, place string, fields []*model.Field, members []*model.Member, keepExtra bool, orders []*model.KeyOrder,
	exempt string, flat *model.Flat) {
	var defaults, fills, lenient, absent []*model.Field
	var required []string
	for _, fld := range fields {
		if fld.Default != nil {
			defaults = append(defaults, fld)
		}
		// A patch field without default-on-error decoding decodes
		// strictly, through Patch's UnmarshalJSON (upstream 0059-PLAN,
		// deviation 1).
		if fld.Facts.DefaultOnError || fld.Facts.SkipInvalidItems {
			lenient = append(lenient, fld)
		}
		if fld.Fill {
			fills = append(fills, fld)
		}
		if fld.NullIsAbsent {
			absent = append(absent, fld)
		}
		if fld.Required && fld.Key != exempt {
			required = append(required, fld.Key)
		}
	}
	slices.Sort(required)
	// A MarshalJSON that would only copy into an alias and encode it is not
	// emitted (0019-PLAN-api-decisions.md, I8).
	if slices.ContainsFunc(defaults, injectsDefault) || len(fills) > 0 || keepExtra || len(members) > 0 || len(orders) > 0 {
		emitObjectMarshal(f, name, place, defaults, fills, members, keepExtra, orders)
	}
	// A default that is its type's zero value needs nothing on decode
	// (0019-PLAN-idioms-performance.md, D3); UnmarshalJSON is still emitted
	// for it, so the errors of a payload that is not an object stay as they
	// were.
	injected := slices.DeleteFunc(slices.Clone(defaults), func(fld *model.Field) bool { return fld.Default.Value.Kind == model.ValueZero })
	if decodesKeys(fields, members, keepExtra, orders, exempt) || flat != nil {
		emitObjectUnmarshal(f, name, place, fields, injected, lenient, absent, members, required, keepExtra, orders, flat)
	}
}

// marshalDoc and unmarshalDoc are the docs of a codec whose receiver is recv,
// for a type whose schema sits at place.
func marshalDoc(recv, place string) string {
	return "MarshalJSON encodes " + recv + " as " + place + "'s JSON."
}

func unmarshalDoc(recv, place string) string {
	return "UnmarshalJSON decodes " + place + "'s JSON into " + recv + "."
}

// injectsDefault reports whether MarshalJSON writes fld's default into a nil
// value: a nilable array or object default. A typed object default, not
// nilable, is not injected on encode.
func injectsDefault(fld *model.Field) bool {
	dp := fld.Default
	return (dp.Kind == model.DefaultArray || dp.Kind == model.DefaultObject) && dp.Nilable
}

// emitObjectMarshal emits MarshalJSON: it fills nil slices and maps with
// their defaults, and nil required ones with empty values, before encoding,
// writes back an Extra, writes the set member's keys, and writes a map in the
// order its key order names (the model refuses an order beside an Extra or
// members).
func emitObjectMarshal(f *GoFile, name, place string, defaults, fills []*model.Field, members []*model.Member, keepExtra bool,
	orders []*model.KeyOrder) {
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }
	marshal := func(x ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Marshal"), x) }

	// MarshalJSON: coerce nil slices and maps to their defaults, and nil
	// required ones to empty, before encoding.
	body := []ast.Stmt{
		typeStmt("Alias", ID(name)),
		Define(Exprs(ID("a")), Call(ID("Alias"), ID("v"))),
	}
	for _, fld := range defaults {
		if injectsDefault(fld) {
			body = append(body, IfStmt(nil, Binary(Dot("a", fld.Name), token.EQL, NilExpr()),
				Assign(Exprs(Dot("a", fld.Name)), valueExpr(f, fld.Default.Value, false)),
			))
		}
	}
	for _, fld := range fills {
		body = append(body, IfStmt(nil, Binary(Dot("a", fld.Name), token.EQL, NilExpr()),
			Assign(Exprs(Dot("a", fld.Name)), Composite(TypeAST(f, fld.Type))),
		))
	}
	if keepExtra {
		// Add each Extra key the declared fields did not write.
		body = append(body,
			Define(Exprs(ID("b"), ID("err")), marshal(ID("a"))),
			IfStmt(nil, Binary(ErrNotNil(), token.LOR, Binary(Call(ID("len"), Dot("v", extraField)), token.EQL, IntLit(0))), Ret(ID("b"), ID("err"))),
			VarStmt("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
			IfStmt(Define(Exprs(ID("err")), unmarshal(ID("b"), Addr(ID("m")))), ErrNotNil(), Ret(NilExpr(), ID("err"))),
			RangeStmt(ID("k"), ID("x"), Dot("v", extraField),
				IfStmt(Define(Exprs(ID("_"), ID("ok")), Index(ID("m"), ID("k"))), Not(ID("ok")),
					Assign(Exprs(Index(ID("m"), ID("k"))), ID("x")))),
			Ret(marshal(ID("m"))),
		)
	} else if len(members) > 0 {
		// Write the set member's keys into the struct's object.
		f.Uses[helperMergeObject] = true
		var cases []ast.Stmt
		for _, mb := range members {
			cases = append(cases, CaseOf(Exprs(Binary(Dot("v", mb.Field), token.NEQ, NilExpr())),
				Ret(Call(ID(helperMergeObject), ID("b"), Dot("v", mb.Field)))))
		}
		body = append(body,
			Define(Exprs(ID("b"), ID("err")), marshal(ID("a"))),
			IfStmt(nil, ErrNotNil(), Ret(NilExpr(), ID("err"))),
			SwitchStmt(nil, cases...),
			Ret(NilExpr(), Call(f.Qual(pkgErrors, "New"), Str(name+": no member set"))),
		)
	} else if len(orders) > 0 {
		body = append(body, orderedMarshal(f, orders)...)
	} else {
		body = append(body, Ret(marshal(ID("a"))))
	}
	f.Comment(marshalDoc("v", place))
	f.Add(Method(Param("v", ID(name)), "MarshalJSON",
		FuncType(nil, Param("", byteSlice()), Param("", ID("error"))), body...))
	f.Line()
}

// emitObjectUnmarshal emits UnmarshalJSON, which decodes b's keys with
// objectKeys and hands them to decodeKeys. decodeKeys requires the required
// keys, decodes the fields, decodes each lenient field from its own raw
// value, empties each optional raw field that holds null, applies defaults
// when a field is missing, or null when the schema does not allow null, and
// keeps a catch-all's undeclared keys. A union that holds the keys already
// calls decodeKeys itself (0019-PLAN-idioms-performance.md, D2).
func emitObjectUnmarshal(f *GoFile, name, place string, fields, defaults, lenient, absent []*model.Field, members []*model.Member, required []string,
	keepExtra bool, orders []*model.KeyOrder, flat *model.Flat) {
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }
	f.Uses[helperObjectKeys] = true
	m := "m"
	if len(required) == 0 && len(defaults) == 0 && !keepExtra && len(members) == 0 && len(orders) == 0 && flat == nil {
		m = "_"
	}
	// The keys read beyond the required ones, which requireKeys folds.
	var more []string
	for _, fld := range defaults {
		more = append(more, fld.Key)
	}
	for _, mb := range members {
		more = append(more, mb.Required...)
	}
	for _, o := range orders {
		more = append(more, o.Key)
	}
	// A gated field's key is not folded: under a value no member names, it
	// is kept in Extra as received
	// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md, D6).
	gated := gatedFields(flat)
	if keepExtra {
		for _, fld := range fields {
			if !gated[fld.Name] {
				more = append(more, fld.Key)
			}
		}
	}
	if flat != nil {
		more = append(more, flat.Disc)
	}
	reads := foldNames(f, name, append(slices.Clone(required), more...))
	var body []ast.Stmt
	if len(required) > 0 {
		f.Uses[helperRequireKeys] = true
		args := []ast.Expr{ID("b"), ID("m"), Str(name)}
		for _, k := range required {
			args = append(args, Str(k))
		}
		body = append(body, IfStmt(Define(Exprs(ID("err")), Call(ID(helperRequireKeys), args...)), ErrNotNil(), Ret(ID("err"))))
	}
	if fold := foldCall(f, "b", "m", slices.DeleteFunc(reads, func(k string) bool { return slices.Contains(required, k) })); fold != nil {
		body = append(body, fold)
	}
	body = append(body, typeStmt("Alias", ID(name)))
	wrap := func() ast.Stmt { return Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(name+": %w"), ID("err"))) }
	if len(lenient) == 0 {
		body = append(body,
			VarStmt("a", ID("Alias")),
			IfStmt(Define(Exprs(ID("err")), unmarshal(ID("b"), Addr(ID("a")))), ErrNotNil(), wrap()),
		)
	} else {
		body = append(body, lenientDecode(f, name, lenient, wrap)...)
	}
	for _, fld := range absent {
		f.Uses[helperAbsentIfNull] = true
		body = append(body, Assign(Exprs(Dot("a", fld.Name)), Call(ID(helperAbsentIfNull), Dot("a", fld.Name))))
	}
	if len(members) > 0 {
		body = append(body, memberDecode(f, name, members))
	}
	for _, fld := range defaults {
		// Only a property that rejects null reads the raw value.
		raw := "_"
		var cond ast.Expr = Not(ID("_ok"))
		if !fld.Default.AllowNull {
			raw = "_rm"
			cond = Binary(Not(ID("_ok")), token.LOR, Paren(Binary(Call(ID("string"), ID("_rm")), token.EQL, Str(schemaTypeNull))))
		}
		body = append(body, Block(
			Define(Exprs(ID(raw), ID("_ok")), Index(ID("m"), Str(fld.Key))),
			IfStmt(nil, cond, Assign(Exprs(Dot("a", fld.Name)), valueExpr(f, fld.Default.Value, false))),
		))
	}
	var keep []ast.Stmt
	if keepExtra {
		// Keep the keys no field declares.
		var declared []ast.Expr
		for _, fld := range fields {
			if !gated[fld.Name] {
				declared = append(declared, Str(fld.Key))
			}
		}
		keep = []ast.Stmt{
			RangeStmt(ID("_"), ID("k"), Composite(SliceOf(ID("string")), declared...), ExprStmt(Call(ID("delete"), ID("m"), ID("k")))),
			IfStmt(nil, Binary(Call(ID("len"), ID("m")), token.GTR, IntLit(0)), Assign(Exprs(Dot("a", extraField)), ID("m"))),
		}
	}
	if flat != nil {
		body = append(body, flatDecode(f, fields, flat, keep)...)
	} else {
		body = append(body, keep...)
	}
	for _, o := range orders {
		// The order the keys of the map's object appear in.
		f.Uses[helperKeyOrder] = true
		body = append(body, Assign(Exprs(Dot("a", o.Field)), Call(ID(helperKeyOrder), Index(ID("m"), Str(o.Key)))))
	}
	body = append(body,
		Assign(Exprs(Star(ID("v"))), Call(ID(name), ID("a"))),
		Ret(NilExpr()),
	)
	f.Comment(unmarshalDoc("v", place))
	f.Add(Method(Param("v", Star(ID(name))), "UnmarshalJSON",
		FuncType([]*ast.Field{Param("b", byteSlice())}, Param("", ID("error"))),
		Define(Exprs(ID("m"), ID("err")), Call(ID(helperObjectKeys), ID("b"), Str(name))),
		IfStmt(nil, ErrNotNil(), Ret(ID("err"))),
		Ret(Call(Dot("v", "decodeKeys"), ID("b"), ID("m"))),
	))
	f.Line()
	f.Comment("decodeKeys decodes b, a JSON object whose keys m holds, into v, as UnmarshalJSON",
		"does. It may fold the keys of m.")
	f.Add(Method(Param("v", Star(ID(name))), "decodeKeys",
		FuncType([]*ast.Field{Param("b", byteSlice()), Param(m, RawMap(f.Qual(PkgJSON, "RawMessage")))}, Param("", ID("error"))), body...))
	f.Line()
}

// orderedMarshal ends a MarshalJSON whose struct keeps key orders: with no
// order set it encodes the alias a as before; otherwise it writes each map
// whose key the encoding holds in its order, through orderedObject
// (0022-MADR-keep-elicitation-property-order-before-v1-15-0.md).
func orderedMarshal(f *GoFile, orders []*model.KeyOrder) []ast.Stmt {
	f.Uses[helperOrderedObject] = true
	marshal := func(x ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Marshal"), x) }
	var unset ast.Expr
	for _, o := range orders {
		c := Binary(Call(ID("len"), Dot("v", o.Field)), token.EQL, IntLit(0))
		if unset == nil {
			unset = c
		} else {
			unset = Binary(unset, token.LAND, c)
		}
	}
	body := []ast.Stmt{
		IfStmt(nil, unset, Ret(marshal(ID("a")))),
		Define(Exprs(ID("b"), ID("err")), marshal(ID("a"))),
		IfStmt(nil, ErrNotNil(), Ret(NilExpr(), ID("err"))),
		VarStmt("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
		IfStmt(Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("m")))), ErrNotNil(), Ret(NilExpr(), ID("err"))),
	}
	for _, o := range orders {
		body = append(body, IfStmt(Define(Exprs(ID("_"), ID("ok")), Index(ID("m"), Str(o.Key))), ID("ok"),
			Define(Exprs(ID("x"), ID("err")), Call(ID(helperOrderedObject), Dot("a", o.Map), Dot("v", o.Field))),
			IfStmt(nil, ErrNotNil(), Ret(NilExpr(), ID("err"))),
			Assign(Exprs(Index(ID("m"), Str(o.Key))), ID("x")),
		))
	}
	return append(body, Ret(marshal(ID("m"))))
}

// memberDecode decodes b into the first member, in schema order, whose
// required keys m holds, and refuses a payload no member fits.
func memberDecode(f *GoFile, name string, members []*model.Member) ast.Stmt {
	var cases []ast.Stmt
	for _, mb := range members {
		var cond ast.Expr = BoolLit(true)
		for i, k := range mb.Required {
			has := Binary(Index(ID("m"), Str(k)), token.NEQ, NilExpr())
			if i == 0 {
				cond = has
			} else {
				cond = Binary(cond, token.LAND, has)
			}
		}
		cases = append(cases, CaseOf(Exprs(cond),
			VarStmt("x", f.TypeName(mb.Type)),
			IfStmt(Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("x")))), ErrNotNil(),
				Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(name+": "+mb.Field+": %w"), ID("err")))),
			Assign(Exprs(Dot("a", mb.Field)), Addr(ID("x"))),
		))
	}
	cases = append(cases, CaseOf(nil, Ret(Call(f.Qual(pkgErrors, "New"), Str(name+": the payload fits no member")))))
	return SwitchStmt(nil, cases...)
}

// lenientDecode decodes b into an anonymous struct that embeds Alias and
// shadows each lenient field with its raw value, so a malformed value cannot
// fail the struct, then decodes each lenient field from its raw value:
// default-on-error decoding falls back to the schema default or the zero
// value, skip-invalid-items decoding drops the items that fail. It leaves
// the decoded fields in a.
func lenientDecode(f *GoFile, name string, lenient []*model.Field, wrap func() ast.Stmt) []ast.Stmt {
	shadow := []*ast.Field{{Type: ID("Alias")}}
	for _, fld := range lenient {
		shadow = append(shadow, StructField(fld.Name, f.Qual(PkgJSON, "RawMessage"), fld.Key))
	}
	body := []ast.Stmt{
		VarStmt("s", &ast.StructType{Fields: Fields(shadow...)}),
		IfStmt(Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("s")))), ErrNotNil(), wrap()),
		Define(Exprs(ID("a")), Dot("s", "Alias")),
	}
	for _, fld := range lenient {
		// def is the default's Go value, nil for none or a zero one.
		var def ast.Expr
		if fld.Default != nil && fld.Default.Value.Kind != model.ValueZero {
			def = valueExpr(f, fld.Default.Value, false)
		}
		raw := Dot("s", fld.Name)
		field := Dot("a", fld.Name)
		if fld.Patch {
			// Absent, null, or a value (0021-MADR-resolve-issues-4-and-5-before-v1-14-0.md).
			if elem := *fld.Type.Elem; fld.Facts.SkipInvalidItems && elem.Kind == model.RefSlice {
				f.Uses[helperPatchItems] = true
				body = append(body, Assign(Exprs(field), Call(Index(ID(helperPatchItems), TypeAST(f, *elem.Elem)), raw)))
			} else {
				f.Uses[helperPatchOf] = true
				body = append(body, Assign(Exprs(field), Call(Index(ID(helperPatchOf), TypeAST(f, elem)), raw)))
			}
			continue
		}
		if !fld.Facts.SkipInvalidItems {
			if def == nil {
				f.Uses[helperOrZero] = true
				body = append(body, Assign(Exprs(field), Call(Index(ID(helperOrZero), TypeAST(f, fld.Type)), raw)))
			} else {
				f.Uses[helperOrDefault] = true
				body = append(body, Assign(Exprs(field), Call(Index(ID(helperOrDefault), TypeAST(f, fld.Type)), raw, def)))
			}
			body = append(body, unknownAbsent(f, fld, field, def)...)
			continue
		}
		f.Uses[helperSkipInvalid] = true
		items := Call(Index(ID(helperSkipInvalid), TypeAST(f, *fld.Type.Elem)), raw)
		if !fld.Facts.DefaultOnError {
			body = append(body, Block(
				Define(Exprs(ID("items"), ID("err")), items),
				IfStmt(nil, ErrNotNil(), Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(name+": %q: %w"), Str(fld.Key), ID("err")))),
				Assign(Exprs(field), ID("items")),
			))
			continue
		}
		var fallback []ast.Stmt
		if def != nil {
			fallback = []ast.Stmt{Assign(Exprs(field), def)}
		}
		then := []ast.Stmt{Assign(Exprs(field), ID("items"))}
		if fallback == nil {
			body = append(body, IfStmt(Define(Exprs(ID("items"), ID("err")), items), Binary(ID("err"), token.EQL, NilExpr()), then...))
		} else {
			body = append(body, IfElse(Define(Exprs(ID("items"), ID("err")), items), Binary(ID("err"), token.EQL, NilExpr()), then, fallback))
		}
		body = append(body, unknownAbsent(f, fld, field, def)...)
	}
	return body
}

// unknownAbsent reads a lenient closed enumeration's unknown value as one that
// failed to decode, as the schema's annotation has it: a field takes its
// default, def, or without one its zero value, nil for a pointer or a slice;
// with skip-invalid-items a slice drops the item instead
// (0012-MADR-schema-fidelity-framework.md, treatments 5 and 6;
// 0049-PLAN-surface-fixes.md, phase 3; the default for a pointer and a slice,
// 0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G24). Nothing for any
// other field.
func unknownAbsent(f *GoFile, fld *model.Field, field, def ast.Expr) []ast.Stmt {
	if !fld.Closed {
		return nil
	}
	switch r := fld.Type; r.Kind {
	case model.RefPointer:
		return []ast.Stmt{IfStmt(nil, Binary(Binary(field, token.NEQ, NilExpr()), token.LAND,
			Not(knownExpr(f, r.Elem.Name, fld.ClosedValues, field))), Assign(Exprs(field), orNil(def)))}
	case model.RefSlice:
		unknown := &ast.FuncLit{Type: FuncType([]*ast.Field{Param("x", f.TypeName(r.Elem.Name))}, Param("", ID("bool"))),
			Body: Block(Ret(Not(knownExpr(f, r.Elem.Name, fld.ClosedValues, ID("x")))))}
		if !fld.Facts.SkipInvalidItems {
			// Without skip-invalid-items an item that fails fails the array,
			// which then takes its default, or its zero value.
			return []ast.Stmt{IfStmt(nil, Call(f.Qual("slices", "ContainsFunc"), field, unknown), Assign(Exprs(field), orNil(def)))}
		}
		return []ast.Stmt{Assign(Exprs(field), Call(f.Qual("slices", "DeleteFunc"), field, unknown))}
	default:
		if def == nil {
			def = Str("")
		}
		return []ast.Stmt{IfStmt(nil, Not(knownExpr(f, r.Name, fld.ClosedValues, field)), Assign(Exprs(field), def))}
	}
}

// orNil is def, or nil when there is none.
func orNil(def ast.Expr) ast.Expr {
	if def == nil {
		return NilExpr()
	}
	return def
}

// InlineVariant emits the type the model gives variant vi of union t when
// vi has no $ref, if any; its doc names the place and, after its first
// paragraph, the discriminator field discDoc describes.
func InlineVariant(f *GoFile, t *model.Type, vi *model.Variant, dep *model.Deprecation) {
	in := vi.Inline
	if in == nil {
		return
	}
	tname, place := vi.TypeName, schemaVariantPlace(t, vi)
	f.Comment(f.WithNotice(afterFirstParagraph(typeDoc(tname, place, in.Doc), discDoc(t, vi)), place, dep)...)
	switch in.Kind {
	case model.InlineStruct:
		emitStruct(f, tname, place, in.Fields, in.Members, in.KeepExtra, nil, in.Exempt, in.Flat, in.Validation)
	case model.InlineNamed:
		// Non-object title-only variants can still carry payloads (e.g. arrays).
		f.Add(TypeDecl(tname, TypeAST(f, in.Type)))
		f.Line()
	default:
		f.Add(TypeDecl(tname, &ast.StructType{Fields: Fields()}))
		f.Line()
	}
}

// discDoc is the sentence that names the discriminator field of variant vi of
// union t, so the field counts as documented by its type's comment
// (0056-PLAN-bring-the-docs-current-and-keep-them-current.md, phase 4b). For a
// variant with a discriminator value, held by a string field, it names the
// field, the JSON key and the value the schema fixes; the field itself may
// hold another value, as a variant decoded or built on its own keeps what it
// is given. For a key-less variant of a union with a catch-all, the variant
// the union decodes when the discriminator is absent or null, it names the
// field and says the schema leaves it so. Nil for any other variant: a
// catch-all's field has the schema's description, and a key-less variant of a
// union without a catch-all may also be named by a present value.
func discDoc(t *model.Type, vi *model.Variant) []string {
	if t.DiscKey == "" || vi.Inline == nil {
		return nil
	}
	key := strconv.Quote(t.DiscKey)
	if vi.DiscValue != "" {
		for i, kv := range vi.ConstPairs {
			if kv[0] == t.DiscKey && kv[1] == vi.DiscValue && i < len(vi.ConstFields) {
				return WrapDoc("Its " + vi.ConstFields[i] + " field holds the " + key +
					" discriminator, which the schema fixes at " + strconv.Quote(vi.DiscValue) + ".")
			}
		}
		return nil
	}
	if !vi.KeyLess || t.CatchAll < 0 {
		return nil
	}
	for _, fld := range vi.Inline.Fields {
		if fld.Key == t.DiscKey {
			return WrapDoc("Its " + fld.Name + " field holds the " + key +
				" discriminator, which the schema leaves absent or null for this variant.")
		}
	}
	return nil
}

// afterFirstParagraph returns doc with extra as a paragraph of its own after
// doc's first paragraph, so the line that names the type stays first. doc is
// not changed.
func afterFirstParagraph(doc, extra []string) []string {
	if len(extra) == 0 {
		return doc
	}
	end := slices.Index(doc, "")
	if end < 0 {
		end = len(doc)
	}
	out := append(slices.Clone(doc[:end]), "")
	out = append(out, extra...)
	return append(out, doc[end:]...)
}

// setVariant is u.<field> = &v; return nil.
func setVariant(vi *model.Variant) []ast.Stmt {
	return []ast.Stmt{
		Assign(Exprs(Dot("u", vi.FieldName)), Addr(ID("v"))),
		Ret(NilExpr()),
	}
}

// decodeStrict decodes b into v and sets the variant. A failure returns
// "<where>: <cause>".
func decodeStrict(f *GoFile, vi *model.Variant, where string) []ast.Stmt {
	return decodeChosen(f, vi, where, false)
}

// decodeChosen is decodeStrict for a union whose map of b's keys, m, is in
// scope when withKeys is set: a variant with a decodeKeys decodes from it,
// so b is read into a map once (0019-PLAN-idioms-performance.md, D2).
func decodeChosen(f *GoFile, vi *model.Variant, where string, withKeys bool) []ast.Stmt {
	decode := Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("v")))
	if withKeys && f.KeyDecoders[vi.TypeName] {
		decode = Call(Dot("v", "decodeKeys"), ID("b"), ID("m"))
	}
	return append([]ast.Stmt{
		IfStmt(Define(Exprs(ID("err")), decode), ErrNotNil(),
			Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(where+": %w"), ID("err")))),
	}, setVariant(vi)...)
}

// variantPlace names a variant in an error: "<Union>: variant <Field>".
func variantPlace(union string, vi *model.Variant) string { return union + ": variant " + vi.FieldName }

// keyMatch sets match = false when key is missing from m.
func keyMatch(m, key string) ast.Stmt {
	return IfStmt(Define(Exprs(ID("_"), ID("ok")), Index(ID(m), Str(key))), Not(ID("ok")),
		Assign(Exprs(ID("match")), BoolLit(false)))
}

// unionStart is the head of every union UnmarshalJSON: JSON null leaves the
// union as it was, unless a variant is null; then the union is reset.
func unionStart(name string, variants []*model.Variant) []ast.Stmt {
	isNull := Binary(Call(ID("string"), ID("b")), token.EQL, Str(schemaTypeNull))
	var null *model.Variant
	for _, vi := range variants {
		if vi.IsNull {
			null = vi
			break
		}
	}
	var body []ast.Stmt
	if null == nil {
		body = append(body, IfStmt(nil, isNull, Ret(NilExpr())))
	}
	body = append(body, Assign(Exprs(Star(ID("u"))), Composite(ID(name))))
	if null != nil {
		body = append(body, IfStmt(nil, isNull, append([]ast.Stmt{VarStmt("v", ID(null.TypeName))}, setVariant(null)...)...))
	}
	return body
}

// missingDisc is the error for a payload without its discriminator that the
// union cannot place.
func missingDisc(f *GoFile, name, discKey string) ast.Stmt {
	return Ret(Call(f.Qual(pkgErrors, "New"), Str(name+": missing discriminator "+strconv.Quote(discKey))))
}

func unionUnmarshalBody(f *GoFile, name string, variants []*model.Variant, discKey string, hasUnknown bool, catchAll *model.Variant) []ast.Stmt {
	body := unionStart(name, variants)
	if discKey != "" {
		return append(body, discUnmarshalBody(f, name, variants, discKey, hasUnknown, catchAll)...)
	}
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }

	// Required-key match, on keys folded as encoding/json matches names.
	var reads []string
	for _, vi := range variants {
		if vi.IsObject {
			reads = append(reads, vi.Required...)
		}
	}
	var object []ast.Stmt
	if fold := foldCall(f, "b", "m", foldNames(f, name, reads)); fold != nil {
		object = append(object, fold)
	}
	for _, vi := range variants {
		if !vi.IsObject || len(vi.Required) == 0 {
			continue
		}
		stmts := []ast.Stmt{
			VarStmt("v", f.TypeName(vi.TypeName)),
			Define(Exprs(ID("match")), BoolLit(true)),
		}
		for _, rk := range vi.Required {
			stmts = append(stmts, keyMatch("m", rk))
		}
		stmts = append(stmts, IfStmt(nil, ID("match"), decodeChosen(f, vi, variantPlace(name, vi), true)...))
		object = append(object, Block(stmts...))
	}
	body = append(body,
		VarStmt("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
		ElseIf(IfStmt(Define(Exprs(ID("err")), unmarshal(ID("b"), Addr(ID("m")))), Binary(ID("err"), token.EQL, NilExpr()),
			object...),
			// Not an object (e.g., primitive union variant) or invalid JSON.
			IfStmt(Define(Exprs(ID("_"), ID("ok")),
				Call(Index(f.Qual(pkgErrors, "AsType"), Star(f.Qual(PkgJSON, "UnmarshalTypeError"))), ID("err"))), Not(ID("ok")),
				Ret(ID("err")))),
	)
	return append(body, arrayMatch(f, name, variants)...)
}

// arrayMatch decodes an array variant whose items carry its required keys,
// each item's keys folded as encoding/json matches names, then tries each
// variant in turn.
func arrayMatch(f *GoFile, name string, variants []*model.Variant) []ast.Stmt {
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }
	var body, array []ast.Stmt
	for _, vi := range variants {
		if !vi.IsArray || len(vi.ArrayItemRequired) == 0 {
			continue
		}
		loop := []ast.Stmt{
			VarStmt("elem", RawMap(f.Qual(PkgJSON, "RawMessage"))),
			IfStmt(nil, Binary(unmarshal(ID("item"), Addr(ID("elem"))), token.NEQ, NilExpr()),
				Assign(Exprs(ID("match")), BoolLit(false)), BreakStmt()),
			foldCall(f, "item", "elem", foldNames(f, name, vi.ArrayItemRequired)),
		}
		for _, rk := range vi.ArrayItemRequired {
			loop = append(loop, keyMatch("elem", rk))
		}
		array = append(array, Block(
			VarStmt("v", f.TypeName(vi.TypeName)),
			Define(Exprs(ID("match")), BoolLit(true)),
			RangeStmt(ID("_"), ID("item"), ID("arr"), loop...),
			IfStmt(nil, ID("match"), decodeStrict(f, vi, variantPlace(name, vi))...),
		))
	}
	// Without an array variant to match, nothing reads the payload as an
	// array (0019-PLAN-idioms-performance.md, D4).
	if len(array) > 0 {
		body = append(body,
			VarStmt("arr", SliceOf(f.Qual(PkgJSON, "RawMessage"))),
			IfStmt(nil, Binary(unmarshal(ID("b"), Addr(ID("arr"))), token.EQL, NilExpr()), array...),
		)
	}

	// Fallback: try each variant in turn. A null variant is not tried: JSON
	// null took it already, and its empty struct would take any object
	// (0011-MADR-harden-code-generator-engine.md, the amendment of
	// 2026-10-31, D-A1).
	for _, vi := range variants {
		if vi.IsNull {
			continue
		}
		body = append(body, Block(
			VarStmt("v", f.TypeName(vi.TypeName)),
			IfStmt(nil, Binary(unmarshal(ID("b"), Addr(ID("v"))), token.EQL, NilExpr()), setVariant(vi)...),
		))
	}
	return append(body, Ret(Call(f.Qual(pkgErrors, "New"), Str(name+": no variant matches"))))
}

// discUnmarshalBody decodes a discriminated union, whose variants are all
// objects: by the discriminator's value when it is present, else by the rule
// for a payload without it.
func discUnmarshalBody(f *GoFile, name string, variants []*model.Variant, discKey string, hasUnknown bool, catchAll *model.Variant) []ast.Stmt {
	unmarshal := func(args ...ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Unmarshal"), args...) }
	var cases []ast.Stmt
	for _, vi := range variants {
		// A key-less variant's own name, in a union without a catch-all,
		// decodes into it as a named variant's value does
		// (0049-PLAN-surface-fixes.md, phase 1, deviation 1).
		value := vi.DiscValue
		if value == "" {
			value = vi.Title
		}
		if value != "" {
			cases = append(cases, CaseOf(Exprs(Str(value)),
				append([]ast.Stmt{VarStmt("v", f.TypeName(vi.TypeName))},
					decodeChosen(f, vi, name+": "+discKey+" "+strconv.Quote(value), true)...)...))
		}
	}
	reads := []string{discKey}
	for _, vi := range variants {
		reads = append(reads, vi.FitKeys...)
	}
	body := []ast.Stmt{
		VarStmt("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
		IfStmt(Define(Exprs(ID("err")), unmarshal(ID("b"), Addr(ID("m")))), ErrNotNil(),
			Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(name+": %w"), ID("err")))),
		foldCall(f, "b", "m", foldNames(f, name, reads)),
		// A discriminator that is present and not a string is an error.
		VarStmt("disc", ID("string")),
		IfStmt(Define(Exprs(ID("v"), ID("ok")), Index(ID("m"), Str(discKey))), ID("ok"),
			IfStmt(Define(Exprs(ID("err")), unmarshal(ID("v"), Addr(ID("disc")))), ErrNotNil(),
				Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(name+": discriminator "+strconv.Quote(discKey)+": %w"), ID("err"))))),
		SwitchOrIf(ID("disc"), cases...),
	}
	present := func(v string) ast.Expr {
		return Binary(ID("ok"), token.LAND, Binary(Call(ID("string"), ID(v)), token.NEQ, Str(schemaTypeNull)))
	}
	if catchAll != nil {
		// A present value no case took belongs to the schema's catch-all.
		body = append(body, IfStmt(Define(Exprs(ID("raw"), ID("ok")), Index(ID("m"), Str(discKey))), present("raw"),
			append([]ast.Stmt{
				VarStmt("v", ID(catchAll.TypeName)),
				IfStmt(Define(Exprs(ID("err")), unmarshal(ID("b"), Addr(ID("v")))), ErrNotNil(),
					Ret(Call(f.Qual(PkgFmt, "Errorf"), Str(name+": "+discKey+" %q: %w"), ID("disc"), ID("err")))),
			}, setVariant(catchAll)...)...,
		))
	}
	var keyLess []*model.Variant
	for _, vi := range variants {
		if vi.KeyLess {
			keyLess = append(keyLess, vi)
		}
	}
	if hasUnknown {
		// A present value no case took goes to a key-less variant whose keys
		// the payload carries and which it decodes as, as JSON Schema's anyOf
		// allows (0049-PLAN-surface-fixes.md, phase 1), and is kept as received
		// otherwise.
		var fallback []ast.Stmt
		for _, vi := range keyLess {
			if vi.Fallback {
				fallback = append(fallback, tryKeyLess(f, vi))
			}
		}
		// The present value is v, as it has always been named, unless a
		// fallback block declares its own v.
		disc := "v"
		if len(fallback) > 0 {
			disc = "raw"
		}
		body = append(body, IfStmt(Define(Exprs(ID(disc), ID("ok")), Index(ID("m"), Str(discKey))), present(disc),
			append(fallback,
				Assign(Exprs(Dot("u", unknownField)), Call(f.Qual(pkgBytes, "Clone"), ID("b"))),
				Ret(NilExpr()),
			)...,
		))
	}

	// The discriminator is absent or null.
	if len(keyLess) > 0 {
		return append(body, keyLessBody(f, name, keyLess, discKey)...)
	}
	return append(body, fitBody(f, name, variants, discKey, hasUnknown, catchAll)...)
}

// tryKeyLess is a block that sets the key-less variant vi and returns when the
// payload carries vi's keys and decodes as vi; otherwise it falls through.
func tryKeyLess(f *GoFile, vi *model.Variant) ast.Stmt {
	decode := Call(f.Qual(PkgJSON, "Unmarshal"), ID("b"), Addr(ID("v")))
	if f.KeyDecoders[vi.TypeName] {
		decode = Call(Dot("v", "decodeKeys"), ID("b"), ID("m"))
	}
	set := IfStmt(Define(Exprs(ID("err")), decode), Binary(ID("err"), token.EQL, NilExpr()), setVariant(vi)...)
	stmts := []ast.Stmt{VarStmt("v", f.TypeName(vi.TypeName))}
	if len(vi.FitKeys) == 0 {
		return Block(append(stmts, set)...)
	}
	stmts = append(stmts, Define(Exprs(ID("match")), BoolLit(true)))
	for _, k := range vi.FitKeys {
		stmts = append(stmts, keyMatch("m", k))
	}
	return Block(append(stmts, IfStmt(nil, ID("match"), set))...)
}

// keyLessBody decodes the variants the schema means when the discriminator is
// absent: each by its required keys, in schema order. A variant without
// required keys takes every payload that reaches it. No trial decode follows:
// a variant's fit keys are its required keys, which its own decoder requires,
// so a payload its match refused it would refuse too
// (0011-MADR-harden-code-generator-engine.md, the amendment of 2026-10-31,
// D-A2).
func keyLessBody(f *GoFile, name string, keyLess []*model.Variant, discKey string) []ast.Stmt {
	var body []ast.Stmt
	for _, vi := range keyLess {
		if len(vi.FitKeys) == 0 {
			return append(append(body, VarStmt("v", f.TypeName(vi.TypeName))), decodeChosen(f, vi, variantPlace(name, vi), true)...)
		}
		stmts := []ast.Stmt{
			VarStmt("v", f.TypeName(vi.TypeName)),
			Define(Exprs(ID("match")), BoolLit(true)),
		}
		for _, k := range vi.FitKeys {
			stmts = append(stmts, keyMatch("m", k))
		}
		body = append(body, Block(append(stmts, IfStmt(nil, ID("match"), decodeChosen(f, vi, variantPlace(name, vi), true)...))...))
	}
	return append(body, missingDisc(f, name, discKey))
}

// fitBody decodes the one variant, the catch-all aside, whose required keys
// other than the discriminator are all in the payload. When none or several
// fit, the payload is kept in Unknown, or refused in a union with a catch-all.
func fitBody(f *GoFile, name string, variants []*model.Variant, discKey string, hasUnknown bool, catchAll *model.Variant) []ast.Stmt {
	// The variants without keys to match always fit: they start the list.
	var always []ast.Expr
	var matches, cases []ast.Stmt
	for _, vi := range variants {
		if vi == catchAll {
			continue
		}
		if len(vi.FitKeys) == 0 {
			always = append(always, Str(vi.FieldName))
		} else {
			stmts := []ast.Stmt{Define(Exprs(ID("match")), BoolLit(true))}
			for _, k := range vi.FitKeys {
				stmts = append(stmts, keyMatch("m", k))
			}
			add := Assign(Exprs(ID("fit")), Call(ID("append"), ID("fit"), Str(vi.FieldName)))
			matches = append(matches, Block(append(stmts, IfStmt(nil, ID("match"), add))...))
		}
		cases = append(cases, CaseOf(Exprs(Str(vi.FieldName)),
			append([]ast.Stmt{VarStmt("v", f.TypeName(vi.TypeName))}, decodeChosen(f, vi, variantPlace(name, vi), true)...)...))
	}
	body := []ast.Stmt{VarStmt("fit", SliceOf(ID("string")))}
	if len(always) > 0 {
		body = []ast.Stmt{Define(Exprs(ID("fit")), Composite(SliceOf(ID("string")), always...))}
	}
	body = append(append(body, matches...), IfStmt(nil, Binary(Call(ID("len"), ID("fit")), token.EQL, IntLit(1)),
		SwitchOrIf(Index(ID("fit"), IntLit(0)), cases...)))
	if hasUnknown {
		return append(body,
			Assign(Exprs(Dot("u", unknownField)), Call(f.Qual(pkgBytes, "Clone"), ID("b"))),
			Ret(NilExpr()),
		)
	}
	return append(body, missingDisc(f, name, discKey))
}

func unionMarshalBody(f *GoFile, name string, variants []*model.Variant, hasUnknown bool) []ast.Stmt {
	marshal := func(x ast.Expr) *ast.CallExpr { return Call(f.Qual(PkgJSON, "Marshal"), x) }
	var body []ast.Stmt
	for _, vi := range variants {
		var then []ast.Stmt
		switch {
		case vi.IsNull:
			// Null-only variant encodes to JSON null.
			then = []ast.Stmt{Ret(marshal(NilExpr()))}
		case !vi.IsObject:
			// Non-object variants (e.g., arrays/primitives) are already in final wire shape.
			then = nil
			if vi.IsArray {
				// A nil array is sent as [], as a required array field is
				// (0014-MADR-union-constructors-take-every-required-key.md, item 7).
				then = append(then, IfStmt(nil, Binary(Star(Dot("u", vi.FieldName)), token.EQL, NilExpr()), Ret(bytesOf("[]"), NilExpr())))
			}
			then = append(then, Ret(marshal(Star(Dot("u", vi.FieldName)))))
		case len(vi.ConstPairs) == 0:
			// An object with no constant to set encodes as it is
			// (0019-PLAN-idioms-performance.md, D1).
			then = []ast.Stmt{Ret(marshal(Star(Dot("u", vi.FieldName))))}
		case vi.ConstFields != nil:
			// The constants are set on a copy, which encodes once.
			then = []ast.Stmt{Define(Exprs(ID("v")), Star(Dot("u", vi.FieldName)))}
			for i, kv := range vi.ConstPairs {
				then = append(then, Assign(Exprs(Dot("v", vi.ConstFields[i])), Str(kv[1])))
			}
			then = append(then, Ret(marshal(ID("v"))))
		default:
			// A constant without a string field to hold it is set on the
			// encoded object.
			then = []ast.Stmt{
				Define(Exprs(ID("_b"), ID("_e")), marshal(Star(Dot("u", vi.FieldName)))),
				IfStmt(nil, Binary(ID("_e"), token.NEQ, NilExpr()), Ret(emptyBytes(), ID("_e"))),
				// Reshape as raw values, so numbers keep every digit.
				VarStmt("m", RawMap(f.Qual(PkgJSON, "RawMessage"))),
				IfStmt(Define(Exprs(ID("err")), Call(f.Qual(PkgJSON, "Unmarshal"), ID("_b"), Addr(ID("m")))), ErrNotNil(),
					Ret(NilExpr(), Call(f.Qual(PkgFmt, "Errorf"), Str(name+": %w"), ID("err")))),
			}
			// Inject const discriminants, as raw JSON strings.
			for _, kv := range vi.ConstPairs {
				then = append(then, Assign(Exprs(Index(ID("m"), Str(kv[0]))), Call(f.Qual(PkgJSON, "RawMessage"), Str(strconv.Quote(kv[1])))))
			}
			// Remarshal, with the injected discriminant.
			then = append(then, Ret(marshal(ID("m"))))
		}
		body = append(body, IfStmt(nil, Binary(Dot("u", vi.FieldName), token.NEQ, NilExpr()), then...))
	}
	if hasUnknown {
		body = append(body, IfStmt(nil, Binary(Dot("u", unknownField), token.NEQ, NilExpr()), Ret(Dot("u", unknownField), NilExpr())))
	}
	return append(body, Ret(NilExpr(), Call(f.Qual(pkgErrors, "New"), Str(name+": no variant set"))))
}

// unionValidateBody counts the variants set, Unknown included, requires
// exactly one, refuses a catch-all holding a value its not excludes, and
// validates the set variant when its type has Validate.
func unionValidateBody(f *GoFile, t *model.Type, variants []*model.Variant) []ast.Stmt {
	name, hasUnknown := t.Name, t.HasUnknown
	body := []ast.Stmt{VarStmt("count", ID("int"))}
	for _, vi := range variants {
		body = append(body, IfStmt(nil, Binary(Dot("u", vi.FieldName), token.NEQ, NilExpr()), incr(ID("count"))))
	}
	if hasUnknown {
		body = append(body, IfStmt(nil, Binary(Dot("u", unknownField), token.NEQ, NilExpr()), incr(ID("count"))))
	}
	body = append(body, IfStmt(nil, Binary(ID("count"), token.NEQ, IntLit(1)),
		Ret(validationError(f, name, nil, nil, "RuleOneVariant", Str(name+" must have exactly one variant set")))))
	if ca := catchAllOf(t); ca != nil && len(ca.Excluded) > 0 {
		// The schema's not excludes these values from the catch-all; the
		// peer would read them as another variant
		// (0014-MADR-union-constructors-take-every-required-key.md, C1).
		value := Dot("u", ca.FieldName, t.DiscField)
		var list []ast.Expr
		for _, x := range ca.Excluded {
			list = append(list, Str(x))
		}
		body = append(body, IfStmt(nil, Binary(Dot("u", ca.FieldName), token.NEQ, NilExpr()),
			SwitchOrIf(value, CaseOf(list,
				Ret(validationError(f, name, Str(t.DiscKey), value, "RuleExcludedValue",
					Call(f.Qual(PkgFmt, "Sprintf"), Str(name+": variant "+ca.FieldName+": "+t.DiscKey+" %q names another variant"), value)))))))
	}
	for _, vi := range variants {
		if vi.ItemsValidate {
			// A named slice or map variant: each item is validated
			// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G19).
			in := vi.Inline
			held := func() ast.Expr { return Paren(Star(Dot("u", vi.FieldName))) }
			body = append(body, IfStmt(nil, Binary(Dot("u", vi.FieldName), token.NEQ, NilExpr()),
				nestedStmt(f, in.Type.Elem.Name, held, in.Type.Kind, name+": variant "+vi.FieldName)))
			continue
		}
		if !vi.Validates {
			continue
		}
		body = append(body, IfStmt(nil, Binary(Dot("u", vi.FieldName), token.NEQ, NilExpr()),
			validateCall(f, vi.TypeName, Dot("u", vi.FieldName), name+": variant "+vi.FieldName+": %w")))
	}
	return append(body, Ret(NilExpr()))
}

// addValidate adds Validate, which checks with the receiving host's rule for
// absolute paths, and validate, which takes the rule and holds the body, so
// the SDK can check what it sends with the portable rule
// (0015-MADR-validate-absolute-protocol-paths.md, A4). place names where
// the type's schema sits, for Validate's doc.
func addValidate(f *GoFile, recv, name, place string, body ...ast.Stmt) {
	f.Comment("Validate returns an error if " + recv + " does not satisfy " + place + ".")
	f.Add(Method(Param(recv, Star(ID(name))), "Validate", FuncType(nil, Param("", ID("error"))),
		Ret(Call(Sel(ID(recv), "validate"), Composite(ID("validation"),
			KV(ID("abs"), f.Qual("path/filepath", "IsAbs")), KV(ID("closed"), BoolLit(true)))))))
	f.Line()
	if f.local != nil {
		f.Uses[helperValidation] = true
	}
	f.Add(Method(Param(recv, Star(ID(name))), "validate", FuncType([]*ast.Field{Param("how", ID(helperValidation))}, Param("", ID("error"))), body...))
}

// validateCall is if err := x.validate(abs); err != nil { return fmt.Errorf(format, args..., err) }, for x
// of the type named typeName. From a package under the root, a type of the
// root's is checked through its exported Validate, by the host's rule
// (upstream 0039-MADR, question 9).
func validateCall(f *GoFile, typeName string, x ast.Expr, format string, args ...ast.Expr) ast.Stmt {
	check := Call(Sel(x, "validate"), ID("how"))
	if f.external(typeName) {
		check = Call(Sel(x, "Validate"))
	}
	return IfStmt(Define(Exprs(ID("err")), check), ErrNotNil(),
		Ret(Call(f.Qual(PkgFmt, "Errorf"), append(append([]ast.Expr{Str(format)}, args...), ID("err"))...)))
}

// emitValidate emits Validate for a struct from the checks of val, in field
// order (0012-MADR-schema-fidelity-framework.md).
func emitValidate(f *GoFile, name, place string, val *model.Validation) {
	var body []ast.Stmt
	for _, c := range val.Checks {
		body = append(body, checkStmt(f, name, c))
	}
	if len(val.Members) > 0 {
		body = append(body, VarStmt("count", ID("int")))
		for _, mb := range val.Members {
			body = append(body, IfStmt(nil, Binary(Dot("v", mb.Field), token.NEQ, NilExpr()), incr(ID("count"))))
		}
		body = append(body, IfStmt(nil, Binary(ID("count"), token.NEQ, IntLit(1)),
			Ret(validationError(f, name, nil, nil, "RuleOneMember", Str(name+" must have exactly one member set")))))
		for _, mb := range val.Members {
			if mb.Validates {
				body = append(body, IfStmt(nil, Binary(Dot("v", mb.Field), token.NEQ, NilExpr()),
					validateCall(f, mb.Type, Dot("v", mb.Field), name+": member "+mb.Field+": %w")))
			}
		}
	}
	addValidate(f, "v", name, place, append(body, Ret(NilExpr()))...)
	f.Line()
}

// checkStmt renders one check of a struct's Validate.
func checkStmt(f *GoFile, name string, c model.Check) ast.Stmt {
	field := Dot("v", c.Field)
	where := name + ": " + c.Key
	if c.Kind == model.CheckAbsolutePath {
		return absPathStmt(f, name, c)
	}
	if c.Kind == model.CheckClosedEnum {
		return closedEnumStmt(f, name, c)
	}
	if c.Kind == model.CheckNonEmpty {
		// An array the protocol forbids to be empty, refused both ways
		// (upstream 0054-MADR, D6).
		// One the schema lets be absent or null passes nil: only a present
		// empty array fails
		// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md, D10).
		var cond ast.Expr = Binary(Call(ID("len"), field), token.EQL, IntLit(0))
		if c.AllowNil {
			cond = Binary(Binary(Dot("v", c.Field), token.NEQ, NilExpr()), token.LAND, cond)
		}
		return IfStmt(nil, cond,
			Ret(validationError(f, name, Str(c.Key), nil, "RuleMinItems", Str(where+": must not be empty"))))
	}
	if c.Kind == model.CheckNested {
		if c.InPatch {
			// A patch's value is checked when it holds one.
			return IfStmt(Define(Exprs(ID("pv"), ID("ok")), Call(Sel(field, "Value"))), ID("ok"),
				nestedStmt(f, c.Type, func() ast.Expr { return ID("pv") }, c.Shape, where))
		}
		return nestedStmt(f, c.Type, func() ast.Expr { return Dot("v", c.Field) }, c.Shape, where)
	}
	value := field
	if c.Shape == model.RefPointer {
		value = Star(Dot("v", c.Field))
	}
	bound := boundLit(c)
	var cond ast.Expr
	var msg, rule string
	switch c.Kind {
	case model.CheckMinLength:
		s := value
		if c.NamedString {
			s = Call(ID("string"), value)
		}
		cond = Binary(Call(f.Qual("unicode/utf8", "RuneCountInString"), s), token.LSS, bound)
		msg, rule = where+": shorter than minLength "+bound.Value, "RuleMinLength"
	case model.CheckMinimum:
		cond = Binary(value, token.LSS, bound)
		msg, rule = where+": less than minimum "+bound.Value, "RuleMinimum"
	default:
		cond = Binary(value, token.GTR, bound)
		msg, rule = where+": greater than maximum "+bound.Value, "RuleMaximum"
	}
	if c.Shape == model.RefPointer {
		cond = Binary(Binary(Dot("v", c.Field), token.NEQ, NilExpr()), token.LAND, cond)
	}
	return IfStmt(nil, cond, Ret(validationError(f, name, Str(c.Key), value, rule, Str(msg))))
}

// nestedStmt calls the Validate of what x holds, by its shape: a value, a
// pointer when set, each element of a slice, or each value of a map in key
// order.
func nestedStmt(f *GoFile, typeName string, x func() ast.Expr, shape model.RefKind, where string) ast.Stmt {
	switch shape {
	case model.RefPointer:
		return IfStmt(nil, Binary(x(), token.NEQ, NilExpr()), validateCall(f, typeName, x(), where+": %w"))
	case model.RefSlice:
		return RangeStmt(ID("i"), nil, x(), validateCall(f, typeName, Index(x(), ID("i")), where+"[%d]: %w", ID("i")))
	case model.RefMap:
		keys := Call(f.Qual("slices", "Sorted"), Call(f.Qual("maps", "Keys"), x()))
		return RangeStmt(ID("_"), ID("k"), keys,
			Define(Exprs(ID("x")), Index(x(), ID("k"))),
			validateCall(f, typeName, ID("x"), where+"[%q]: %w", ID("k")))
	default:
		return validateCall(f, typeName, x(), where+": %w")
	}
}

// knownExpr is x.known() for x of the closed enumeration typeName. From a file
// of a package under the root, for one of the root's, whose known it cannot
// call, it is slices.Contains over values, the enumeration's constants.
func knownExpr(f *GoFile, typeName string, values []string, x ast.Expr) ast.Expr {
	if !f.external(typeName) {
		return Call(Sel(x, "known"))
	}
	var consts []ast.Expr
	for _, v := range values {
		consts = append(consts, f.rootName(v))
	}
	return Call(f.Qual("slices", "Contains"), Composite(SliceOf(f.TypeName(typeName)), consts...), x)
}

// closedEnumStmt checks that a closed enumeration's field holds one of its
// values when how asks for it, by the field's shape: a value, required or set,
// a pointer when set, or each element of a slice, named by its index. The
// message quotes the value, as a path's does (0049-PLAN-surface-fixes.md,
// phase 3).
func closedEnumStmt(f *GoFile, name string, c model.Check) ast.Stmt {
	sprintf := func(format string, args ...ast.Expr) ast.Expr {
		return Call(f.Qual(PkgFmt, "Sprintf"), append([]ast.Expr{Str(format)}, args...)...)
	}
	where := name + ": " + c.Key
	known := func(x ast.Expr) ast.Expr { return knownExpr(f, c.Type, c.Values, x) }
	field := Dot("v", c.Field)
	var check ast.Stmt
	switch c.Shape {
	case model.RefPointer:
		check = IfStmt(nil, Binary(Binary(field, token.NEQ, NilExpr()), token.LAND, Not(known(field))),
			Ret(validationError(f, name, Str(c.Key), Star(field), "RuleEnum", sprintf(where+": %q is not a "+c.Type, Star(field)))))
	case model.RefSlice:
		elem := sprintf(c.Key+"[%d]", ID("i"))
		check = RangeStmt(ID("i"), ID("x"), field, IfStmt(nil, Not(known(ID("x"))),
			Ret(validationError(f, name, elem, ID("x"), "RuleEnum", sprintf(where+"[%d]: %q is not a "+c.Type, ID("i"), ID("x"))))))
	default:
		cond := ast.Expr(Not(known(field)))
		if !c.Required {
			// An optional value's zero is the field left out.
			cond = Binary(Binary(field, token.NEQ, Str("")), token.LAND, cond)
		}
		check = IfStmt(nil, cond,
			Ret(validationError(f, name, Str(c.Key), field, "RuleEnum", sprintf(where+": %q is not a "+c.Type, field))))
	}
	return IfStmt(nil, Dot("how", "closed"), check)
}

// absPathStmt checks a path the protocol requires to be absolute with the
// rule abs, by the field's shape: a string, a pointer to one when set, or
// each element of a slice, named by its index
// (0015-MADR-validate-absolute-protocol-paths.md, item 2).
func absPathStmt(f *GoFile, name string, c model.Check) ast.Stmt {
	sprintf := func(format string, args ...ast.Expr) ast.Expr {
		return Call(f.Qual(PkgFmt, "Sprintf"), append([]ast.Expr{Str(format)}, args...)...)
	}
	where := name + ": " + c.Key
	fail := func(value ast.Expr) ast.Stmt {
		return Ret(validationError(f, name, Str(c.Key), value, "RuleAbsolutePath", sprintf(where+": %q is not an absolute path", value)))
	}
	field := Dot("v", c.Field)
	if c.InPatch {
		// A patch's value is checked when it holds one
		// (upstream 0059-PLAN, deviation 1).
		field = ID("pv")
	}
	var check ast.Stmt
	switch c.Shape {
	case model.RefPointer:
		check = IfStmt(nil, Binary(Binary(field, token.NEQ, NilExpr()), token.LAND, Not(Call(Dot("how", "abs"), Star(field)))), fail(Star(field)))
	case model.RefSlice:
		elem := sprintf(c.Key+"[%d]", ID("i"))
		check = RangeStmt(ID("i"), ID("x"), field, IfStmt(nil, Not(Call(Dot("how", "abs"), ID("x"))),
			Ret(validationError(f, name, elem, ID("x"), "RuleAbsolutePath", sprintf(where+"[%d]: %q is not an absolute path", ID("i"), ID("x"))))))
	default:
		check = IfStmt(nil, Not(Call(Dot("how", "abs"), field)), fail(field))
	}
	if c.InPatch {
		return IfStmt(Define(Exprs(ID("pv"), ID("ok")), Call(Sel(Dot("v", c.Field), "Value"))), ID("ok"), check)
	}
	return check
}

// validationError is &ValidationError{...} for a failed check: the Go type,
// the JSON key (empty for a check of the whole value), the offending value
// (nil for a count), the rule, and the message, which is the text Validate
// returned before the type existed
// (0015-PLAN-validate-absolute-protocol-paths.md, step 3).
func validationError(f *GoFile, typeName string, field, value ast.Expr, rule string, msg ast.Expr) ast.Expr {
	elts := []ast.Expr{KV(ID("Type"), Str(typeName))}
	if field != nil {
		elts = append(elts, KV(ID("Field"), field))
	}
	if value != nil {
		elts = append(elts, KV(ID("Value"), value))
	}
	elts = append(elts, KV(ID("Rule"), f.runtimeName(rule)))
	if f.local == nil {
		// Only the root package's code can set the message; a
		// ValidationError of a package under the root reads as its fallback,
		// "Type: Field: Rule" (upstream 0039-MADR, question 9).
		elts = append(elts, KV(ID("msg"), msg))
	}
	return Addr(Composite(f.runtimeName("ValidationError"), elts...))
}

// boundLit is a check's bound as a literal: an integer, exactly as the model
// computed it, so one above math.MaxInt64, which only a uint64 holds, is
// written as one (0019-PLAN-generator-hardening.md, G21); or a float written
// without a needless fraction.
func boundLit(c model.Check) *ast.BasicLit {
	// The exact integer, which a float64 Bound rounds at 2^53 or more
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G4).
	if c.Integer {
		return &ast.BasicLit{Kind: token.INT, Value: c.BoundText}
	}
	return &ast.BasicLit{Kind: token.FLOAT, Value: strconv.FormatFloat(c.Bound, 'g', -1, 64)}
}

// catchAllOf returns a union's catch-all variant, or nil.
func catchAllOf(t *model.Type) *model.Variant {
	if t.CatchAll < 0 {
		return nil
	}
	return t.Variants[t.CatchAll]
}

// Union adds union t's wrapper type, its variants' inline types and its
// methods to f.
func Union(f *GoFile, t *model.Type) {
	name := t.Name
	var variants []*model.Variant
	for _, vi := range t.Variants {
		if vi.Skip {
			continue
		}
		InlineVariant(f, t, vi, vi.Deprecation)
		variants = append(variants, vi)
	}

	// Wrapper: one pointer field per variant, set by UnmarshalJSON.
	var st FieldSet
	for _, vi := range variants {
		st.Comment(f.WithNotice(vi.Doc, schemaVariantPlace(t, vi), vi.Deprecation)...)
		st.Add(StructField(vi.FieldName, Star(f.TypeName(vi.TypeName)), "-"))
	}
	if t.HasUnknown {
		doc := fmt.Sprintf("Unknown holds a payload whose %q names no variant this SDK knows, as it was received.", t.DiscKey)
		if slices.ContainsFunc(t.Variants, func(vi *model.Variant) bool { return vi.Fallback }) {
			// A payload the key-less variant takes is not kept here
			// (0049-PLAN-surface-fixes.md, phase 1, deviation 2).
			doc = fmt.Sprintf("Unknown holds a payload whose %q names no variant this SDK knows and that does", t.DiscKey)
			st.Comment(doc, "not decode as the variant the schema means without it, as it was received.")
		} else {
			st.Comment(doc)
		}
		st.Comment(
			"MarshalJSON writes it back unchanged when no variant is set.",
		)
		st.Add(StructField(unknownField, f.Qual(PkgJSON, "RawMessage"), "-"))
	}
	// The union's description belongs on the wrapper, after the variant types.
	f.Comment(f.WithNotice(typeDoc(name, defPlace(t), t.Doc), defPlace(t), t.Deprecation)...)
	f.Add(TypeDecl(name, st.StructType(f)))
	f.Line()
	f.Comment(unmarshalDoc("u", defPlace(t)))
	f.Add(Method(Param("u", Star(ID(name))), "UnmarshalJSON",
		FuncType([]*ast.Field{Param("b", byteSlice())}, Param("", ID("error"))),
		unionUnmarshalBody(f, name, variants, t.DiscKey, t.HasUnknown, catchAllOf(t))...))
	f.Line()
	f.Comment(marshalDoc("u", defPlace(t)))
	f.Add(Method(Param("u", ID(name)), "MarshalJSON",
		FuncType(nil, Param("", byteSlice()), Param("", ID("error"))),
		unionMarshalBody(f, name, variants, t.HasUnknown)...))
	f.Line()

	// Every union has exactly one variant set, which validates when it can.
	addValidate(f, "u", name, defPlace(t), unionValidateBody(f, t, variants)...)
	f.Line()
}
