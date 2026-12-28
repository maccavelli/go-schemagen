// Package x is the mutated package of the interrupt fixture (row F14 of
// 0003-MADR-fast-mutation-runs.md); y's tests are its stage 2.
package x

// Ready reports whether n is positive. Its mutant makes x's test block.
func Ready(n int) bool { return n > 0 }

// Zero reports whether n is 0. No test checks it, so stage 1 passes.
func Zero(n int) bool { return n == 0 }
