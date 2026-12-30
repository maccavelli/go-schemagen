package model

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/maccavelli/go-schemagen/load"
)

// refChain returns n+1 definitions named prefix00 to prefix<n>, each holding a
// $ref to the next through wrap, so a chain of n hops starts at the first; the
// last is a plain object.
func refChain(prefix string, from, to int, wrap func(ref string) string) map[string]string {
	defs := map[string]string{}
	for i := from; i <= to; i++ {
		name := fmt.Sprintf("%s%02d", prefix, i)
		if i == to {
			defs[name] = `{"type":"object","properties":{"x":{"type":"string"}}}`
			continue
		}
		defs[name] = wrap(fmt.Sprintf("#/$defs/%s%02d", prefix, i+1))
	}
	return defs
}

// viaAllOf and viaAnyOf wrap a reference as one member of an allOf or anyOf.
func viaAllOf(ref string) string { return `{"allOf":[{"$ref":"` + ref + `"}]}` }
func viaAnyOf(ref string) string {
	return `{"anyOf":[{"$ref":"` + ref + `"},{"type":"null"}]}`
}

// inline nests the reference two inline members deep.
func inline(ref string) string {
	return `{"allOf":[{"anyOf":[{"$ref":"` + ref + `"}]}]}`
}

// TestRefHopCap requires a chain of 64 local $ref hops to build and 65 to be
// refused naming the cap, the definition and its pointer; the maximum across
// branches, never the sum; the merged schema of two files checked as one graph;
// the no-indirection cycle refusals and productive recursion to be unchanged;
// the hops of a fan-out DAG to be found by a memoized walk, not one per path;
// and a lower override of Input.MaxRefHops, row B13.
func TestRefHopCap(t *testing.T) {
	build := func(defs map[string]string, hops int) error { return buildHops(t, defs, hops) }
	t.Run("64 builds, 65 is refused", func(t *testing.T) {
		if err := build(refChain("C", 0, 64, viaAnyOf), 0); err != nil {
			t.Errorf("64 hops: %v", err)
		}
		err := build(refChain("C", 0, 65, viaAnyOf), 0)
		if err == nil || !strings.Contains(err.Error(), "#/$defs/C00:") ||
			!strings.Contains(err.Error(), "65 local $ref hops") || !strings.Contains(err.Error(), "cap of 64") {
			t.Errorf("65 hops: %v, want the chain, the cap and #/$defs/C00 named", err)
		}
	})
	t.Run("a union member is a hop, an inline member too", func(t *testing.T) {
		for name, wrap := range map[string]func(string) string{"anyOf": viaAnyOf, "inline": inline} {
			schema := fragmentOf(t, refChain("C", 0, 65, wrap))
			if err := checkRefHops(schema, "", 64); err == nil || !strings.Contains(err.Error(), "65 local $ref hops") {
				t.Errorf("%s: 65 hops: %v, want a refusal", name, err)
			}
			if err := checkRefHops(fragmentOf(t, refChain("C", 0, 64, wrap)), "", 64); err != nil {
				t.Errorf("%s: 64 hops: %v", name, err)
			}
		}
	})
	t.Run("a property starts a new path", func(t *testing.T) {
		// A chain of 40 reached through a property of a chain of 40: 80 hops
		// in all, but two paths of 41 and 40.
		defs := refChain("C", 0, 40, viaAllOf)
		defs["Holder"] = `{"type":"object","properties":{"p":{"$ref":"#/$defs/C00"}}}`
		defs["D"] = `{"type":"object","properties":{"p":{"allOf":[{"$ref":"#/$defs/Holder"}]}}}`
		if err := checkRefHops(fragmentOf(t, defs), "", 64); err != nil {
			t.Errorf("paths through properties were added: %v", err)
		}
		// The property's own $ref is the first hop of its path.
		defs = refChain("C", 0, 64, viaAllOf)
		defs["Holder"] = `{"type":"object","properties":{"p":{"$ref":"#/$defs/C00"}}}`
		err := checkRefHops(fragmentOf(t, defs), "", 64)
		if err == nil || !strings.Contains(err.Error(), "#/$defs/Holder:") || !strings.Contains(err.Error(), "65 local $ref hops") {
			t.Errorf("a property that refs a 64-hop chain: %v, want 65 hops from Holder", err)
		}
	})
	t.Run("a branch counts its longest arm, not the sum", func(t *testing.T) {
		defs := refChain("X", 0, 40, viaAllOf)
		maps.Copy(defs, refChain("Y", 0, 40, viaAllOf))
		defs["R"] = `{"allOf":[{"$ref":"#/$defs/X00"},{"$ref":"#/$defs/Y00"}]}`
		if err := checkRefHops(fragmentOf(t, defs), "", 64); err != nil {
			t.Errorf("two arms of 41 hops each: %v", err)
		}
	})
	t.Run("two files merged are one graph", func(t *testing.T) {
		first := fragmentOf(t, refChain("C", 0, 40, viaAllOf))
		second := fragmentOf(t, refChain("C", 40, 65, viaAllOf))
		first.Defs["C40"] = fragmentOf(t, map[string]string{"C40": viaAllOf("#/$defs/C41")}).Defs["C40"]
		for _, half := range []*load.Schema{first, second} {
			if err := checkRefHops(half, "", 64); err != nil {
				t.Errorf("a half on its own: %v", err)
			}
		}
		merged := &load.Schema{Defs: map[string]*load.Definition{}}
		for _, half := range []*load.Schema{first, second} {
			for name, d := range half.Defs {
				if merged.Defs[name] == nil || name != "C40" {
					merged.Defs[name] = d
				}
			}
		}
		if err := checkRefHops(merged, "", 64); err == nil || !strings.Contains(err.Error(), "65 local $ref hops") {
			t.Errorf("merged: %v, want 65 hops", err)
		}
	})
	t.Run("Input.MaxRefHops lowers the cap", func(t *testing.T) {
		if err := build(refChain("C", 0, 5, viaAnyOf), 5); err != nil {
			t.Errorf("5 hops under a cap of 5: %v", err)
		}
		err := build(refChain("C", 0, 6, viaAnyOf), 5)
		if err == nil || !strings.Contains(err.Error(), "cap of 5") {
			t.Errorf("6 hops under a cap of 5: %v, want the cap of 5 named", err)
		}
		for _, bad := range []int{-1, load.DefaultMaxRefHops + 1} {
			err := build(map[string]string{"A": `{"type":"string"}`}, bad)
			if err == nil || !strings.Contains(err.Error(), "MaxRefHops") || !strings.Contains(err.Error(), "cap of 64") {
				t.Errorf("MaxRefHops %d: %v, want it refused naming the cap", bad, err)
			}
		}
	})
}

