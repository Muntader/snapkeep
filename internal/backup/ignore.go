package backup

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	gitignore "github.com/git-pkgs/gitignore"
)

type IgnoreMatcher struct {
	gitIgnore    *gitignore.Matcher
	keepIgnore   *gitignore.Matcher
	hardExcludes []string
	cliExcludes  []string
}

var hardcodedExcludes = []string{
	"node_modules",
	"dist",
	"build",
	".next",
	"coverage",
	".cache",
	"logs",
	"__pycache__",
	"*.pyc",
	".DS_Store",
	"Thumbs.db",
	"*.o",
	"*.obj",
	"*.exe",
	"*.dll",
	"*.so",
	"*.dylib",
}

// exclude folders/files like gitignore would (when includeGit is on)
func NewIgnoreMatcher(projectPath string, includeGit bool, cliExcludes []string) (*IgnoreMatcher, error) {
	m := &IgnoreMatcher{
		cliExcludes: cliExcludes,
	}

	// patterns load in order, last one wins - same as git
	m.gitIgnore = gitignore.New("")

	// global ignore file (~/.config/git/ignore)
	xdgHome := os.Getenv("XDG_CONFIG_HOME")
	if xdgHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			xdgHome = filepath.Join(home, ".config")
		}
	}
	if xdgHome != "" {
		if data, err := os.ReadFile(filepath.Join(xdgHome, "git", "ignore")); err == nil {
			m.gitIgnore.AddPatterns(data, "")
		}
	}

	// repo's .git/info/exclude
	if data, err := os.ReadFile(filepath.Join(projectPath, ".git", "info", "exclude")); err == nil {
		m.gitIgnore.AddPatterns(data, "")
	}

	// parent .gitignore files, far parents first
	var parentDirs []string
	dir := filepath.Dir(projectPath)
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		parentDirs = append(parentDirs, dir)
		dir = parent
	}
	for i := len(parentDirs) - 1; i >= 0; i-- {
		if data, err := os.ReadFile(filepath.Join(parentDirs[i], ".gitignore")); err == nil {
			m.gitIgnore.AddPatterns(data, "")
		}
	}

	// project root .gitignore goes last
	if data, err := os.ReadFile(filepath.Join(projectPath, ".gitignore")); err != nil {
		if !os.IsNotExist(err) {
			log.Printf("Warning: failed to read .gitignore: %v", err)
		}
	} else {
		m.gitIgnore.AddPatterns(data, "")
	}

	m.keepIgnore = gitignore.New("")

	if !includeGit {
		m.hardExcludes = append(m.hardExcludes, ".git")
	}

	return m, nil
}

func shouldMatchPath(pattern, path string) bool {
	if matched, _ := filepath.Match(pattern, filepath.Base(path)); matched {
		return true
	}
	if matched, _ := filepath.Match(pattern, path); matched {
		return true
	}
	if strings.HasPrefix(path, pattern+string(filepath.Separator)) {
		return true
	}
	return false
}

func (m *IgnoreMatcher) ShouldIgnore(path string, info os.FileInfo) bool {
	rel := strings.TrimPrefix(path, "/")
	rel = strings.TrimPrefix(rel, "./")

	for _, excl := range hardcodedExcludes {
		if shouldMatchPath(excl, rel) {
			return true
		}
	}

	for _, excl := range m.hardExcludes {
		if shouldMatchPath(excl, rel) {
			return true
		}
	}

	for _, excl := range m.cliExcludes {
		if shouldMatchPath(excl, rel) {
			return true
		}
	}

	isDir := info != nil && info.IsDir()
	matcherRel := rel
	if isDir {
		matcherRel = rel + "/"
	}

	if m.gitIgnore != nil && m.gitIgnore.MatchPath(matcherRel, isDir) {
		return true
	}
	if m.keepIgnore != nil && m.keepIgnore.MatchPath(matcherRel, isDir) {
		return true
	}

	return false
}
