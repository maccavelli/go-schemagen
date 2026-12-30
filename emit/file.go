package emit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/maccavelli/go-schemagen/model"
)

// Layout is what a plug-in names for its generated files (SM07): Package,
// the package name of every file; Header, the text of the comment that is
// the first line of every file, which output.Write reads to tell a stale
// generated file from a hand-written one
// (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, G16); and Dirs, the
// package directories under the output directory the files go into, "" for
// the root. HandWrittenRuntime is true when the adopter declares the
// validation runtime by hand under the names the generated code calls, so
// Render adds no runtime file (SM20, row S51).
type Layout struct {
	Package            string
	Header             string
	Dirs               []string
	HandWrittenRuntime bool
}

// Text is the wording a plug-in gives a file's generated doc comments (SM18):
// Schema names the schema in a deprecation notice, "Deprecated: <Schema>
// marks <place> deprecated."; AbsentIfNull is the doc of the absentIfNull
// helper; ClosedEnum is the doc paragraph of a closed enumeration's type; and
// Unknown ends the first sentence of a union's Unknown field doc, after
// `Unknown holds a payload whose "<key>" names no variant`. An empty field
// takes the engine's neutral text.
type Text struct {
	Schema       string
	AbsentIfNull []string
	ClosedEnum   []string
	Unknown      string
}

// schema is t's name for the schema.
func (t Text) schema() string {
	if t.Schema == "" {
		return "the schema"
	}
	return t.Schema
}

// absentIfNull is t's doc of the absentIfNull helper.
func (t Text) absentIfNull() []string {
	if len(t.AbsentIfNull) == 0 {
		return []string{"absentIfNull returns raw, or nil when raw is the JSON null: a null raw value",
			"is an absent one."}
	}
	return t.AbsentIfNull
}

// closedEnum is t's doc paragraph of a closed enumeration's type.
func (t Text) closedEnum() []string {
	if len(t.ClosedEnum) == 0 {
		return []string{
			"Its values are the constants below: Validate refuses another. One received",
			"is kept as it was, or read as absent where the schema lets a malformed",
			"value default.",
		}
	}
	return t.ClosedEnum
}

// unknown is t's end of the first sentence of a union's Unknown field doc.
func (t Text) unknown() string {
	if t.Unknown == "" {
		return "this package declares"
	}
	return t.Unknown
}

// Helper is a plug-in's own unexported helper function, which its code calls:
// emitted once with the decode helpers, by Emit, at the place of the engine
// helper named After in their fixed order, whether or not that helper is used
// (SM19).
type Helper struct {
	Name, After string
	Emit        func(*GoFile)
}

// FileBuild is one generated file of a plug-in: its name and the function
// that builds it (SM07).
type FileBuild struct {
	Name  string
	Build func(*model.Model) *GoFile
}

// GoFile collects the top-level items of one generated file in output order:
// comment lines, blank lines, and declarations.
//
// go/printer places comments and line breaks by token position. A tree built
// in memory has none, so render lays the items out on the lines they would
// occupy in written source before printing, then formats the result with
// go/format.
type GoFile struct {
	pkg     string
	header  string
	imports map[string]bool
	items   []fileItem
	// Uses records the unexported helpers the file's code calls, so the
	// file emits each once.
	Uses map[string]bool
	// KeyDecoders holds the types whose decoder starts with objectKeys and
	// keeps no Extra: a union decodes such a variant from the keys it holds
	// (0019-PLAN-idioms-performance.md, D2).
	KeyDecoders map[string]bool
	// root and local are set for a file of a package under the root: root is
	// the import path of the root package, and local names the types the
	// file declares. Every other type, and the runtime's names, are the
	// root's (upstream 0039-MADR, questions 9 and 10).
	root    string
	rootPkg string
	local   map[string]bool
	// aliases names an import whose package name is not its path's last
	// element.
	aliases map[string]string
	// err is the first failure recorded while the file was built.
	err error
	// text is the plug-in's wording of the file's generated docs (SM18).
	text Text
	// helpers are the plug-in's own helpers, in the order they were added
	// (SM19).
	helpers []Helper
}

// SetText gives f the plug-in's wording of its generated docs (SM18).
func (f *GoFile) SetText(t Text) { f.text = t }

// UseHelper records a plug-in's own helper, which the decode helpers emit
// once, at its place (SM19).
func (f *GoFile) UseHelper(h Helper) {
	if !slices.ContainsFunc(f.helpers, func(x Helper) bool { return x.Name == h.Name }) {
		f.helpers = append(f.helpers, h)
	}
}