// hub returns a definition H that refers to each of n spokes, each of which
// refers back to it.
func hub(n int) map[string]string {
	defs := map[string]string{}
	var members []string
	for i := range n {
		name := fmt.Sprintf("S%03d", i)
		defs[name] = viaAnyOf("#/$defs/H")
		members = append(members, `{"$ref":"#/$defs/`+name+`"}`)
	}
	defs["H"] = `{"anyOf":[` + strings.Join(members, ",") + `,{"type":"null"}]}`
	return defs
}

// arrays returns n levels of arrays around a string: n+1 levels in all.
func arrays(n int) *load.Definition {
	d := &load.Definition{Type: "string"}
	for range n {
		d = &load.Definition{Type: "array", Items: d}
	}
	return d
}

// buildHops builds defs with the cap hops, 0 being the default.
func buildHops(t *testing.T, defs map[string]string, hops int) error {
	t.Helper()
	_, err := Build(context.Background(), Input{Schema: fragmentOf(t, defs), MaxRefHops: hops})
	return err
}

// buildCounted builds defs and counts the runs of the plug-in's Built hook,
// which Build calls once every type is built.
func buildCounted(t *testing.T, defs map[string]string) (int, error) {
	t.Helper()
	built := 0
	_, err := Build(context.Background(), Input{Schema: fragmentOf(t, defs), Plugin: &Plugin{Built: func(*Model) error {
		built++
		return nil
	}}})
	return built, err
}

