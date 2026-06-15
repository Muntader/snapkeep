package backup

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/git"
	"github.com/Muntader/snapkeep/internal/storage"
	"time"

	"github.com/google/uuid"
)

type Runner struct {
	Config *config.Config
}

func NewRunner(cfg *config.Config) *Runner {
	return &Runner{Config: cfg}
}

type ProjectConfig struct {
	ID              string
	Name            string
	Path            string
	IntervalSeconds int
	KeepLast        int
	IncludeGit      bool
}

var safeNameRe = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)

func safeProjectName(name string) string {
	return safeNameRe.ReplaceAllString(name, "_")
}

// scan project, tar+zst, upload to s3, write db row
func (r *Runner) Run(project ProjectConfig) error {
	log.Printf("Starting backup for project %s (%s)", project.Name, project.Path)

	if err := CleanStaleRuns(); err != nil {
		log.Printf("Warning: failed to clean stale runs: %v", err)
	}

	if _, err := os.Stat(project.Path); os.IsNotExist(err) {
		return fmt.Errorf("project path %s does not exist", project.Path)
	}

	f, err := os.Open(project.Path)
	if err != nil {
		return fmt.Errorf("project path %s is not readable: %w", project.Path, err)
	}
	f.Close()

	scfg, err := storage.LoadConfig()
	if err != nil {
		return fmt.Errorf("load s3 config: %w", err)
	}

	runID := uuid.New().String()
	now := time.Now().UTC()
	timestamp := now.Format("2006-01-02T15-04-05Z")
	snapshotID := uuid.New().String()

	runLogged := false
	defer func() {
		if rec := recover(); rec != nil {
			err := fmt.Errorf("panic during backup: %v", rec)
			if runLogged {
				failLog(runID, err)
			}
			panic(rec)
		}
	}()

	if err := startLog(project.ID, runID); err != nil {
		return fmt.Errorf("log run start: %w", err)
	}
	runLogged = true

	matcher, err := NewIgnoreMatcher(project.Path, project.IncludeGit, nil)
	if err != nil {
		failLog(runID, err)
		return fmt.Errorf("create ignore matcher: %w", err)
	}

	files, err := Scan(project.Path, matcher)
	if err != nil {
		failLog(runID, err)
		return fmt.Errorf("scan files: %w", err)
	}

	archiveName := fmt.Sprintf("%s.tar.zst", timestamp)
	safeName := safeProjectName(project.Name)
	archivePath := filepath.Join(r.Config.TempDir, fmt.Sprintf("%s-%s", safeName, archiveName))

	if err := checkDiskSpace(r.Config.TempDir); err != nil {
		failLog(runID, err)
		return err
	}

	result, err := CreateArchive(files, project.Path, archivePath)
	if err != nil {
		failLog(runID, err)
		return fmt.Errorf("create archive: %w", err)
	}

	archiveChecksum := result.ChecksumSHA256

	defer func() {
		if err := os.Remove(archivePath); err != nil && !os.IsNotExist(err) {
			log.Printf("Warning: failed to remove temp archive %s: %v", archivePath, err)
		}
	}()

	gitInfo := git.GetInfo(project.Path)

	year, month, day := now.Format("2006"), now.Format("01"), now.Format("02")
	s3Key := scfg.ArchiveKey(safeName, year, month, day, archiveName)
	manifestKey := scfg.ManifestKey(safeName, year, month, day, timestamp)

	if err := storage.UploadFile(archivePath, s3Key); err != nil {
		log.Printf("Warning: upload failed, waiting 5s before reinitializing S3 client and retrying: %v", err)
		time.Sleep(5 * time.Second)
		if reinitErr := storage.ReinitClient(scfg); reinitErr != nil {
			log.Printf("Warning: S3 reinit failed: %v", reinitErr)
		}
		if err := storage.UploadFile(archivePath, s3Key); err != nil {
			failLog(runID, err)
			return fmt.Errorf("upload archive: %w", err)
		}
	}

	manifest := Manifest{
		ProjectID:      project.Name,
		ProjectPath:    project.Path,
		CreatedAt:      now.Format(time.RFC3339),
		Archive:        s3Key,
		ChecksumSHA256: archiveChecksum,
		SizeBytes:      result.SizeBytes,
		FileCount:      countFiles(files),
		GitBranch:      gitInfo.Branch,
		GitCommit:      gitInfo.Commit,
		IncludeGit:     project.IncludeGit,
	}

	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		failLog(runID, err)
		return fmt.Errorf("marshal manifest: %w", err)
	}

	if err := storage.UploadBytes(manifestData, manifestKey, "application/json"); err != nil {
		failLog(runID, err)
		return fmt.Errorf("upload manifest: %w", err)
	}

	needsS3Rollback := true
	defer func() {
		if !needsS3Rollback {
			return
		}
		if delErr := storage.DeleteObject(s3Key); delErr != nil {
			log.Printf("Warning: failed to rollback s3 archive %s: %v", s3Key, delErr)
		}
		if delErr := storage.DeleteObject(manifestKey); delErr != nil {
			log.Printf("Warning: failed to rollback s3 manifest %s: %v", manifestKey, delErr)
		}
	}()

	if _, err := db.DB.Exec(
		`INSERT INTO snapshots (id, project_id, s3_key, manifest_key, checksum_sha256, created_at, size_bytes, file_count, git_branch, git_commit, status)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'completed')`,
		snapshotID, project.ID, s3Key, manifestKey, archiveChecksum, now.Format(time.RFC3339), result.SizeBytes, countFiles(files), gitInfo.Branch, gitInfo.Commit,
	); err != nil {
		failLog(runID, err)
		return fmt.Errorf("insert snapshot record: %w", err)
	}
	needsS3Rollback = false

	if err := finishLog(runID); err != nil {
		log.Printf("Warning: failed to log run finish: %v", err)
	}
	runLogged = false

	// Both scheduled and manual backups update last_content_hash after every successful snapshot.
	if contentHash, err := ContentHashFromEntries(project.Path, files); err != nil {
		log.Printf("Warning: failed to compute content hash for %s: %v", project.Name, err)
	} else if err := db.UpdateProjectContentHash(project.ID, contentHash); err != nil {
		log.Printf("Warning: failed to update content hash for %s: %v", project.Name, err)
	}

	if err := RunCleanup(project.ID, project.KeepLast); err != nil {
		log.Printf("Warning: cleanup failed: %v", err)
	}

	log.Printf("Backup complete for %s: %d files, %d bytes", project.Name, countFiles(files), result.SizeBytes)
	return nil
}

func countFiles(files []FileEntry) int {
	count := 0
	for _, f := range files {
		if !f.Info.IsDir() {
			count++
		}
	}
	return count
}

func startLog(projectID, runID string) error {
	_, err := db.DB.Exec(
		`INSERT INTO runs (id, project_id, started_at, status) VALUES (?, ?, ?, 'running')`,
		runID, projectID, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func failLog(runID string, err error) {
	if _, execErr := db.DB.Exec(
		`UPDATE runs SET finished_at = ?, status = 'failed', error = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), err.Error(), runID,
	); execErr != nil {
		log.Printf("Warning: failed to log run failure for %s: %v", runID, execErr)
	}
}

func finishLog(runID string) error {
	_, err := db.DB.Exec(
		`UPDATE runs SET finished_at = ?, status = 'completed' WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), runID,
	)
	return err
}
