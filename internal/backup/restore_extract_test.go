package backup

import (
	"testing"
)

func TestValidateTarPath(t *testing.T) {
	root := "/tmp/restore"

	tests := []struct {
		name    string
		entry   string
		wantErr bool
	}{
		{"normal file", "src/main.go", false},
		{"nested dir", "src/pkg/foo.go", false},
		{"dot dot", "../etc/passwd", true},
		{"absolute", "/etc/passwd", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTarPath(tt.entry, root)
			if tt.wantErr && err == nil {
				t.Fatalf("expected error for %q", tt.entry)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.entry, err)
			}
		})
	}
}

func TestValidateSymlinkTarget(t *testing.T) {
	root := t.TempDir()

	tests := []struct {
		name    string
		link    string
		wantErr bool
	}{
		{"relative inside", "data/file.txt", false},
		{"parent escape", "../../outside", true},
		{"absolute", "/etc/passwd", true},
		{"empty", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSymlinkTarget(tt.link, root)
			if tt.wantErr && err == nil {
				t.Fatalf("expected error for link %q", tt.link)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error for link %q: %v", tt.link, err)
			}
		})
	}
}
