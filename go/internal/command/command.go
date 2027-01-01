// Package command is the Go port of Relatex::Command, RuntimeTools and RunWorkspace.scratch:
// external programs (mutool, qpdf, pdfinfo, kpsewhich) run with the TeX search variables
// cleared, under a timeout, in scratch directories of the run.
package command

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/stagefail"
)

var searchVariable = regexp.MustCompile(`\A(?:TEX|BIB|BST|LUA|OSFONT|VFFONT|TFMFONT|T1FONT|TTFONT|OPENTYPE|ENCFONT)`)

var workspace atomic.Value

// Workspace is the root of the current run, "" when it has none: its scratch directories and the TMPDIR and XDG directories
// of the programs it runs live there. Programs may be running beside the change to another root.
func Workspace() string {
	root, _ := workspace.Load().(string)
	return root
}

// SetWorkspace gives the run another root and returns the one it had.
func SetWorkspace(root string) string {
	previous, _ := workspace.Swap(root).(string)
	return previous
}

// Environment is Command.clean_environment applied to this process's environment.
func Environment(extra map[string]string) []string {
	result, own := []string{}, workspaceEnvironment()
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !searchVariable.MatchString(name) && !overridden(name, extra, own) {
			result = append(result, entry)
		}
	}
	for name, value := range own {
		if _, ok := extra[name]; !ok {
			result = append(result, name+"="+value)
		}
	}
	for name, value := range extra {
		result = append(result, name+"="+value)
	}
	return result
}

func overridden(name string, extra, own map[string]string) bool {
	if _, ok := extra[name]; ok {
		return true
	}
	_, ok := own[name]
	return ok
}

func workspaceEnvironment() map[string]string {
	root := Workspace()
	if root == "" {
		return nil
	}
	values := map[string]string{"XDG_CACHE_HOME": filepath.Join(root, "_cache"), "XDG_CONFIG_HOME": filepath.Join(root, "_config")}
	for _, name := range temporaryVariables() {
		values[name] = filepath.Join(root, "_tmp")
	}
	for _, directory := range values {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			stagefail.Fail("%v", err)
		}
	}
	return values
}

// Capture is Command.capture: the program's standard output, stripped; a failure is a
// stagefail.Failure with its standard error.
func Capture(arguments ...string) string {
	cmd := overload.Command(arguments[0], arguments[1:]...)
	cmd.Env = Environment(nil)
	var out, err bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &err
	runErr := cmd.Run()
	overload.Hold()
	if runErr != nil {
		stagefail.Fail("%s: %s", arguments[0], strings.TrimSpace(err.String()))
	}
	return strings.Trim(out.String(), " \t\n\v\f\r\x00")
}

// CaptureBytes runs a program and returns its raw standard output.
func CaptureBytes(arguments ...string) []byte {
	cmd := overload.Command(arguments[0], arguments[1:]...)
	cmd.Env = Environment(nil)
	var out, err bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &err
	runErr := cmd.Run()
	overload.Hold()
	if runErr != nil {
		stagefail.Fail("%s: %s", arguments[0], strings.TrimSpace(err.String()))
	}
	return out.Bytes()
}

// Run is Command.run: the program in directory, its output (both streams) in log, killed
// with its process group after timeout. The result is Ruby's: command, exit, signal,
// timeout and seconds.
func Run(arguments []string, directory, log string, timeout time.Duration, environment map[string]string) map[string]any {
	receipt, err := RunReceipt(arguments, directory, log, timeout, environment)
	if err != nil {
		panic(err)
	}
	return receipt.Record()
}

// Receipt records the outcome of one external command. An absent exit or signal serializes as null.
type Receipt struct {
	Command []string
	Exit    int64
	HasExit bool
	Signal  *int64
	Timeout bool
	Seconds float64
}

// MarshalJSON encodes the receipt with a nullable exit status.
func (r Receipt) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.Record())
}

