package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// AutoStarter abstracts the service auto-start entrypoint so scheduler tests stay fast and isolated.
type AutoStarter interface {
	AutoStartDueTasks(ctx context.Context) (int, error)
}

// Scheduler periodically transitions unstarted tasks whose planned_start_date has arrived
// in their team's timezone to in_progress.
type Scheduler struct {
	runner   AutoStarter
	interval time.Duration
	logger   *slog.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// New constructs a Scheduler with a default 1-minute interval when interval <= 0.
func New(runner AutoStarter, interval time.Duration, logger *slog.Logger) *Scheduler {
	if interval <= 0 {
		interval = time.Minute
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{
		runner:   runner,
		interval: interval,
		logger:   logger,
	}
}

// Start launches the background goroutine and returns immediately.
// Cancel parentCtx or call Stop() for graceful shutdown.
func (s *Scheduler) Start(parentCtx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})
	s.cancel = cancel
	s.done = done

	go func() {
		defer close(done)
		s.tick(ctx)

		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.tick(ctx)
			}
		}
	}()
}

// Stop signals the scheduler loop to exit and waits for clean shutdown.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	done := s.done
	s.cancel = nil
	s.done = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	tickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	n, err := s.runner.AutoStartDueTasks(tickCtx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Warn("auto-start scheduler tick failed", "err", err)
		}
		return
	}
	if n > 0 {
		s.logger.Info("auto-started due tasks", "count", n)
	}
}
