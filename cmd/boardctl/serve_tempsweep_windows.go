//go:build windows

package main

import "syscall"

// processAlive reports whether a process with the given pid exists right
// now (windows): OpenProcess with PROCESS_QUERY_LIMITED_INFORMATION; a zero
// handle means no such process. The multiarch release builds
// windows/amd64 (go build only, no windows test runner), so this must
// compile standalone: plain syscall + kernel32, no external modules.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	const processQueryLimitedInformation = 0x0400
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	open, closeFn := kernel32.NewProc("OpenProcess"), kernel32.NewProc("CloseHandle")
	handle, _, _ := open.Call(uintptr(processQueryLimitedInformation), 0, uintptr(pid))
	if handle == 0 {
		return false // no such process
	}
	_, _, _ = closeFn.Call(handle)
	return true
}
