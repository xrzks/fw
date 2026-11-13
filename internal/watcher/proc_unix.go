//go:build unix

package watcher

import (
	"os/exec"
	"syscall"
	"time"
)

// killGrace is how long a command gets to exit after SIGTERM before its
// process group is sent SIGKILL.
const killGrace = 5 * time.Second

// setProcessGroup runs the command in its own process group so that
// cancellation terminates the whole tree (e.g. the binary started by
// `go run`), not just the shell.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		pgid := -cmd.Process.Pid
		time.AfterFunc(killGrace, func() { _ = syscall.Kill(pgid, syscall.SIGKILL) })
		return syscall.Kill(pgid, syscall.SIGTERM)
	}
	cmd.WaitDelay = killGrace + time.Second
}
