package ignore

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

// Matcher decides whether a path relative to the watch root is ignored, using
// gitignore semantics. Patterns are evaluated in order and the last match wins.
type Matcher struct {
	repoRoot string
	// prefix is the watch root relative to repoRoot, split into components.
	prefix   []string
	patterns []gitignore.Pattern
}

// New returns a matcher with the given patterns anchored at the watch root.
func New(patterns []string) *Matcher {
	m := &Matcher{}
	m.Add(patterns)
	return m
}

// NewForRoot returns an empty matcher for the watch root. If root is inside a
// git repository, .gitignore files are resolved relative to the repository
// root so that ignore rules from parent directories apply.
func NewForRoot(root string) (*Matcher, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	m := &Matcher{repoRoot: abs}
	if repo, ok := findRepoRoot(abs); ok {
		rel, err := filepath.Rel(repo, abs)
		if err != nil {
			return nil, err
		}
		m.repoRoot = repo
		m.prefix = splitPath(rel)
	}
	return m, nil
}

// Add appends patterns anchored at the watch root.
func (m *Matcher) Add(patterns []string) {
	for _, p := range patterns {
		p = strings.ReplaceAll(p, "\\", "/")
		m.patterns = append(m.patterns, gitignore.ParsePattern(p, slices.Clone(m.prefix)))
	}
}

// AddGitignore appends the repository's .git/info/exclude, the .gitignore
// files of every directory between the repository root and the watch root,
// and all .gitignore files below the watch root. It returns the number of
// patterns added.
func (m *Matcher) AddGitignore() (int, error) {
	before := len(m.patterns)

	m.patterns = append(m.patterns, readIgnoreFile(filepath.Join(m.repoRoot, ".git", "info", "exclude"), nil)...)
	for i := range m.prefix {
		domain := m.prefix[:i]
		file := filepath.Join(m.repoRoot, filepath.Join(domain...), ".gitignore")
		m.patterns = append(m.patterns, readIgnoreFile(file, slices.Clone(domain))...)
	}

	below, err := gitignore.ReadPatterns(osfs.New(m.repoRoot), slices.Clone(m.prefix))
	m.patterns = append(m.patterns, below...)
	return len(m.patterns) - before, err
}

// Match reports whether path, relative to the watch root, is ignored.
func (m *Matcher) Match(path string, isDir bool) bool {
	parts := splitPath(path)
	if len(parts) == 0 {
		return false
	}
	full := append(slices.Clone(m.prefix), parts...)
	for i := len(m.patterns) - 1; i >= 0; i-- {
		if result := m.patterns[i].Match(full, isDir); result != gitignore.NoMatch {
			return result == gitignore.Exclude
		}
	}
	return false
}

func splitPath(path string) []string {
	path = strings.ReplaceAll(path, "\\", "/")
	var parts []string
	for part := range strings.SplitSeq(path, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	return parts
}

func findRepoRoot(dir string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func readIgnoreFile(path string, domain []string) []gitignore.Pattern {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var patterns []gitignore.Pattern
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		patterns = append(patterns, gitignore.ParsePattern(line, domain))
	}
	return patterns
}
