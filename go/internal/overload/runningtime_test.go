package overload

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

func TestARunningTimeEndsAsADeadline(t *testing.T) {
	ctx, cancel := WithRunningTime(context.Background(), 40*time.Millisecond)
	defer cancel()
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the limit never came")
	}
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Errorf("ended with %v", ctx.Err())
	}
}

func TestACanceledRunningTimeIsNoDeadline(t *testing.T) {
	ctx, cancel := WithRunningTime(context.Background(), time.Hour)
	if ctx.Err() != nil {
		t.Errorf("already ended: %v", ctx.Err())
	}
	cancel()
	<-ctx.Done()
	if !errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Errorf("ended with %v", ctx.Err())
	}
}

func TestTheEndOfTheParentEndsARunningTime(t *testing.T) {
	parent, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	ctx, cancel := WithRunningTime(parent, time.Hour)
	defer cancel()
	<-ctx.Done()
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Errorf("ended with %v", ctx.Err())
	}
}

// A program over its limit is killed as with context.WithTimeout.
func TestARunningTimeKillsItsProgram(t *testing.T) {
	ctx, cancel := WithRunningTime(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	if err := exec.CommandContext(ctx, "sleep", "20").Run(); err == nil || time.Since(started) > 10*time.Second {
		t.Errorf("ended after %v with %v", time.Since(started), err)
	}
}

// The time between two looks counts whole on a busy computer, and as one look when relatex was stopped between them.
func TestAPauseCountsAsOneLook(t *testing.T) {
	const look = 500 * time.Millisecond
	for passed, want := range map[time.Duration]time.Duration{
		look: look, 3 * look: 3 * look, 95 * time.Second: look,
	} {
		if got := counted(passed, look); got != want {
			t.Errorf("%v counts as %v, want %v", passed, got, want)
		}
	}
}
