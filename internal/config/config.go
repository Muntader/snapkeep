package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	HomeDir string
	EnvPath string
	DBPath  string
	TempDir string

	AwsAccessKeyID     string
	AwsSecretAccessKey string
}

// reads ~/.snapkeep/.env for aws keys (or under SNAPKEEP_HOME if set)
func Load() (*Config, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("home dir: %w", err)
	}
	if snapHome := os.Getenv("SNAPKEEP_HOME"); snapHome != "" {
		homeDir = snapHome
	}

	snapDir := filepath.Join(homeDir, ".snapkeep")
	envPath := filepath.Join(snapDir, ".env")

	c := &Config{
		HomeDir: homeDir,
		EnvPath: envPath,
		DBPath:  filepath.Join(snapDir, "snapkeep.db"),
		TempDir: filepath.Join(snapDir, "tmp"),
	}

	if err := godotenv.Load(envPath); err != nil && !os.IsNotExist(err) {
		log.Printf("Warning: failed to load .env file: %v", err)
	}

	c.AwsAccessKeyID = os.Getenv("SNAPKEEP_AWS_ACCESS_KEY_ID")
	c.AwsSecretAccessKey = os.Getenv("SNAPKEEP_AWS_SECRET_ACCESS_KEY")

	return c, nil
}

func (c *Config) SnapDir() string {
	return filepath.Join(c.HomeDir, ".snapkeep")
}

func (c *Config) EnsureDirs() error {
	for _, d := range []string{c.SnapDir(), c.TempDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			return fmt.Errorf("create dir %s: %w", d, err)
		}
	}
	return nil
}

func (c *Config) WriteEnvFile(accessKey, secretKey string) error {
	if err := c.EnsureDirs(); err != nil {
		return fmt.Errorf("ensure dirs: %w", err)
	}
	quotedAccess := quoteEnvValue(accessKey)
	quotedSecret := quoteEnvValue(secretKey)
	content := fmt.Sprintf(`# Snapkeep AWS credentials
# This file contains sensitive information.
# Protect it like a password.
SNAPKEEP_AWS_ACCESS_KEY_ID=%s
SNAPKEEP_AWS_SECRET_ACCESS_KEY=%s
`, quotedAccess, quotedSecret)
	return os.WriteFile(c.EnvPath, []byte(content), 0600)
}

func quoteEnvValue(val string) string {
	if val == "" {
		return ""
	}
	needsQuotes := false
	for _, ch := range val {
		if ch == ' ' || ch == '#' || ch == '$' || ch == '\\' || ch == '\'' || ch == '"' || ch == '\n' || ch == '\r' {
			needsQuotes = true
			break
		}
	}
	if !needsQuotes {
		return val
	}
	escaped := strings.ReplaceAll(val, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, "\n", `\n`)
	escaped = strings.ReplaceAll(escaped, "\r", `\r`)
	return `"` + escaped + `"`
}
