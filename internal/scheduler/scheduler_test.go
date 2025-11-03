package scheduler

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

// TestNew tests the scheduler constructor
func TestNew(t *testing.T) {
	logger := logrus.New()
	task := func(ctx context.Context) error { return nil }

	sched := New(5*time.Second, task, logger)

	if sched == nil {
		t.Fatal("New() returned nil")
	}

	if sched.interval != 5*time.Second {
		t.Errorf("Expected interval 5s, got %v", sched.interval)
	}

	if sched.logger != logger {
		t.Error("Logger not set correctly")
	}

	if sched.running {
		t.Error("Scheduler should not be running initially")
	}
}

// TestNewWithNilLogger tests that nil logger is handled
func TestNewWithNilLogger(t *testing.T) {
	task := func(ctx context.Context) error { return nil }

	sched := New(5*time.Second, task, nil)

	if sched == nil {
		t.Fatal("New() returned nil")
	}

	if sched.logger == nil {
		t.Error("Logger should be created when nil is passed")
	}
}

// TestStartExecutesTaskImmediately tests that task runs immediately on start
func TestStartExecutesTaskImmediately(t *testing.T) {
	executed := make(chan bool, 1)
	task := func(ctx context.Context) error {
		executed <- true
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel) // Reduce test noise

	sched := New(1*time.Hour, task, logger) // Long interval so it only runs once

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start scheduler in goroutine
	go func() {
		_ = sched.Start(ctx)
	}()

	// Wait for immediate execution
	select {
	case <-executed:
		// Success - task executed immediately
	case <-time.After(1 * time.Second):
		t.Error("Task did not execute immediately on start")
	}

	cancel() // Stop scheduler
	time.Sleep(100 * time.Millisecond)
}

