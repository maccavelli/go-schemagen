// Package b imports a; the fixture's tests name it with -last.
package b

import "example.com/s/a"

// Small reports whether n is below a's limit.
func Small(n int) bool { return a.Limit(n) }