// TestRefHopCycles requires a cycle to be the cycle refusals' and to use no
// hops, and a reference to a missing or external target to be left to the
// reference check (row B13).
func TestRefHopCycles(t *testing.T) {
	build := func(defs map[string]string, hops int) error { return buildHops(t, defs, hops) }
	t.Run("cycles are the cycle refusals' and use no hops", func(t *testing.T) {
		for name, tt := range map[string]struct {
			defs map[string]string
			want string
		}{
			"allOf": {map[string]string{
				"A": `{"allOf":[{"$ref":"#/$defs/B"}]}`, "B": `{"allOf":[{"$ref":"#/$defs/A"}]}`,
			}, "allOf cycle with no indirection"},
			"union": {map[string]string{
				"U": `{"anyOf":[{"$ref":"#/$defs/U"},{"type":"string"}]}`,
			}, ""},
		} {
			if err := checkRefHops(fragmentOf(t, tt.defs), "", 64); err != nil {
				t.Errorf("%s cycle: the hop walk refused it: %v", name, err)
			}
			err := build(tt.defs, 0)
			if err == nil || strings.Contains(err.Error(), "hops") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s cycle: Build = %v, want its own refusal (%q), no hop refusal", name, err, tt.want)
			}
		}
	})
	t.Run("a group of many definitions is the cycle refusal's, not a hop refusal", func(t *testing.T) {
		// A hub and its spokes refer to each other: the longest true chain is 2
		// hops, and the group's count passes the cap from 65 spokes on.
		for _, spokes := range []int{64, 65, 200} {
			err := build(hub(spokes), 0)
			if err == nil || !strings.Contains(err.Error(), "union cycle with no indirection") || strings.Contains(err.Error(), "hops") {
				t.Errorf("%d spokes: Build = %v, want the union cycle refusal, no hop refusal", spokes, err)
			}
		}
	})
	t.Run("a ring of allOf past the cap is the cycle refusal's", func(t *testing.T) {
		defs := refChain("C", 0, 70, viaAllOf)
		defs["C70"] = viaAllOf("#/$defs/C00")
		err := build(defs, 0)
		if err == nil || !strings.Contains(err.Error(), "allOf cycle with no indirection") || strings.Contains(err.Error(), "hops") {
			t.Errorf("Build = %v, want the allOf cycle refusal, no hop refusal", err)
		}
	})
	t.Run("a count does not depend on definition names", func(t *testing.T) {
		// Two definitions refer to each other, and each starts a chain of its
		// own: 66 hops from one (by way of S00), 61 from the other (by way of
		// T00). The longest, 67 hops, goes from the second through the first.
		// Which of the two is named A must not change the verdict or the count.
		for name, roles := range map[string]struct{ long, short string }{
			"the long tail is A's": {"A", "B"},
			"the long tail is B's": {"B", "A"},
		} {
			defs := refChain("S", 0, 65, viaAnyOf)
			maps.Copy(defs, refChain("T", 0, 60, viaAnyOf))
			defs[roles.long] = `{"anyOf":[{"$ref":"#/$defs/` + roles.short + `"},{"$ref":"#/$defs/S00"}]}`
			defs[roles.short] = `{"anyOf":[{"$ref":"#/$defs/` + roles.long + `"},{"$ref":"#/$defs/T00"}]}`
			schema := fragmentOf(t, defs)
			err := checkRefHops(schema, "", 66)
			if err == nil || !strings.Contains(err.Error(), "#/$defs/A:") || !strings.Contains(err.Error(), "67 local $ref hops") {
				t.Errorf("%s: cap 66: %v, want 67 hops from A", name, err)
			}
			if err := checkRefHops(schema, "", 67); err != nil {
				t.Errorf("%s: cap 67: %v", name, err)
			}
		}
	})
	t.Run("recursion through a property, an item and a map value builds", func(t *testing.T) {
		defs := map[string]string{
			"Node": `{"type":"object","properties":{"next":{"$ref":"#/$defs/Node"},` +
				`"kids":{"type":"array","items":{"$ref":"#/$defs/Node"}},` +
				`"byName":{"type":"object","additionalProperties":{"$ref":"#/$defs/Node"}}}}`,
		}
		if err := build(defs, 0); err != nil {
			t.Errorf("recursive type: %v", err)
		}
	})
	t.Run("an external or missing target is left to the reference check", func(t *testing.T) {
		defs := map[string]string{"A": `{"allOf":[{"$ref":"other.json#/$defs/B"},{"$ref":"#/$defs/Missing"}]}`}
		if err := checkRefHops(fragmentOf(t, defs), "", 64); err != nil {
			t.Errorf("hop walk: %v", err)
		}
		if err := build(defs, 0); err == nil || strings.Contains(err.Error(), "hops") {
			t.Errorf("Build = %v, want the reference refusal", err)
		}
	})
}

