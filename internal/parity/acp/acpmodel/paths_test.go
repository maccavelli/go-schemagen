package acpmodel

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/model"
)

// TestAbsolutePathRules requires a rule to check its property in each shape,
// in the definition's type and in an inline variant built from it through
// allOf, and to be skipped where the schema lacks its definition or property
// (0015-PLAN-validate-absolute-protocol-paths.md, step 4).
func TestAbsolutePathRules(t *testing.T) {
	t.Parallel()
	p := &Protocol{AbsolutePaths: []model.PathRule{
		pathRule("Req", "cwd"), pathRule("Req", "dirs"), pathRule("Req", "opt"), pathRule("Diff", "path"),
		pathRule("Absent", "x"), pathRule("Req", "missing"),
	}}
	m, err := Build(context.Background(), Input{Meta: &acpload.Meta{}, Schema: schemaOf(t, pathDefs), Protocol: p})
	if err != nil {
		t.Fatal(err)
	}
	var applied []string
	for _, pp := range m.AbsolutePaths {
		applied = append(applied, pp.Type+"."+pp.Property)
	}
	if want := []string{"Req.cwd", "Req.dirs", "Req.opt", "Diff.path"}; !slices.Equal(applied, want) {
		t.Errorf("rules applied %v, want %v", applied, want)
	}
	got := absolutePathChecks(m)
	want := map[string][]string{
		"Req":         {"Cwd/value", "Dirs/slice", "Opt/pointer"},
		"Diff":        {"Path/value"},
		"ContentDiff": {"Path/value"},
	}
	for name, w := range want {
		if c := got[name]; !slices.Equal(c, w) {
			t.Errorf("%s: absolute-path checks %v, want %v", name, c, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("absolute-path checks in %v, want only %v", got, want)
	}
	if !m.Validates("Diff") || !m.Validates("ContentDiff") {
		t.Error("a type whose only check is a path check does not validate")
	}
}

// TestAbsolutePathRuleRefusals requires Build to refuse a rule on a property
// that is not a string, an optional string, or an array of strings, and the
// table to refuse an incomplete or repeated rule.
func TestAbsolutePathRuleRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		rules []model.PathRule
		want  []string
	}{
		{"integer", []model.PathRule{pathRule("Req", "n")}, []string{"Req.n", "an absolute-path rule needs a string"}},
		{"enum", []model.PathRule{pathRule("Req", "e")}, []string{"Req.e", "an absolute-path rule needs a string"}},
		{"array of integers", []model.PathRule{pathRule("Req", "ns")}, []string{"Req.ns", "an absolute-path rule needs a string"}},
		{"no source", []model.PathRule{{Definition: "Req", Property: "cwd"}}, []string{`absolute-path rule "Req"."cwd"`, "needs a definition, a property, and a source"}},
		{"no property", []model.PathRule{{Definition: "Req", Source: "s"}}, []string{"needs a definition, a property, and a source"}},
		{"two rules", []model.PathRule{pathRule("Req", "cwd"), pathRule("Req", "cwd")}, []string{"absolute-path rule Req.cwd", "two rules"}},
	} {
		_, err := Build(context.Background(), Input{Meta: &acpload.Meta{}, Schema: schemaOf(t, pathDefs), Protocol: &Protocol{AbsolutePaths: tt.rules}})
		if err == nil {
			t.Errorf("%s: Build accepted the table", tt.name)
			continue
		}
		for _, w := range tt.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: error %q does not contain %q", tt.name, err, w)
			}
		}
	}
}
