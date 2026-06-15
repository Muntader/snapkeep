package cmd

import (
	"fmt"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/storage"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var s3Cmd = &cobra.Command{
	Use:   "s3",
	Short: "Configure S3-compatible storage",
}

var s3SetupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Set up S3-compatible storage",
	Long: `Configure S3-compatible storage (AWS S3, Cloudflare R2, Backblaze B2, MinIO, DigitalOcean Spaces).
Credentials are stored in ~/.snapkeep/.env.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if err := db.Init(cfg.HomeDir); err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		defer db.Close()

		qs := []*survey.Question{
			{
				Name:     "bucket",
				Prompt:   &survey.Input{Message: "Bucket:"},
				Validate: survey.Required,
			},
			{
				Name:     "region",
				Prompt:   &survey.Input{Message: "Region:", Default: "us-east-1"},
				Validate: survey.Required,
			},
			{
				Name:   "endpoint",
				Prompt: &survey.Input{Message: "Endpoint (leave empty for AWS):"},
			},
			{
				Name:     "prefix",
				Prompt:   &survey.Input{Message: "Prefix:", Default: "snapshots"},
				Validate: survey.Required,
			},
			{
				Name:     "accessKey",
				Prompt:   &survey.Password{Message: "Access key:"},
				Validate: survey.Required,
			},
			{
				Name:     "secretKey",
				Prompt:   &survey.Password{Message: "Secret key:"},
				Validate: survey.Required,
			},
		}

		answers := struct {
			Bucket    string
			Region    string
			Endpoint  string
			Prefix    string
			AccessKey string
			SecretKey string
		}{}

		if err := survey.Ask(qs, &answers); err != nil {
			return fmt.Errorf("setup cancelled: %w", err)
		}

		scfg := &storage.S3Config{
			Bucket:       answers.Bucket,
			Region:       answers.Region,
			Prefix:       answers.Prefix,
			Endpoint:     answers.Endpoint,
			StorageClass: "STANDARD",
			AccessKeyID:  answers.AccessKey,
			SecretKey:    answers.SecretKey,
		}

		var testUpload bool
		if err := survey.AskOne(&survey.Confirm{
			Message: "Test connection?",
			Default: true,
		}, &testUpload); err != nil {
			return fmt.Errorf("test prompt cancelled: %w", err)
		}

		if testUpload {
			fmt.Println("Testing connection...")
			if err := storage.TestConnection(scfg); err != nil {
				return fmt.Errorf("connection test failed: %w", err)
			}
			fmt.Println("Connection OK")
		}

		if err := storage.SaveConfig(scfg); err != nil {
			return fmt.Errorf("save config: %w", err)
		}

		if answers.AccessKey != "" && answers.SecretKey != "" {
			if err := cfg.WriteEnvFile(answers.AccessKey, answers.SecretKey); err != nil {
				return fmt.Errorf("write env file: %w", err)
			}
		}

		fmt.Println("S3 configuration saved")
		return nil
	},
}

func init() {
	s3Cmd.AddCommand(s3SetupCmd)
}