// TestRefHopGroups requires the chain refusal of a schema with no group of
// definitions to come before any build work, and that of a schema with a group
// to give way to a cycle refusal and to nothing else, whatever the definitions
// are named (row B13).
func TestRefHopGroups(t *testing.T) {
	build := func(defs map[string]string, hops int) error { return buildHops(t, defs, hops) }
	t.Run("recursion through properties is no group and is refused before any build work", func(t *testing.T) {
		defs := refChain("C", 0, 65, viaAnyOf)
		defs["A"] = `{"type":"object","properties":{"b":{"$ref":"#/$defs/B"}}}`
		defs["B"] = `{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}}}`
		built, err := buildCounted(t, defs)
		if err == nil || !strings.Contains(err.Error(), "65 local $ref hops") {
			t.Errorf("Build = %v, want the hop refusal", err)
		}
		if built != 0 {
			t.Errorf("Built ran %d times, want the refusal before any build work", built)
		}
		// The hook does observe a schema with a group, which is built first.
		if built, _ := buildCounted(t, hub(65)); built != 1 {
			t.Errorf("Built ran %d times for a group, want 1", built)
		}
	})
	t.Run("a definition that refers to itself is no group", func(t *testing.T) {
		defs := refChain("C", 0, 65, viaAnyOf)
		defs["U"] = `{"anyOf":[{"$ref":"#/$defs/U"},{"type":"null"}]}`
		err := build(defs, 0)
		if err == nil || !strings.Contains(err.Error(), "65 local $ref hops") {
			t.Errorf("Build = %v, want the hop refusal", err)
		}
	})
	t.Run("a group whose build fails for another reason keeps the hop refusal", func(t *testing.T) {
		// A and B are a group, and Z names no definition, so building fails
		// with no cycle found.
		defs := map[string]string{
			"A": `{"anyOf":[{"$ref":"#/$defs/B"},{"type":"null"}]}`,
			"B": `{"anyOf":[{"$ref":"#/$defs/A"},{"type":"null"}]}`,
			"Z": `{"type":"object","properties":{"p":{"$ref":"#/$defs/Missing"}}}`,
		}
		if err := build(defs, 0); err == nil || !strings.Contains(err.Error(), "Missing") {
			t.Fatalf("without the chain: Build = %v, want the missing reference", err)
		}
		maps.Copy(defs, refChain("C", 0, 65, viaAnyOf))
		err := build(defs, 0)
		if err == nil || !strings.Contains(err.Error(), "65 local $ref hops") || strings.Contains(err.Error(), "Missing") {
			t.Errorf("Build = %v, want the hop refusal", err)
		}
	})
	t.Run("a group is found whatever the refused chain is named", func(t *testing.T) {
		// The chain sorts before the hub (C) or after it and its spokes (Z).
		for _, prefix := range []string{"C", "Z"} {
			defs := refChain(prefix, 0, 65, viaAnyOf)
			maps.Copy(defs, hub(3))
			err := build(defs, 0)
			if err == nil || !strings.Contains(err.Error(), "union cycle with no indirection") || strings.Contains(err.Error(), "hops") {
				t.Errorf("chain %s: Build = %v, want the union cycle refusal", prefix, err)
			}
		}
	})
}

