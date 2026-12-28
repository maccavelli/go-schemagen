// Package h has no tests and imports g, which has none either.
package h

import "example.com/s/g"

// room has a length that is not negative only while g.Size is above 4.
var room [g.Size - 4]struct{}

// Step returns the next number after n, clamped.
func Step(n int) int { return g.Next(g.Clamp(n)) }
