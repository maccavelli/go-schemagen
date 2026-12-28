// Package g has no tests, and no test binary holds it: only h, which has no
// tests either, imports it. go test compiles both, so a mutant of g that does
// not compile is invalid, found by the build of stage 0 (row F04).
package g

// Clamp returns n, or 0 when n is negative. Its break made a continue does
// not compile.
func Clamp(n int) int {
	switch {
	case n < 0:
		return 0
	default:
		break
	}
	return n
}

// Next returns n + 1. Its mutant compiles, and no test checks it: it survives
// stage 0, with no go test run.
func Next(n int) int { return n + 1 }

// Size is a constant h's array length needs to be above 4. Its mutant, 4 - 1,
// compiles in g and breaks only h, its importer.
const Size = 4 + 1
