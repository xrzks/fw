package watcher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/xrzks/fw/internal/ignore"
	"github.com/xrzks/fw/internal/logger"
)

const debounceMs = 500

type WatchOptions struct {
	Path       string
	Commands   []string
	Extensions []string
	Ignorer    *ignore.Matcher
	Logger     *logger.Logger
	// Stdout and Stderr receive command output: streamed with ShowOutput,
	// otherwise only a failed command's, on Stderr. Stderr also receives the
	// run headers and progress lines.
	Stdout   io.Writer
	Stderr   io.Writer
	FailFast bool
	// ShowOutput streams command output to the terminal. When false, output is
	// captured and only printed if the command fails.
	ShowOutput bool
	// Restart runs the commands on startup and, on every change, stops the
	// still-running commands before starting them again.
	Restart bool
}

func Watch(ctx context.Context, opts WatchOptions) error {
	path := opts.Path
	ignorer := opts.Ignorer
	logger := opts.Logger
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}

	normalizedExts := normalizeExtensions(opts.Extensions)
	logger.Debugf("Starting watcher with path: %s, debounce: %dms, restart: %v", path, debounceMs, opts.Restart)

	pt, err := getPathType(path)
	if err != nil {
		return err
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("failed to create watcher: %w", err)
	}
	defer func() { _ = watcher.Close() }()

	logger.Debug("Created fsnotify watcher")

	if pt == "file" {
		if err := watcher.Add(path); err != nil {
			return fmt.Errorf("failed to watch path %q: %w", path, err)
		}
		logger.Infof("Watching %s: %s", pt, path)
	} else {
		watchedCount, err := addWatchDir(watcher, path, path, ignorer, logger)
		if err != nil {
			return fmt.Errorf("failed to watch path %q: %w", path, err)
		}
		logger.Infof("Watching directory: %s (%d directories)", path, watchedCount)
	}

	var running atomic.Bool
	var onChange func(fsnotify.Event)
	if opts.Restart {
		r := &restarter{ctx: ctx, opts: opts}
		defer r.stop()
		r.start(fsnotify.Event{})
		onChange = r.start
	} else {
		onChange = func(event fsnotify.Event) {
			running.Store(true)
			defer running.Store(false)
			if err := runCommands(ctx, opts, event); err != nil {
				logger.Errorf("Command failed: %v", err)
			}
		}
	}

	debouncer := NewDebouncer(ctx, time.Duration(debounceMs)*time.Millisecond, func(event fsnotify.Event) {
		logger.Debugf("Debounce settled, executing callback for: %s (%v)", event.Name, event.Op)
		onChange(event)
	})
	defer debouncer.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("Stopping watcher...")
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if !running.Load() {
				logger.Debugf("Received event: %s (%v)", event.Name, event.Op)
			}

			// Metadata-only changes (permissions, timestamps, xattrs) don't alter
			// contents and fire constantly on macOS, so don't rerun for them.
			if event.Op == fsnotify.Chmod {
				continue
			}

			eventRel, err := filepath.Rel(path, event.Name)
			if err != nil {
				logger.Warnf("Failed to compute relative path for %q: %v", event.Name, err)
				eventRel = event.Name
			}

			info, statErr := os.Stat(event.Name)
			isDir := statErr == nil && info.IsDir()

			if isDir && event.Has(fsnotify.Create) {
				if ignorer.Match(eventRel, true) {
					logger.Debugf("Skipping ignored new directory %q", eventRel)
					continue
				}
				count, err := addWatchDir(watcher, path, event.Name, ignorer, logger)
				if err != nil {
					logger.Errorf("Failed to watch new directory %q: %v", event.Name, err)
				} else {
					logger.Debugf("Watching new directory: %s (%d subdirectories)", event.Name, count)
				}
				// Files that were there before the watch, as after a move or a
				// git checkout, send no events of their own.
				if file := findMatch(path, event.Name, normalizedExts, ignorer); file != "" {
					event.Name = file
					debouncer.Trigger(event)
					continue
				}
			}

			if !matchExtension(event.Name, normalizedExts) {
				logger.Debugf("Skipping event: extension filter did not match %s", event.Name)
				continue
			}

			if ignorer.Match(eventRel, isDir) {
				logger.Debugf("Skipping event: ignore pattern matched %s", eventRel)
				continue
			}
			debouncer.Trigger(event)
		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				// Some changes were dropped, so rerun to be safe.
				logger.Warnf("Watcher event queue overflowed, some changes may have been missed")
				debouncer.Trigger(fsnotify.Event{Name: path})
				continue
			}
			logger.Errorf("Watcher error: %v", err)
		}
	}
}

// restarter runs the commands in the background and cancels the previous run
// whenever a new one is started. It is not safe for concurrent use; start is
// only called from the debouncer goroutine after the initial run.
type restarter struct {
	ctx  context.Context
	opts WatchOptions

	cancel context.CancelFunc
	done   chan struct{}
}

