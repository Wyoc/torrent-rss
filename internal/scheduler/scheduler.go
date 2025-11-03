package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// Task is a function that performs work and can be scheduled.
// It receives a context for cancellation and returns an error if it fails.
type Task func(ctx context.Context) error

// Scheduler runs a task periodically at a configured interval.
// It supports graceful shutdown via context cancellation and tracks
// execution statistics.
type Scheduler struct {
	// interval is the time between task executions
	interval time.Duration

	// task is the function to execute periodically
	task Task

	// logger for recording scheduler operations
	logger *logrus.Logger

	// mu protects the stats fields
	mu sync.RWMutex

	// lastRun is when the task was last executed
	lastRun time.Time

	// nextRun is when the task is scheduled to run next
	nextRun time.Time

	// totalRuns is the number of times the task has executed
	totalRuns int64

	// totalErrors is the number of times the task returned an error
	totalErrors int64

	// running indicates if the scheduler is currently running
	running bool
}

// Stats contains scheduler statistics
type Stats struct {
	LastRun     time.Time
	NextRun     time.Time
	TotalRuns   int64
	TotalErrors int64
	Running     bool
}

// New creates a new Scheduler with the given interval and task.
//
// Parameters:
//   - interval: Time between task executions (must be > 0)
//   - task: Function to execute periodically
//   - logger: Logger for scheduler operations
//
// Returns:
//   - Configured Scheduler instance
func New(interval time.Duration, task Task, logger *logrus.Logger) *Scheduler {
	if logger == nil {
		logger = logrus.New()
	}

	return &Scheduler{
		interval: interval,
		task:     task,
		logger:   logger,
	}
}

// Start begins executing the task periodically until the context is cancelled.
// The task runs immediately on start, then at the configured interval.
//
// This method blocks until the context is cancelled. Run it in a goroutine
// if you need non-blocking behavior.
//
// Parameters:
//   - ctx: Context for cancellation
//
// Returns:
//   - Error if the scheduler was already running
//
// Thread-safe: Safe for concurrent use
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("scheduler already running")
	}
	s.running = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	s.logger.WithFields(logrus.Fields{
		"interval": s.interval,
	}).Info("Scheduler starting")

	// Run immediately on start
	s.executeTask(ctx)

	// Create ticker for periodic execution
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Scheduler stopping due to context cancellation")
			return ctx.Err()
		case <-ticker.C:
			s.executeTask(ctx)
		}
	}
}

// executeTask runs the task and updates statistics
func (s *Scheduler) executeTask(ctx context.Context) {
	s.mu.Lock()
	s.lastRun = time.Now()
	s.nextRun = s.lastRun.Add(s.interval)
	s.totalRuns++
	currentRun := s.totalRuns
	s.mu.Unlock()

	s.logger.WithFields(logrus.Fields{
		"run_number": currentRun,
		"timestamp":  s.lastRun,
	}).Debug("Executing scheduled task")

	// Execute task
	err := s.task(ctx)

	if err != nil {
		s.mu.Lock()
		s.totalErrors++
		s.mu.Unlock()

		s.logger.WithError(err).WithFields(logrus.Fields{
			"run_number": currentRun,
		}).Error("Scheduled task failed")
	} else {
		s.logger.WithFields(logrus.Fields{
			"run_number": currentRun,
		}).Debug("Scheduled task completed successfully")
	}
}

// GetStats returns current scheduler statistics.
//
// Returns:
//   - Stats with current execution statistics
//
// Thread-safe: Safe for concurrent use
func (s *Scheduler) GetStats() Stats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return Stats{
		LastRun:     s.lastRun,
		NextRun:     s.nextRun,
		TotalRuns:   s.totalRuns,
		TotalErrors: s.totalErrors,
		Running:     s.running,
	}
}

// IsRunning returns true if the scheduler is currently running.
//
// Thread-safe: Safe for concurrent use
func (s *Scheduler) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.running
}

// GetLastRun returns the time when the task was last executed.
// Returns zero time if the task has never run.
//
// Thread-safe: Safe for concurrent use
func (s *Scheduler) GetLastRun() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.lastRun
}

// GetNextRun returns the time when the task is scheduled to run next.
// Returns zero time if the scheduler is not running.
//
// Thread-safe: Safe for concurrent use
func (s *Scheduler) GetNextRun() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.nextRun
}
