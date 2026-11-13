//go:build !unix

package watcher

import "os/exec"

func setProcessGroup(cmd *exec.Cmd) {}
