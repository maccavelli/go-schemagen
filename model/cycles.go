package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maccavelli/go-schemagen/load"
)

// cycleError is the refusal of a cycle with no indirection.
type cycleError string

func (e cycleError) Error() string { return string(e) }

// checkAllOfCycles refuses definitions whose allOf entries reach back to
// themselves: such a cycle has no indirection, so no Go type can hold it.
// The error names the cycle's path, starting at its smallest definition name
// (row S45 of docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md,
// row S2's cycle case). A reference through a property, an item or a map
// value is not an allOf edge: it is a recursive Go type, which Build allows.
func checkAllOfCycles(schema *load.Schema) error {
	edges := map[string][]string{}
	for name, def := range schema.Defs {
		if def == nil {
			continue
		}
		for _, part := range def.AllOf {
			if part == nil {
				continue
			}
			if target, ok := strings.CutPrefix(part.Ref, RefPrefix); ok {
				if _, defined := schema.Defs[target]; defined {
					edges[name] = append(edges[name], target)
				}
			}
		}
	}
	if cycle := findCycle(edges); cycle != nil {
		return cycleError(fmt.Sprintf("allOf cycle with no indirection: %s -> %s", strings.Join(cycle, " -> "), cycle[0]))
	}
	return nil
}

// checkUnionCycles refuses a union that reaches itself again with nothing in
// between: through a variant whose type is a definition, or a flattened
// member of an object, each of which decodes the very bytes its owner
// decodes, so the generated decoder would call itself on the same input
// until the stack overflowed. The error names the cycle's path, starting at
// its smallest definition name (row S49). A reference through a property, an
// array item or a map value decodes a part of the input, and builds.
func (m *Model) checkUnionCycles() error {
	edges := map[string][]string{}
	add := func(from string, members []*Member) {
		for _, mb := range members {
			if m.Type(mb.Type) != nil {
				edges[from] = append(edges[from], mb.Type)
			}
		}
	}
	for _, t := range m.Types {
		add(t.Name, t.Members)
		for _, vi := range t.Variants {
			switch {
			case vi.Skip:
			case vi.Inline == nil:
				if m.Type(vi.TypeName) != nil {
					edges[t.Name] = append(edges[t.Name], vi.TypeName)
				}
			default:
				// An inline variant decodes its members from the union's
				// bytes too.
				add(t.Name, vi.Inline.Members)
			}
		}
	}
	if cycle := findCycle(edges); cycle != nil {
		return cycleError(fmt.Sprintf("union cycle with no indirection: %s -> %s", strings.Join(cycle, " -> "), cycle[0]))
	}
	return nil
}

// findCycle returns a cycle of the graph edges, walked in sorted order and
// rotated to start at its smallest name, so the result does not depend on
// where the walk entered it; nil when there is none.
func findCycle(edges map[string][]string) []string {
	const (
		unseen = iota
		onPath
		done
	)
	state := map[string]int{}
	var path []string
	var visit func(name string) []string
	visit = func(name string) []string {
		state[name] = onPath
		path = append(path, name)
		for _, next := range slices.Sorted(slices.Values(edges[name])) {
			switch state[next] {
			case onPath:
				start := slices.Index(path, next)
				return slices.Clone(path[start:])
			case unseen:
				if cycle := visit(next); cycle != nil {
					return cycle
				}
			}
		}
		path = path[:len(path)-1]
		state[name] = done
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(edges)) {
		if state[name] != unseen {
			continue
		}
		if cycle := visit(name); cycle != nil {
			// Rotate the cycle to start at its smallest name, so the error
			// does not depend on where the walk entered it.
			i := slices.Index(cycle, slices.Min(cycle))
			return slices.Concat(cycle[i:], cycle[:i])
		}
	}
	return nil
}
