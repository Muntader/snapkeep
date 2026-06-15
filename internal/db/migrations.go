package db

const schema = `
CREATE TABLE IF NOT EXISTS projects (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  path TEXT NOT NULL,
  interval_seconds INTEGER NOT NULL DEFAULT 10800,
  keep_last INTEGER NOT NULL DEFAULT 3,
  include_git INTEGER NOT NULL DEFAULT 1,
  enabled INTEGER NOT NULL DEFAULT 1,
  last_content_hash TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS s3_config (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  bucket TEXT NOT NULL,
  region TEXT NOT NULL,
  prefix TEXT NOT NULL DEFAULT 'snapshots',
  endpoint TEXT,
  storage_class TEXT DEFAULT 'STANDARD',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS snapshots (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  s3_key TEXT NOT NULL,
  manifest_key TEXT,
  checksum_sha256 TEXT,
  created_at TEXT NOT NULL,
  size_bytes INTEGER,
  file_count INTEGER,
  git_branch TEXT,
  git_commit TEXT,
  status TEXT NOT NULL DEFAULT 'completed',
  error TEXT,
  FOREIGN KEY(project_id) REFERENCES projects(id)
);

CREATE TABLE IF NOT EXISTS runs (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  started_at TEXT NOT NULL,
  finished_at TEXT,
  status TEXT NOT NULL,
  error TEXT,
  FOREIGN KEY(project_id) REFERENCES projects(id)
);

CREATE INDEX IF NOT EXISTS idx_snapshots_project ON snapshots(project_id);
CREATE INDEX IF NOT EXISTS idx_snapshots_created ON snapshots(created_at);
CREATE INDEX IF NOT EXISTS idx_runs_project ON runs(project_id);
`
