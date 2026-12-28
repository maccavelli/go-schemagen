//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// getDiskFreeSpaceEx is kernel32's GetDiskFreeSpaceExW.
var getDiskFreeSpaceEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// diskFree returns the bytes the calling user may still write on the volume
// holding path (row F29 of 0003-MADR-fast-mutation-runs.md).
func diskFree(path string) (uint64, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var free uint64
	ok, _, callErr := getDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), 0, 0) //nolint:gosec // G103: the Win32 call takes pointers.
	if ok == 0 {
		return 0, callErr
	}
	return free, nil
}
