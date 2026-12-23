//go:build !windows

package hive

import (
	"os/exec"
	"syscall"
)

// prepare puts the child in its own group so cancel stops its children too.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
