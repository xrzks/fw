package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/log"
	"github.com/urfave/cli/v3"
	"github.com/xrzks/fw/internal/config"
	"github.com/xrzks/fw/internal/ignore"
	"github.com/xrzks/fw/internal/watcher"
)

func TestNewCommand(t *testing.T) {
	cmd := New("test")

	if cmd.Name != "fw" {
		t.Errorf("expected command name 'fw', got %q", cmd.Name)
	}
	if cmd.Version != "test" {
		t.Errorf("expected version 'test', got %q", cmd.Version)
	}
	if cmd.Action == nil {
		t.Error("expected action to be set")
	}
	if len(cmd.Flags) != 9 {
		t.Errorf("expected 9 flags, got %d", len(cmd.Flags))
	}
}

func TestRunFlags(t *testing.T) {
	cmd := New("test")

	found := map[string]bool{}
	for _, f := range cmd.Flags {
		for _, name := range f.Names() {
			found[name] = true
		}
	}

	for _, name := range []string{"command", "c", "config", "C", "debug", "D", "extension", "e", "ignore", "i", "restart", "r"} {
		if !found[name] {
			t.Errorf("expected flag %q to be defined", name)
		}
	}
}

func TestRunHelp(t *testing.T) {
	cmd := New("test")

	ctx := context.Background()
	args := []string{"fw", "--help"}

	err := cmd.Run(ctx, args)
	if err != nil {
		t.Errorf("help should not error: %v", err)
	}
}

func TestRunWatchesThenCancel(t *testing.T) {
	cmd := New("test")

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	args := []string{"fw", "."}

	err := cmd.Run(ctx, args)
	if err != nil {
		t.Errorf("expected clean shutdown on context cancel, got: %v", err)
	}
}

func TestHasStringArg(t *testing.T) {
	cmd := New("test")

	hasPathArg := false
	for _, arg := range cmd.Arguments {
		if a, ok := arg.(*cli.StringArg); ok && a.Name == "path" {
			hasPathArg = true
		}
	}
	if !hasPathArg {
		t.Error("expected 'path' string argument to be defined")
	}
}

func newTestCmd(t *testing.T, flags map[string][]string) *cli.Command {
	t.Helper()
	cmd := New("test")
	for name, values := range flags {
		for _, v := range values {
			if err := cmd.Set(name, v); err != nil {
				t.Fatalf("failed to set flag %s=%s: %v", name, v, err)
			}
		}
	}
	return cmd
}

func TestResolveCommandsMerge(t *testing.T) {
	cmd := newTestCmd(t, map[string][]string{
		"command": {"go test"},
	})
	cfg := &config.Config{Commands: []string{"go build", "go vet"}}

	result := resolveCommands(cmd, cfg)

	if len(result) != 3 {
		t.Fatalf("expected 3 commands, got %d: %v", len(result), result)
	}
	if result[0] != "go build" || result[1] != "go vet" || result[2] != "go test" {
		t.Errorf("expected [go build go vet go test], got %v", result)
	}
}

func TestResolveCommandsConfigOnly(t *testing.T) {
	cmd := newTestCmd(t, nil)
	cfg := &config.Config{Commands: []string{"go build"}}

	result := resolveCommands(cmd, cfg)

	if len(result) != 1 || result[0] != "go build" {
		t.Errorf("expected [go build], got %v", result)
	}
}

func TestResolveCommandsCLIOnly(t *testing.T) {
	cmd := newTestCmd(t, map[string][]string{
		"command": {"go test"},
	})

	result := resolveCommands(cmd, nil)

	if len(result) != 1 || result[0] != "go test" {
		t.Errorf("expected [go test], got %v", result)
	}
}

func TestResolveCommandsNone(t *testing.T) {
	cmd := newTestCmd(t, nil)

	result := resolveCommands(cmd, nil)

	if len(result) != 0 {
		t.Errorf("expected empty, got %v", result)
	}
}

func TestResolveExtensionsMerge(t *testing.T) {
	cmd := newTestCmd(t, map[string][]string{
		"extension": {".go"},
	})
	cfg := &config.Config{Extensions: []string{".ts", ".js"}}

	result := resolveExtensions(cmd, cfg)

	if len(result) != 3 {
		t.Fatalf("expected 3 extensions, got %d: %v", len(result), result)
	}
	if result[0] != ".ts" || result[1] != ".js" || result[2] != ".go" {
		t.Errorf("expected [.ts .js .go], got %v", result)
	}
}

func TestResolveExtensionsConfigOnly(t *testing.T) {
	cmd := newTestCmd(t, nil)
	cfg := &config.Config{Extensions: []string{".ts"}}

	result := resolveExtensions(cmd, cfg)

	if len(result) != 1 || result[0] != ".ts" {
		t.Errorf("expected [.ts], got %v", result)
	}
}

func TestResolveExtensionsCLIOnly(t *testing.T) {
	cmd := newTestCmd(t, map[string][]string{
		"extension": {".go"},
	})

	result := resolveExtensions(cmd, nil)

	if len(result) != 1 || result[0] != ".go" {
		t.Errorf("expected [.go], got %v", result)
	}
}

