package scheduler

import (
	"log"
	"github.com/Muntader/snapkeep/internal/backup"
	"github.com/Muntader/snapkeep/internal/db"
	"sync"
	"time"
)

type Scheduler struct {
	mu      sync.Mutex
	timers  map[string]*time.Timer
	stopCh  map[string]chan struct{}
	busy    map[string]bool
	runner  *backup.Runner
	stopped bool
	wg      sync.WaitGroup
}

func New(runner *backup.Runner) *Scheduler {
	return &Scheduler{
		timers: make(map[string]*time.Timer),
		stopCh: make(map[string]chan struct{}),
		busy:   make(map[string]bool),
		runner: runner,
	}
}

// kick off interval timer for one project
func (s *Scheduler) StartProject(project backup.ProjectConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped {
		return
	}

	if _, exists := s.timers[project.ID]; exists {
		return
	}

	interval := time.Duration(project.IntervalSeconds) * time.Second

	// random delay up to 30s so backups dont all fire at once
	jitter := time.Duration(time.Now().UnixNano()%30000) * time.Millisecond

	stop := make(chan struct{})
	s.stopCh[project.ID] = stop

	timer := time.NewTimer(jitter)
	s.timers[project.ID] = timer

	s.wg.Add(1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("Scheduler: panic in project %s goroutine: %v", project.Name, r)
			}
		}()
		defer s.wg.Done()

		for {
			select {
			case <-timer.C:
				s.mu.Lock()
				if s.busy[project.ID] {
					s.mu.Unlock()
					log.Printf("Scheduler: backup for %s still in progress, skipping", project.Name)
					timer.Reset(interval)
					continue
				}
				s.busy[project.ID] = true
				s.mu.Unlock()

				running, err := backup.HasRunningBackup(project.ID)
				if err != nil {
					log.Printf("Scheduler: failed to check running backup for %s: %v", project.Name, err)
				} else if running {
					log.Printf("Scheduler: backup for %s already running in db, skipping", project.Name)
					s.mu.Lock()
					s.busy[project.ID] = false
					s.mu.Unlock()
					timer.Reset(interval)
					continue
				}

				// Skip-on-unchanged is scheduler-only; manual "snapkeep backup run" bypasses this check.
				currentHash, err := backup.ComputeContentHash(project.Path, project.IncludeGit)
				if err != nil {
					log.Printf("Scheduler: failed to compute content hash for %s: %v — proceeding with backup", project.Name, err)
				} else {
					storedHash, err := db.GetProjectContentHash(project.ID)
					if err != nil {
						log.Printf("Scheduler: failed to read content hash for %s: %v — proceeding with backup", project.Name, err)
					} else if storedHash != "" && currentHash == storedHash {
						log.Printf("project %s: no changes since last snapshot, skipping", project.Name)
						s.mu.Lock()
						s.busy[project.ID] = false
						s.mu.Unlock()
						timer.Reset(interval)
						continue
					}
				}

				log.Printf("project %s: changes detected, starting snapshot", project.Name)
				if err := s.runner.Run(project); err != nil {
					log.Printf("Scheduler: backup failed for %s: %v", project.Name, err)
				}

				s.mu.Lock()
				s.busy[project.ID] = false
				s.mu.Unlock()

				timer.Reset(interval)

			case <-stop:
				timer.Stop()
				return
			}
		}
	}()

	log.Printf("Scheduler: started project %s with interval %v (jitter %v)", project.Name, interval, jitter)
}

func (s *Scheduler) StopProject(projectID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if stop, exists := s.stopCh[projectID]; exists {
		if timer, ok := s.timers[projectID]; ok {
			timer.Stop()
		}
		close(stop)
		delete(s.timers, projectID)
		delete(s.stopCh, projectID)
		delete(s.busy, projectID)
		log.Printf("Scheduler: stopped project %s", projectID)
	}
}

func (s *Scheduler) StopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, stop := range s.stopCh {
		if timer, ok := s.timers[id]; ok {
			timer.Stop()
		}
		close(stop)
		delete(s.timers, id)
		delete(s.stopCh, id)
		delete(s.busy, id)
	}
	s.stopped = true
}

func (s *Scheduler) Wait() {
	s.wg.Wait()
}
