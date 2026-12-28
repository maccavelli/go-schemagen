//go:build darwin || linux

package main

import "syscall"

// diskFree returns the bytes an unprivileged process may still write on the
// volume holding path (row F29 of 0003-MADR-fast-mutation-runs.md).
func diskFree(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return widen(st.Bavail) * widen(st.Bsize), nil
}

// widen returns a Statfs_t count as uint64; the fields' types differ between
// operating systems and architectures (Bsize is int32 on linux/386 and
// linux/arm), and none is negative.
func widen[T ~int32 | ~int64 | ~uint32 | ~uint64](v T) uint64 {
	return uint64(v)
}
