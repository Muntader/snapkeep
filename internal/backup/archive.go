package backup

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/klauspost/compress/zstd"
)

type ArchiveResult struct {
	Path           string
	SizeBytes      int64
	ChecksumSHA256 string
}

type Manifest struct {
	ProjectID      string `json:"project_id"`
	ProjectPath    string `json:"project_path"`
	CreatedAt      string `json:"created_at"`
	Archive        string `json:"archive"`
	ChecksumSHA256 string `json:"checksum_sha256,omitempty"`
	SizeBytes      int64  `json:"size_bytes"`
	FileCount      int    `json:"file_count"`
	GitBranch      string `json:"git_branch,omitempty"`
	GitCommit      string `json:"git_commit,omitempty"`
	IncludeGit     bool   `json:"include_git"`
}

// builds tar.zst and sha256 checksum
func CreateArchive(files []FileEntry, projectPath, outputPath string) (*ArchiveResult, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}

	f, err := os.Create(outputPath)
	if err != nil {
		return nil, fmt.Errorf("create archive file: %w", err)
	}
	defer f.Close()

	hash := sha256.New()
	mw := io.MultiWriter(f, hash)

	zw, err := zstd.NewWriter(mw)
	if err != nil {
		return nil, fmt.Errorf("zstd writer: %w", err)
	}
	defer zw.Close()

	tw := tar.NewWriter(zw)

	var fileErrors int
	for _, entry := range files {
		rel, err := filepath.Rel(projectPath, entry.Path)
		if err != nil {
			log.Printf("Warning: cannot compute rel path for %s: %v", entry.Path, err)
			fileErrors++
			continue
		}

		header, err := tar.FileInfoHeader(entry.Info, entry.LinkTarget)
		if err != nil {
			log.Printf("Warning: cannot create tar header for %s: %v", entry.Path, err)
			fileErrors++
			continue
		}
		header.Name = filepath.ToSlash(rel)

		if err := tw.WriteHeader(header); err != nil {
			return nil, fmt.Errorf("write header for %s: %w", rel, err)
		}

		if !entry.Info.Mode().IsRegular() {
			continue
		}

		r, err := os.Open(entry.Path)
		if err != nil {
			log.Printf("Warning cannot open %s for archive: %v", entry.Path, err)
			fileErrors++
			continue
		}
		written, err := io.Copy(tw, r)
		r.Close()
		if err != nil {
			return nil, fmt.Errorf("copy file data for %s: %w", rel, err)
		}

		if written != header.Size {
			return nil, fmt.Errorf("size mismatch for %s: wrote %d, expected %d", rel, written, header.Size)
		}
	}

	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("close tar: %w", err)
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close zstd: %w", err)
	}

	if fileErrors > 0 {
		return nil, fmt.Errorf("%d file(s) could not be added to the archive", fileErrors)
	}

	stat, err := os.Stat(outputPath)
	if err != nil {
		return nil, fmt.Errorf("stat archive: %w", err)
	}

	return &ArchiveResult{
		Path:           outputPath,
		SizeBytes:      stat.Size(),
		ChecksumSHA256: hex.EncodeToString(hash.Sum(nil)),
	}, nil
}
