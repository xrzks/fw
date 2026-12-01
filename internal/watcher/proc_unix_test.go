//go:build unix

package watcher

import (
	"context"
	"io"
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
		done <- runCommands(ctx, WatchOptions{Commands: []string{"sleep 30 & echo $! > " + pidFile + "; wait"}, Stdout: io.Discard, Stderr: io.Discard}, fsnotify.Event{})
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
	case <-done: //nolint:errcheck // the cancelled run's error is irrelevant here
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