// external reports whether the type named name is the root's, from a file of
// a package under the root: one the file does not declare and Go does not
// predeclare.
func (f *GoFile) external(name string) bool {
	return f.local != nil && !f.local[name] && types.Universe.Lookup(name) == nil
}

// TypeName is the type named name as f's code writes it: unqualified, or
// the root's through the root's import path.
func (f *GoFile) TypeName(name string) ast.Expr {
	if f.external(name) {
		return f.rootName(name)
	}
	return ID(name)
}

// runtimeName is a name of the root's validation runtime, such as
// ValidationError, as f's code writes it (row S51).
func (f *GoFile) runtimeName(name string) ast.Expr {
	if f.local != nil {
		return f.rootName(name)
	}
	return ID(name)
}

// rootName is pkg.name, importing the root under its package name.
func (f *GoFile) rootName(name string) ast.Expr {
	f.imports[f.root] = true
	if path.Base(f.root) != f.rootPkg {
		f.aliases[f.root] = f.rootPkg
	}
	return Dot(f.rootPkg, name)
}

// SetRoot makes f a file of a package under the root that refers to the
// root's types: importPath is the root's import path, pkg its package name,
// and local names the types f declares; every other type, and the runtime's
// names, are the root's (SM08).
func (f *GoFile) SetRoot(importPath, pkg string, local map[string]bool) {
	f.root, f.rootPkg, f.local = importPath, pkg, local
}

// fileItem is one comment line, one blank line, or one declaration.
type fileItem struct {
	comment string
	blank   bool
	decl    ast.Decl
}

// NewFile returns an empty file; Render gives it the layout's package and
// header (SM08).
func NewFile() *GoFile {
	return &GoFile{imports: map[string]bool{}, Uses: map[string]bool{}, aliases: map[string]string{}}
}

// Comment adds one Comment line per argument. Comment lines directly above a
// declaration become its doc Comment.
func (f *GoFile) Comment(lines ...string) {
	for _, line := range lines {
		f.items = append(f.items, fileItem{comment: line})
	}
}

// Line adds a blank Line.
func (f *GoFile) Line() { f.items = append(f.items, fileItem{blank: true}) }

// Add appends a declaration.
func (f *GoFile) Add(d ast.Decl) { f.items = append(f.items, fileItem{decl: d}) }

// Fail records err unless an earlier failure was recorded.
func (f *GoFile) Fail(err error) {
	if f.err == nil {
		f.err = err
	}
}

// Qual returns the qualified identifier name from the package at importPath
// and records the import.
func (f *GoFile) Qual(importPath, name string) ast.Expr {
	f.imports[importPath] = true
	return Dot(path.Base(importPath), name)
}

// File is one generated file: its package's directory under the output
// directory, "" for the root, its name there, and its formatted source.
type File struct {
	Dir  string
	Name string
	Src  []byte
}

// Path is f's path relative to the output directory.
func (f File) Path() string {
	if f.Dir == "" {
		return f.Name
	}
	return f.Dir + "/" + f.Name
}

// Render builds and formats each of builds for m, in order, each in the
// layout's package and under its header, into the root directory, then the
// validation runtime unless the layout's adopter writes it by hand (SM20). It
// returns the first failure, prefixed with the file's name (SM07); a build
// that is nil, or builds no file, is one (row S52).
//
// ctx must not be nil: a nil one is refused before any work (row B18). Render
// checks it on entry, before each file, and before and after each build
// function, a plug-in's callback; a cancellation returns no files and an
// error wrapping ctx's (row B4). A build, the printer and the formatter are
// not interrupted, and once the last file is rendered the result stands.
func Render(ctx context.Context, m *model.Model, l Layout, builds []FileBuild) ([]File, error) {
	if ctx == nil {
		return nil, errors.New("emit: Render: nil context")
	}
	if err := check(ctx, "entry"); err != nil {
		return nil, err
	}
	if !l.HandWrittenRuntime {
		builds = append(slices.Clone(builds), FileBuild{Name: RuntimeFile, Build: func(*model.Model) *GoFile { return RuntimeFileBuild() }})
	}
	files := make([]File, 0, len(builds))
	for _, b := range builds {
		if err := check(ctx, "file"); err != nil {
			return nil, err
		}
		if slices.ContainsFunc(files, func(f File) bool { return f.Name == b.Name }) {
			return nil, fmt.Errorf("%s: two files of the root have this name", b.Name)
		}
		if b.Build == nil {
			return nil, fmt.Errorf("%s: no build function", b.Name)
		}
		if err := check(ctx, "callback"); err != nil {
			return nil, err
		}
		gf := b.Build(m)
		if err := check(ctx, "callback"); err != nil {
			return nil, err
		}
		if gf == nil {
			return nil, fmt.Errorf("%s: the build function built no file", b.Name)
		}
		src, err := formatFile(gf, l)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", b.Name, err)
		}
		files = append(files, File{Name: b.Name, Src: src})
	}
	return files, nil
}

