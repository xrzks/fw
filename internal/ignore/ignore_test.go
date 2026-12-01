package ignore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMatchEmptyPatterns(t *testing.T) {
	m := newMatcher(nil)
	if m.Match("foo.go", false) {
		t.Error("empty matcher should not match anything")
	}

	m = newMatcher([]string{})
	if m.Match("foo.go", false) {
		t.Error("empty matcher should not match anything")
	}
}

func TestMatchSimpleGlob(t *testing.T) {
	m := newMatcher([]string{"*.log"})
	tests := []struct {
		path string
		want bool
	}{
		{"debug.log", true},
		{"error.log", true},
		{"foo.go", false},
		{"src/main.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchDirectoryName(t *testing.T) {
	m := newMatcher([]string{"node_modules"})
	tests := []struct {
		path string
		want bool
	}{
		{"node_modules", true},
		{"node_modules/react/index.js", true},
		{"src/node_modules/pkg", true},
		{"src/main.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchAbsolutePathPattern(t *testing.T) {
	m := newMatcher([]string{"/vendor"})
	tests := []struct {
		path string
		want bool
	}{
		{"vendor", true},
		{"vendor/pkg", true},
		{"src/vendor", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchTrailingSlash(t *testing.T) {
	m := newMatcher([]string{"dist/"})
	tests := []struct {
		path string
		want bool
	}{
		{"dist/output.js", true},
		{"build/dist/output.js", true},
		{"dist", false},
		{"distant/file.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchMultiplePatterns(t *testing.T) {
	m := newMatcher([]string{"*.log", "node_modules", ".git"})
	tests := []struct {
		path string
		want bool
	}{
		{"debug.log", true},
		{"node_modules/react/index.js", true},
		{".git/config", true},
		{"src/main.go", false},
		{"src/app_test.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchQuestionMark(t *testing.T) {
	m := newMatcher([]string{"test?.go"})
	tests := []struct {
		path string
		want bool
	}{
		{"tests.go", true},
		{"test2.go", true},
		{"test.go", false},
		{"testing.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchNegation(t *testing.T) {
	m := newMatcher([]string{"*.log", "!error.log"})
	tests := []struct {
		path string
		want bool
	}{
		{"debug.log", true},
		{"error.log", false},
		{"src/error.log", false},
		{"foo.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchNegationDirectory(t *testing.T) {
	m := newMatcher([]string{"node_modules", "!node_modules/important"})
	tests := []struct {
		path string
		want bool
	}{
		{"node_modules/react/index.js", true},
		{"node_modules/important/pkg.go", false},
		{"node_modules", true},
		{"src/main.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchNegationReinclude(t *testing.T) {
	m := newMatcher([]string{"*.log", "!*.log", "important.log"})
	tests := []struct {
		path string
		want bool
	}{
		{"debug.log", false},
		{"important.log", true},
		{"foo.go", false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, false); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestMatchNegationOnly(t *testing.T) {
	m := newMatcher([]string{"!*.log"})
	if m.Match("debug.log", false) {
		t.Error("negation-only pattern with no prior match should not match")
	}
	if m.Match("foo.go", false) {
		t.Error("negation-only pattern should not match unrelated paths")
	}
}

func TestMatchWindowsPaths(t *testing.T) {
	m := newMatcher([]string{"node_modules", "*.log"})
	if !m.Match(`node_modules\react\index.js`, false) {
		t.Error("should match Windows-style paths")
	}
	if !m.Match(`src\debug.log`, false) {
		t.Error("should match glob against Windows path components")
	}
}

func TestMatchTrailingSlashDirectory(t *testing.T) {
	m := newMatcher([]string{"build/"})
	if !m.Match("build", true) {
		t.Error("dir-only pattern should match the directory itself")
	}
	if m.Match("build", false) {
		t.Error("dir-only pattern should not match a file with the same name")
	}
}

func TestMatchDoubleStar(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/node_modules", "node_modules", true},
		{"**/node_modules", "a/node_modules/x.js", true},
		{"docs/**/*.md", "docs/a/b.md", true},
		{"docs/**/*.md", "docs/b.md", true},
		{"docs/**/*.md", "src/b.md", false},
		{"a/**", "a/b/c.go", true},
	}
	for _, tt := range tests {
		if got := newMatcher([]string{tt.pattern}).Match(tt.path, false); got != tt.want {
			t.Errorf("%q: Match(%q) = %v, want %v", tt.pattern, tt.path, got, tt.want)
		}
	}
}

func TestMatchRoot(t *testing.T) {
	m := newMatcher([]string{"*"})
	if m.Match(".", true) || m.Match("", true) {
		t.Error("watch root itself should never be ignored")
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAddGitignoreNested(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".gitignore"), "# comment\n\n*.log\n")
	writeFile(t, filepath.Join(dir, "sub", ".gitignore"), "/gen\n")

	m, err := NewForRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	n, err := m.AddGitignore()
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("expected 2 patterns, got %d", n)
	}

	tests := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"app.log", false, true},
		{"sub/gen", true, true},
		{"gen", true, false},
		{"sub/main.go", false, false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, tt.isDir); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestAddGitignoreFromRepoRoot(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".gitignore"), "/src/dist\n*.tmp\n")
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "secret\n")

	m, err := NewForRoot(filepath.Join(repo, "src"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddGitignore(); err != nil {
		t.Fatal(err)
	}
	m.Add([]string{"/local"})

	tests := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"dist", true, true},
		{"x.tmp", false, true},
		{"secret", false, true},
		{"local", true, true},
		{"main.go", false, false},
	}
	for _, tt := range tests {
		if got := m.Match(tt.path, tt.isDir); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

// newMatcher returns a matcher with patterns anchored at the watch root.
func newMatcher(patterns []string) *Matcher {
	m := &Matcher{}
	m.Add(patterns)
	return m
}
