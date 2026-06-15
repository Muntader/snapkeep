package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitFreshDatabase(t *testing.T) {
	home := t.TempDir()
	if err := Init(home); err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer Close()

	version, err := SchemaVersion()
	if err != nil {
		t.Fatalf("schema version: %v", err)
	}
	if version < 3 {
		t.Fatalf("expected schema version >= 3, got %d", version)
	}

	dbPath := filepath.Join(home, ".snapkeep", "snapkeep.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("db file missing: %v", err)
	}
}

func TestUniqueProjectNameIndex(t *testing.T) {
	home := t.TempDir()
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	defer Close()

	now := "2024-01-01T00:00:00Z"
	_, err := DB.Exec(
		`INSERT INTO projects (id, name, path, interval_seconds, keep_last, include_git, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		"p1", "myapp", "/tmp/a", 3600, 3, 1, now, now,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = DB.Exec(
		`INSERT INTO projects (id, name, path, interval_seconds, keep_last, include_git, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		"p2", "myapp", "/tmp/b", 3600, 3, 1, now, now,
	)
	if err == nil {
		t.Fatal("expected unique constraint violation for duplicate project name")
	}
}
