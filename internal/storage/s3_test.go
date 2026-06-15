package storage

import (
	"testing"

	"github.com/Muntader/snapkeep/internal/db"
)

func TestArchiveKey(t *testing.T) {
	sc := &S3Config{Prefix: "snapshots"}
	got := sc.ArchiveKey("myapp", "2024", "06", "15", "2024-06-15T12-00-00Z.tar.zst")
	want := "snapshots/myapp/2024/06/15/2024-06-15T12-00-00Z.tar.zst"
	if got != want {
		t.Fatalf("ArchiveKey = %q, want %q", got, want)
	}
}

func TestManifestKey(t *testing.T) {
	sc := &S3Config{Prefix: "backups"}
	got := sc.ManifestKey("myapp", "2024", "06", "15", "2024-06-15T12-00-00Z")
	want := "backups/myapp/2024/06/15/2024-06-15T12-00-00Z.manifest.json"
	if got != want {
		t.Fatalf("ManifestKey = %q, want %q", got, want)
	}
}

func TestSaveLoadConfig(t *testing.T) {
	home := t.TempDir()
	if err := db.Init(home); err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer db.Close()

	in := &S3Config{
		Bucket:       "my-bucket",
		Region:       "us-east-1",
		Prefix:       "proj-snaps",
		Endpoint:     "https://s3.example.com",
		StorageClass: "STANDARD",
	}
	if err := SaveConfig(in); err != nil {
		t.Fatalf("save config: %v", err)
	}

	out, err := LoadConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if out.Bucket != in.Bucket || out.Region != in.Region || out.Prefix != in.Prefix ||
		out.Endpoint != in.Endpoint || out.StorageClass != in.StorageClass {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", out, in)
	}
}

func TestLoadConfigMissing(t *testing.T) {
	home := t.TempDir()
	if err := db.Init(home); err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer db.Close()

	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error when s3 config row is missing")
	}
}
