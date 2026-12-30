package acpemit

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"slices"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
	"github.com/maccavelli/go-schemagen/model"
)

// UnstableDir is package unstable's directory under the root's: the API the
// live unstable schema adds beyond the manifest
// (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, item 1 and
// question 5).
const UnstableDir = "unstable"

const (
	unstablePackage  = "unstable"
	unstableFileName = "unstable_gen.go"
)

// Unstable is what package unstable declares from its model, as
// acpload.Unstable lists it: Root is the root package's import path; Local the
// new definitions, by name; Variants, for each stable union with a new
// variant, the indexes of those variants; Wires the new methods' wires.
type Unstable struct {
	Root     string
	Local    map[string]bool
	Variants map[string][]int
	Wires    map[string]bool
}

// SkipOpenEnumValues removes from u.Variants each value the live unstable
// schema adds to a stable open enum, and names each one it removes. An open
// enum decodes and re-encodes any string already, so the value needs no Go
// name, and package unstable gets nothing for it; a new entry of any other
// type stays, for RenderUnstable to refuse, and so does an entry with no
// const, which is no value to skip
// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D10, the
// owner's answer to its Q3, "Skip it", and row S30 of its fourth amendment).
func SkipOpenEnumValues(m *acpmodel.Model, u *Unstable) []string {
	var skipped []string
	for _, name := range slices.Sorted(maps.Keys(u.Variants)) {
		t := m.Type(name)
		if t == nil || t.Kind != model.KindOpenEnum {
			continue
		}
		var keep []int
		for _, i := range u.Variants[name] {
			value, ok := t.EntryConst(i)
			if !ok {
				keep = append(keep, i)
				continue
			}
			skipped = append(skipped, fmt.Sprintf("%s: value %q skipped (an open enum's unstable value; 0059-MADR Q3)", name, value))
		}
		if len(keep) == 0 {
			delete(u.Variants, name)
		} else {
			u.Variants[name] = keep
		}
	}
	return skipped
}

// RenderUnstable builds and formats package unstable's generated file from m,
// the model of acpload.Unstable's inputs. It returns no file when u adds
// nothing. ctx is the engine's (emit.RenderFile).
func RenderUnstable(ctx context.Context, m *acpmodel.Model, u Unstable) ([]emit.File, error) {
	if len(u.Local) == 0 && len(u.Variants) == 0 && len(u.Wires) == 0 {
		return nil, nil
	}
	// A new entry renders as a variant of the stable union, so a type that
	// has no variant at an entry's index, such as an enum, cannot hold it
	// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G15).
	for _, name := range slices.Sorted(maps.Keys(u.Variants)) {
		t := m.Type(name)
		for _, i := range u.Variants[name] {
			if t == nil || i < 0 || i >= len(t.Variants) {
				n := 0
				if t != nil {
					n = len(t.Variants)
				}
				return nil, fmt.Errorf("%s: the live unstable schema adds an entry, index %d, that the generated %s, with %d variants, cannot hold",
					name, i, name, n)
			}
		}
	}
	src, err := emit.RenderFile(ctx, unstableFile(m, u), emit.Layout{Package: unstablePackage, Header: Layout.Header})
	if err != nil {
		return nil, fmt.Errorf("%s/%s: %w", UnstableDir, unstableFileName, err)
	}
	return []emit.File{{Dir: UnstableDir, Name: unstableFileName, Src: src}}, nil
}

