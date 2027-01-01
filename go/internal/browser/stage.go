package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/overload"
)

// The deadline of one browser page, in time that relatex runs (overload.WithRunningTime; the Go side of lib/relatex/browser_stage.rb): stageBase
// plus stagePerPage for each PDF page the served page holds, estimated from its bytes (pageBytes; 60 s +
// 4 s: a 1 MB chapter gets 2.3 min, an 11 MB one 15.7 min), times a load factor. Every command has its own limit, but a write to a browser that stopped reading,
// a reply that never comes on a connection that stays open, or a run of slow commands each under its
// limit could still hold a conversion and its session slot for hours (books/0003, 0004, 0006, 0007 sat
// 30+ minutes at 0 CPU, 2026-11-22). At the deadline the connection is closed: every wait on the
// browser ends, and the stage fails as an infrastructure failure, never a verdict on the product.
const (
	stageBase    = 60 * time.Second
	stagePerPage = 4 * time.Second
	// stageQuarter and stageMaxFactor make the load factor: 1 up to a quarter of the cores busy, then
	// in proportion, at most 4.
	stageQuarter   = 0.25
	stageMaxFactor = 4.0
	// pageBytes estimates the PDF pages a served page holds: a book.s reading page holds 55 to 82 kB
	// per PDF page (books 0001, 0003, 0004, 0006, 0007), so 50 kB errs long.
	pageBytes = 50_000
)

// The environment variables the Ruby stage reads too: a fixed bound (a test's), or other base and
// per-page seconds.
const (
	stageVariable     = "RELATEX_BROWSER_STAGE_SECONDS"
	stageBaseVariable = "RELATEX_BROWSER_STAGE_BASE_SECONDS"
	stagePageVariable = "RELATEX_BROWSER_STAGE_PAGE_SECONDS"
)

// errStageExpired begins the failure of a browser stage that passed its deadline.
var errStageExpired = errors.New("browser stage timed out")

// stagePlan is one stage's deadline: base times the load factor, extended once when the machine got
// busier by the time it is reached.
type stagePlan struct {
	base     time.Duration
	pages    int
	factor   float64
	extended bool
	load     func() float64
}

// newStagePlan is the plan of a stage over pages PDF pages, its load factor sampled now.
func newStagePlan(pages int, load func() float64) *stagePlan {
	return &stagePlan{base: stageBaseFor(pages), pages: pages, factor: loadFactor(load()), load: load}
}

// stageBaseFor is the deadline before the load factor: the fixed bound, else base plus per-page seconds.
func stageBaseFor(pages int) time.Duration {
	if fixed := seconds(os.Getenv(stageVariable), 0); fixed > 0 {
		return fixed
	}
	return seconds(os.Getenv(stageBaseVariable), stageBase) +
		seconds(os.Getenv(stagePageVariable), stagePerPage)*time.Duration(pages)
}

// seconds is a positive number of seconds from the environment, or fallback.
func seconds(value string, fallback time.Duration) time.Duration {
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || number <= 0 {
		return fallback
	}
	return time.Duration(number * float64(time.Second))
}

// loadFactor is the slowdown a busy machine earns: 1 up to a quarter of the cores busy, then in
// proportion, at most 4 (50% busy: 2; 100%: 4).
func loadFactor(fraction float64) float64 {
	return min(max(fraction/stageQuarter, 1), stageMaxFactor)
}

func (p *stagePlan) limit() time.Duration { return time.Duration(float64(p.base) * p.factor) }

// extend raises the factor once, when the machine is busier now than when the stage started.
func (p *stagePlan) extend() bool {
	if p.extended {
		return false
	}
	p.extended = true
	now := loadFactor(p.load())
	if now <= p.factor {
		return false
	}
	p.factor = now
	return true
}

// failure is the stage's timeout as the diagnostic names it.
func (p *stagePlan) failure() error {
	return fmt.Errorf("%w after %d s (base %d s, %d pages, load factor %.2f; infrastructure failure)", errStageExpired,
		int(p.limit().Round(time.Second)/time.Second), int(p.base.Round(time.Second)/time.Second), p.pages, p.factor)
}

// watchdog ends a stage's browser connection at the plan's deadline.
type watchdog struct {
	mu      sync.Mutex
	plan    *stagePlan
	browser *connection
	err     error
	stop    chan struct{}
}

// startWatchdog starts the clock of a stage.
func startWatchdog(plan *stagePlan) *watchdog {
	dog := &watchdog{plan: plan, stop: make(chan struct{})}
	go dog.run()
	return dog
}

func (w *watchdog) run() {
	limit := w.plan.limit()
	for w.ranFor(limit) {
		if !w.plan.extend() {
			w.expire()
			return
		}
		limit = w.plan.limit() - limit
	}
}

// ranFor waits until relatex has run for the limit; false when the stage is over before.
func (w *watchdog) ranFor(limit time.Duration) bool {
	limited, cancel := overload.WithRunningTime(context.Background(), limit)
	defer cancel()
	select {
	case <-w.stop:
		return false
	case <-limited.Done():
		return true
	}
}

// expire records the stage's failure and closes the connection of the browser it watches.
func (w *watchdog) expire() {
	w.mu.Lock()
	w.err = w.plan.failure()
	browser := w.browser
	w.mu.Unlock()
	if browser != nil {
		browser.expire(w.err)
	}
}

// attach watches browser; a stage already past its deadline closes it at once.
func (w *watchdog) attach(browser *connection) {
	w.mu.Lock()
	w.browser = browser
	err := w.err
	w.mu.Unlock()
	if err != nil {
		browser.expire(err)
	}
}

// expired is the stage's failure once its deadline passed, else nil.
func (w *watchdog) expired() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

// halt stops the clock (the stage is over).
func (w *watchdog) halt() { close(w.stop) }

// servedSize is the size of the page root serves (index.html), 0 when it has none.
func servedSize(root string) int64 {
	info, err := os.Stat(filepath.Join(root, "index.html"))
	if err != nil {
		return 0
	}
	return info.Size()
}

// busyFraction is the busy fraction of the machine's processors over a short sample of /proc/stat
// (LoadGate's sampler, not the lagging load average); 0 where it cannot be read.
func busyFraction() float64 {
	first, ok := cpuTimes()
	if !ok {
		return 0
	}
	time.Sleep(250 * time.Millisecond)
	second, ok := cpuTimes()
	if !ok {
		return 0
	}
	total, idle := second[0]-first[0], second[1]-first[1]
	if total <= 0 {
		return 0
	}
	return float64(total-idle) / float64(total)
}

// cpuTimes is /proc/stat's total and idle (idle plus iowait) time of all processors.
func cpuTimes() ([2]int64, bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return [2]int64{}, false
	}
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) < 6 || fields[0] != "cpu" {
		return [2]int64{}, false
	}
	var times [2]int64
	for index, field := range fields[1:] {
		value, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return [2]int64{}, false
		}
		times[0] += value
		if index == 3 || index == 4 {
			times[1] += value
		}
	}
	return times, true
}
