package model

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/maccavelli/go-schemagen/load"
)

// maxSubschemaDepth is S43's nesting number, as Build applies it to a schema
// no loader produced: each subschema level costs at least one JSON level, so
// no loaded document reaches it (row B16 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
const maxSubschemaDepth = load.DefaultMaxDepth

// refWalkVisits counts the definitions the $ref-hop walk looks at, edge by
// edge. It is a test seam: a fan-out of references that a walk of every path
// would visit two million times is visited a few hundred times.
var refWalkVisits atomic.Int64

// refHopCap returns the cap on a chain of $ref hops that an Input asks for,
// zero being the default, or an error naming the limit and its cap.
func refHopCap(asked int) (int, error) {
	switch {
	case asked == 0:
		return load.DefaultMaxRefHops, nil
	case asked < 0 || asked > load.DefaultMaxRefHops:
		return 0, fmt.Errorf("MaxRefHops is %d; it must be from 1 to its cap of %d, or 0 for the cap", asked, load.DefaultMaxRefHops)
	}
	return asked, nil
}

// children returns the subschemas of d in the order the bounds walks take
// them, with the JSON Pointer segment that leads to each: items,
// additionalProperties, not, unevaluatedProperties, if, then, the properties
// in name order, then the members of anyOf, oneOf and allOf. Nil ones are
// left out.
func children(d *load.Definition) (defs []*load.Definition, segs []string) {
	add := func(c *load.Definition, seg string) {
		if c != nil {
			defs, segs = append(defs, c), append(segs, seg)
		}
	}
	add(d.Items, "/"+kwItems)
	add(d.AdditionalProperties, "/"+kwAdditional)
	add(d.Not, "/"+kwNot)
	add(d.UnevaluatedProperties, "/"+kwUnevaluated)
	add(d.If, "/if")
	add(d.Then, "/then")
	for _, k := range slices.Sorted(maps.Keys(d.Properties)) {
		add(d.Properties[k], "/"+kwProperties+"/"+escapePointer(k))
	}
	for _, kw := range []struct {
		name string
		list []*load.Definition
	}{{kwAnyOf, d.AnyOf}, {kwOneOf, d.OneOf}, {kwAllOf, d.AllOf}} {
		for i, c := range kw.list {
			add(c, "/"+kw.name+"/"+strconv.Itoa(i))
		}
	}
	return defs, segs
}

// boundsWalk checks the shape of a schema no loader produced (row B16).
type boundsWalk struct {
	file   string
	onPath map[*load.Definition]bool
	// done holds, for each definition whose subtree was walked, the number of
	// levels it holds, itself included, so a shared subtree reached again
	// deeper is still checked against the depth on the current path.
	done map[*load.Definition]int
	path []string
}

// checkInput bounds the input of Build before any other work: the cap on $ref
// hops it asks for, a missing schema, then the shape of the schema (row B16)
// and its chains of hops (row B13). A chain refusal of a schema with a group of
// definitions is a *hopError that the cycle refusals come before.
func checkInput(in Input) error {
	hops, err := refHopCap(in.MaxRefHops)
	if err != nil {
		return err
	}
	if in.Schema == nil {
		return errNoSchema
	}
	if err := checkBuildInput(in.Schema, in.File); err != nil {
		return err
	}
	return checkRefHops(in.Schema, in.File, hops)
}

// checkBuildInput refuses, before Build does any other work, a pointer cycle
// among Definition values and subschema nesting past maxSubschemaDepth on one
// path, naming where. A definition shared by two parents is no cycle. The
// definition itself is level 1.
func checkBuildInput(schema *load.Schema, file string) error {
	w := &boundsWalk{file: file, onPath: map[*load.Definition]bool{}, done: map[*load.Definition]int{}}
	for _, name := range slices.Sorted(maps.Keys(schema.Defs)) {
		w.path = []string{"/$defs/" + escapePointer(name)}
		if _, err := w.visit(schema.Defs[name], 1); err != nil {
			return err
		}
	}
	return nil
}

// here is the position of the node being visited.
func (w *boundsWalk) here() string { return w.file + "#" + strings.Join(w.path, "") }

// visit checks d, which is at the given level of the current path, and
// returns the number of levels its subtree holds. The cycle check comes before
// the depth check, so a cycle reports itself and not the depth it would reach.
func (w *boundsWalk) visit(d *load.Definition, level int) (int, error) {
	if d == nil {
		return 0, nil
	}
	if w.onPath[d] {
		return 0, fmt.Errorf("%s: subschema cycle: this definition is its own ancestor", w.here())
	}
	if h, ok := w.done[d]; ok {
		if level+h-1 > maxSubschemaDepth {
			return 0, w.tooDeep()
		}
		return h, nil
	}
	if level > maxSubschemaDepth {
		return 0, w.tooDeep()
	}
	w.onPath[d] = true
	height := 1
	kids, segs := children(d)
	for i, c := range kids {
		w.path = append(w.path, segs[i])
		h, err := w.visit(c, level+1)
		if err != nil {
			return 0, err
		}
		w.path = w.path[:len(w.path)-1]
		height = max(height, 1+h)
	}
	delete(w.onPath, d)
	w.done[d] = height
	return height, nil
}

// tooDeep is the refusal for nesting past maxSubschemaDepth at the current
// position.
func (w *boundsWalk) tooDeep() error {
	return fmt.Errorf("%s: subschemas are nested more than %d levels deep", w.here(), maxSubschemaDepth)
}