func (r *restarter) start(event fsnotify.Event) {
	r.stop()
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan struct{})
	r.cancel, r.done = cancel, done
	go func() {
		defer close(done)
		if err := runCommands(ctx, r.opts, event); err != nil && ctx.Err() == nil {
			r.opts.Logger.Errorf("Command failed: %v", err)
		}
	}()
}

func (r *restarter) stop() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	<-r.done
	r.cancel, r.done = nil, nil
}

func getPathType(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("failed to stat path: %w", err)
	}
	if info.Mode().IsRegular() {
		return "file", nil
	}
	return "directory", nil
}

// findMatch returns the first file below dir that the extension filter and the
// ignore patterns let through, or "" if there is none.
func findMatch(root, dir string, exts map[string]bool, ignorer *ignore.Matcher) string {
	found := ""
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // what can't be read can't match
		}
		if rel, relErr := filepath.Rel(root, path); relErr == nil && ignorer.Match(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && matchExtension(path, exts) {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// addWatchDir watches dir and the directories below it, except ignored ones.
// Ignore patterns are relative to root, the watch root.
func addWatchDir(watcher *fsnotify.Watcher, root, dir string, ignorer *ignore.Matcher, logger *logger.Logger) (int, error) {
	var count, failed int
	var firstErr error
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			logger.Debugf("Skipping inaccessible path %q: %v", path, err)
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr == nil && rel != "." && ignorer.Match(rel, true) {
			logger.Debugf("Skipping ignored directory %q", rel)
			return filepath.SkipDir
		}
		if err := watcher.Add(path); err != nil {
			logger.Debugf("Skipping unwatchable directory %q: %v", path, err)
			if firstErr == nil {
				firstErr = fmt.Errorf("failed to watch %s: %w", path, err)
			}
			failed++
			return nil
		}
		count++
		return nil
	})
	if failed > 0 {
		logger.Warnf("Could not watch %d directories, changes there will be missed (first error: %v)", failed, firstErr)
	}
	return count, err
}

func normalizeExtensions(extensions []string) map[string]bool {
	extSet := make(map[string]bool, len(extensions))
	for _, e := range extensions {
		ext := strings.ToLower(e)
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		extSet[ext] = true
	}
	return extSet
}

func matchExtension(name string, extSet map[string]bool) bool {
	if len(extSet) == 0 {
		return true
	}
	ext := strings.ToLower(filepath.Ext(name))
	return extSet[ext]
}

// runCommands runs opts.Commands in order for event, writing progress to
// opts.Stderr.
func runCommands(ctx context.Context, opts WatchOptions, event fsnotify.Event) error {
	commands, progress := opts.Commands, opts.Stderr
	header := "--- starting ---"
	if event.Name != "" {
		header = fmt.Sprintf("--- change detected: %s (%v) ---", event.Name, event.Op)
	}
	if len(commands) == 0 {
		_, _ = fmt.Fprintf(progress, "\n%s (no commands configured)\n", header)
		return nil
	}

	_, _ = fmt.Fprintf(progress, "\n%s\n", header)
	var lastErr error
	for i, cmd := range commands {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		_, _ = fmt.Fprintf(progress, "[%d/%d] running: %s\n", i+1, len(commands), cmd)

		command := exec.CommandContext(ctx, "sh", "-c", cmd)
		var output tailBuffer
		if opts.ShowOutput {
			command.Stdout = opts.Stdout
			command.Stderr = opts.Stderr
		} else {
			// Same writer for both keeps stdout and stderr in order.
			command.Stdout = &output
			command.Stderr = &output
		}
		setProcessGroup(command)

		if err := command.Run(); err != nil {
			if ctx.Err() != nil {
				_, _ = fmt.Fprintf(progress, "[%d/%d] stopped\n", i+1, len(commands))
				return ctx.Err()
			}
			_, _ = output.WriteTo(opts.Stderr)
			_, _ = fmt.Fprintf(progress, "[%d/%d] failed: %v\n", i+1, len(commands), err)
			lastErr = fmt.Errorf("failed to run command %q: %w", cmd, err)
			if opts.FailFast {
				return lastErr
			}
		} else {
			_, _ = fmt.Fprintf(progress, "[%d/%d] done\n", i+1, len(commands))
		}
	}
	return lastErr
}

// maxCapturedOutput is how much hidden output is kept per command, so a
// long-running process in restart mode can't grow it without bound.
const maxCapturedOutput = 1 << 20

// tailBuffer keeps roughly the last maxCapturedOutput bytes written to it.
type tailBuffer struct {
	buf       []byte
	truncated bool
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	// Trim only once twice the limit is reached so chatty processes don't
	// copy the whole buffer on every write.
	if len(b.buf) > 2*maxCapturedOutput {
		b.buf = append(b.buf[:0], b.buf[len(b.buf)-maxCapturedOutput:]...)
		b.truncated = true
	}
	return len(p), nil
}

func (b *tailBuffer) WriteTo(w io.Writer) (int64, error) {
	var total int64
	if b.truncated {
		n, err := io.WriteString(w, "... (earlier output truncated)\n")
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	n, err := w.Write(b.buf)
	return total + int64(n), err
}