// RenderFile prints and formats f in the layout's package and under its
// header, for a file Render does not build, such as one of a package under
// the root (SM07).
//
// ctx must not be nil: a nil one is refused before any work (row B18). It is
// checked on entry; a cancellation returns no bytes and an error wrapping
// ctx's (rows B4 and B14). The printer and the formatter are not interrupted.
func RenderFile(ctx context.Context, f *GoFile, l Layout) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("emit: RenderFile: nil context")
	}
	if err := check(ctx, "entry"); err != nil {
		return nil, err
	}
	return formatFile(f, l)
}

// formatFile is RenderFile once its context is checked.
func formatFile(f *GoFile, l Layout) ([]byte, error) {
	f.pkg, f.header = l.Package, l.Header
	return f.render()
}

// checkpoint is the cancellation seam of row B4 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md:
// when an in-package test that is not parallel sets it, it is called with the
// name of each point where Render or RenderFile checks its context, just
// before the check.
var checkpoint func(name string)

// check is one point where emit checks ctx, named for the checkpoint seam.
func check(ctx context.Context, name string) error {
	if checkpoint != nil {
		checkpoint(name)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("emit: stopped at %s: %w", name, err)
	}
	return nil
}

// render prints the file and formats it. It returns the first failure
// recorded while the file was built, if any.
func (f *GoFile) render() ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	fset := token.NewFileSet()
	file, err := f.layout(fset)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		return nil, fmt.Errorf("print: %w", err)
	}
	// A second pass parses real positions back, so gofmt rules that depend
	// on them (doc comment reformatting) apply as they do to written source.
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format: %w", err)
	}
	return out, nil
}

// standardImport reports whether importPath is one of the standard library:
// its first element has no dot, which is how goimports tells one from an
// import of another module.
func standardImport(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

// importDecl is the file's import declaration as goimports formats one: the
// standard library's imports, sorted by path, then the others, sorted by
// path. layout.genDecl puts a blank line between the two groups, which gofmt
// alone does not require and goimports does: a file of a package under the
// root imports the root beside the standard library (upstream 0054-PLAN,
// deviation 4).
func (f *GoFile) importDecl() *ast.GenDecl {
	if len(f.imports) == 0 {
		return nil
	}
	d := &ast.GenDecl{Tok: token.IMPORT}
	paths := slices.Sorted(maps.Keys(f.imports))
	for _, standard := range []bool{true, false} {
		for _, p := range paths {
			if standardImport(p) != standard {
				continue
			}
			spec := &ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(p)}}
			if name, ok := f.aliases[p]; ok {
				spec.Name = ID(name)
			}
			d.Specs = append(d.Specs, spec)
		}
	}
	return d
}

// startsOtherImports reports whether specs[i] is the first import of another
// module after one of the standard library, where goimports has a blank
// line.
func startsOtherImports(specs []ast.Spec, i int) bool {
	standard := func(s ast.Spec) bool {
		is, ok := s.(*ast.ImportSpec)
		if !ok {
			return false
		}
		p, err := strconv.Unquote(is.Path.Value)
		return err == nil && standardImport(p)
	}
	if _, ok := specs[i].(*ast.ImportSpec); !ok || i == 0 {
		return false
	}
	return standard(specs[i-1]) && !standard(specs[i])
}

