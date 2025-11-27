package jobs

import (
	"log"

	"github.com/robfig/cron/v3"
)

// Job interface represents a schedulable job
type Job interface {
	Run()
	GetSchedule() string
	GetName() string
}

// Scheduler manages cron jobs
type Scheduler struct {
	cron *cron.Cron
	jobs []Job
}

// NewScheduler creates a new job scheduler
func NewScheduler() *Scheduler {
	// Create cron with seconds precision and logging
	c := cron.New(cron.WithSeconds())

	return &Scheduler{
		cron: c,
		jobs: make([]Job, 0),
	}
}

// AddJob registers a new job with the scheduler
func (s *Scheduler) AddJob(job Job) error {
	schedule := job.GetSchedule()
	name := job.GetName()

	_, err := s.cron.AddFunc(schedule, func() {
		log.Printf("⏰ [Scheduler] Starting job: %s", name)
		job.Run()
		log.Printf("✅ [Scheduler] Completed job: %s", name)
	})

	if err != nil {
		return err
	}

	s.jobs = append(s.jobs, job)
	log.Printf("📅 [Scheduler] Registered job: %s (schedule: %s)", name, schedule)

	return nil
}

// Start begins running all scheduled jobs
func (s *Scheduler) Start() {
	log.Printf("🚀 [Scheduler] Starting scheduler with %d jobs", len(s.jobs))
	s.cron.Start()

	// Log all registered jobs
	for _, job := range s.jobs {
		log.Printf("   - %s: %s", job.GetName(), job.GetSchedule())
	}
}

// Stop gracefully stops the scheduler
func (s *Scheduler) Stop() {
	log.Println("🛑 [Scheduler] Stopping scheduler...")
	ctx := s.cron.Stop()
	<-ctx.Done()
	log.Println("✅ [Scheduler] Scheduler stopped")
}

// RunJobNow executes a specific job immediately (for testing)
func (s *Scheduler) RunJobNow(jobName string) {
	for _, job := range s.jobs {
		if job.GetName() == jobName {
			log.Printf("▶️ [Scheduler] Running job manually: %s", jobName)
			job.Run()
			return
		}
	}
	log.Printf("⚠️ [Scheduler] Job not found: %s", jobName)
}

// ListJobs returns all registered jobs
func (s *Scheduler) ListJobs() []string {
	names := make([]string, len(s.jobs))
	for i, job := range s.jobs {
		names[i] = job.GetName()
	}
	return names
}

