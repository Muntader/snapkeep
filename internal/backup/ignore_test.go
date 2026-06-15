package backup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIgnoreMatcherGitignorePriority(t *testing.T) {
	project := t.TempDir()

	if err := os.WriteFile(filepath.Join(project, ".gitignore"), []byte("ignored.txt\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "ignored.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "kept.txt"), []byte("y"), 0644); err != nil {
		t.Fatal(err)
	}

	matcher, err := NewIgnoreMatcher(project, true, nil)
	if err != nil {
		t.Fatal(err)
	}

	ignoredInfo, err := os.Stat(filepath.Join(project, "ignored.txt"))
	if err != nil {
		t.Fatal(err)
	}
	keptInfo, err := os.Stat(filepath.Join(project, "kept.txt"))
	if err != nil {
		t.Fatal(err)
	}

	if !matcher.ShouldIgnore("ignored.txt", ignoredInfo) {
		t.Fatal("expected ignored.txt to be ignored via .gitignore")
	}
	if matcher.ShouldIgnore("kept.txt", keptInfo) {
		t.Fatal("expected kept.txt not to be ignored")
	}
}

func TestIgnoreMatcherHardcodedExcludes(t *testing.T) {
	project := t.TempDir()
	matcher, err := NewIgnoreMatcher(project, true, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !matcher.ShouldIgnore("node_modules/pkg", nil) {
		t.Fatal("expected node_modules to be ignored")
	}
}
