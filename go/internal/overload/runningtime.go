package overload

import (
	"context"
	"errors"
	"time"
)

// A limit on a program's time counts the time in which relatex runs. The computer's load control stops relatex together with its programs;
// the clock goes on meanwhile, and at the first moment after the pause a program with a limit of a minute was killed for having taken a
// minute and a half (a document lost the name of a font so, papers3/0639, 2026-12-28).

const (
	limitLooks  = 50                     // a limit looks at the clock this often, unless it is shorter than 50 ms
	longestLook = 500 * time.Millisecond // the time between two looks, at most
	longestStep = 4                      // the looks' worth of time that may lie between two before it was a pause; a shorter pause counts whole
)

// WithRunningTime is like context.WithTimeout, for a limit that a pause of relatex does not use up. The context ends with DeadlineExceeded; one
// derived from it says Canceled then (its context.Cause is right), and Deadline knows no time.
func WithRunningTime(parent context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	go func() {
		if ranFor(ctx.Done(), limit) {
			cancel(context.DeadlineExceeded)
		}
	}()
	return runningTime{ctx}, func() { cancel(context.Canceled) }
}

// runningTime tells the limit's end as context.WithTimeout does.
type runningTime struct{ context.Context }

func (r runningTime) Err() error {
	if errors.Is(context.Cause(r.Context), context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return r.Context.Err()
}

// ranFor waits until relatex has run for the limit; false when done comes first.
func ranFor(done <-chan struct{}, limit time.Duration) bool {
	look := min(max(limit/limitLooks, time.Millisecond), longestLook)
	ticker := time.NewTicker(look)
	defer ticker.Stop()
	last, ran := time.Now(), time.Duration(0)
	for ran < limit {
		select {
		case <-done:
			return false
		case <-ticker.C:
			now := time.Now()
			ran += counted(now.Sub(last), look)
			last = now
		}
	}
	return true
}

// counted is how much of the time between two looks relatex ran: all of it, or one look's worth when it is too long for a busy computer.
func counted(passed, look time.Duration) time.Duration {
	if passed > longestStep*look {
		return look
	}
	return passed
}