// hopWalk counts the $ref hops of chains of references (row B13). It takes
// the definitions that reach one another as one group (a strongly connected
// component), so a count does not depend on the order the walk meets them in,
// which definition names would decide.
type hopWalk struct {
	schema *load.Schema
	// order numbers the definitions as they are met, and low is the lowest
	// number each reaches; stack holds those whose group is not yet closed.
	order, low map[*load.Definition]int
	stack      []*load.Definition
	// hops holds the longest chain that starts at a definition, once its group
	// is closed.
	hops map[*load.Definition]int
	// grouped records that some group holds more than one referenced
	// definition, so its count may be only an upper bound and the group may be
	// a cycle with no indirection.
	grouped bool
}

// hopError is the refusal of a chain of hops past the cap. grouped is true
// when the schema has a group of definitions that refer to one another, so the
// cycle refusals are to be tried first.
type hopError struct {
	msg     string
	grouped bool
}

func (e *hopError) Error() string { return e.msg }

// hop is an edge of the walk: to a definition, by a $ref or as a member of a
// composition.
type hop struct {
	to  *load.Definition
	ref bool
}

// edges returns the edges of d on the same instance.
func (w *hopWalk) edges(d *load.Definition) []hop {
	var out []hop
	if name, ok := strings.CutPrefix(d.Ref, RefPrefix); ok {
		if target := w.schema.Defs[name]; target != nil {
			out = append(out, hop{target, true})
		}
	}
	for _, list := range [][]*load.Definition{d.AllOf, d.AnyOf, d.OneOf} {
		for _, c := range list {
			if c != nil {
				out = append(out, hop{to: c})
			}
		}
	}
	return out
}

// checkRefHops refuses a definition from which a chain of local $ref hops
// longer than limit starts, naming the definition and the cap; of several, the
// first in definition name order. A hop is a $ref to a definition of $defs on
// one path through the same instance: the $ref of a definition or of a member
// of its allOf, anyOf or oneOf, and on from the definition it names. Entering a
// property, an item or a map value starts a new path, whose own $ref is its
// first hop. A branch counts as the longest of its arms, not the sum.
// Definitions that refer back to one another are one group, and a path takes
// each referenced definition of a group once, so a cycle does not use up hops:
// the no-indirection cycle refusals own that case, and the refusal says whether
// there is a group, for Build to try them first. A reference to a missing or
// foreign target is left to checkRefs.
func checkRefHops(schema *load.Schema, file string, limit int) error {
	w := &hopWalk{schema: schema, order: map[*load.Definition]int{}, low: map[*load.Definition]int{}, hops: map[*load.Definition]int{}}
	seen := map[*load.Definition]bool{}
	var refusal *hopError
	// Every definition is walked, past the first refusal, so that grouped does
	// not depend on definition names.
	for _, name := range slices.Sorted(maps.Keys(schema.Defs)) {
		if n := w.longestFrom(schema.Defs[name], seen); n > limit && refusal == nil {
			refusal = &hopError{msg: fmt.Sprintf("%s: a chain of %d local $ref hops starts here, past the cap of %d",
				definitionSite(file, name), n, limit)}
		}
	}
	if refusal == nil {
		return nil
	}
	refusal.grouped = w.grouped
	return refusal
}

// longestFrom returns the longest chain that starts at d or at any
// definition under it, each node being the start of a path of its own; seen
// holds the nodes already taken, so a shared one is taken once.
func (w *hopWalk) longestFrom(d *load.Definition, seen map[*load.Definition]bool) int {
	if d == nil || seen[d] {
		return 0
	}
	seen[d] = true
	longest := w.chain(d)
	kids, _ := children(d)
	for _, c := range kids {
		longest = max(longest, w.longestFrom(c, seen))
	}
	return longest
}

// chain returns the longest chain of hops that starts at d.
func (w *hopWalk) chain(d *load.Definition) int {
	if d == nil {
		return 0
	}
	if _, met := w.order[d]; !met {
		w.connect(d)
	}
	return w.hops[d]
}

// connect is Tarjan's walk from d: it closes each group after every group the
// group leads to, and so knows their counts.
func (w *hopWalk) connect(d *load.Definition) {
	refWalkVisits.Add(1)
	n := len(w.order) + 1
	w.order[d], w.low[d] = n, n
	at := len(w.stack)
	w.stack = append(w.stack, d)
	for _, e := range w.edges(d) {
		refWalkVisits.Add(1)
		if _, met := w.order[e.to]; !met {
			w.connect(e.to)
			w.low[d] = min(w.low[d], w.low[e.to])
		} else if _, closed := w.hops[e.to]; !closed {
			w.low[d] = min(w.low[d], w.order[e.to])
		}
	}
	if w.low[d] == n {
		w.close(w.stack[at:])
		w.stack = w.stack[:at]
	}
}

// close gives every definition of group its count: the hops a path can take
// inside the group, one for each definition referred to within it but the one
// it is at, then the longest way out.
func (w *hopWalk) close(group []*load.Definition) {
	in := make(map[*load.Definition]bool, len(group))
	for _, d := range group {
		in[d] = true
	}
	inside := map[*load.Definition]bool{}
	out := 0
	for _, d := range group {
		for _, e := range w.edges(d) {
			switch {
			case in[e.to]:
				if e.ref {
					inside[e.to] = true
				}
			case e.ref:
				out = max(out, 1+w.hops[e.to])
			default:
				out = max(out, w.hops[e.to])
			}
		}
	}
	w.grouped = w.grouped || len(inside) > 1
	n := max(len(inside)-1, 0) + out
	for _, d := range group {
		w.hops[d] = n
	}
}
