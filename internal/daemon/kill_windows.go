//go:build windows

package daemon

import (
	"os/exec"
	"strconv"
	"syscall"
)

// killProcessTree terminates the process and its children with taskkill,
// which is part of Windows. The caller also kills the top-level process
// directly as a fallback.
func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}
