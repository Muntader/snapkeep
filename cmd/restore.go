package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"github.com/Muntader/snapkeep/internal/backup"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/storage"

	"github.com/AlecAivazis/survey/v2"
	"github.com/klauspost/compress/zstd"
	"github.com/spf13/cobra"
)

var restoreCmd = &cobra.Command{
	Use:   "restore [project-name]",
	Short: "Restore a project from a backup snapshot",
	Long: `Restore a project from a backup snapshot to the original path or a specified output directory.
By default restores the latest completed snapshot. Use --snapshot to specify a snapshot ID.
Use --output to restore to a different directory.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectName := args[0]
		snapshotID, err := cmd.Flags().GetString("snapshot")
		if err != nil {
			return fmt.Errorf("parse snapshot flag: %w", err)
		}
		outputPath, err := cmd.Flags().GetString("output")
		if err != nil {
			return fmt.Errorf("parse output flag: %w", err)
		}

		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if err := db.Init(cfg.HomeDir); err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		defer db.Close()

		project, err := loadProject(projectName)
		if err != nil {
			return err
		}

		scfg, err := loadS3Config(cfg)
		if err != nil {
			return err
		}

		if err := initStorage(scfg); err != nil {
			return err
		}

		var s3Key, expectedChecksum string
		if snapshotID != "" {
			err = db.DB.QueryRow(
				`SELECT s3_key, COALESCE(checksum_sha256,'') FROM snapshots WHERE id = ? AND project_id = ? AND status = 'completed'`,
				snapshotID, project.ID,
			).Scan(&s3Key, &expectedChecksum)
			if err != nil {
				return fmt.Errorf("snapshot %q not found for project %q", snapshotID, projectName)
			}
		} else {
			err = db.DB.QueryRow(
				`SELECT s3_key, COALESCE(checksum_sha256,'') FROM snapshots WHERE project_id = ? AND status = 'completed' ORDER BY created_at DESC LIMIT 1`,
				project.ID,
			).Scan(&s3Key, &expectedChecksum)
			if err != nil {
				return fmt.Errorf("no completed snapshots found for project %q", projectName)
			}
		}

		restorePath := project.Path
		if outputPath != "" {
			restorePath = outputPath
		}

		if restorePath == project.Path {
			fmt.Printf("WARNING: This will overwrite existing files in %s!\n", restorePath)
		} else {
			fmt.Printf("Files will be restored to %s\n", restorePath)
		}

		force, err := cmd.Flags().GetBool("force")
		if err != nil {
			return fmt.Errorf("parse force flag: %w", err)
		}

		if !force {
			var confirm1 string
			if err := survey.AskOne(&survey.Input{
				Message: fmt.Sprintf("Type '%s' to confirm restore:", projectName),
			}, &confirm1); err != nil {
				return fmt.Errorf("cancelled: %w", err)
			}
			if confirm1 != projectName {
				return fmt.Errorf("confirmation mismatch: expected '%s'", projectName)
			}

			var confirm2 string
			if err := survey.AskOne(&survey.Input{
				Message: fmt.Sprintf("Type '%s' again to proceed:", projectName),
			}, &confirm2); err != nil {
				return fmt.Errorf("cancelled: %w", err)
			}
			if confirm2 != projectName {
				return fmt.Errorf("confirmation mismatch: expected '%s'", projectName)
			}
		}

		fmt.Printf("Restoring %q from snapshot %s\n", projectName, s3Key)
		fmt.Printf("Output directory: %s\n", restorePath)

		if err := os.MkdirAll(restorePath, 0755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}

		if err := cfg.EnsureDirs(); err != nil {
			return fmt.Errorf("ensure snapkeep dirs: %w", err)
		}

		tmpFile := filepath.Join(cfg.TempDir, "restore-"+project.ID+".tar.zst")
		defer os.Remove(tmpFile)

		fmt.Println("Downloading archive...")
		body, size, err := storage.DownloadObject(s3Key)
		if err != nil {
			return fmt.Errorf("download archive: %w", err)
		}
		defer body.Close()

		log.Printf("Downloading %s (%d bytes)", s3Key, size)

		hash := sha256.New()
		tmpF, err := os.Create(tmpFile)
		if err != nil {
			return fmt.Errorf("create temp file: %w", err)
		}

		written, err := io.Copy(tmpF, io.TeeReader(body, hash))
		tmpF.Close()
		if err != nil {
			return fmt.Errorf("download archive to disk: %w", err)
		}
		log.Printf("Downloaded %d bytes to %s", written, tmpFile)

		if expectedChecksum != "" {
			actualChecksum := hex.EncodeToString(hash.Sum(nil))
			if actualChecksum != expectedChecksum {
				return fmt.Errorf("checksum mismatch: expected %s, got %s — archive may be corrupted", expectedChecksum, actualChecksum)
			}
			log.Printf("Checksum verified: %s", actualChecksum)
		} else {
			log.Printf("WARNING: no checksum recorded for this snapshot — archive integrity was not verified")
		}

		tmpF, err = os.Open(tmpFile)
		if err != nil {
			return fmt.Errorf("open temp archive: %w", err)
		}
		defer tmpF.Close()

		zr, err := zstd.NewReader(tmpF)
		if err != nil {
			return fmt.Errorf("zstd decompressor: %w", err)
		}
		defer zr.Close()

		extractDir, err := os.MkdirTemp(cfg.TempDir, "restore-extract-*")
		if err != nil {
			return fmt.Errorf("create extract temp dir: %w", err)
		}
		defer os.RemoveAll(extractDir)

		// extract archive - checks paths so you cant escape output dir
		extracted, err := backup.ExtractTar(zr, extractDir)
		if err != nil {
			return fmt.Errorf("extract archive: %w", err)
		}

		if err := backup.CopyDirTree(extractDir, restorePath); err != nil {
			return fmt.Errorf("copy restored files to %s: %w", restorePath, err)
		}

		fmt.Printf("Restore complete: %d files and directories extracted to %s\n", extracted, restorePath)
		return nil
	},
}

func init() {
	restoreCmd.Flags().String("snapshot", "", "Snapshot ID to restore (default: latest)")
	restoreCmd.Flags().String("output", "", "Output directory (default: original project path)")
	restoreCmd.Flags().Bool("force", false, "Skip confirmation prompts")
}