// TestRefHopFanOut requires the hops of a fan-out DAG to be found by a walk that
// visits each definition once. It is not parallel: it reads a counter every
// walk adds to.
func TestRefHopFanOut(t *testing.T) {
	t.Run("a fan-out DAG is walked once per definition", func(t *testing.T) {
		defs := map[string]string{}
		const levels = 20
		for i := range levels + 1 {
			for _, side := range []string{"a", "b"} {
				name := fmt.Sprintf("L%02d%s", i, side)
				if i == levels {
					defs[name] = `{"type":"object","properties":{"x":{"type":"string"}}}`
					continue
				}
				defs[name] = fmt.Sprintf(`{"allOf":[{"$ref":"#/$defs/L%02da"},{"$ref":"#/$defs/L%02db"}]}`, i+1, i+1)
			}
		}
		schema := fragmentOf(t, defs)
		before := refWalkVisits.Load()
		if err := checkRefHops(schema, "", 64); err != nil {
			t.Fatal(err)
		}
		if visits := refWalkVisits.Load() - before; visits >= 1000 {
			t.Errorf("%d visits for 2^20 paths, want fewer than 1,000", visits)
		}
		if err := checkRefHops(schema, "", levels-1); err == nil || !strings.Contains(err.Error(), "20 local $ref hops") {
			t.Errorf("a cap of 19: %v, want the 20-hop chain refused", err)
		}
	})
}

// chainOf returns a definition that holds n levels in all, the definition
// being level 1: an object whose one property is an array nested to fit.
func chainOf(n int) *load.Definition {
	return &load.Definition{Type: "object", Properties: map[string]*load.Definition{"p": arrays(n - 2)}}
}

// TestEscapePointerAllocations requires a key with nothing to escape to cost
// no allocation, the case of nearly every property and definition name the
// walks of Build meet, and the two escapes to be RFC 6901's. It is not
// parallel: testing.AllocsPerRun forbids it.
func TestEscapePointerAllocations(t *testing.T) {
	var got string
	if n := testing.AllocsPerRun(100, func() { got = escapePointer("plainName") }); n != 0 || got != "plainName" {
		t.Errorf("a plain key: %v allocations, %q; want none", n, got)
	}
	if got := escapePointer("a/b~c~1"); got != "a~1b~0c~01" {
		t.Errorf("escapes: %q", got)
	}
}

