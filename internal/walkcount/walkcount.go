// Package walkcount counts the token walks the loader makes, one per input
// walked. It is a test seam, kept out of the public API: the tests of load and
// of the in-tree plug-in read how many walks an input costs (row B9 of
// docs/decisions/0005-MADR-public-engine-fidelity-confinement-and-bounds.md).
package walkcount

import "sync/atomic"

var walks atomic.Int64

// Add counts one walk.
func Add() { walks.Add(1) }

// Load returns how many walks this process has made. A test reads it before
// and after a run, so it cannot be read in a test that runs in parallel with
// others.
func Load() int64 { return walks.Load() }
