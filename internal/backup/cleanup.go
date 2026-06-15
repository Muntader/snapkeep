package backup

import (
	"fmt"
	"log"
	"time"

	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/storage"
)

type SnapshotRecord struct {
	ID          string
	ProjectID   string
	S3Key       string
	ManifestKey string
	CreatedAt   time.Time
	SizeBytes   int64
	FileCount   int
	GitBranch   string
	GitCommit   string
	Status      string
}

// drop old snapshots from s3+db, keep the N newest
func RunCleanup(projectID string, keepLast int) error {
	if keepLast < 0 {
		log.Printf("Warning: keepLast=%d is invalid, treating as 0", keepLast)
		keepLast = 0
	}

	rows, err := db.DB.Query(
		`SELECT id, project_id, s3_key, manifest_key, size_bytes, file_count, git_branch, git_commit, status, created_at
		 FROM snapshots WHERE project_id = ? AND status = 'completed' ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return fmt.Errorf("query snapshots: %w", err)
	}
	defer rows.Close()

	var snapshots []SnapshotRecord
	for rows.Next() {
		var s SnapshotRecord
		var createdAt string
		if err := rows.Scan(&s.ID, &s.ProjectID, &s.S3Key, &s.ManifestKey, &s.SizeBytes, &s.FileCount, &s.GitBranch, &s.GitCommit, &s.Status, &createdAt); err != nil {
			return fmt.Errorf("scan snapshot: %w", err)
		}
		parsed, err := time.Parse(time.RFC3339, createdAt)
		if err != nil {
			log.Printf("Warning: skipping snapshot %s with invalid timestamp %q: %v", s.ID, createdAt, err)
			continue
		}
		s.CreatedAt = parsed
		snapshots = append(snapshots, s)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate snapshots: %w", err)
	}

	if len(snapshots) <= keepLast {
		return nil
	}

	toDelete := snapshots[keepLast:]

	for _, s := range toDelete {
		log.Printf("Deleting old snapshot %s (key: %s)", s.ID, s.S3Key)

		s3OK := true
		if err := storage.DeleteObject(s.S3Key); err != nil {
			log.Printf("Warning: failed to delete s3 object %s: %v", s.S3Key, err)
			s3OK = false
		}

		if s.ManifestKey != "" {
			if err := storage.DeleteObject(s.ManifestKey); err != nil {
				log.Printf("Warning: failed to delete manifest %s: %v", s.ManifestKey, err)
				s3OK = false
			}
		}

		if !s3OK {
			log.Printf("Warning: skipping db delete for snapshot %s because s3 delete failed", s.ID)
			continue
		}

		if _, err := db.DB.Exec("DELETE FROM snapshots WHERE id = ?", s.ID); err != nil {
			log.Printf("Warning: failed to delete snapshot record %s: %v", s.ID, err)
		}
	}

	return nil
}
