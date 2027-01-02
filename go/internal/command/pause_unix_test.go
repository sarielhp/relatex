//go:build unix

package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const pausedRun = "RELATEX_TEST_PAUSED_RUN"

// A helper program is not said to have taken too long because relatex was stopped while it ran. The program still runs when relatex goes on:
// its end must not race with the limit's.
func TestAPauseUsesUpNoLimit(t *testing.T) {
	t.Parallel()
	if log := os.Getenv(pausedRun); log != "" {
		receipt, err := RunReceipt([]string{"sleep", "2.1"}, filepath.Dir(log), log, time.Second, nil)
		if err != nil || receipt.Timeout || receipt.Exit != 0 {
			t.Fatalf("stopped for longer than the limit: %+v %v", receipt, err)
		}
		return
	}
	log := filepath.Join(t.TempDir(), "sleep.log")
	program := exec.Command(os.Args[0], "-test.run", "^TestAPauseUsesUpNoLimit$", "-test.v")
	program.Env = append(os.Environ(), pausedRun+"="+log)
	var said strings.Builder
	program.Stdout, program.Stderr = &said, &said
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(log); err == nil {
			break
		}
	}
	time.Sleep(200 * time.Millisecond)
	if err := program.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if err := program.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if err := program.Wait(); err != nil {
		t.Errorf("%v: %s", err, said.String())
	}
}