// UnmarshalJSON restores the presence of an exit status from the nullable exit field.
func (r *Receipt) UnmarshalJSON(data []byte) error {
	type fields Receipt
	wire := struct {
		fields
		Exit *int64
	}{fields: fields(*r)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*r = Receipt(wire.fields)
	r.Exit, r.HasExit = 0, wire.Exit != nil
	if wire.Exit != nil {
		r.Exit = *wire.Exit
	}
	return nil
}

// Record returns a detached copy in the pipeline's canonical JSON representation.
func (r Receipt) Record() map[string]any {
	var exit, signal any
	if r.HasExit {
		exit = r.Exit
	}
	if r.Signal != nil {
		signal = *r.Signal
	}
	return map[string]any{"command": canonjson.Strings(r.Command), "exit": exit, "signal": signal,
		"timeout": r.Timeout, "seconds": r.Seconds}
}

// RunReceipt executes a command and returns its typed receipt.
func RunReceipt(arguments []string, directory, log string, timeout time.Duration, environment map[string]string) (_ Receipt, err error) {
	defer stagefail.RecoverError(&err)
	if Stopping() {
		return Receipt{}, stagefail.Failure{Message: "Interrupted"}
	}
	started := time.Now()
	output, err := os.Create(log)
	if err != nil {
		return Receipt{}, stagefail.Failure{Message: err.Error()}
	}
	defer func() {
		if closeErr := output.Close(); closeErr != nil && err == nil {
			err = stagefail.Failure{Message: closeErr.Error()}
		}
	}()
	ctx, cancel := overload.WithRunningTime(context.Background(), timeout)
	defer cancel()
	cmd := overload.CommandContext(ctx, arguments[0], arguments[1:]...)
	cmd.Dir = directory
	cmd.Env = Environment(environment)
	cmd.Stdout, cmd.Stderr = output, output
	var leader atomic.Pointer[Group]
	cmd.Cancel = func() error { return killGroup(&leader, cmd) }
	group, runErr := StartGroup(cmd)
	if runErr == nil {
		leader.Store(group)
		release := hold(cmd.Process.Pid, group)
		runErr = cmd.Wait()
		overload.Hold()
		release()
		group.Kill()
		group.Close()
	}
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	result := Receipt{Command: slices.Clone(arguments), Timeout: timedOut, Seconds: time.Since(started).Seconds()}
	var exitErr *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exitErr) && cmd.ProcessState == nil {
		return Receipt{}, stagefail.Failure{Message: fmt.Sprintf("%s: %v", arguments[0], runErr)}
	}
	if state := cmd.ProcessState; state != nil && !timedOut {
		status, _ := state.Sys().(syscall.WaitStatus)
		if status.Signaled() {
			result.Signal = new(int64(status.Signal()))
		} else {
			result.Exit, result.HasExit = int64(status.ExitStatus()), true
		}
	}
	return result, nil
}

// killGroup kills a timed-out program with its group, or the program alone when its group is not
// recorded yet (Run kills the group once the program has ended).
func killGroup(leader *atomic.Pointer[Group], cmd *exec.Cmd) error {
	if group := leader.Load(); group != nil {
		group.Kill()
		return nil
	}
	return cmd.Process.Kill()
}

// Resolve is RuntimeTools.resolve for the PDF helpers: RELATEX_NAME, else the configuration's
// "tools" path, else PATH (Locate).
func Resolve(name string) string {
	path, _ := Locate(name)
	return path
}

// Identity is RuntimeTools.identity.
func Identity(name string) map[string]any {
	path := Resolve(name)
	if path == "" {
		return map[string]any{"available": false}
	}
	resolved, err := fspath.Real(path)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return map[string]any{"available": true, "path": resolved, "sha256": FileDigest(path)}
}

// FileDigest is Digest::SHA256.file(path).hexdigest.
func FileDigest(path string) string {
	digest, err := DigestFile(path)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return digest
}

// DigestFile returns the SHA-256 of the file at path.
func DigestFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// CacheRoot is Relatex::CACHE_ROOT, the directory relatex keeps its caches in (decision 129,
// amendment 6): RELATEX_CACHE_ROOT, else XDG_CACHE_HOME/relatex, else the configuration's "cache",
// else the platform's user cache directory with relatex/ (~/.cache on Unix, %LOCALAPPDATA% on
// Windows). The variables come first, as for the programs (a variable, then the configuration, then
// the default): the harness and the tests choose a cache by XDG_CACHE_HOME.
func CacheRoot() string {
	if root := os.Getenv("RELATEX_CACHE_ROOT"); root != "" {
		return absolutePath(root)
	}
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" && configuredCache != "" {
		return absolutePath(configuredCache)
	}
	if base == "" {
		base = userCacheBase()
	}
	absolute, _ := filepath.Abs(base)
	return filepath.Join(absolute, "relatex")
}