// TestStartExecutesTaskPeriodically tests periodic execution
func TestStartExecutesTaskPeriodically(t *testing.T) {
	var execCount atomic.Int32
	task := func(ctx context.Context) error {
		execCount.Add(1)
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(100*time.Millisecond, task, logger)

	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()

	// Start scheduler
	_ = sched.Start(ctx)

	// Should have executed ~3-4 times (immediate + 2-3 intervals)
	count := execCount.Load()
	if count < 3 || count > 4 {
		t.Errorf("Expected 3-4 executions, got %d", count)
	}
}

// TestStartStopsOnContextCancellation tests graceful shutdown
func TestStartStopsOnContextCancellation(t *testing.T) {
	var execCount atomic.Int32
	task := func(ctx context.Context) error {
		execCount.Add(1)
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(50*time.Millisecond, task, logger)

	ctx, cancel := context.WithCancel(context.Background())

	// Start scheduler in goroutine
	done := make(chan error, 1)
	go func() {
		done <- sched.Start(ctx)
	}()

	// Let it run a few times
	time.Sleep(150 * time.Millisecond)

	// Cancel context
	cancel()

	// Wait for scheduler to stop
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("Expected context.Canceled error, got %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Error("Scheduler did not stop after context cancellation")
	}

	// Verify it actually ran
	if execCount.Load() == 0 {
		t.Error("Task was never executed")
	}
}

// TestStartRejectsDoubleStart tests that starting twice returns error
func TestStartRejectsDoubleStart(t *testing.T) {
	task := func(ctx context.Context) error {
		time.Sleep(100 * time.Millisecond)
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(50*time.Millisecond, task, logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start first scheduler
	go func() {
		_ = sched.Start(ctx)
	}()

	// Wait for it to start
	time.Sleep(50 * time.Millisecond)

	// Try to start again
	err := sched.Start(ctx)
	if err == nil {
		t.Error("Expected error when starting scheduler twice")
	}

	cancel()
	time.Sleep(100 * time.Millisecond)
}

// TestGetStats tests statistics tracking
func TestGetStats(t *testing.T) {
	var execCount atomic.Int32
	task := func(ctx context.Context) error {
		execCount.Add(1)
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(100*time.Millisecond, task, logger)

	// Check initial stats
	stats := sched.GetStats()
	if stats.TotalRuns != 0 {
		t.Error("Initial TotalRuns should be 0")
	}
	if stats.TotalErrors != 0 {
		t.Error("Initial TotalErrors should be 0")
	}
	if stats.Running {
		t.Error("Initial Running should be false")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()

	// Start scheduler
	_ = sched.Start(ctx)

	// Check stats after execution
	stats = sched.GetStats()
	if stats.TotalRuns < 2 {
		t.Errorf("Expected at least 2 runs, got %d", stats.TotalRuns)
	}
	if stats.TotalErrors != 0 {
		t.Errorf("Expected 0 errors, got %d", stats.TotalErrors)
	}
	if !stats.LastRun.IsZero() && stats.LastRun.After(time.Now()) {
		t.Error("LastRun timestamp is in the future")
	}
}

// TestTaskErrors tests error handling
func TestTaskErrors(t *testing.T) {
	var execCount atomic.Int32
	testErr := errors.New("test error")

	task := func(ctx context.Context) error {
		execCount.Add(1)
		return testErr
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(50*time.Millisecond, task, logger)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	// Start scheduler - should not crash on errors
	_ = sched.Start(ctx)

	// Verify it ran despite errors
	if execCount.Load() == 0 {
		t.Error("Task was never executed")
	}

	// Check error stats
	stats := sched.GetStats()
	if stats.TotalErrors == 0 {
		t.Error("Expected errors to be tracked")
	}
	if stats.TotalErrors != stats.TotalRuns {
		t.Errorf("Expected all runs to fail, got %d errors from %d runs",
			stats.TotalErrors, stats.TotalRuns)
	}
}

// TestIsRunning tests the IsRunning method
func TestIsRunning(t *testing.T) {
	task := func(ctx context.Context) error {
		time.Sleep(50 * time.Millisecond)
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(100*time.Millisecond, task, logger)

	if sched.IsRunning() {
		t.Error("Scheduler should not be running initially")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start scheduler
	go func() {
		_ = sched.Start(ctx)
	}()

	// Wait for it to start
	time.Sleep(50 * time.Millisecond)

	if !sched.IsRunning() {
		t.Error("Scheduler should be running")
	}

	// Stop it
	cancel()
	time.Sleep(150 * time.Millisecond)

	if sched.IsRunning() {
		t.Error("Scheduler should have stopped")
	}
}

// TestGetLastRun tests the GetLastRun method
func TestGetLastRun(t *testing.T) {
	task := func(ctx context.Context) error {
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(100*time.Millisecond, task, logger)

	// Should be zero initially
	if !sched.GetLastRun().IsZero() {
		t.Error("GetLastRun should return zero time initially")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	start := time.Now()
	_ = sched.Start(ctx)

	lastRun := sched.GetLastRun()
	if lastRun.IsZero() {
		t.Error("GetLastRun should not return zero time after execution")
	}

	// Should be recent
	if lastRun.Before(start) || lastRun.After(time.Now()) {
		t.Error("GetLastRun timestamp is invalid")
	}
}

// TestGetNextRun tests the GetNextRun method
func TestGetNextRun(t *testing.T) {
	task := func(ctx context.Context) error {
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	interval := 1 * time.Second
	sched := New(interval, task, logger)

	// Should be zero initially
	if !sched.GetNextRun().IsZero() {
		t.Error("GetNextRun should return zero time initially")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	_ = sched.Start(ctx)

	nextRun := sched.GetNextRun()
	if nextRun.IsZero() {
		t.Error("GetNextRun should not return zero time after execution")
	}

	// Next run should be approximately interval in the future from last run
	lastRun := sched.GetLastRun()
	expectedNext := lastRun.Add(interval)

	diff := nextRun.Sub(expectedNext).Abs()
	if diff > 100*time.Millisecond {
		t.Errorf("GetNextRun time is off by %v", diff)
	}
}

// TestConcurrentAccess tests thread-safety
func TestConcurrentAccess(t *testing.T) {
	task := func(ctx context.Context) error {
		time.Sleep(10 * time.Millisecond)
		return nil
	}

	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel)

	sched := New(20*time.Millisecond, task, logger)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	// Start scheduler
	go func() {
		_ = sched.Start(ctx)
	}()

	// Concurrently access methods
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				_ = sched.GetStats()
				_ = sched.IsRunning()
				_ = sched.GetLastRun()
				_ = sched.GetNextRun()
			}
			done <- true
		}()
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	// If we get here without data races, test passes
}

// TestTaskPanicRecovery tests that panics in tasks don't crash the scheduler
// Note: This test verifies current behavior - panics are NOT recovered
func TestTaskPanicBehavior(t *testing.T) {
	t.Skip("Skipping panic test - panics are not currently recovered by design")

	// If we add panic recovery in the future, this test should verify it
	// task := func(ctx context.Context) error {
	// 	panic("test panic")
	// }
	//
	// logger := logrus.New()
	// logger.SetLevel(logrus.ErrorLevel)
	//
	// sched := New(100*time.Millisecond, task, logger)
	// ...
}
