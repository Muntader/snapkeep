package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "snapkeep",
	Short: "Automatic project snapshot backup for developers",
	Long: `Snapkeep is a lightweight developer backup daemon that automatically
snapshots selected project folders to S3-compatible storage.
It respects .gitignore, stores backup metadata locally in SQLite,
runs as a background service, and keeps only the latest snapshots
based on your retention rules.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.Version = resolveVersion()
	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(s3Cmd)
	rootCmd.AddCommand(projectCmd)
	rootCmd.AddCommand(backupCmd)
	rootCmd.AddCommand(restoreCmd)
	rootCmd.AddCommand(cleanupCmd)
	rootCmd.AddCommand(daemonCmd)
	rootCmd.AddCommand(serviceCmd)
}
