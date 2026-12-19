package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type countingRunner struct {
	calls atomic.Int32
}

func (c *countingRunner) AutoStartDueTasks(context.Context) (int, error) {
	c.calls.Add(1)
	return 1, nil
}

func TestSchedulerRunsTicksAndStopsCleanly(t *testing.T) {
	runner := &countingRunner{}
	sched := New(runner, 15*time.Millisecond, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sched.Start(ctx)

	deadline := time.Now().Add(500 * time.Millisecond)
	for runner.calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := runner.calls.Load(); got < 3 {
		t.Fatalf("expected >= 3 scheduler ticks, got %d", got)
	}

	sched.Stop()
	afterStop := runner.calls.Load()
	time.Sleep(50 * time.Millisecond)
	if got := runner.calls.Load(); got != afterStop {
		t.Fatalf("scheduler continued ticking after Stop(): before=%d after=%d", afterStop, got)
	}
}
