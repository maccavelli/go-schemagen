// Package a is the mutated package of the staged-run fixture (rows F01 to
// F12 of 0003-MADR-fast-mutation-runs.md). Its own tests are stage 1; c's
// external test imports b, which imports a, so c's tests are stage 2; b is
// the package the tests name with -last, stage 3.
package a

// Pos reports whether n is positive. a's own test checks it, so its mutant
// is killed in stage 1.
func Pos(n int) bool { return n > 0 }

// Limit reports whether n is below 10. Only b's test checks it, so its
// mutant is killed in stage 3 alone.
func Limit(n int) bool { return n < 10 }

// Next returns n + 1. a's own test checks it, and b's test counts with it
// until 5, which its mutant never reaches: a kill in stage 1 and a hang in
// stage 3.
func Next(n int) int { return n + 1 }

// Spin counts n down to 0. Its mutant counts up and never ends: a hang in
// stage 1.
func Spin(n int) int {
	for n > 0 {
		n = n - 1
	}
	return n
}

// Clamp returns n, or 0 when n is negative. Its break made a continue does
// not compile: invalid in stage 1.
func Clamp(n int) int {
	switch {
	case n < 0:
		return 0
	default:
		break
	}
	return n
}

// Even reports whether n is even. No test checks it, so its mutant survives
// every stage.
func Even(n int) bool { return n%2 == 0 }
