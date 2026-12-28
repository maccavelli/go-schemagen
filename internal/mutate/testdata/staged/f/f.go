// Package f has no tests and no package imports it: no test binary holds
// it, so its mutants survive with no go test run.
package f

// Zero reports whether n is 0.
func Zero(n int) bool { return n == 0 }
