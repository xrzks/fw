package watcher

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/xrzks/fw/internal/ignore"
	"github.com/xrzks/fw/internal/logger"
)

func newTestLogger() *logger.Logger {
	return logger.New(io.Discard, logger.InfoLevel)
}

func newTestIgnorer() *ignore.Matcher {
	return new(ignore.Matcher)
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
	defer func() { _ = watcher.Close() }()

	logger := newTestLogger()

	count, err := addWatchDir(watcher, dir, dir, new(ignore.Matcher), logger)
	if err != nil {
		t.Fatalf("addWatchDir failed: %v", err)
	}

	if count != 3 {
		t.Errorf("expected 3 directories watched, got %d", count)
	}
}

func TestAddWatchDirMatchesPatternsFromTheRoot(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"cmd/fw", "cmd/out"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watcher.Close() }()
	ignorer := new(ignore.Matcher)
	ignorer.Add([]string{"/fw", "/cmd/out"})

	if _, err := addWatchDir(watcher, root, filepath.Join(root, "cmd"), ignorer, newTestLogger()); err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(root, "cmd"), filepath.Join(root, "cmd/fw")}
	if got := watcher.WatchList(); len(got) != 2 || !slices.Contains(got, want[0]) || !slices.Contains(got, want[1]) {
		t.Errorf("watching %q, want %q", got, want)
	}
}

func TestWatchDirectoryMovedIn(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	runs := filepath.Join(outside, "runs")
	for _, name := range []string{"docs/readme.md", "pkg/sub/a.go"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(outside, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- Watch(ctx, WatchOptions{
			Path: dir, Commands: []string{"echo run >> " + runs}, Extensions: []string{"go"},
			Ignorer: newTestIgnorer(), Logger: newTestLogger(),
		})
	}()
	time.Sleep(200 * time.Millisecond)

	if err := os.Rename(filepath.Join(outside, "docs"), filepath.Join(dir, "docs")); err != nil {
		t.Fatal(err)
	}
	if err := waitForLines(runs, 1, time.Second); err == nil {
		t.Error("ran for a directory without .go files")
	}
	if err := os.Rename(filepath.Join(outside, "pkg"), filepath.Join(dir, "pkg")); err != nil {
		t.Fatal(err)
	}
	if err := waitForLines(runs, 1, 3*time.Second); err != nil {
		t.Error("did not run for a directory with a .go file")
	}
	cancel()
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}

func TestGetPathType(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
	}{
		{name: "file", path: file, want: "file"},
		{name: "directory", path: dir, want: "directory"},
		{name: "missing", path: filepath.Join(dir, "missing"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getPathType(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("getPathType() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("getPathType() = %q, want %q", got, tt.want)
			}
		})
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
	ignorer := new(ignore.Matcher)
	ignorer.Add([]string{"node_modules"})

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
	ignorer := new(ignore.Matcher)
	ignorer.Add([]string{"node_modules"})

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
	_, _ = b.Write([]byte("head"))
	_, _ = b.Write(chunk)
	_, _ = b.Write(chunk)
	_, _ = b.Write([]byte("tail"))

	var out bytes.Buffer
	_, _ = b.WriteTo(&out)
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

func TestRunCommandsOutput(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		showOutput bool
		wantErr    bool
		wantStdout string
		wantStderr string
		hidden     []string
	}{
		{
			name:    "hidden by default",
			command: "echo hidden-out; echo hidden-err >&2",
			hidden:  []string{"hidden-out\n", "hidden-err\n"},
		},
		{
			name:       "shown on failure",
			command:    "echo out-line; echo err-line >&2; exit 1",
			wantErr:    true,
			wantStderr: "out-line\nerr-line\n",
		},
		{
			name:       "shown with show-output",
			command:    "echo shown-out; echo shown-err >&2",
			showOutput: true,
			wantStdout: "shown-out\n",
			wantStderr: "shown-err\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			opts := WatchOptions{Commands: []string{tt.command}, ShowOutput: tt.showOutput, Stdout: &stdout, Stderr: &stderr}
			err := runCommands(context.Background(), opts, fsnotify.Event{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) || !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("got stdout=%q stderr=%q, want %q and %q", stdout.String(), stderr.String(), tt.wantStdout, tt.wantStderr)
			}
			for _, h := range tt.hidden {
				if strings.Contains(stdout.String()+stderr.String(), h) {
					t.Errorf("expected %q to be hidden, got stdout=%q stderr=%q", h, stdout.String(), stderr.String())
				}
			}
			if strings.Contains(stdout.String(), "[1/1]") {
				t.Errorf("progress belongs on stderr, got stdout=%q", stdout.String())
			}
		})
	}
}