func TestResolveExtensionsNone(t *testing.T) {
	cmd := newTestCmd(t, nil)

	result := resolveExtensions(cmd, nil)

	if len(result) != 0 {
		t.Errorf("expected empty, got %v", result)
	}
}

func TestResolveIgnoreMerge(t *testing.T) {
	cmd := newTestCmd(t, map[string][]string{
		"ignore": {"*.log"},
	})
	cfg := &config.Config{Ignore: []string{"node_modules", ".git"}}

	matcher := mustResolveIgnore(t, cmd, cfg, t.TempDir())

	if !matcher.Match("node_modules", true) {
		t.Error("expected config ignore 'node_modules' to match")
	}
	if !matcher.Match("app.log", false) {
		t.Error("expected CLI ignore '*.log' to match")
	}
	if matcher.Match("main.go", false) {
		t.Error("expected 'main.go' to not match")
	}
}

func TestResolveIgnoreConfigOnly(t *testing.T) {
	cmd := newTestCmd(t, nil)
	cfg := &config.Config{Ignore: []string{"node_modules"}}

	matcher := mustResolveIgnore(t, cmd, cfg, t.TempDir())

	if !matcher.Match("node_modules", true) {
		t.Error("expected config ignore to match")
	}
}

func TestResolveIgnoreCLIOnly(t *testing.T) {
	cmd := newTestCmd(t, map[string][]string{
		"ignore": {"*.log"},
	})

	matcher := mustResolveIgnore(t, cmd, nil, t.TempDir())

	if !matcher.Match("app.log", false) {
		t.Error("expected CLI ignore to match")
	}
	if matcher.Match("node_modules", true) {
		t.Error("expected 'node_modules' to not match")
	}
}

func TestResolveIgnoreNone(t *testing.T) {
	cmd := newTestCmd(t, nil)

	matcher := mustResolveIgnore(t, cmd, nil, t.TempDir())

	if matcher.Match("anything", false) {
		t.Error("expected nothing to match with no patterns")
	}
}

func mustResolveIgnore(t *testing.T, cmd *cli.Command, cfg *config.Config, path string) *ignore.Matcher {
	t.Helper()
	matcher, err := resolveIgnore(cmd, cfg, path, log.New(os.Stderr))
	if err != nil {
		t.Fatalf("resolveIgnore: %v", err)
	}
	return matcher
}

func TestResolveIgnoreGitDirByDefault(t *testing.T) {
	matcher := mustResolveIgnore(t, newTestCmd(t, nil), nil, t.TempDir())

	if !matcher.Match(".git", true) {
		t.Error("expected .git to be ignored by default")
	}
	if !matcher.Match(".git/index", false) {
		t.Error("expected files in .git to be ignored by default")
	}
}

func TestResolveIgnoreReadsGitignoreFromWatchedPath(t *testing.T) {
	cwd := t.TempDir()
	watched := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, ".gitignore"), []byte("*.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(watched, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)

	matcher := mustResolveIgnore(t, newTestCmd(t, nil), nil, watched)

	if !matcher.Match("app.log", false) {
		t.Error("expected .gitignore in the watched path to apply")
	}
	if matcher.Match("main.go", false) {
		t.Error("expected .gitignore in the working directory to be ignored")
	}
}

func TestResolveIgnoreFlagOverridesGitignore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newTestCmd(t, map[string][]string{"ignore": {"!keep.log"}})

	matcher := mustResolveIgnore(t, cmd, nil, dir)

	if !matcher.Match("app.log", false) {
		t.Error("expected .gitignore pattern to match")
	}
	if matcher.Match("keep.log", false) {
		t.Error("expected --ignore negation to override .gitignore")
	}
}

func TestResolveIgnoreNoGitignore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	matcher := mustResolveIgnore(t, newTestCmd(t, nil), &config.Config{NoGitignore: true}, dir)

	if matcher.Match("app.log", false) {
		t.Error("expected .gitignore to be skipped")
	}
}

func TestResolveBool(t *testing.T) {
	if !resolveBool(newTestCmd(t, nil), "restart", true) {
		t.Error("expected config value when flag is not set")
	}
	cmd := newTestCmd(t, map[string][]string{"restart": {"false"}})
	if resolveBool(cmd, "restart", true) {
		t.Error("expected flag to override config value")
	}
}

func TestLogSettings(t *testing.T) {
	var out strings.Builder
	logSettings(log.New(&out), "fw.toml", watcher.WatchOptions{
		Commands:   []string{"go build", "go test ./..."},
		Extensions: []string{".go"},
		Restart:    true,
	}, []string{"vendor", "*.tmp"}, true)

	want := `INFO Config: fw.toml
INFO Command: go build
INFO Command: go test ./...
INFO Extensions: .go
INFO Ignore: vendor, *.tmp
INFO Gitignore: off
INFO Restart: on
`
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestLogSettingsDefaults(t *testing.T) {
	var out strings.Builder
	logSettings(log.New(&out), "", watcher.WatchOptions{}, nil, false)

	if out.String() != "" {
		t.Errorf("expected no output for defaults, got:\n%s", out.String())
	}
}
