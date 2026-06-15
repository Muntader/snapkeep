// Package db holds one process-wide SQLite connection for snapkeep.
// The global handle is intentional: snapkeep is a single CLI or daemon
// process, so a lightweight singleton beats wiring a DB through every call.
package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

var (
	DB   *sql.DB
	mu   sync.Mutex
	open bool
)

// open sqlite, run schema if needed
func Init(homeDir string) error {
	mu.Lock()
	defer mu.Unlock()

	if open && DB != nil {
		return nil
	}

	dir := filepath.Join(homeDir, ".snapkeep")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create snapkeep dir: %w", err)
	}

	dbPath := filepath.Join(dir, "snapkeep.db")
	var err error
	DB, err = sql.Open("sqlite", dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	DB.SetMaxOpenConns(1)

	if _, err := DB.Exec("PRAGMA journal_mode=WAL"); err != nil {
		log.Printf("Warning: failed to set WAL mode: %v", err)
	}
	if _, err := DB.Exec("PRAGMA foreign_keys=ON"); err != nil {
		log.Printf("Warning: failed to enable foreign keys: %v", err)
	}
	if _, err := DB.Exec("PRAGMA busy_timeout=5000"); err != nil {
		log.Printf("Warning: failed to set busy timeout: %v", err)
	}

	if err := runMigrations(); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	open = true
	return nil
}

func runMigrations() error {
	if _, err := DB.Exec(schema); err != nil {
		return err
	}

	if _, err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS schema_version (
			version INTEGER PRIMARY KEY
		)
	`); err != nil {
		return err
	}

	var count int
	if err := DB.QueryRow("SELECT COUNT(*) FROM schema_version").Scan(&count); err != nil {
		return fmt.Errorf("read schema version count: %w", err)
	}
	if count == 0 {
		if _, err := DB.Exec("ALTER TABLE snapshots ADD COLUMN checksum_sha256 TEXT"); err != nil {
			if !strings.Contains(err.Error(), "duplicate column") {
				return fmt.Errorf("add checksum_sha256 column: %w", err)
			}
		}
		if _, err := DB.Exec("INSERT INTO schema_version (version) VALUES (1)"); err != nil {
			return fmt.Errorf("insert schema version 1: %w", err)
		}
	}

	version, err := currentSchemaVersion()
	if err != nil {
		return err
	}
	if version < 2 {
		if _, err := DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_name ON projects(name)`); err != nil {
			return fmt.Errorf("create unique project name index: %w", err)
		}
		if _, err := DB.Exec("INSERT INTO schema_version (version) VALUES (2)"); err != nil {
			return fmt.Errorf("insert schema version 2: %w", err)
		}
	}

	if version < 3 {
		if _, err := DB.Exec(`ALTER TABLE projects ADD COLUMN last_content_hash TEXT DEFAULT ''`); err != nil {
			if !strings.Contains(err.Error(), "duplicate column") {
				return fmt.Errorf("add last_content_hash column: %w", err)
			}
		}
		if _, err := DB.Exec("INSERT INTO schema_version (version) VALUES (3)"); err != nil {
			return fmt.Errorf("insert schema version 3: %w", err)
		}
	}

	return nil
}

func currentSchemaVersion() (int, error) {
	var version int
	err := DB.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_version").Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

// SchemaVersion returns the current applied schema version (for tests).
func SchemaVersion() (int, error) {
	if DB == nil {
		return 0, sql.ErrConnDone
	}
	return currentSchemaVersion()
}

func Close() {
	mu.Lock()
	defer mu.Unlock()

	if DB != nil {
		DB.Close()
		DB = nil
		open = false
	}
}
