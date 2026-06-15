# snapkeep

I was always needed a tool to take backups of my projects besides Github. Sometimes i forget to commit, things get messy, and i need to go back but there's no commit to go back to. i use nvim and there's no built-in history that helps revert accidental deletes or changes. So i built this.

This is a personal project but i'm sharing it maybe it will help someone.

## What it does

- Backs up your project folders to s3 compatible storage on a schedule
- Respects .gitignore it reads `.gitignore` from your project AND from all parent folders up to root (so if your project is inside a bigger repo or a monorepo, those ignore rules apply too)
- Keeps only the last N snapshots (old ones get cleaned up automatically)
- Runs as a background daemon via systemd (Just test on arch linux)
- Stores metadata locally in SQLite so you can list and restore snapshots
- Saves git branch/commit info with each backup so you know what state things were in

## How to use it

1. Initialize

```bash
snapkeep init
```

Creates `~/.snapkeep` with the database and config file.

2. Set up S3 storage

```bash
snapkeep s3 setup
```

It'll ask for your bucket, region, endpoint, access key, secret key, and storage class. Works with AWS S3, Cloudflare R2, Backblaze B2, MinIO, DigitalOcean Spaces anything S3compatible.

3. Add a project to back up

```bash
snapkeep project add {your_project_path}
```

You will see:

- **Project name**: defaults to the folder name
- **Backup interval**: how often to back up (e.g. `3h`, `30m`, `6h`)
- **Keep latest**: how many recent snapshots to keep (default 3)
- **Include .git folder**: whether to include the `.git` directory in the backup

4. Run a backup manually

```bash
snapkeep backup run {your_project_name}
```

Or let the daemon handle it on schedule.

5. Set up the daemon

```bash
snapkeep service install
snapkeep service start
```

Runs in the background and backs up all enabled projects on their configured intervals.

6. List backups

```bash
snapkeep backup list my-project
```

Shows snapshot IDs, timestamps, sizes, file counts, and git branch info.

7. Restore

```bash
snapkeep restore my-project
```

Restores the latest snapshot to the original project path. You can also specify a snapshot ID or an output directory:

```bash
snapkeep restore my-project --snapshot <id> --output /some/other/path
```

8. Manual cleanup

```bash
snapkeep cleanup my-project
```

Deletes old snapshots beyond the configured retention count. Use `--keep N` to override.

How ignores work

The tool respects `.gitignore` the same way git does patterns are loaded in order, and the closest `.gitignore` wins. But it also goes one step further: it walks up from your project folder to the filesystem root and loads any `.gitignore` it finds along the way. So if you keep a common `.gitignore` in a parent folder (like a monorepo root or your home directory), those patterns get applied too.

There's also a built-in list of common stuff to always skip: `node_modules`, `dist`, `build`, `.next`, `__pycache__`, `.DS_Store`, compiled binaries, and similar junk.

## Development

```bash
make test    # go test ./...
make vet     # go vet ./...
make build   # produces ./snapkeep
make all     # vet, test, build
```

## License

MIT — see [LICENSE](LICENSE).

## Notes

- The restore func is not tested yet
