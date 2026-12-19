//go:build !windows

package daemon

import "syscall"

// killProcessTree kills the session's process group. go-pty starts the child
// as a session leader, so its pid is also its process group id.
func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
