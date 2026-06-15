package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type contentRecord struct {
	rel   string
	size  int64
	mtime int64
}

// ComputeContentHash walks the project tree (respecting gitignore) and returns
// a SHA256 hex digest of sorted file metadata (path + size + mtime). No file contents are read.
func ComputeContentHash(projectPath string, includeGit bool) (string, error) {
	matcher, err := NewIgnoreMatcher(projectPath, includeGit, nil)
	if err != nil {
		return "", fmt.Errorf("create ignore matcher: %w", err)
	}

	var records []contentRecord
	err = filepath.Walk(projectPath, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == projectPath {
			return nil
		}
		rel, err := filepath.Rel(projectPath, path)
		if err != nil {
			return err
		}
		if matcher.ShouldIgnore(rel, info) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			return nil
		}
		records = append(records, contentRecord{
			rel:   filepath.ToSlash(rel),
			size:  info.Size(),
			mtime: info.ModTime().UnixNano(),
		})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk project: %w", err)
	}
	return hashRecords(records), nil
}

// ContentHashFromEntries hashes the same metadata from an existing Scan result (no extra walk).
func ContentHashFromEntries(projectPath string, entries []FileEntry) (string, error) {
	var records []contentRecord
	for _, e := range entries {
		if e.Info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(projectPath, e.Path)
		if err != nil {
			return "", err
		}
		records = append(records, contentRecord{
			rel:   filepath.ToSlash(rel),
			size:  e.Info.Size(),
			mtime: e.Info.ModTime().UnixNano(),
		})
	}
	return hashRecords(records), nil
}

func hashRecords(records []contentRecord) string {
	sort.Slice(records, func(i, j int) bool {
		return records[i].rel < records[j].rel
	})
	h := sha256.New()
	for _, r := range records {
		fmt.Fprintf(h, "%s\x00%d\x00%d\n", r.rel, r.size, r.mtime)
	}
	return hex.EncodeToString(h.Sum(nil))
}
