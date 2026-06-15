package cmd

import (
	"fmt"
	"github.com/Muntader/snapkeep/internal/backup"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/storage"
	"time"

	"github.com/spf13/cobra"
)

var backupCmd = &cobra.Command{
	Use:   "backup",
	Short: "Run and manage backups",
}

var backupRunCmd = &cobra.Command{
	Use:   "run [project-name]",
	Short: "Run backup for a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectName := args[0]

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

		if running, err := backup.HasRunningBackup(project.ID); err != nil {
			return fmt.Errorf("check running backups: %w", err)
		} else if running {
			return fmt.Errorf("backup already in progress for project %q (likely running via daemon)", projectName)
		}

		scfg, err := loadS3Config(cfg)
		if err != nil {
			return err
		}

		if err := initStorage(scfg); err != nil {
			return err
		}

		runner := backup.NewRunner(cfg)
		return runner.Run(project)
	},
}

var backupListCmd = &cobra.Command{
	Use:   "list [project-name]",
	Short: "List snapshots for a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectName := args[0]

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

		rows, err := db.DB.Query(
			`SELECT id, s3_key, created_at, size_bytes, file_count, git_branch, git_commit, status, error
			 FROM snapshots WHERE project_id = ? ORDER BY created_at DESC`,
			project.ID,
		)
		if err != nil {
			return fmt.Errorf("query snapshots: %w", err)
		}
		defer rows.Close()

		fmt.Printf("%-36s %-25s %-12s %-10s %-20s\n", "SNAPSHOT ID", "CREATED", "SIZE", "FILES", "GIT BRANCH")
		fmt.Println("------------------------------------    -------------------------    ------------    ---------    --------------------")

		for rows.Next() {
			var id, s3Key, createdAt, status string
			var sizeBytes, fileCount int64
			var gitBranch, gitCommit, errMsg *string
			if scanErr := rows.Scan(&id, &s3Key, &createdAt, &sizeBytes, &fileCount, &gitBranch, &gitCommit, &status, &errMsg); scanErr != nil {
				return fmt.Errorf("scan snapshot: %w", scanErr)
			}

			gitBranchStr := "-"
			if gitBranch != nil {
				gitBranchStr = *gitBranch
			}

			t, parseErr := time.Parse(time.RFC3339, createdAt)
			timeStr := createdAt
			if parseErr == nil {
				timeStr = t.Format("2006-01-02 15:04:05")
			}

			sizeStr := formatSize(sizeBytes)
			fmt.Printf("%-36s %-25s %-12s %-10d %-20s\n", id, timeStr, sizeStr, fileCount, gitBranchStr)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate snapshots: %w", err)
		}

		return nil
	},
}

func init() {
	backupCmd.AddCommand(backupRunCmd)
	backupCmd.AddCommand(backupListCmd)
}

func loadProject(name string) (backup.ProjectConfig, error) {
	var p backup.ProjectConfig
	var includeGit int
	err := db.DB.QueryRow(
		`SELECT id, name, path, interval_seconds, keep_last, include_git
		 FROM projects WHERE name = ?`, name,
	).Scan(&p.ID, &p.Name, &p.Path, &p.IntervalSeconds, &p.KeepLast, &includeGit)
	if err != nil {
		return p, fmt.Errorf("project %q not found", name)
	}
	p.IncludeGit = includeGit == 1
	return p, nil
}

func loadS3Config(cfg *config.Config) (*storage.S3Config, error) {
	scfg, err := storage.LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("load S3 config: %w\nRun 'snapkeep s3 setup' first", err)
	}

	scfg.AccessKeyID = cfg.AwsAccessKeyID
	scfg.SecretKey = cfg.AwsSecretAccessKey

	if scfg.AccessKeyID == "" || scfg.SecretKey == "" {
		return nil, fmt.Errorf("AWS credentials not found in ~/.snapkeep/.env")
	}

	return scfg, nil
}

func initStorage(scfg *storage.S3Config) error {
	return storage.InitClient(scfg)
}

func formatSize(bytes int64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(bytes)/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(bytes)/(1<<20))
	case bytes >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(bytes)/(1<<10))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
