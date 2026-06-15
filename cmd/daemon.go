package cmd

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"github.com/Muntader/snapkeep/internal/backup"
	"github.com/Muntader/snapkeep/internal/config"
	"github.com/Muntader/snapkeep/internal/db"
	"github.com/Muntader/snapkeep/internal/scheduler"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Run the snapkeep background daemon",
	Long: `Run the snapkeep backup scheduler as a background daemon.
This is typically managed by systemd via 'snapkeep service install'.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if err := db.Init(cfg.HomeDir); err != nil {
			return fmt.Errorf("init database: %w", err)
		}

		scfg, err := loadS3Config(cfg)
		if err != nil {
			return err
		}

		if err := initStorage(scfg); err != nil {
			return err
		}

		rows, err := db.DB.Query(
			`SELECT id, name, path, interval_seconds, keep_last, include_git
			 FROM projects WHERE enabled = 1`,
		)
		if err != nil {
			return fmt.Errorf("load projects: %w", err)
		}
		defer rows.Close()

		var projects []backup.ProjectConfig
		for rows.Next() {
			var p backup.ProjectConfig
			var includeGit int
			if err := rows.Scan(&p.ID, &p.Name, &p.Path, &p.IntervalSeconds, &p.KeepLast, &includeGit); err != nil {
				log.Printf("Warning: skipping project: %v", err)
				continue
			}
			p.IncludeGit = includeGit == 1
			projects = append(projects, p)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate projects: %w", err)
		}

		if len(projects) == 0 {
			log.Println("No enabled projects found. Add one with 'snapkeep project add'")
			db.Close()
			return nil
		}

		runner := backup.NewRunner(cfg)
		sched := scheduler.New(runner)

		log.Printf("Starting daemon with %d project(s)", len(projects))
		for _, p := range projects {
			log.Printf("Scheduling project %q (every %ds)", p.Name, p.IntervalSeconds)
			sched.StartProject(p)
		}

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh
		log.Printf("Received signal %v, shutting down...", sig)

		sched.StopAll()

		done := make(chan struct{})
		go func() {
			sched.Wait()
			close(done)
		}()

		select {
		case <-done:
			log.Println("All backups completed, exiting")
		case <-time.After(30 * time.Second):
			log.Println("Timed out waiting for backups to finish, exiting")
		}

		db.Close()
		return nil
	},
}
