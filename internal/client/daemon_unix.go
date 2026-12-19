//go:build !windows

package client

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// startDaemon launches a detached copy of trm in its own session. Standard
// streams are redirected so the daemon does not keep the caller's terminal
// open.
func startDaemon(exe, logPath string) error {
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devNull.Close()

	cmd := exec.Command(exe, "__daemon")
	cmd.Dir = filepath.Dir(logPath)
	cmd.Env = os.Environ()
	cmd.Stdin = devNull
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