// layout builds the *ast.File and gives every line-starting token a position.
func (f *GoFile) layout(fset *token.FileSet) (*ast.File, error) {
	l := &layout{}
	file := &ast.File{Name: ID(f.pkg)}

	l.doc(DocLines(f.header))
	l.next() // blank line, so the header is not the package doc
	l.at(&file.Package, l.next())
	if imp := f.importDecl(); imp != nil {
		l.next()
		l.genDecl(imp)
		file.Decls = append(file.Decls, imp)
	}
	l.next()

	var pending *ast.CommentGroup
	for _, it := range f.items {
		switch {
		case it.decl != nil:
			setDoc(it.decl, pending)
			pending = nil
			l.decl(it.decl)
			file.Decls = append(file.Decls, it.decl)
		case it.blank:
			pending = nil
			l.next()
		default:
			c := &ast.Comment{Text: CommentText(it.comment)}
			l.at(&c.Slash, l.next())
			if pending == nil {
				pending = &ast.CommentGroup{}
				l.comments = append(l.comments, pending)
			}
			pending.List = append(pending.List, c)
		}
	}

	if l.err != nil {
		return nil, l.err
	}
	if err := l.apply(fset); err != nil {
		return nil, err
	}
	file.Comments = l.comments
	return file, nil
}

func setDoc(d ast.Decl, g *ast.CommentGroup) {
	switch d := d.(type) {
	case *ast.FuncDecl:
		d.Doc = g
	case *ast.GenDecl:
		d.Doc = g
	}
}

// lineBytes is the byte length of a laid-out line, longer than any line the
// generator prints.
//
// Between two positioned tokens go/printer advances its idea of the source
// offset by the bytes it prints, and it flushes a pending comment once that
// offset passes the comment. Lines inside a function body therefore also
// reserve the printed size of the body, so the estimate never reaches the
// doc comment of the next declaration. Offsets stay far below the printer's
// own 1<<30 "no more comments" sentinel.
const lineBytes = 1 << 12

// layout hands out line numbers in output order and records which positions
// get which line. Positions are resolved once the line count is known.
type layout struct {
	line     int
	marks    []mark
	comments []*ast.CommentGroup
	extra    map[int]int // line -> bytes reserved beyond lineBytes
	err      error       // the first failure
}

// reserve adds n bytes to the length of line.
func (l *layout) reserve(line, n int) {
	if l.extra == nil {
		l.extra = map[int]int{}
	}
	l.extra[line] += n
}

// printedSize is the length of n printed without positions.
func printedSize(n ast.Node) (int, error) {
	var buf bytes.Buffer
	if err := format.Node(&buf, token.NewFileSet(), n); err != nil {
		return 0, fmt.Errorf("print %T: %w", n, err)
	}
	return buf.Len(), nil
}

type mark struct {
	pos  *token.Pos
	line int
}

func (l *layout) next() int {
	l.line++
	return l.line
}

func (l *layout) at(p *token.Pos, line int) {
	if p != nil {
		l.marks = append(l.marks, mark{pos: p, line: line})
	}
}

// doc gives each comment of g its own line.
func (l *layout) doc(g *ast.CommentGroup) {
	if g == nil {
		return
	}
	for _, c := range g.List {
		l.at(&c.Slash, l.next())
	}
	l.comments = append(l.comments, g)
}

// apply resolves the recorded positions in a file of fset.
func (l *layout) apply(fset *token.FileSet) error {
	lines := make([]int, l.line+1)
	for i := 1; i < len(lines); i++ {
		lines[i] = lines[i-1] + lineBytes + l.extra[i]
	}
	tf := fset.AddFile("", -1, lines[l.line]+lineBytes)
	if !tf.SetLines(lines) {
		return errors.New("line table rejected")
	}
	for _, m := range l.marks {
		*m.pos = tf.LineStart(m.line)
	}
	return nil
}

func (l *layout) decl(d ast.Decl) {
	switch d := d.(type) {
	case *ast.FuncDecl:
		// Braces on different lines keep go/printer from collapsing a short
		// body onto the signature line.
		size, err := printedSize(d.Body)
		if err != nil && l.err == nil {
			l.err = fmt.Errorf("func %s: %w", d.Name.Name, err)
		}
		line := l.next()
		l.reserve(line, size)
		l.at(&d.Type.Func, line)
		l.at(&d.Body.Lbrace, line)
		l.inline(d, line)
		l.literals(d.Body, size)
		l.at(&d.Body.Rbrace, l.next())
	case *ast.GenDecl:
		l.genDecl(d)
	}
}

func (l *layout) genDecl(d *ast.GenDecl) {
	line := l.next()
	l.at(&d.TokPos, line)
	if d.Lparen.IsValid() || len(d.Specs) != 1 {
		l.at(&d.Lparen, line)
		for i, s := range d.Specs {
			// A grouped constant's doc sits on the lines above it.
			if vs, ok := s.(*ast.ValueSpec); ok {
				l.doc(vs.Doc)
			}
			// A blank line parts the standard library's imports from the
			// others, as goimports has them.
			if startsOtherImports(d.Specs, i) {
				l.next()
			}
			l.spec(s, l.next())
		}
		l.at(&d.Rparen, l.next())
		return
	}
	l.spec(d.Specs[0], line)
}

