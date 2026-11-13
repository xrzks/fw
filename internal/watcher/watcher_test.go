package watcher

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/log"
	"github.com/fsnotify/fsnotify"
	"github.com/xrzks/fw/internal/ignore"
)

func newTestLogger() *log.Logger {
	logger := log.New(os.Stderr)
	logger.SetLevel(log.InfoLevel)
	return logger
}

func newTestIgnorer() *ignore.Matcher {
	return ignore.New(nil)
}

func TestWatchDetectsFileChange(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(file, []byte("initial"), 0o644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(file, []byte("modified"), 0o644); err != nil {
		t.Fatalf("failed to modify test file: %v", err)
	}

	err := waitForFile(marker, 3*time.Second)
	if err != nil {
		t.Fatalf("command did not execute after file change: %v", err)
	}

	cancel()

	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func TestWatchDetectsNewFile(t *testing.T) {
	dir := t.TempDir()

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	newFile := filepath.Join(dir, "newfile.txt")
	if err := os.WriteFile(newFile, []byte("new"), 0o644); err != nil {
		t.Fatalf("failed to create new file: %v", err)
	}

	err := waitForFile(marker, 3*time.Second)
	if err != nil {
		t.Fatalf("command did not execute after new file created: %v", err)
	}

	cancel()

	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func TestWatchInvalidPath(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := Watch(ctx, WatchOptions{Path: "/nonexistent/path/that/does/not/exist", Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	if err == nil {
		t.Error("expected error for invalid path")
	}
}

func TestWatchContextCancellation(t *testing.T) {
	dir := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: []string{"echo test"}, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Watch returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not stop after context cancellation")
	}
}

func TestGetPathTypeFile(t *testing.T) {
	file, err := os.CreateTemp("", "testfile")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	defer os.Remove(file.Name())

	pt, err := getPathType(file.Name())
	if err != nil {
		t.Fatalf("getPathType failed: %v", err)
	}
	if pt != "file" {
		t.Errorf("expected file, got %q", pt)
	}
}

func TestGetPathTypeDir(t *testing.T) {
	dir := t.TempDir()

	pt, err := getPathType(dir)
	if err != nil {
		t.Fatalf("getPathType failed: %v", err)
	}
	if pt != "directory" {
		t.Errorf("expected directory, got %q", pt)
	}
}

func TestWatchRecursiveDetectsNestedFileChange(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("failed to create nested dirs: %v", err)
	}

	nestedFile := filepath.Join(sub, "deep.txt")
	if err := os.WriteFile(nestedFile, []byte("initial"), 0o644); err != nil {
		t.Fatalf("failed to create nested file: %v", err)
	}

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(nestedFile, []byte("modified"), 0o644); err != nil {
		t.Fatalf("failed to modify nested file: %v", err)
	}

	err := waitForFile(marker, 3*time.Second)
	if err != nil {
		t.Fatalf("command did not execute after nested file change: %v", err)
	}

	cancel()

	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func TestWatchRecursiveDetectsNewDirectory(t *testing.T) {
	dir := t.TempDir()

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	newDir := filepath.Join(dir, "subdir")
	if err := os.Mkdir(newDir, 0o755); err != nil {
		t.Fatalf("failed to create new directory: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	newFile := filepath.Join(newDir, "file.txt")
	if err := os.WriteFile(newFile, []byte("hello"), 0o644); err != nil {
		t.Fatalf("failed to create file in new directory: %v", err)
	}

	err := waitForFile(marker, 3*time.Second)
	if err != nil {
		t.Fatalf("command did not execute after file change in newly created directory: %v", err)
	}

	cancel()

	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func TestAddWatchDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatalf("failed to create nested dirs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a", "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatalf("failed to create watcher: %v", err)
	}
	defer watcher.Close()

	logger := newTestLogger()

	count, err := addWatchDir(watcher, dir, ignore.New(nil), logger)
	if err != nil {
		t.Fatalf("addWatchDir failed: %v", err)
	}

	if count != 3 {
		t.Errorf("expected 3 directories watched, got %d", count)
	}
}

func TestGetPathTypeInvalid(t *testing.T) {
	_, err := getPathType("/nonexistent/path")
	if err == nil {
		t.Error("expected error for invalid path")
	}
}

func TestMatchExtension(t *testing.T) {
	tests := []struct {
		name       string
		fileName   string
		extensions []string
		want       bool
	}{
		{"no extensions matches all", "foo.go", nil, true},
		{"empty extensions matches all", "foo.go", []string{}, true},
		{"exact match with dot", "foo.go", []string{".go"}, true},
		{"match without dot", "foo.go", []string{"go"}, true},
		{"case insensitive", "foo.Go", []string{".go"}, true},
		{"no match", "foo.go", []string{".rs"}, false},
		{"multiple extensions match", "foo.go", []string{".rs", ".go"}, true},
		{"multiple extensions no match", "foo.go", []string{".rs", ".py"}, false},
		{"no extension file", "Makefile", []string{".go"}, false},
		{"no extension file nil filter", "Makefile", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extSet := normalizeExtensions(tt.extensions)
			if got := matchExtension(tt.fileName, extSet); got != tt.want {
				t.Errorf("matchExtension(%q, %v) = %v, want %v", tt.fileName, tt.extensions, got, tt.want)
			}
		})
	}
}

func TestWatchExtensionFilter(t *testing.T) {
	dir := t.TempDir()
	goFile := filepath.Join(dir, "test.go")
	txtFile := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(goFile, []byte("initial"), 0o644); err != nil {
		t.Fatalf("failed to create go file: %v", err)
	}
	if err := os.WriteFile(txtFile, []byte("initial"), 0o644); err != nil {
		t.Fatalf("failed to create txt file: %v", err)
	}

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Extensions: []string{".go"}, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(txtFile, []byte("modified"), 0o644); err != nil {
		t.Fatalf("failed to modify txt file: %v", err)
	}

	time.Sleep(1 * time.Second)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("command should not have run for .txt file when filtering by .go")
	}

	if err := os.WriteFile(goFile, []byte("modified"), 0o644); err != nil {
		t.Fatalf("failed to modify go file: %v", err)
	}

	if err := waitForFile(marker, 3*time.Second); err != nil {
		t.Fatalf("command did not execute for .go file: %v", err)
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func TestWatchIgnoredFileSkipped(t *testing.T) {
	dir := t.TempDir()
	ignoredDir := filepath.Join(dir, "node_modules", "pkg")
	if err := os.MkdirAll(ignoredDir, 0o755); err != nil {
		t.Fatalf("failed to create ignored dir: %v", err)
	}

	ignoredFile := filepath.Join(ignoredDir, "index.js")
	if err := os.WriteFile(ignoredFile, []byte("initial"), 0o644); err != nil {
		t.Fatalf("failed to create ignored file: %v", err)
	}

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}
	ignorer := ignore.New([]string{"node_modules"})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Ignorer: ignorer, Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	if err := os.WriteFile(ignoredFile, []byte("modified"), 0o644); err != nil {
		t.Fatalf("failed to modify ignored file: %v", err)
	}

	time.Sleep(1 * time.Second)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("command should not have run for ignored file")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func TestWatchIgnoredNewDirectorySkipped(t *testing.T) {
	dir := t.TempDir()

	marker := filepath.Join(dir, "ran")
	commands := []string{"touch " + marker}
	ignorer := ignore.New([]string{"node_modules"})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Ignorer: ignorer, Logger: newTestLogger()})
	}()

	time.Sleep(200 * time.Millisecond)

	newDir := filepath.Join(dir, "node_modules", "pkg")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatalf("failed to create new dir: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	newFile := filepath.Join(newDir, "index.js")
	if err := os.WriteFile(newFile, []byte("hello"), 0o644); err != nil {
		t.Fatalf("failed to create file in ignored dir: %v", err)
	}

	time.Sleep(1 * time.Second)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("command should not have run for file in ignored directory")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
}

func waitForFile(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return os.ErrNotExist
}

func TestWatchRestartRunsOnStartAndRestarts(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(t.TempDir(), "runs")
	commands := []string{"echo run >> " + out + " && sleep 30"}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{Path: dir, Commands: commands, Restart: true, Ignorer: newTestIgnorer(), Logger: newTestLogger()})
	}()

	if err := waitForLines(out, 1, 2*time.Second); err != nil {
		t.Fatalf("command did not run on startup: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := waitForLines(out, 2, 3*time.Second); err != nil {
		t.Fatalf("command was not restarted after change: %v", err)
	}

	start := time.Now()
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Watch returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("shutdown took %v, running command was not stopped", elapsed)
	}
}

func waitForLines(path string, n int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && strings.Count(string(data), "\n") >= n {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return os.ErrNotExist
}

func TestTailBufferKeepsTail(t *testing.T) {
	var b tailBuffer
	chunk := bytes.Repeat([]byte("x"), maxCapturedOutput)
	b.Write([]byte("head"))
	b.Write(chunk)
	b.Write(chunk)
	b.Write([]byte("tail"))

	var out bytes.Buffer
	b.WriteTo(&out)
	if !b.truncated {
		t.Error("expected buffer to be truncated")
	}
	if strings.Contains(out.String(), "head") {
		t.Error("expected earliest output to be dropped")
	}
	if !strings.HasSuffix(out.String(), "tail") {
		t.Error("expected latest output to be kept")
	}
}

// captureOutput runs fn with os.Stdout and os.Stderr redirected and returns
// what was written to them.
func captureOutput(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	dir := t.TempDir()
	outFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	errFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outFile, errFile
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()

	fn()

	outFile.Close()
	errFile.Close()
	o, _ := os.ReadFile(outFile.Name())
	e, _ := os.ReadFile(errFile.Name())
	return string(o), string(e)
}

func TestRunCommandsHidesOutputByDefault(t *testing.T) {
	stdout, stderr := captureOutput(t, func() {
		if err := runCommands(context.Background(), []string{"echo hidden-out; echo hidden-err >&2"}, fsnotify.Event{}, false, false); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if strings.Contains(stdout+stderr, "hidden-out\n") || strings.Contains(stdout+stderr, "hidden-err\n") {
		t.Errorf("expected command output to be hidden, got stdout=%q stderr=%q", stdout, stderr)
	}
}

func TestRunCommandsShowsOutputOnFailure(t *testing.T) {
	_, stderr := captureOutput(t, func() {
		if err := runCommands(context.Background(), []string{"echo out-line; echo err-line >&2; exit 1"}, fsnotify.Event{}, false, false); err == nil {
			t.Error("expected error")
		}
	})
	if !strings.Contains(stderr, "out-line\nerr-line\n") {
		t.Errorf("expected failed command output on stderr, got %q", stderr)
	}
}

func TestRunCommandsShowOutput(t *testing.T) {
	stdout, stderr := captureOutput(t, func() {
		runCommands(context.Background(), []string{"echo shown-out; echo shown-err >&2"}, fsnotify.Event{}, false, true)
	})
	if !strings.Contains(stdout, "shown-out\n") || !strings.Contains(stderr, "shown-err\n") {
		t.Errorf("expected command output to be shown, got stdout=%q stderr=%q", stdout, stderr)
	}
}
