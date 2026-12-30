package acpemit

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpload"
	"github.com/maccavelli/go-schemagen/internal/parity/acp/acpmodel"
	"github.com/maccavelli/go-schemagen/load"
	"github.com/maccavelli/go-schemagen/model"
)

// TestOutboundErrors requires a typed outbound method's doc to name the errors
// its gates, its checks and the connection return, and only those, in lines
// of at most 76 characters (0024-PLAN-documentation.md, A6).
func TestOutboundErrors(t *testing.T) {
	t.Parallel()
	const (
		notInit   = "an error wrapping ErrNotInitialized until initialize completes"
		capErr    = "a *CapabilityError when what initialize agreed"
		termAuth  = "ErrTerminalAuthMethod"
		advAuth   = "ErrUnadvertisedAuthMethod"
		version   = "a *ProtocolVersionError when params ask for a version"
		valid     = "a *ValidationError when params break the schema"
		conn      = "a *RequestError wrapping context.Cause(ctx) when ctx ends, ErrPeerDisconnected or ErrConnectionClosed"
		answer    = "the peer's error answer as a *RequestError."
		gatedResp = "A response that breaks the schema or what initialize agreed returns an error wrapping *ValidationError or *CapabilityError"
		plainResp = "A response that breaks the schema returns an error wrapping *ValidationError,"
		undecoded = "one that does not decode a *RequestError."
		versionAn = "An answer with another protocol version returns a *ProtocolVersionError."
	)
	every := []string{notInit, capErr, termAuth, advAuth, version, valid, conn, answer, gatedResp, plainResp, undecoded, versionAn}
	for _, tt := range []struct {
		name  string
		mi    acpmodel.Method
		gated bool
		auth  authGates
		want  []string
	}{
		{"a gated notification", acpmodel.Method{Notif: "CancelNotification"}, true, authGates{},
			[]string{notInit, capErr, valid, conn}},
		{"a gated request with no result", acpmodel.Method{}, true, authGates{},
			[]string{notInit, capErr, valid, conn, answer}},
		{"a gated request", acpmodel.Method{HasResult: true}, true, authGates{},
			[]string{notInit, capErr, valid, conn, answer, gatedResp, undecoded}},
		{"a terminal-auth request", acpmodel.Method{HasResult: true}, true, authGates{terminal: true},
			[]string{notInit, capErr, termAuth, valid, conn, answer, gatedResp, undecoded}},
		{"an authenticate request", acpmodel.Method{HasResult: true}, true, authGates{terminal: true, advertised: true},
			[]string{notInit, capErr, termAuth, advAuth, valid, conn, answer, gatedResp, undecoded}},
		{"initialize", acpmodel.Method{HasResult: true, Initializes: true}, true, authGates{},
			[]string{version, valid, conn, answer, gatedResp, undecoded, versionAn}},
		{"an ungated request", acpmodel.Method{HasResult: true}, false, authGates{},
			[]string{valid, conn, answer, plainResp, undecoded}},
		{"an ungated notification", acpmodel.Method{Notif: "N"}, false, authGates{},
			[]string{valid, conn}},
	} {
		lines := outboundErrors(&tt.mi, tt.gated, tt.auth)
		for _, l := range lines {
			if len(l) > 76 {
				t.Errorf("%s: line of %d characters: %q", tt.name, len(l), l)
			}
		}
		text := strings.Join(lines, " ")
		for _, phrase := range every {
			if want := slices.Contains(tt.want, phrase); strings.Contains(text, phrase) != want {
				t.Errorf("%s: names %q: %v, want %v\n%s", tt.name, phrase, !want, want, text)
			}
		}
		if tt.mi.Notif != "" && !strings.HasSuffix(text, "or the write's error when writing fails.") {
			t.Errorf("%s: a notification's errors end %q", tt.name, text)
		}
	}
}

// TestListOf requires one item alone and the last of several after "; and".
func TestListOf(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		items []string
		want  string
	}{
		{[]string{"a"}, "a"},
		{[]string{"a", "b"}, "a; and b"},
		{[]string{"a", "b or c", "d"}, "a; b or c; and d"},
	} {
		if got := listOf(tt.items); got != tt.want {
			t.Errorf("listOf(%q) = %q, want %q", tt.items, got, tt.want)
		}
	}
}

