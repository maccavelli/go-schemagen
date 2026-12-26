package emit

import (
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/model"
)

// TestTypeDoc requires a type's doc to open with the line that names its
// place, before the description, unless the description already starts with
// the name (0024-PLAN-documentation.md, A7).
func TestTypeDoc(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		doc  []string
		want []string
	}{
		{"no description", nil, []string{"Foo is the Foo schema definition."}},
		{"a description", []string{"Says what.", "More."}, []string{"Foo is the Foo schema definition.", "", "Says what.", "More."}},
		{"named already", []string{"Foo holds things."}, []string{"Foo holds things."}},
		{"a longer name", []string{"Foobar holds things."}, []string{"Foo is the Foo schema definition.", "", "Foobar holds things."}},
	} {
		if got := typeDoc("Foo", "the Foo schema definition", tt.doc); !slices.Equal(got, tt.want) {
			t.Errorf("%s: typeDoc = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestWrapDoc requires lines that hold the text's words in order, each of at
// most 76 characters unless it is one longer word, and each as full as the
// next line's first word allows.
func TestWrapDoc(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("word ", 40) + "a-single-word-longer-than-seventy-six-characters-" + strings.Repeat("x", 40) + " end."
	lines := WrapDoc(text)
	for i, l := range lines {
		if len(l) > 76 && strings.Contains(l, " ") {
			t.Errorf("line of %d characters: %q", len(l), l)
		}
		if i+1 < len(lines) && len(l)+1+len(strings.Fields(lines[i+1])[0]) <= 76 {
			t.Errorf("line %d could hold the next word: %q", i, l)
		}
	}
	if got := strings.Join(lines, " "); got != strings.Join(strings.Fields(text), " ") {
		t.Errorf("wrapDoc lost words: %q", got)
	}
	if got := WrapDoc("short"); !slices.Equal(got, []string{"short"}) {
		t.Errorf("wrapDoc(short) = %q", got)
	}
}

// TestDiscDoc requires the sentence about a variant's discriminator field to
// name the field, the JSON key and the value the schema fixes, or, for a
// key-less variant of a union with a catch-all, to say the schema leaves it
// absent or null; and no sentence for any other variant
// (0056-PLAN-bring-the-docs-current-and-keep-them-current.md, phase 4b).
func TestDiscDoc(t *testing.T) {
	t.Parallel()
	inline := &model.Inline{Fields: []*model.Field{{Key: "kind", Name: "Kind"}, {Key: "x", Name: "X"}}}
	withCatchAll := &model.Type{DiscKey: "kind", DiscField: "Kind", CatchAll: 1}
	noCatchAll := &model.Type{DiscKey: "kind", DiscField: "Kind", CatchAll: -1}
	const (
		fixed  = `Its Kind field holds the "kind" discriminator, which the schema fixes at "a".`
		absent = `Its Kind field holds the "kind" discriminator, which the schema leaves absent or null for this variant.`
	)
	for _, tt := range []struct {
		name string
		t    *model.Type
		vi   *model.Variant
		want string
	}{
		{"a value", noCatchAll, &model.Variant{Inline: inline, DiscValue: "a",
			ConstPairs: [][2]string{{"kind", "a"}}, ConstFields: []string{"Kind"}}, fixed},
		{"a value after another constant", noCatchAll, &model.Variant{Inline: inline, DiscValue: "a",
			ConstPairs: [][2]string{{"aaa", "z"}, {"kind", "a"}}, ConstFields: []string{"Aaa", "Kind"}}, fixed},
		{"a value no string field holds", noCatchAll, &model.Variant{Inline: inline, DiscValue: "a",
			ConstPairs: [][2]string{{"kind", "a"}}}, ""},
		{"a variant with a $ref", noCatchAll, &model.Variant{DiscValue: "a",
			ConstPairs: [][2]string{{"kind", "a"}}, ConstFields: []string{"Kind"}}, ""},
		{"key-less, in a union with a catch-all", withCatchAll, &model.Variant{Inline: inline, KeyLess: true}, absent},
		{"key-less, in a union without one", noCatchAll, &model.Variant{Inline: inline, KeyLess: true}, ""},
		{"key-less, without the field", withCatchAll, &model.Variant{KeyLess: true,
			Inline: &model.Inline{Fields: []*model.Field{{Key: "x", Name: "X"}}}}, ""},
		{"the catch-all", withCatchAll, &model.Variant{Inline: inline}, ""},
		{"a union without a discriminator", &model.Type{CatchAll: -1}, &model.Variant{Inline: inline}, ""},
	} {
		if got := strings.Join(discDoc(tt.t, tt.vi), " "); got != tt.want {
			t.Errorf("%s: discDoc = %q, want %q", tt.name, got, tt.want)
		}
	}
}