func (l *layout) spec(s ast.Spec, line int) {
	switch s := s.(type) {
	case *ast.ImportSpec:
		// A named import starts at its name, which the printer reads the
		// spec's line from: without it the blank line before the import of
		// another module is lost.
		if s.Name != nil {
			l.at(&s.Name.NamePos, line)
		}
		l.at(&s.Path.ValuePos, line)
	case *ast.ValueSpec:
		l.at(&s.Names[0].NamePos, line)
	case *ast.TypeSpec:
		l.at(&s.Name.NamePos, line)
		if s.Assign.IsValid() {
			l.at(&s.Assign, line)
		}
		switch t := s.Type.(type) {
		case *ast.StructType:
			l.members(t.Fields, line)
		case *ast.InterfaceType:
			l.members(t.Methods, line)
		}
	}
}

// inline puts on the function's line the positions the printer reads that
// no other rule places: an empty struct in the signature, which then prints
// as struct{}, and the ... of a spread call in the body. A ... left at
// placeholderPos moves the printer back to the first line, and it then
// writes a blank line before the closing brace.
func (l *layout) inline(d *ast.FuncDecl, line int) {
	ast.Inspect(d.Type, func(n ast.Node) bool {
		if st, ok := n.(*ast.StructType); ok && len(st.Fields.List) == 0 {
			l.at(&st.Fields.Opening, line)
			l.at(&st.Fields.Closing, line)
		}
		return true
	})
	ast.Inspect(d.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && c.Ellipsis.IsValid() {
			l.at(&c.Ellipsis, line)
		}
		return true
	})
}

// members puts each struct field or interface method on its own line after
// its doc comment. An empty list stays on the opening line, as struct{}.
func (l *layout) members(list *ast.FieldList, line int) {
	l.at(&list.Opening, line)
	if len(list.List) == 0 {
		l.at(&list.Closing, line)
		return
	}
	for _, fld := range list.List {
		l.doc(fld.Doc)
		fline := l.next()
		if len(fld.Names) > 0 {
			l.at(&fld.Names[0].NamePos, fline)
		} else {
			l.at(firstPos(fld.Type), fline)
		}
	}
	l.at(&list.Closing, l.next())
}

// literals puts the elements of every composite literal with more than one
// element on their own lines. Each line reserves size bytes, the printed
// size of the enclosing body.
func (l *layout) literals(n ast.Node, size int) {
	line := func() int {
		ln := l.next()
		l.reserve(ln, size)
		return ln
	}
	var place func(lit *ast.CompositeLit, open int)
	place = func(lit *ast.CompositeLit, open int) {
		l.at(&lit.Lbrace, open)
		for _, e := range lit.Elts {
			// An element that is itself a broken literal opens on its own
			// line, and a keyed one on its key's line, so no line stays blank.
			if inner, ok := e.(*ast.CompositeLit); ok && inner.Type == nil && len(inner.Elts) > 1 {
				place(inner, line())
				continue
			}
			ln := line()
			l.at(firstPos(e), ln)
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if inner, ok := kv.Value.(*ast.CompositeLit); ok && len(inner.Elts) > 1 {
					place(inner, ln)
					continue
				}
			}
			l.literals(e, size)
		}
		l.at(&lit.Rbrace, line())
	}
	ast.Inspect(n, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || len(lit.Elts) < 2 {
			return true
		}
		place(lit, line())
		return false
	})
}

// firstPos returns the position field of the first token of x, or nil.
func firstPos(x ast.Expr) *token.Pos {
	switch x := x.(type) {
	case *ast.Ident:
		return &x.NamePos
	case *ast.BasicLit:
		return &x.ValuePos
	case *ast.KeyValueExpr:
		return firstPos(x.Key)
	case *ast.UnaryExpr:
		return &x.OpPos
	case *ast.StarExpr:
		return &x.Star
	case *ast.SelectorExpr:
		return firstPos(x.X)
	case *ast.CallExpr:
		return firstPos(x.Fun)
	case *ast.CompositeLit:
		if x.Type != nil {
			return firstPos(x.Type)
		}
		return &x.Lbrace
	default:
		return nil
	}
}