// TestVariantDocsNameTheDiscriminator renders a union with two variants that
// have a value, a catch-all and a key-less variant, and a union whose
// key-less variant may also be named by a present value, and requires each
// variant type's doc to keep its first line and to carry discDoc's sentence
// as its second paragraph, or no such sentence
// (0056-PLAN-bring-the-docs-current-and-keep-them-current.md, phase 4b).
func TestVariantDocsNameTheDiscriminator(t *testing.T) {
	t.Parallel()
	var schema load.Schema
	if err := json.Unmarshal([]byte(`{"$defs":{
		"U":{"description":"A union.","anyOf":[
			{"title":"a","description":"The a variant.","type":"object","required":["kind"],
				"properties":{"kind":{"type":"string","const":"a"},"x":{"type":"string"}}},
			{"title":"b","type":"object","required":["kind"],"properties":{"kind":{"type":"string","const":"b"}}},
			{"title":"other","type":"object","required":["kind"],"properties":{"kind":{"type":"string","description":"Another kind."}},
				"not":{"anyOf":[{"type":"object","required":["kind"],"properties":{"kind":{"type":"string","const":"a"}}},
					{"type":"object","required":["kind"],"properties":{"kind":{"type":"string","const":"b"}}}]}},
			{"title":"none","description":"No kind.","type":"object","properties":{"kind":{"type":"null"}}}]},
		"V":{"anyOf":[
			{"title":"c","type":"object","required":["kind"],"properties":{"kind":{"type":"string","const":"c"}}},
			{"title":"plain","type":"object","properties":{"kind":{"type":"null"}}}]}}}`), &schema); err != nil {
		t.Fatal(err)
	}
	m, err := acpmodel.Build(context.Background(), acpmodel.Input{Meta: &acpload.Meta{}, Schema: &schema})
	if err != nil {
		t.Fatal(err)
	}
	f := emit.NewFile()
	emit.SchemaDef(f, m.Type("U"))
	emit.SchemaDef(f, m.Type("V"))
	emit.DecodeHelperFuncs(f)
	docs := typeDocs(t, mustRender(t, f))
	const absent = `Its Kind field holds the "kind" discriminator, which the schema leaves absent or null for this variant.`
	variants := 0
	for _, u := range []*model.Type{m.Type("U"), m.Type("V")} {
		for _, vi := range u.Variants {
			variants++
			doc, ok := docs[vi.TypeName]
			if !ok {
				t.Fatalf("no type %s in the output", vi.TypeName)
			}
			paras := strings.Split(strings.TrimSpace(doc), "\n\n")
			if !strings.HasPrefix(paras[0], vi.TypeName+" is the ") {
				t.Errorf("%s: doc does not start with its name and place: %q", vi.TypeName, doc)
			}
			want := ""
			switch {
			case vi.DiscValue != "":
				want = `Its Kind field holds the "kind" discriminator, which the schema fixes at "` + vi.DiscValue + `".`
			case vi.KeyLess && u.CatchAll >= 0:
				want = absent
			}
			if want == "" {
				if strings.Contains(doc, "discriminator, which") {
					t.Errorf("%s: doc has a discriminator sentence: %q", vi.TypeName, doc)
				}
				continue
			}
			if len(paras) < 2 || strings.Join(strings.Fields(paras[1]), " ") != want {
				t.Errorf("%s: second paragraph is not %q:\n%s", vi.TypeName, want, doc)
			}
		}
	}
	if variants != 6 {
		t.Errorf("the unions have %d variants, want 6", variants)
	}
}

// TestNegotiationDocNamesItsFields requires Negotiation's doc to keep its
// first line and to name Request and Response, each as a word, so each field
// counts as documented by its type's comment
// (0056-PLAN-bring-the-docs-current-and-keep-them-current.md, phase 4b).
func TestNegotiationDocNamesItsFields(t *testing.T) {
	t.Parallel()
	doc := typeDocs(t, rendered(t, renamedProtocol(t))["types_gen.go"])["Negotiation"]
	if !strings.HasPrefix(doc, "Negotiation is ") {
		t.Errorf("Negotiation's doc does not start with its name: %q", doc)
	}
	for _, field := range []string{"Request", "Response"} {
		if !slices.Contains(strings.FieldsFunc(doc, func(r rune) bool { return !isIdentRune(r) }), field) {
			t.Errorf("Negotiation's doc does not name %s as a word: %q", field, doc)
		}
	}
}
