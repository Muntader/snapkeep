package cmd

import (
	"fmt"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize snapkeep configuration",
	Long:  `Create the ~/.snapkeep directory, SQLite database, and environment file.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if err := cfg.EnsureDirs(); err != nil {
			return fmt.Errorf("create directories: %w", err)
		}

		if err := db.Init(cfg.HomeDir); err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		defer db.Close()

		fmt.Println("Created ~/.snapkeep")
		fmt.Println("Created SQLite database")
		fmt.Println("Ready")
		return nil
	},
}
