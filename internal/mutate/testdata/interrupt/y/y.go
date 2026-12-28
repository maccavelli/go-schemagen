// Package y imports x: its tests are stage 2 of x's mutants.
package y

import "example.com/i/x"

// Positive reports whether n is positive.
func Positive(n int) bool { return x.Ready(n) }
