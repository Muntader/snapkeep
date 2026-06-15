package backup

import (
	"log"
	"os"
	"path/filepath"
)

type FileEntry struct {
	Path       string
	Info       os.FileInfo
	LinkTarget string
}

// walk project tree, apply ignore rules
func Scan(projectPath string, matcher *IgnoreMatcher) ([]FileEntry, error) {
	var files []FileEntry
	var allDirs []FileEntry
	var dirsWithChildren map[string]bool

	err := filepath.Walk(projectPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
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

		entry := FileEntry{Path: path, Info: info}

		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				log.Printf("Warning: skipping unreadable symlink %s: %v", path, err)
				return nil
			}
			entry.LinkTarget = target
		}

		if info.IsDir() {
			allDirs = append(allDirs, entry)
		} else {
			files = append(files, entry)
		}

		return nil
	})

	dirsWithChildren = make(map[string]bool)
	for _, f := range files {
		parent := filepath.Dir(f.Path)
		dirsWithChildren[parent] = true
	}

	for _, d := range allDirs {
		if !dirsWithChildren[d.Path] {
			files = append(files, d)
		}
	}

	return files, err
}
