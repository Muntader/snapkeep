package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestComputeContentHashDeterministic(t *testing.T) {
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "a.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "b.txt"), []byte("world"), 0644); err != nil {
		t.Fatal(err)
	}

	h1, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == "" {
		t.Fatal("expected non-empty hash")
	}
	if h1 != h2 {
		t.Fatalf("expected deterministic hash, got %s and %s", h1, h2)
	}
}

func TestComputeContentHashDetectsChanges(t *testing.T) {
	project := t.TempDir()
	path := filepath.Join(project, "file.txt")
	if err := os.WriteFile(path, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}

	before, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("v2-longer"), 0644); err != nil {
		t.Fatal(err)
	}
	afterSize, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}
	if before == afterSize {
		t.Fatal("expected hash to change after file size change")
	}

	past := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	afterMtime, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}
	if afterSize == afterMtime {
		t.Fatal("expected hash to change after mtime change")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	afterRemove, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}
	if afterMtime == afterRemove {
		t.Fatal("expected hash to change after file removal")
	}
}

func TestComputeContentHashRespectsGitignore(t *testing.T) {
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".gitignore"), []byte("ignored.txt\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "kept.txt"), []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "ignored.txt"), []byte("ignore"), 0644); err != nil {
		t.Fatal(err)
	}

	before, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(project, "ignored.txt"), []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	after, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("expected hash unchanged when only gitignored file changed")
	}
}

func TestContentHashFromEntriesMatchesComputeContentHash(t *testing.T) {
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "a.txt"), []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "b.txt"), []byte("bb"), 0644); err != nil {
		t.Fatal(err)
	}

	fromWalk, err := ComputeContentHash(project, true)
	if err != nil {
		t.Fatal(err)
	}

	matcher, err := NewIgnoreMatcher(project, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := Scan(project, matcher)
	if err != nil {
		t.Fatal(err)
	}
	fromEntries, err := ContentHashFromEntries(project, entries)
	if err != nil {
		t.Fatal(err)
	}
	if fromWalk != fromEntries {
		t.Fatalf("expected matching hashes, walk=%s entries=%s", fromWalk, fromEntries)
	}
}
