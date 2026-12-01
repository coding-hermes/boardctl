//go:build !windows

package main

import "syscall"

// processAlive reports whether a process with the given pid exists right
// now (unix): a signal 0 probe. ESRCH = no such process (dead); any other
// error (EPERM: exists but not ours; a different signal failure) counts as
// ALIVE — the sweep must never delete a tree it cannot prove is orphaned.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	switch syscall.Kill(pid, 0) {
	case nil:
		return true
	case syscall.ESRCH:
		return false
	default:
		return true
	}
}