// absolutePath is path with ~ expanded, made absolute.
func absolutePath(path string) string {
	absolute, _ := filepath.Abs(fspath.ExpandHome(path))
	return absolute
}

// Scratch is RunWorkspace.scratch: a new directory under the run's workspace, else under
// RELATEX_RUNS_DIR or the cache's tmp.
func Scratch(prefix string) string {
	directory, err := ReadScratch(prefix)
	if err != nil {
		panic(err)
	}
	return directory
}

// ReadScratch creates a scratch directory for a stage that returns errors.
func ReadScratch(prefix string) (string, error) {
	root := Workspace()
	parent := filepath.Join(root, "_scratch")
	if root == "" {
		parent = os.Getenv("RELATEX_RUNS_DIR")
		if parent == "" {
			parent = filepath.Join(CacheRoot(), "tmp")
		}
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", stagefail.Failure{Message: err.Error()}
	}
	directory, err := os.MkdirTemp(parent, prefix)
	if err != nil {
		return "", stagefail.Failure{Message: err.Error()}
	}
	return directory, nil
}

// TeXLiveRoot is Relatex.texlive_root: RELATEX_TEXLIVE, else the configuration's "texlive"
// (amendment 6), else the tree of the lualatex the configuration names, else the platform's
// default tree (~/.texlive on Unix; on Windows the tree of the lualatex on PATH, else the newest
// texlive\YYYY on the system drive or in the user profile).
func TeXLiveRoot() string {
	if root := os.Getenv("RELATEX_TEXLIVE"); root != "" {
		return absolutePath(root)
	}
	if configuredTeXLive != "" {
		return absolutePath(configuredTeXLive)
	}
	if tree := configuredTree(); tree != "" {
		return tree
	}
	return defaultTeXLiveRoot()
}

// TeXLiveBin is Relatex.texlive_bin: a binary in the TeX Live tree's platform directory.
func TeXLiveBin(name string) string { return texLiveBin(TeXLiveRoot(), name) }

// receiptKeys are Run's result keys in the order Command.run builds them.
var receiptKeys = []string{"command", "exit", "signal", "timeout", "seconds"}

// WriteReceipt is Relatex.write_json of a Run result: the stage receipt beside its log.
func WriteReceipt(path string, stage map[string]any) {
	bytes, err := canonjson.PrettyKeys(stage, receiptKeys)
	if err == nil {
		err = canonjson.WriteAtomic(path, append(bytes, '\n'))
	}
	if err != nil {
		stagefail.Fail("%v", err)
	}
}

// MakeTemp is Dir.mktmpdir(prefix, parent): a new directory named prefix, the date, the
// process id and a random base-36 number (Ruby's Dir::Tmpname), mode 0700.
func MakeTemp(parent, prefix string) string {
	return makeUniqueDir(parent, func(nonce uint64) string {
		return fmt.Sprintf("%s%s-%d-%s", prefix, time.Now().Format("20060102"), os.Getpid(),
			strconv.FormatUint(uint64(uint32(nonce)), 36))
	})
}

// MakeShortTemp creates a private 0700 directory under parent named prefix plus 6 lowercase
// base-36 characters (for compact conversion attempt paths).
func MakeShortTemp(parent, prefix string) string {
	const base36Six = 36 * 36 * 36 * 36 * 36 * 36
	return makeUniqueDir(parent, func(nonce uint64) string {
		return fmt.Sprintf("%s%06s", prefix, strconv.FormatUint(nonce%base36Six, 36))
	})
}

func makeUniqueDir(parent string, format func(uint64) string) string {
	if err := os.MkdirAll(parent, 0o755); err != nil {
		stagefail.Fail("%v", err)
	}
	for {
		buffer := make([]byte, 8)
		if _, err := cryptorand.Read(buffer); err != nil {
			stagefail.Fail("%v", err)
		}
		path := filepath.Join(parent, format(binary.LittleEndian.Uint64(buffer)))
		err := os.Mkdir(path, 0o700)
		if err == nil {
			return path
		}
		if !errors.Is(err, os.ErrExist) {
			stagefail.Fail("%v", err)
		}
	}
}
