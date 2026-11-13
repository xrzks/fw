//go:build unix

package watcher

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestRunCommandsKillsProcessGroupOnCancel(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- runCommands(ctx, []string{"sleep 30 & echo $! > " + pidFile + "; wait"}, fsnotify.Event{}, false, false)
	}()

	if err := waitForFile(pidFile, 2*time.Second); err != nil {
		t.Fatalf("command did not start: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("bad pid %q: %v", data, err)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("runCommands did not return after cancel")
	}

	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("background child survived cancellation")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
