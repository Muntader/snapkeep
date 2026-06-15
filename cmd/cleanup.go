package cmd

import (
	"fmt"
	"github.com/Muntader/snapkeep/internal/backup"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var cleanupCmd = &cobra.Command{
	Use:   "cleanup [project-name]",
	Short: "Cleanup old backups for a project",
	Long: `Remove old snapshots keeping only the latest N for a project.
Uses the project's configured retention count, or --keep flag to override.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectName := args[0]

		keepOverride, err := cmd.Flags().GetInt("keep")
		if err != nil {
			return fmt.Errorf("parse keep flag: %w", err)
		}
		keepFlagSet := cmd.Flags().Changed("keep")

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

		keep := project.KeepLast
		if keepFlagSet {
			keep = keepOverride
		}

		if keep == 0 {
			fmt.Println("WARNING: keep=0 will delete ALL completed snapshots for this project!")
			var confirm string
			if err := survey.AskOne(&survey.Input{
				Message: fmt.Sprintf("Type '%s' to confirm deleting all snapshots:", projectName),
			}, &confirm); err != nil {
				return fmt.Errorf("cancelled: %w", err)
			}
			if confirm != projectName {
				return fmt.Errorf("confirmation mismatch: expected '%s'", projectName)
			}
		}

		fmt.Printf("Cleaning up %s, keeping %d snapshots...\n", projectName, keep)
		if err := backup.RunCleanup(project.ID, keep); err != nil {
			return fmt.Errorf("cleanup: %w", err)
		}
		fmt.Println("Cleanup complete")
		return nil
	},
}

func init() {
	cleanupCmd.Flags().Int("keep", 0, "Number of snapshots to keep (0 to delete all)")
}