// TestBuildInputBounds requires Build to refuse a Go pointer cycle among
// Definition values with the cycle message, and subschema nesting past 128
// levels with the depth message and the path; to build 128 levels and a
// definition shared by two parents; to check a shared subtree reached again
// deeper; and to do so before any other work (row B16).
func TestBuildInputBounds(t *testing.T) {
	t.Parallel()
	build := func(defs map[string]*load.Definition) error {
		_, err := Build(context.Background(), Input{Schema: &load.Schema{Defs: defs}})
		return err
	}
	t.Run("a cycle through each subschema keyword", func(t *testing.T) {
		t.Parallel()
		for name, link := range map[string]func(d *load.Definition){
			"items":                 func(d *load.Definition) { d.Items = d },
			"if":                    func(d *load.Definition) { d.If = d },
			"then":                  func(d *load.Definition) { d.Then = d },
			"not":                   func(d *load.Definition) { d.Not = d },
			"additionalProperties":  func(d *load.Definition) { d.AdditionalProperties = d },
			"unevaluatedProperties": func(d *load.Definition) { d.UnevaluatedProperties = d },
			"properties":            func(d *load.Definition) { d.Properties = map[string]*load.Definition{"k": d} },
			"anyOf":                 func(d *load.Definition) { d.AnyOf = []*load.Definition{{Type: "string"}, d} },
			"oneOf":                 func(d *load.Definition) { d.OneOf = []*load.Definition{d} },
			"allOf":                 func(d *load.Definition) { d.AllOf = []*load.Definition{d} },
		} {
			d := &load.Definition{Type: "object"}
			link(d)
			err := build(map[string]*load.Definition{"S": d})
			if err == nil || !strings.Contains(err.Error(), "subschema cycle") || strings.Contains(err.Error(), "levels deep") ||
				!strings.Contains(err.Error(), "#/$defs/S/") {
				t.Errorf("%s: %v, want the cycle message naming a path under /$defs/S", name, err)
			}
		}
	})
	t.Run("a cycle back to an ancestor", func(t *testing.T) {
		t.Parallel()
		top := &load.Definition{Type: "object"}
		mid := &load.Definition{Type: "object", Properties: map[string]*load.Definition{"back": top}}
		top.Properties = map[string]*load.Definition{"mid": mid}
		err := build(map[string]*load.Definition{"S": top})
		if err == nil || !strings.Contains(err.Error(), "#/$defs/S/properties/mid/properties/back: subschema cycle") {
			t.Errorf("%v, want the cycle at /$defs/S/properties/mid/properties/back", err)
		}
	})
	t.Run("128 levels build, 129 are refused with the path", func(t *testing.T) {
		t.Parallel()
		if err := build(map[string]*load.Definition{"S": chainOf(128)}); err != nil {
			t.Errorf("128 levels: %v", err)
		}
		err := build(map[string]*load.Definition{"S": chainOf(129)})
		want := "#/$defs/S/properties/p" + strings.Repeat("/items", 127) + ": subschemas are nested more than 128 levels deep"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("129 levels: %v, want %q", err, want)
		}
	})
	t.Run("one definition shared by two properties is a DAG", func(t *testing.T) {
		t.Parallel()
		shared := &load.Definition{Type: "string"}
		s := &load.Definition{Type: "object", Properties: map[string]*load.Definition{"a": shared, "b": shared}}
		if err := build(map[string]*load.Definition{"S": s}); err != nil {
			t.Errorf("shared: %v", err)
		}
	})
	t.Run("a shared subtree reached again deeper is checked there", func(t *testing.T) {
		t.Parallel()
		// x holds 3 levels. Reached as property a (level 2) it is fine; as the
		// end of m items under property b it sits at level 2+m, so its deepest
		// level is m+4: 128 for m=124, 129 for m=125.
		for _, tt := range []struct {
			m  int
			ok bool
		}{{124, true}, {125, false}} {
			x := arrays(2)
			deep := x
			for range tt.m {
				deep = &load.Definition{Type: "array", Items: deep}
			}
			s := &load.Definition{Type: "object", Properties: map[string]*load.Definition{"a": x, "b": deep}}
			err := build(map[string]*load.Definition{"S": s})
			if tt.ok && err != nil {
				t.Errorf("m=%d: %v", tt.m, err)
			}
			if !tt.ok && (err == nil || !strings.Contains(err.Error(), "levels deep") || !strings.Contains(err.Error(), "#/$defs/S/properties/b/items")) {
				t.Errorf("m=%d: %v, want the depth refusal under /properties/b", tt.m, err)
			}
		}
	})
	t.Run("nil members and boolean schemas are leaves", func(t *testing.T) {
		t.Parallel()
		var yes load.Definition
		if err := yes.UnmarshalJSON([]byte("true")); err != nil {
			t.Fatal(err)
		}
		s := &load.Definition{Type: "object",
			Properties: map[string]*load.Definition{"nilProp": nil, "yes": &yes},
			AnyOf:      []*load.Definition{nil, &yes}}
		if err := checkBuildInput(&load.Schema{Defs: map[string]*load.Definition{"S": s, "Nil": nil}}, ""); err != nil {
			t.Errorf("checkBuildInput = %v, want nil", err)
		}
	})
	t.Run("it runs before the reference check", func(t *testing.T) {
		t.Parallel()
		d := &load.Definition{Type: "array"}
		d.Items = d
		err := build(map[string]*load.Definition{"A": d, "B": {Ref: "#/$defs/Missing"}})
		if err == nil || !strings.Contains(err.Error(), "subschema cycle") {
			t.Errorf("%v, want the cycle, not the dangling reference", err)
		}
	})
	t.Run("a loaded document at the depth cap builds", func(t *testing.T) {
		t.Parallel()
		inner := `{"type":"string"}`
		for range 123 {
			inner = `{"type":"array","items":` + inner + `}`
		}
		doc := `{"$defs":{"S":{"type":"object","properties":{"p":` + inner + `}}}}`
		s, err := load.ParseSchema(context.Background(), []byte(doc), nil)
		if err != nil {
			t.Fatalf("a document at the loader's depth cap: %v", err)
		}
		if _, err := Build(context.Background(), Input{Schema: s}); err != nil {
			t.Errorf("Build of a 125-level loaded chain: %v", err)
		}
	})
}
