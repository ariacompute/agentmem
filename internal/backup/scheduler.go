package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// SchedulerOptions configures a periodic backup loop.
type SchedulerOptions struct {
	Interval time.Duration
	Run      func(context.Context) error
	After    func(time.Duration) <-chan time.Time
}

// Scheduler runs one backup per interval until Stop. It is deliberately small:
// retention, single-flight and status live in the service.
type Scheduler struct {
	interval time.Duration
	run      func(context.Context) error
	after    func(time.Duration) <-chan time.Time

	mu      sync.Mutex
	started bool
	stop    chan struct{}
	done    chan struct{}
}

// NewScheduler returns a scheduler. A nil After uses time.After; a nil Run is a
// no-op so a misconfigured caller cannot panic a serve process.
func NewScheduler(opts SchedulerOptions) *Scheduler {
	after := opts.After
	if after == nil {
		after = time.After
	}
	run := opts.Run
	if run == nil {
		run = func(context.Context) error { return nil }
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	return &Scheduler{interval: interval, run: run, after: after}
}

// Start launches the loop. Repeated calls are ignored until Stop.
func (s *Scheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	stop := make(chan struct{})
	done := make(chan struct{})
	s.stop, s.done = stop, done
	s.mu.Unlock()
	go s.loop(ctx, stop, done)
}

// Stop ends the loop and waits for an in-flight run to return.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	s.started = false
	close(s.stop)
	done := s.done
	s.mu.Unlock()
	<-done
}

func (s *Scheduler) loop(ctx context.Context, stop, done chan struct{}) {
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-s.after(s.interval):
			if err := s.run(ctx); err != nil && !errors.Is(err, ErrBusy) {
				slog.Warn("backup run failed", "error_type", fmt.Sprintf("%T", err))
			}
		}
	}
}
