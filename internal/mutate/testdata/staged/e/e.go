// Package e has no tests; d's test is its only check, so its mutants have
// no stage 1.
package e

// Neg reports whether n is negative.
func Neg(n int) bool { return n < 0 }
