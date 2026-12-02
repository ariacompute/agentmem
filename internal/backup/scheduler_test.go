package backup

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNewSchedulerDefaults(t *testing.T) {
	s := NewScheduler(SchedulerOptions{})
	if s.interval != 6*time.Hour || s.after == nil || s.run == nil {
		t.Fatalf("defaults = %+v", s)
	}
	if err := s.run(context.Background()); err != nil {
		t.Fatalf("nil run = %v", err)
	}
	if s.after(time.Second) == nil {
		t.Fatal("default after returned nil")
	}
}

func TestSchedulerRunsAndStops(t *testing.T) {
	ticks := make(chan time.Time)
	ran := make(chan error, 1)
	s := NewScheduler(SchedulerOptions{
		Interval: time.Millisecond,
		After:    func(time.Duration) <-chan time.Time { return ticks },
		Run:      func(context.Context) error { ran <- nil; return nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	s.Start(ctx) // repeated Start is ignored
	ticks <- time.Now()
	<-ran
	s.Stop()
	s.Stop() // repeated Stop is a no-op
	select {
	case ticks <- time.Now():
	default:
	}
	time.Sleep(time.Millisecond)
	select {
	case <-ran:
		t.Fatal("run after stop")
	default:
	}
}

func TestSchedulerLoopErrors(t *testing.T) {
	for _, runErr := range []error{errors.New("boom"), ErrBusy} {
		ticks := make(chan time.Time)
		ran := make(chan struct{}, 1)
		s := NewScheduler(SchedulerOptions{
			After: func(time.Duration) <-chan time.Time { return ticks },
			Run: func(context.Context) error {
				ran <- struct{}{}
				return runErr
			},
		})
		s.Start(context.Background())
		ticks <- time.Now()
		<-ran
		s.Stop()
	}
}

func TestSchedulerStopsOnContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := NewScheduler(SchedulerOptions{
		After: func(time.Duration) <-chan time.Time { return make(chan time.Time) },
	})
	s.Start(ctx)
	<-s.done
}
