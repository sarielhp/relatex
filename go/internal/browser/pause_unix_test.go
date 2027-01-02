//go:build unix

package browser

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

const pausedStage = "RELATEX_TEST_PAUSED_STAGE"

// A browser stage is not said to have taken too long because relatex was stopped (the load control) for longer than the stage's limit.
func TestAPauseUsesUpNoStage(t *testing.T) {
	t.Parallel()
	if os.Getenv(pausedStage) != "" {
		dog := startWatchdog(newStagePlan(0, func() float64 { return 0 }))
		defer dog.halt()
		time.Sleep(600 * time.Millisecond)
		if err := dog.expired(); err != nil {
			t.Fatal(err)
		}
		return
	}
	program := exec.Command(os.Args[0], "-test.run", "^TestAPauseUsesUpNoStage$", "-test.v")
	program.Env = append(os.Environ(), pausedStage+"=1", "RELATEX_BROWSER_STAGE_SECONDS=2")
	var said strings.Builder
	program.Stdout, program.Stderr = &said, &said
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if err := program.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	if err := program.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if err := program.Wait(); err != nil {
		t.Errorf("%v: %s", err, said.String())
	}
}
