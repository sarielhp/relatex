// Package overload stops relatex when the computer is overloaded ("overload_stop" in the global
// configuration, off by default; decision 209). On, it looks at the machine once a second and before
// every program relatex starts, and stops at the first reading over a limit: a stop that comes late
// comes from a process that no longer gets to run. Off, it costs one nil test. Without Linux's /proc
// it does nothing.
package overload

import (
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// ExitStatus is the exit status of a stop: EX_TEMPFAIL, "try again later", never a failed document.
const ExitStatus = 75

const interval = time.Second

// Limits are the limits of "overload_stop"; a zero limit is not checked.
type Limits struct {
	LoadPerCore       float64 // the load average over the last minute, for each processor
	FreeMemoryPercent float64 // the memory still available, of all of it
}

// DefaultLimits are the limits a section that is on does not set.
var DefaultLimits = Limits{LoadPerCore: 2.5, FreeMemoryPercent: 12}

// Hooks are what a stop needs from the packages above this one.
type Hooks struct {
	Freeze  func()        // suspends every program this process started: they take no more while it explains itself
	Kill    func()        // kills them, without waiting
	Clean   func()        // removes what a stopped run would leave beside the user's files
	LogPath func() string // the file a stop is noted in
}

var (
	limits   atomic.Pointer[Limits]
	cores    atomic.Int64 // the computer's processors, counted when the check is turned on
	stopping atomic.Bool
	watching sync.Once
	hooks    Hooks
	exit     = os.Exit
)

// SetHooks joins the given hooks to those already set; call it before Enable.
func SetHooks(added Hooks) {
	if added.Freeze != nil {
		hooks.Freeze = added.Freeze
	}
	if added.Kill != nil {
		hooks.Kill = added.Kill
	}
	if added.Clean != nil {
		hooks.Clean = added.Clean
	}
	if added.LogPath != nil {
		hooks.LogPath = added.LogPath
	}
}

// Enable turns the check on, or off with nil, and looks at once: relatex does not start on a
// computer that is overloaded already.
func Enable(chosen *Limits) {
	if chosen == nil {
		limits.Store(nil)
		return
	}
	cores.Store(int64(processors(procRoot())))
	limits.Store(chosen)
	check(momentStart)
	watching.Do(func() { go watch() })
}

func watch() {
	for range time.Tick(interval) {
		check(momentRunning)
	}
}

// Command is exec.Command after a look at the machine: relatex starts no program on an overloaded one.
func Command(name string, arguments ...string) *exec.Cmd {
	check(momentRunning)
	return exec.Command(name, arguments...)
}

// Hold never returns once a stop has begun: a run whose programs a stop killed fails, and must not
// report that failure or exit with its status before the stop does.
func Hold() {
	if stopping.Load() {
		select {}
	}
}

func check(when moment) {
	chosen := limits.Load()
	if chosen == nil {
		return
	}
	Hold()
	seen, ok := read(procRoot(), int(cores.Load()))
	if !ok || !seen.over(*chosen) {
		return
	}
	if !stopping.CompareAndSwap(false, true) {
		select {}
	}
	stop(when, seen, *chosen)
}

// The message and the cleaning are bounded: a reader that does not read, or a disk that does not answer,
// must not keep relatex running.
const (
	tellingLimit  = 2 * time.Second
	cleaningLimit = 5 * time.Second
)

func stop(when moment, seen reading, chosen Limits) {
	run(hooks.Freeze)
	within(tellingLimit, func() { tell(os.Stderr, when, seen, chosen) })
	run(hooks.Kill)
	within(cleaningLimit, func() { run(hooks.Clean) })
	exit(ExitStatus)
}

func run(hook func()) {
	if hook != nil {
		hook()
	}
}

func within(limit time.Duration, work func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		work()
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
}
