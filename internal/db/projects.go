package db

import "fmt"

func GetProjectContentHash(projectID string) (string, error) {
	var hash string
	err := DB.QueryRow(
		`SELECT COALESCE(last_content_hash, '') FROM projects WHERE id = ?`, projectID,
	).Scan(&hash)
	if err != nil {
		return "", fmt.Errorf("get content hash: %w", err)
	}
	return hash, nil
}

func UpdateProjectContentHash(projectID, hash string) error {
	_, err := DB.Exec(
		`UPDATE projects SET last_content_hash = ?, updated_at = datetime('now') WHERE id = ?`,
		hash, projectID,
	)
	if err != nil {
		return fmt.Errorf("update content hash: %w", err)
	}
	return nil
}
