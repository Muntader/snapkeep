package cmd

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/storage"
	"strconv"
	"strings"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

type projectAnswers struct {
	Name       string
	Interval   string
	KeepLast   string
	IncludeGit bool
}

var projectCmd = &cobra.Command{
	Use:   "project",
	Short: "Manage backup projects",
}

var intervalValidator = survey.Validator(func(val interface{}) error {
	s, ok := val.(string)
	if !ok {
		return fmt.Errorf("invalid input type")
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: expected format like 30m, 1h, 6h", s)
	}
	if d < time.Minute {
		return fmt.Errorf("minimum interval is 1 minute")
	}
	return nil
})

var projectAddCmd = &cobra.Command{
	Use:   "add [path]",
	Short: "Add a project to backup",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectPath := args[0]

		if _, err := os.Stat(projectPath); os.IsNotExist(err) {
			return fmt.Errorf("path does not exist: %s", projectPath)
		}

		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if err := db.Init(cfg.HomeDir); err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		defer db.Close()

		answers := projectAnswers{}
		qs := []*survey.Question{
			{
				Name:     "name",
				Prompt:   &survey.Input{Message: "Project name:", Default: filepath.Base(projectPath)},
				Validate: survey.Required,
			},
			{
				Name: "interval",
				Prompt: &survey.Input{
					Message: "Backup every:",
					Default: "3h",
					Help:    "Examples: 30m, 1h, 6h, 24h",
				},
				Validate: intervalValidator,
			},
			{
				Name:     "keepLast",
				Prompt:   &survey.Input{Message: "Keep latest backups:", Default: "3"},
				Validate: survey.Required,
			},
			{
				Name:   "includeGit",
				Prompt: &survey.Confirm{Message: "Include .git folder:", Default: true},
			},
		}

		if err := survey.Ask(qs, &answers); err != nil {
			return fmt.Errorf("setup cancelled: %w", err)
		}

		dur, err := time.ParseDuration(answers.Interval)
		if err != nil {
			return fmt.Errorf("invalid interval %q: %w", answers.Interval, err)
		}

		intervalSeconds := int(dur.Seconds())

		keepLast := 3
		if answers.KeepLast != "" {
			n, err := strconv.Atoi(answers.KeepLast)
			if err != nil {
				return fmt.Errorf("invalid keep count %q: must be a number", answers.KeepLast)
			}
			if n < 0 {
				return fmt.Errorf("keep count must be >= 0")
			}
			keepLast = n
		}

		safeNameRe := regexp.MustCompile(`[^a-zA-Z0-9_.-]`)
		if safeNameRe.MatchString(answers.Name) {
			fmt.Printf("Warning: project name contains special characters that will be sanitized in file paths\n")
		}

		now := time.Now().UTC().Format(time.RFC3339)
		id := uuid.New().String()

		includeGit := 0
		if answers.IncludeGit {
			includeGit = 1
		}

		_, err = db.DB.Exec(
			`INSERT INTO projects (id, name, path, interval_seconds, keep_last, include_git, enabled, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, answers.Name, projectPath, intervalSeconds, keepLast, includeGit, now, now,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return fmt.Errorf("project name %q already exists", answers.Name)
			}
			return fmt.Errorf("insert project: %w", err)
		}

		fmt.Printf("Project %q added (backup every %s, keep %d)\n", answers.Name, answers.Interval, keepLast)
		return nil
	},
}

var projectListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all backup projects",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if err := db.Init(cfg.HomeDir); err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		defer db.Close()

		rows, err := db.DB.Query(
			`SELECT p.name, p.path, p.interval_seconds, p.keep_last, p.include_git,
			        (SELECT MAX(created_at) FROM snapshots WHERE project_id = p.id AND status = 'completed') as last_backup
			 FROM projects p ORDER BY p.name`,
		)
		if err != nil {
			return fmt.Errorf("query projects: %w", err)
		}
		defer rows.Close()

		fmt.Printf("%-20s %-30s %-10s %-6s %-20s\n", "NAME", "PATH", "INTERVAL", "KEEP", "LAST BACKUP")
		fmt.Println("------                          ------                        --------    ----    -----------")

		for rows.Next() {
			var name, path string
			var interval, keep int
			var includeGit int
			var lastBackup *string
			if err := rows.Scan(&name, &path, &interval, &keep, &includeGit, &lastBackup); err != nil {
				return fmt.Errorf("scan project: %w", err)
			}

			lastStr := "-"
			if lastBackup != nil {
				t, err := time.Parse(time.RFC3339, *lastBackup)
				if err == nil {
					lastStr = t.Format("2006-01-02 15:04")
				} else {
					lastStr = *lastBackup
				}
			}

			intervalStr := formatDuration(interval)
			fmt.Printf("%-20s %-30s %-10s %-6d %-20s\n", name, path, intervalStr, keep, lastStr)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate projects: %w", err)
		}

		return nil
	},
}

var projectRemoveCmd = &cobra.Command{
	Use:   "remove [project-name]",
	Short: "Remove a project from snapkeep",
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

		var projectID string
		err = db.DB.QueryRow(`SELECT id FROM projects WHERE name = ?`, projectName).Scan(&projectID)
		if err != nil {
			return fmt.Errorf("project %q not found", projectName)
		}

		var confirm string
		if err := survey.AskOne(&survey.Input{
			Message: fmt.Sprintf("Type '%s' to confirm removal:", projectName),
		}, &confirm); err != nil {
			return fmt.Errorf("cancelled: %w", err)
		}
		if confirm != projectName {
			return fmt.Errorf("confirmation mismatch: expected '%s'", projectName)
		}

		scfg, err := loadS3Config(cfg)
		if err != nil {
			return err
		}
		if err := initStorage(scfg); err != nil {
			return err
		}

		rows, err := db.DB.Query(`SELECT s3_key, manifest_key FROM snapshots WHERE project_id = ?`, projectID)
		if err != nil {
			return fmt.Errorf("query snapshots: %w", err)
		}
		defer rows.Close()

		var s3Errors []string
		for rows.Next() {
			var s3Key, manifestKey string
			if err := rows.Scan(&s3Key, &manifestKey); err != nil {
				continue
			}
			if err := storage.DeleteObject(s3Key); err != nil {
				s3Errors = append(s3Errors, fmt.Sprintf("%s: %v", s3Key, err))
			}
			if manifestKey != "" {
				if err := storage.DeleteObject(manifestKey); err != nil {
					s3Errors = append(s3Errors, fmt.Sprintf("%s: %v", manifestKey, err))
				}
			}
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate snapshots: %w", err)
		}
		if len(s3Errors) > 0 {
			return fmt.Errorf("failed to delete s3 objects: %s", strings.Join(s3Errors, "; "))
		}

		if _, err := db.DB.Exec(`DELETE FROM snapshots WHERE project_id = ?`, projectID); err != nil {
			log.Printf("Warning: failed to delete snapshot records: %v", err)
		}
		if _, err := db.DB.Exec(`DELETE FROM runs WHERE project_id = ?`, projectID); err != nil {
			log.Printf("Warning: failed to delete run records: %v", err)
		}
		if _, err := db.DB.Exec(`DELETE FROM projects WHERE id = ?`, projectID); err != nil {
			return fmt.Errorf("delete project: %w", err)
		}

		fmt.Printf("Project %q removed\n", projectName)
		return nil
	},
}

var projectDisableCmd = &cobra.Command{
	Use:   "disable [project-name]",
	Short: "Disable backups for a project",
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

		result, err := db.DB.Exec(`UPDATE projects SET enabled = 0, updated_at = ? WHERE name = ?`,
			time.Now().UTC().Format(time.RFC3339), projectName)
		if err != nil {
			return fmt.Errorf("disable project: %w", err)
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			return fmt.Errorf("project %q not found", projectName)
		}

		fmt.Printf("Project %q disabled\n", projectName)
		return nil
	},
}

var projectEnableCmd = &cobra.Command{
	Use:   "enable [project-name]",
	Short: "Enable backups for a project",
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

		result, err := db.DB.Exec(`UPDATE projects SET enabled = 1, updated_at = ? WHERE name = ?`,
			time.Now().UTC().Format(time.RFC3339), projectName)
		if err != nil {
			return fmt.Errorf("enable project: %w", err)
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			return fmt.Errorf("project %q not found", projectName)
		}

		fmt.Printf("Project %q enabled\n", projectName)
		return nil
	},
}

func init() {
	projectCmd.AddCommand(projectAddCmd)
	projectCmd.AddCommand(projectListCmd)
	projectCmd.AddCommand(projectRemoveCmd)
	projectCmd.AddCommand(projectDisableCmd)
	projectCmd.AddCommand(projectEnableCmd)
}

func formatDuration(seconds int) string {
	d := time.Duration(seconds) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("%dh%dm", h, m)
		}
		return fmt.Sprintf("%dh", h)
	}
	if m > 0 {
		if s > 0 {
			return fmt.Sprintf("%dm%ds", m, s)
		}
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%ds", s)
}
