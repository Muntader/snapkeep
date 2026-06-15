package cmd

import (
	"testing"

	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
)

func TestFormatSize(t *testing.T) {
	tests := []struct {
		bytes int64
		want  string
	}{
		{512, "512 B"},
		{2048, "2.0 KiB"},
		{5 << 20, "5.0 MiB"},
		{3 << 30, "3.0 GiB"},
	}
	for _, tc := range tests {
		if got := formatSize(tc.bytes); got != tc.want {
			t.Errorf("formatSize(%d) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}

func TestLoadProject(t *testing.T) {
	home := t.TempDir()
	if err := db.Init(home); err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer db.Close()

	now := "2024-06-15T12:00:00Z"
	_, err := db.DB.Exec(
		`INSERT INTO projects (id, name, path, interval_seconds, keep_last, include_git, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		"p1", "myapp", "/tmp/myapp", 3600, 5, 0, now, now,
	)
	if err != nil {
		t.Fatalf("insert project: %v", err)
	}

	got, err := loadProject("myapp")
	if err != nil {
		t.Fatalf("loadProject: %v", err)
	}
	if got.ID != "p1" || got.Name != "myapp" || got.Path != "/tmp/myapp" ||
		got.IntervalSeconds != 3600 || got.KeepLast != 5 || got.IncludeGit {
		t.Fatalf("unexpected project: %+v", got)
	}

	if _, err := loadProject("missing"); err == nil {
		t.Fatal("expected error for missing project")
	}
}

func TestLoadS3Config(t *testing.T) {
	home := t.TempDir()
	if err := db.Init(home); err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer db.Close()

	cfg := &config.Config{
		HomeDir:            home,
		AwsAccessKeyID:     "key-id",
		AwsSecretAccessKey: "secret",
	}

	if _, err := loadS3Config(cfg); err == nil {
		t.Fatal("expected error when s3 config row is missing")
	}

	now := "2024-06-15T12:00:00Z"
	_, err := db.DB.Exec(
		`INSERT INTO s3_config (id, bucket, region, prefix, endpoint, storage_class, created_at, updated_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?)`,
		"bucket", "us-east-1", "snapshots", "", "STANDARD", now, now,
	)
	if err != nil {
		t.Fatalf("insert s3 config: %v", err)
	}

	scfg, err := loadS3Config(cfg)
	if err != nil {
		t.Fatalf("loadS3Config: %v", err)
	}
	if scfg.Bucket != "bucket" || scfg.AccessKeyID != "key-id" || scfg.SecretKey != "secret" {
		t.Fatalf("unexpected s3 config: %+v", scfg)
	}

	cfg.AwsAccessKeyID = ""
	if _, err := loadS3Config(cfg); err == nil {
		t.Fatal("expected error when AWS credentials are missing")
	}
}

func TestRootCommandTree(t *testing.T) {
	want := map[string]bool{
		"init":     true,
		"s3":       true,
		"project":  true,
		"backup":   true,
		"restore":  true,
		"cleanup":  true,
		"daemon":   true,
		"service":  true,
	}
	for _, cmd := range rootCmd.Commands() {
		delete(want, cmd.Name())
	}
	if len(want) != 0 {
		t.Fatalf("root command missing subcommands: %v", want)
	}
}
