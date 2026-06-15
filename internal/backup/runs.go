package backup

import (
	"fmt"
	"log"
	"time"

	"github.com/Muntader/snapkeep/internal/db"
)

const staleRunAge = 2 * time.Hour

// CleanStaleRuns marks old 'running' rows as failed so they dont block new backups forever.
func CleanStaleRuns() error {
	cutoff := time.Now().UTC().Add(-staleRunAge).Format(time.RFC3339)
	_, err := db.DB.Exec(
		`UPDATE runs SET finished_at = ?, status = 'failed', error = 'stale run cleaned up'
		 WHERE status = 'running' AND started_at < ?`,
		time.Now().UTC().Format(time.RFC3339), cutoff,
	)
	return err
}

// HasRunningBackup returns true if the project already has a running backup logged.
func HasRunningBackup(projectID string) (bool, error) {
	if err := CleanStaleRuns(); err != nil {
		log.Printf("Warning: failed to clean stale runs: %v", err)
	}
	var count int
	err := db.DB.QueryRow(
		`SELECT COUNT(*) FROM runs WHERE project_id = ? AND status = 'running'`,
		projectID,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("check running backups: %w", err)
	}
	return count > 0, nil
}
