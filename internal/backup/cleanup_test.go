package backup

import (
	"fmt"
	"testing"
	"time"

	"github.com/Muntader/snapkeep/internal/db"
)

func TestRunCleanupKeepsSnapshots(t *testing.T) {
	home := t.TempDir()
	if err := db.Init(home); err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	projectID := "proj-1"
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.DB.Exec(
		`INSERT INTO projects (id, name, path, interval_seconds, keep_last, include_git, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		projectID, "test", "/tmp/test", 3600, 3, 0, now, now,
	)
	if err != nil {
		t.Fatal(err)
	}

	timestamps := []string{
		"2024-01-01T00:00:00Z",
		"2024-01-02T00:00:00Z",
		"2024-01-03T00:00:00Z",
	}
	for i, ts := range timestamps {
		_, err := db.DB.Exec(
			`INSERT INTO snapshots (id, project_id, s3_key, manifest_key, size_bytes, file_count, git_branch, git_commit, created_at, status)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'completed')`,
			fmt.Sprintf("snap-%d", i), projectID, "key-"+ts, "", 100, 1, "", "", ts,
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	// keep all 3 — verifies created_at RFC3339 scan (old bug skipped every row)
	if err := RunCleanup(projectID, 5); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	var count int
	if err := db.DB.QueryRow(
		`SELECT COUNT(*) FROM snapshots WHERE project_id = ? AND status = 'completed'`,
		projectID,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("expected 3 snapshots after keep=5 cleanup, got %d", count)
	}
}

func TestRunCleanupKeepZeroAllowed(t *testing.T) {
	home := t.TempDir()
	if err := db.Init(home); err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	projectID := "proj-2"
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.DB.Exec(
		`INSERT INTO projects (id, name, path, interval_seconds, keep_last, include_git, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		projectID, "test2", "/tmp/test2", 3600, 0, 0, now, now,
	)
	if err != nil {
		t.Fatal(err)
	}

	ts := "2024-01-01T00:00:00Z"
	_, err = db.DB.Exec(
		`INSERT INTO snapshots (id, project_id, s3_key, manifest_key, size_bytes, file_count, git_branch, git_commit, created_at, status)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'completed')`,
		"snap-only", projectID, "key-1", "", 100, 1, "", "", ts,
	)
	if err != nil {
		t.Fatal(err)
	}

	// keepLast=0 means delete all; s3 delete will fail without client so db row stays
	if err := RunCleanup(projectID, 0); err != nil {
		t.Fatalf("cleanup keep=0: %v", err)
	}
}
