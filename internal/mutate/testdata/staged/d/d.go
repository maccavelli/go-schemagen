// Package d imports e, which has no tests of its own.
package d

import "example.com/s/e"

// Below reports whether n is negative.
func Below(n int) bool { return e.Neg(n) }
