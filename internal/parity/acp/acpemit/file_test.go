package acpemit

import (
	"go/ast"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
)

// TestNestedLiteralLayout requires a composite literal whose elements are
// composite literals, or keyed composite literals, to print without blank
// lines, as gofmt writes it.
func TestNestedLiteralLayout(t *testing.T) {
	t.Parallel()
	f := emit.NewFile()
	pair := func(a, b string) ast.Expr {
		return emit.Composite(nil, emit.KV(emit.ID("A"), emit.Str(a)), emit.KV(emit.ID("B"), emit.Str(b)))
	}
	f.Add(emit.Function("f", emit.FuncType(nil, emit.Param("", emit.SliceOf(emit.ID("T")))), emit.Ret(emit.Composite(emit.SliceOf(emit.ID("T")),
		pair("1", "2"),
		emit.Composite(nil, emit.KV(emit.ID("A"), emit.Str("3")), emit.KV(emit.ID("C"), emit.Composite(emit.SliceOf(emit.ID("T")), pair("4", "5"), pair("6", "7")))),
	))))
	want := `func f() []T {
	return []T{
		{
			A: "1",
			B: "2",
		},
		{
			A: "3",
			C: []T{
				{
					A: "4",
					B: "5",
				},
				{
					A: "6",
					B: "7",
				},
			},
		},
	}
}
`
	if got := mustRender(t, f); !strings.HasSuffix(got, want) {
		t.Errorf("rendered:\n%s\nwant it to end with:\n%s", got, want)
	}
}

// TestCommentTextAlwaysComments requires every comment line, a description's
// included, to be a line comment, so a line that starts with a comment marker
// stays text: no code, no directive (0019-PLAN-behaviour-fixes.md, G1).
func TestCommentTextAlwaysComments(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                     "//",
		"A paint.":             "// A paint.",
		"// already a comment": "// // already a comment",
		"/* x */ func Injected() int { return 42 }": "// /* x */ func Injected() int { return 42 }",
		"//go:generate echo directive":              "// //go:generate echo directive",
		"//line other.go:1":                         "// //line other.go:1",
	} {
		if got := emit.CommentText(in); got != want {
			t.Errorf("commentText(%q) = %q, want %q", in, got, want)
		}
	}

	f := emit.NewFile()
	f.Comment("A paint.", "/* x */ func Injected() int { return 42 }", "//go:generate echo directive")
	f.Add(emit.TypeDecl("Paint", &ast.StructType{Fields: emit.Fields()}))
	out := mustRender(t, f)
	for _, bad := range []string{"\n/* x */", "\n//go:generate", "\nfunc Injected"} {
		if strings.Contains(out, bad) {
			t.Errorf("rendered %q as source:\n%s", strings.TrimSpace(bad), out)
		}
	}
}
