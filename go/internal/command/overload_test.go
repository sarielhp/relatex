//go:build !windows

package command

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/overload"
)

// overloadPlay is a made-up computer and a configuration with the check on, for a test binary
// started again as a process of its own.
type overloadPlay struct {
	proc        string
	environment []string
}

func newOverloadPlay(t *testing.T, load string) overloadPlay {
	t.Helper()
	root := t.TempDir()
	play := overloadPlay{proc: filepath.Join(root, "proc")}
	play.environment = append(os.Environ(), "XDG_CONFIG_HOME="+root, "RELATEX_OVERLOAD_PROC="+play.proc,
		"RELATEX_CACHE_ROOT="+filepath.Join(root, "cache"), "RELATEX_OVERLOAD_PLAY="+root)
	writeOverloadFile(t, filepath.Join(root, "relatex", "config.jsonc"), `{"overload_stop": {"enabled": true, "load_per_core": 2.5},} // on`)
	writeOverloadFile(t, filepath.Join(play.proc, "meminfo"), "MemTotal: 1000000 kB\nMemAvailable: 900000 kB\n")
	writeOverloadFile(t, filepath.Join(play.proc, "stat"), "cpu  1\ncpu0 1\ncpu1 1\n")
	play.load(t, load)
	return play
}

func (p overloadPlay) load(t *testing.T, load string) {
	t.Helper()
	writeOverloadFile(t, filepath.Join(p.proc, "loadavg.new"), load+" 0 0\n")
	if err := os.Rename(filepath.Join(p.proc, "loadavg.new"), filepath.Join(p.proc, "loadavg")); err != nil {
		t.Fatal(err)
	}
}

func writeOverloadFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func overloadExit(t *testing.T, err error, output string) {
	t.Helper()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != overload.ExitStatus {
		t.Fatalf("ended with %v, want exit status %d:\n%s", err, overload.ExitStatus, output)
	}
}

// Not a test by itself: the process the tests below start. It runs a long program.
func TestOverloadPlayed(t *testing.T) {
	root := os.Getenv("RELATEX_OVERLOAD_PLAY")
	if root == "" {
		t.Skip("started by the overload tests")
	}
	Run([]string{"sh", "-c", `echo $$ > "$1/pid.new"; mv "$1/pid.new" "$1/pid"; exec sleep 60`, "sh", root}, root,
		filepath.Join(root, "log"), time.Minute, nil)
	t.Error("the killed program's end was reported as a result")
}

func TestOverloadedComputerRefusesTheStart(t *testing.T) {
	t.Parallel()
	play := newOverloadPlay(t, "5.01")
	child := exec.Command(os.Args[0], "-test.run=^TestOverloadPlayed$")
	child.Env = play.environment
	output, err := child.CombinedOutput()
	overloadExit(t, err, string(output))
	if !strings.Contains(string(output), "relatex did not start because this computer is overloaded") {
		t.Errorf("the message is\n%s", output)
	}
}

func TestOverloadStopsRelatexAndItsPrograms(t *testing.T) {
	t.Parallel()
	play := newOverloadPlay(t, "1.00")
	root := filepath.Dir(play.proc)
	child := exec.Command(os.Args[0], "-test.run=^TestOverloadPlayed$")
	child.Env = play.environment
	var output bytes.Buffer
	child.Stdout, child.Stderr = &output, &output
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	pid := 0
	for deadline := time.Now().Add(20 * time.Second); pid == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = child.Process.Kill()
			t.Fatal("the long program did not start")
		}
		if text, err := os.ReadFile(filepath.Join(root, "pid")); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
		}
	}
	play.load(t, "5.01")
	overloadExit(t, child.Wait(), output.String())
	if !strings.Contains(output.String(), "relatex stopped itself because this computer is overloaded") {
		t.Errorf("the message is\n%s", output.String())
	}
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if state, _, ok := processStat("/proc/" + strconv.Itoa(pid) + "/stat"); !ok || state == "Z" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the program relatex had started still runs")
		}
	}
	if log, err := os.ReadFile(filepath.Join(root, "cache", "overload.log")); err != nil || !strings.Contains(string(log), "stopped") {
		t.Errorf("the log holds %q (%v)", log, err)
	}
}