// unstableFile builds unstable_gen.go: the new methods' constants; each new
// definition's type, with its nested and inline types and its constructors;
// and for each new variant of a stable union its inline type and its
// Decode function. Every other name is acp's.
func unstableFile(m *acpmodel.Model, u Unstable) *emit.GoFile {
	f := newFile()
	local := map[string]bool{}
	f.SetRoot(u.Root, Layout.Package, local)
	for _, t := range m.Types {
		if !u.Local[t.Name] {
			continue
		}
		local[t.Name] = true
		for _, ns := range t.NestedStructs {
			local[ns.Name] = true
		}
		for _, v := range t.Variants {
			if v.Inline != nil {
				local[v.TypeName] = true
			}
		}
	}
	unions := slices.Sorted(maps.Keys(u.Variants))
	for _, name := range unions {
		t := m.Type(name)
		for _, i := range u.Variants[name] {
			if v := t.Variants[i]; v.Inline != nil {
				local[v.TypeName] = true
			}
		}
	}
	f.KeyDecoders = map[string]bool{}
	for name := range emit.KeyDecoders(m.Model) {
		if local[name] {
			f.KeyDecoders[name] = true
		}
	}

	var methods []*acpmodel.Method
	for _, mi := range slices.Concat(m.AgentMethods, m.ClientMethods, m.Protocol) {
		if u.Wires[mi.Wire] {
			methods = append(methods, mi)
		}
	}
	if len(methods) > 0 {
		f.Comment("Method names of the unstable methods acp does not declare: acp's",
			"dispatch answers a received one as a method it does not know.")
		f.Add(methodConsts(f, methods))
		f.Line()
	}
	for _, t := range m.Types {
		if u.Local[t.Name] {
			emit.SchemaDef(f, t)
		}
	}
	for _, t := range m.Types {
		if u.Local[t.Name] {
			emit.HelperConstructors(f, t)
		}
	}
	for _, name := range unions {
		t := m.Type(name)
		for _, i := range u.Variants[name] {
			vi := t.Variants[i]
			if vi.Skip {
				continue
			}
			emit.InlineVariant(f, t, vi, nil)
			emitDecodeVariant(f, t, vi)
		}
	}
	emit.DecodeHelperFuncs(f)
	return f
}

// emitDecodeVariant emits Decode<Union><Field>, which decodes the payload of
// a variant of acp's union t that acp does not declare, such as the Unknown
// of a discriminated union, into the variant's type. For a variant with a
// discriminator value, a payload whose discriminator is another is refused.
func emitDecodeVariant(f *emit.GoFile, t *model.Type, vi *model.Variant) {
	name := "Decode" + t.Name + vi.FieldName
	typ := f.TypeName(vi.TypeName)
	place := t.Name + " variant " + vi.FieldName
	body := []ast.Stmt{emit.VarStmt("v", f.TypeName(vi.TypeName))}
	if t.DiscKey != "" && vi.DiscValue != "" {
		tag := &ast.StructType{Fields: emit.Fields(emit.StructField("Value", emit.ID("string"), t.DiscKey))}
		body = append(body,
			emit.VarStmt("tag", tag),
			emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(f.Qual(emit.PkgJSON, "Unmarshal"), emit.ID("raw"), emit.Addr(emit.ID("tag")))), emit.ErrNotNil(),
				emit.Ret(emit.ID("v"), emit.Call(f.Qual(emit.PkgFmt, "Errorf"), emit.Str(place+": %w"), emit.ID("err")))),
			emit.IfStmt(nil, emit.Binary(emit.Dot("tag", "Value"), token.NEQ, emit.Str(vi.DiscValue)),
				emit.Ret(emit.ID("v"), emit.Call(f.Qual(emit.PkgFmt, "Errorf"),
					emit.Str(place+": "+t.DiscKey+" is %q, not "+fmt.Sprintf("%q", vi.DiscValue)), emit.Dot("tag", "Value")))))
	}
	body = append(body,
		emit.IfStmt(emit.Define(emit.Exprs(emit.ID("err")), emit.Call(f.Qual(emit.PkgJSON, "Unmarshal"), emit.ID("raw"), emit.Addr(emit.ID("v")))), emit.ErrNotNil(),
			emit.Ret(emit.ID("v"), emit.Call(f.Qual(emit.PkgFmt, "Errorf"), emit.Str(place+": %w"), emit.ID("err")))),
		emit.Ret(emit.ID("v"), emit.NilExpr()))
	which := vi.FieldName
	if vi.DiscValue != "" {
		which = fmt.Sprintf("%q", vi.DiscValue)
	}
	f.Comment(name+" decodes raw, the payload of the "+which+" variant of acp's "+t.Name+",",
		"which acp does not declare, into its type. For a discriminated union, raw is",
		"its Unknown (0039-MADR-five-adopter-additions-on-schema-1-25-0.md, question 5).")
	f.Add(emit.Function(name, emit.FuncType([]*ast.Field{emit.Param("raw", f.Qual(emit.PkgJSON, "RawMessage"))}, emit.Param("", typ), emit.Param("", emit.ID("error"))),
		body...))
	f.Line()
}
