package cli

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

	"github.com/urfave/cli/v3"

	"github.com/xrzks/fw/internal/config"
	"github.com/xrzks/fw/internal/ignore"
	"github.com/xrzks/fw/internal/logger"
	"github.com/xrzks/fw/internal/watcher"
)

// run executes the command with captured output, as main would.
func run(ctx context.Context, t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	cmd := New("test")
	cmd.Writer, cmd.ErrWriter = &out, &diagnostics
	err = cmd.Run(ctx, append([]string{"fw"}, args...))
	return out.String(), diagnostics.String(), err
}

func TestHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		t.Run(flag, func(t *testing.T) {
			out, diagnostics, err := run(context.Background(), t, flag)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"fw", "watch files and run commands on change", "--command", "--restart", "--help", "--version"} {
				if !strings.Contains(out, want) {
					t.Errorf("help missing %q: %s", want, out)
				}
			}
			if diagnostics != "" {
				t.Fatalf("unexpected diagnostics: %s", diagnostics)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	out, diagnostics, err := run(context.Background(), t, "--version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "test") {
		t.Fatalf("version output %q does not contain the version", out)
	}
	if diagnostics != "" {
		t.Fatalf("unexpected diagnostics: %s", diagnostics)
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"--unknown"}, {".", "stray"}, {"--config"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, diagnostics, err := run(context.Background(), t, args...)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "see fw --help") {
				t.Fatalf("error does not point at --help: %v", err)
			}
			if out != "" || diagnostics != "" {
				t.Fatalf("returned error should be reported only by main: stdout=%q stderr=%q", out, diagnostics)
			}
		})
	}
}

func TestFlagAliases(t *testing.T) {
	found := map[string]bool{}
	for _, f := range New("test").Flags {
		for _, name := range f.Names() {
			found[name] = true
		}
	}
	for _, name := range []string{"command", "c", "config", "C", "debug", "D", "extension", "e", "fail-fast", "f", "ignore", "i", "restart", "r", "show-output", "o"} {
		if !found[name] {
			t.Errorf("expected flag %q to be defined", name)
		}
	}
}

func TestRunWatchesThenCancel(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	_, diagnostics, err := run(ctx, t, ".")
	if err != nil {
		t.Errorf("expected clean shutdown on context cancel, got: %v", err)
	}
	if !strings.Contains(diagnostics, "Watching directory") {
		t.Errorf("expected status on stderr, got %q", diagnostics)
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

// Config values come first and flags are appended after them.
func TestResolveLists(t *testing.T) {
	resolvers := map[string]func(*cli.Command, *config.Config) []string{
		"command":   resolveCommands,
		"extension": resolveExtensions,
		"ignore":    resolveIgnorePatterns,
	}
	tests := []struct {
		name  string
		flags []string
		cfg   []string
		want  []string
	}{
		{name: "merge", flags: []string{"c"}, cfg: []string{"a", "b"}, want: []string{"a", "b", "c"}},
		{name: "config only", cfg: []string{"a"}, want: []string{"a"}},
		{name: "flags only", flags: []string{"c"}, want: []string{"c"}},
		{name: "none"},
	}
	for flag, resolve := range resolvers {
		for _, tt := range tests {
			t.Run(flag+" "+tt.name, func(t *testing.T) {
				cmd := newTestCmd(t, map[string][]string{flag: tt.flags})
				var cfg *config.Config
				if tt.cfg != nil {
					cfg = &config.Config{Commands: tt.cfg, Extensions: tt.cfg, Ignore: tt.cfg}
				}
				if got := resolve(cmd, cfg); !slices.Equal(got, tt.want) {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		}
	}
}

func TestResolveIgnore(t *testing.T) {
	tests := []struct {
		name    string
		flags   []string
		cfg     *config.Config
		match   []string
		noMatch []string
	}{
		{
			name:    "merge",
			flags:   []string{"*.log"},
			cfg:     &config.Config{Ignore: []string{"node_modules", ".git"}},
			match:   []string{"node_modules", "app.log"},
			noMatch: []string{"main.go"},
		},
		{name: "config only", cfg: &config.Config{Ignore: []string{"node_modules"}}, match: []string{"node_modules"}},
		{name: "flags only", flags: []string{"*.log"}, match: []string{"app.log"}, noMatch: []string{"node_modules"}},
		{name: "none", noMatch: []string{"anything"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newTestCmd(t, map[string][]string{"ignore": tt.flags})
			matcher := mustResolveIgnore(t, cmd, tt.cfg, t.TempDir())
			for _, m := range tt.match {
				if !matcher.Match(m, m == "node_modules") {
					t.Errorf("expected %q to match", m)
				}
			}
			for _, m := range tt.noMatch {
				if matcher.Match(m, m == "node_modules") {
					t.Errorf("expected %q not to match", m)
				}
			}
		})
	}
}

func mustResolveIgnore(t *testing.T, cmd *cli.Command, cfg *config.Config, path string) *ignore.Matcher {
	t.Helper()
	matcher, err := resolveIgnore(cmd, cfg, path, logger.New(io.Discard, logger.InfoLevel))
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
	logSettings(logger.New(&out, logger.InfoLevel), "fw.toml", watcher.WatchOptions{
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
	logSettings(logger.New(&out, logger.InfoLevel), "", watcher.WatchOptions{}, nil, false)

	if out.String() != "" {
		t.Errorf("expected no output for defaults, got:\n%s", out.String())
	}
}
