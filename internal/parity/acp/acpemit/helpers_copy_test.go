package acpemit

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
)

func mustRender(t *testing.T, f *emit.GoFile) string {
	t.Helper()
	out, err := emit.RenderFile(context.Background(), f, Layout)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// registryEntries returns, for each element of the slice the named function
// of src returns, the string and bool values of its keyed fields.
func registryEntries(t *testing.T, src, fn string) []map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "schema_gen_test.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn {
			continue
		}
		lit := fd.Body.List[0].(*ast.ReturnStmt).Results[0].(*ast.CompositeLit)
		for _, e := range lit.Elts {
			entry := map[string]string{}
			for _, kvx := range e.(*ast.CompositeLit).Elts {
				kv := kvx.(*ast.KeyValueExpr)
				key := kv.Key.(*ast.Ident).Name
				switch v := kv.Value.(type) {
				case *ast.BasicLit:
					entry[key], _ = strconv.Unquote(v.Value)
				case *ast.Ident:
					entry[key] = v.Name
				case *ast.IndexExpr:
					entry[key] = v.Index.(*ast.Ident).Name
				case *ast.CompositeLit:
					entry[key] = strconv.Itoa(len(v.Elts))
				}
			}
			out = append(out, entry)
		}
		return out
	}
	t.Fatalf("schema_gen_test.go has no func %s", fn)
	return nil
}

// withRuntimeStub returns file with the parsed runtimeStub beside it.
func withRuntimeStub(t *testing.T, fset *token.FileSet, file *ast.File) []*ast.File {
	t.Helper()
	stub, err := parser.ParseFile(fset, "runtime_stub.go", runtimeStub, 0)
	if err != nil {
		t.Fatal(err)
	}
	return []*ast.File{file, stub}
}

// typeDocs returns the doc comment text of each type declared in src.
func typeDocs(t *testing.T, src string) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "src.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string]string{}
	for _, d := range file.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, s := range g.Specs {
				docs[s.(*ast.TypeSpec).Name.Name] = g.Doc.Text()
			}
		}
	}
	return docs
}

// methodsOf returns the names of the methods declared on recv in src.
func methodsOf(t *testing.T, src, recv string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "schema_gen_test.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && fd.Recv.List[0].Type.(*ast.Ident).Name == recv {
			out = append(out, fd.Name.Name)
		}
	}
	return out
}

// isIdentRune reports whether r can be part of a Go identifier.
func isIdentRune(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// negotiationField and pendingField match the two fields as gofmt aligns them.
var (
	negotiationField = regexp.MustCompile(`\tnegotiation +atomic\.Pointer\[Negotiation\]\n`)
	pendingField     = regexp.MustCompile(`\tpending +pendingRequests\n`)
	// initializeGuard matches the agent's guard on initialize, set to the
	// model's initialize constant between building its connection and
	// starting it (0049-MADR-remediate-the-2026-11-01-debugging-pass.md, R2).
	initializeGuard = regexp.MustCompile(`asc\.conn = buildConnection\(asc\.handleWithExtensions, peerInput, peerOutput, opts\.\.\.\)\n` +
		`\tasc\.conn\.guardInitialize = AgentMethod\w+\n\tif aware, ok := agent\.\(AgentConnAware\); ok \{`)
)

// runtimeStub declares the names of errors.go that generated Validate
// methods refer to, for output type-checked without the runtime files
// (0015-PLAN-validate-absolute-protocol-paths.md, step 3).
const runtimeStub = `package acp

type ValidationRule string

const (
	RuleAbsolutePath  ValidationRule = "absolutePath"
	RuleMinLength     ValidationRule = "minLength"
	RuleMinimum       ValidationRule = "minimum"
	RuleMaximum       ValidationRule = "maximum"
	RuleOneVariant    ValidationRule = "oneVariant"
	RuleOneMember     ValidationRule = "oneMember"
	RuleExcludedValue ValidationRule = "excludedValue"
	RuleEnum          ValidationRule = "enum"
	RuleMinItems      ValidationRule = "minItems"
)

type validation struct {
	abs    func(string) bool
	closed bool
}

type ValidationError struct {
	Type, Field string
	Value       any
	Rule        ValidationRule
	msg         string
}

func (e *ValidationError) Error() string { return e.msg }
`
