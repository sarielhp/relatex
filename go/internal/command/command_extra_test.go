package command

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// helperVariable makes this test binary act as the external program the command helpers start.
const helperVariable = "RELATEX_COMMAND_TEST_HELPER"

func commandHelper(arguments ...string) []string {
	executable, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return append([]string{executable, "-test.run=^TestCommandHelper$", "--"}, arguments...)
}

// TestCommandHelper is the program Capture, CaptureBytes and Run start when helperVariable is set.
func TestCommandHelper(_ *testing.T) {
	if os.Getenv(helperVariable) != "1" {
		return
	}
	arguments := os.Args[1:]
	for index, argument := range arguments {
		if argument == "--" {
			arguments = arguments[index+1:]
			break
		}
	}
	if len(arguments) > 0 {
		switch arguments[0] {
		case "stdout":
			_, _ = fmt.Fprint(os.Stdout, "  hello\n\n")
		case "stderr":
			_, _ = fmt.Fprint(os.Stderr, "boom\n")
			os.Exit(3)
		case "exit":
			os.Exit(3)
		case "sleep":
			time.Sleep(time.Minute)
		}
	}
	os.Exit(0)
}

// expectPanic runs call, which must panic.
func expectPanic(t *testing.T, what string, call func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s did not panic", what)
		}
	}()
	call()
}
func TestCaptureTrimsAndKeepsTheRawOutput(t *testing.T) {
	t.Setenv(helperVariable, "1")
	if output := string(CaptureBytes(commandHelper("stdout")...)); output != "  hello\n\n" || Capture(commandHelper("stdout")...) != "hello" {
		t.Fatalf("CaptureBytes = %q", output)
	}
	expectPanic(t, "Capture", func() { Capture(commandHelper("stderr")...) })
}
func TestEnvironmentClearsTheTeXSearchVariables(t *testing.T) {
	old := Workspace()
	t.Cleanup(func() { SetWorkspace(old) })
	SetWorkspace(t.TempDir())
	t.Setenv("TEXINPUTS", "leaked")
	t.Setenv("BIBINPUTS", "leaked")
	t.Setenv("KEEP_ME", "kept")
	values := map[string]string{}
	for _, entry := range Environment(map[string]string{"TEXINPUTS": "mine", "EXTRA": "value"}) {
		name, value, _ := strings.Cut(entry, "=")
		values[name] = value
	}
	_, leaked := values["BIBINPUTS"]
	if leaked || values["TEXINPUTS"] != "mine" || values["EXTRA"] != "value" || values["KEEP_ME"] != "kept" ||
		values["XDG_CACHE_HOME"] != filepath.Join(Workspace(), "_cache") || values["XDG_CONFIG_HOME"] != filepath.Join(Workspace(), "_config") {
		t.Fatalf("environment = %v", values)
	}
	if values[temporaryVariables()[0]] != filepath.Join(Workspace(), "_tmp") {
		t.Fatalf("temporary directory = %v", values)
	}
	if info, err := os.Stat(filepath.Join(Workspace(), "_cache")); err != nil || !info.IsDir() {
		t.Fatalf("workspace cache directory: %v", err)
	}
}
func restoreConfiguration(t *testing.T) {
	t.Helper()
	tools, cache, texlive := configuredTools, configuredCache, configuredTeXLive
	t.Cleanup(func() { configuredTools, configuredCache, configuredTeXLive = tools, cache, texlive })
}
func TestCacheRootPrefersTheVariablesAndTheConfiguration(t *testing.T) {
	restoreConfiguration(t)
	explicit := filepath.Join(t.TempDir(), "explicit")
	t.Setenv("RELATEX_CACHE_ROOT", explicit)
	if got := CacheRoot(); got != explicit {
		t.Fatalf("CacheRoot = %q", got)
	}
	t.Setenv("RELATEX_CACHE_ROOT", "")
	base := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", base)
	if got, want := CacheRoot(), filepath.Join(base, "relatex"); got != want {
		t.Fatalf("CacheRoot = %q, want %q", got, want)
	}
	t.Setenv("XDG_CACHE_HOME", "")
	configured := filepath.Join(t.TempDir(), "configured")
	ConfigureDirectories(configured, "")
	if got := CacheRoot(); got != configured {
		t.Fatalf("CacheRoot = %q, want the configured cache", got)
	}
	ConfigureDirectories("", "")
	if got := CacheRoot(); !strings.HasSuffix(got, string(filepath.Separator)+"relatex") {
		t.Fatalf("CacheRoot = %q", got)
	}
}
func TestTeXLiveRootPrefersTheVariablesThenTheConfiguration(t *testing.T) {
	restoreConfiguration(t)
	explicit := t.TempDir()
	t.Setenv("RELATEX_TEXLIVE", explicit)
	if got := TeXLiveRoot(); got != explicit {
		t.Fatalf("TeXLiveRoot = %q", got)
	}
	t.Setenv("RELATEX_TEXLIVE", "")
	configured := t.TempDir()
	ConfigureDirectories("", configured)
	if got := TeXLiveRoot(); got != configured {
		t.Fatalf("TeXLiveRoot = %q", got)
	}
	tree := t.TempDir()
	engine := filepath.Join(tree, "bin", "platform", "lualatex")
	ConfigureTools(map[string]string{"lualatex": engine})
	ConfigureDirectories("", "")
	if got := TeXLiveRoot(); got != tree || ConfiguredTool("lualatex") != engine {
		t.Fatalf("TeXLiveRoot = %q, ConfiguredTool = %q", got, ConfiguredTool("lualatex"))
	}
	ConfigureTools(map[string]string{"lualatex": filepath.Join(tree, "lualatex")})
	if got := TeXLiveRoot(); got != defaultTeXLiveRoot() {
		t.Fatalf("TeXLiveRoot = %q", got)
	}
	if got := TeXLiveBin("mutool"); got != texLiveBin(TeXLiveRoot(), "mutool") {
		t.Fatalf("TeXLiveBin = %q", got)
	}
}
func TestToolIdentityAndDigests(t *testing.T) {
	restoreConfiguration(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELATEX_COMMAND_TEST_TOOL", executable)
	digest, err := DigestFile(executable)
	identity := Identity("command-test-tool")
	if Resolve("command-test-tool") == "" || err != nil || len(digest) != 64 ||
		identity["available"] != true || identity["sha256"] != digest || identity["path"] == "" || FileDigest(executable) != digest {
		t.Fatalf("digest = %q, %v, identity = %v", digest, err, identity)
	}
	t.Setenv("RELATEX_COMMAND_TEST_TOOL", "")
	ConfigureTools(map[string]string{"command-test-tool": executable})
	if Resolve("command-test-tool") == "" {
		t.Fatal("the configured program was not found")
	}
	absent := filepath.Join(t.TempDir(), "absent")
	t.Setenv("RELATEX_COMMAND_TEST_TOOL", absent)
	if Resolve("command-test-tool") != "" || Identity("command-test-tool")["available"] != false {
		t.Fatal("an absent program resolved")
	}
	if _, err := DigestFile(absent); err == nil {
		t.Fatal("an absent file was digested")
	}
	expectPanic(t, "FileDigest", func() { FileDigest(absent) })
}
func TestScratchLivesInTheWorkspaceOrTheRunsDirectory(t *testing.T) {
	old := Workspace()
	t.Cleanup(func() { SetWorkspace(old) })
	SetWorkspace(t.TempDir())
	directory := Scratch("stage")
	if filepath.Dir(directory) != filepath.Join(Workspace(), "_scratch") || !strings.HasPrefix(filepath.Base(directory), "stage") {
		t.Fatalf("Scratch = %q", directory)
	}
	runs := t.TempDir()
	t.Setenv("RELATEX_RUNS_DIR", runs)
	t.Setenv("RELATEX_CACHE_ROOT", "")
	SetWorkspace("")
	if directory, err := ReadScratch("stage"); err != nil || filepath.Dir(directory) != runs {
		t.Fatalf("ReadScratch = %q, %v", directory, err)
	}
	t.Setenv("RELATEX_RUNS_DIR", "")
	cache := t.TempDir()
	t.Setenv("RELATEX_CACHE_ROOT", cache)
	if directory, err := ReadScratch("stage"); err != nil || filepath.Dir(directory) != filepath.Join(cache, "tmp") {
		t.Fatalf("ReadScratch = %q, %v", directory, err)
	}
	SetWorkspace(writeFile(t))
	if _, err := ReadScratch("stage"); err == nil {
		t.Fatal("a scratch under a file was accepted")
	}
}

// writeFile is a regular file where a directory is required.
func writeFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestWriteReceiptOrdersTheKeysAndFailsUnwritable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipt.json")
	WriteReceipt(path, map[string]any{"seconds": 0.5, "timeout": false, "signal": nil, "exit": int64(1),
		"command": []any{"a"}, "extra": "kept"})
	data, readErr := os.ReadFile(path)
	text := string(data)
	if readErr != nil || !strings.HasPrefix(text, "{\n  \"command\": ") || strings.Index(text, `"exit"`) < strings.Index(text, `"command"`) ||
		strings.Index(text, `"seconds"`) < strings.Index(text, `"timeout"`) {
		t.Fatalf("receipt keys out of order: %q, %v", text, readErr)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil || len(decoded) != 5 || decoded["exit"] != float64(1) {
		t.Fatalf("decoded = %v, %v", decoded, err)
	}
	expectPanic(t, "WriteReceipt", func() { WriteReceipt(filepath.Join(t.TempDir(), "absent", "r.json"), map[string]any{}) })
}
func TestMakeTempCreatesUniquePrivateDirectories(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "parent")
	first, second := MakeTemp(parent, "prefix"), MakeTemp(parent, "prefix")
	info, err := os.Stat(first)
	if first == second || filepath.Dir(first) != parent || !strings.HasPrefix(filepath.Base(first), "prefix") || err != nil ||
		!info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o700) {
		t.Fatalf("MakeTemp = %q, %q", first, second)
	}
	expectPanic(t, "MakeTemp", func() { MakeTemp(writeFile(t), "prefix") })
	shortA, shortB := MakeShortTemp(parent, "c-"), MakeShortTemp(parent, "c-")
	shortInfo, shortErr := os.Stat(shortA)
	suffix, ok := strings.CutPrefix(filepath.Base(shortA), "c-")
	validSuffix := ok && len(suffix) == 6 && strings.Trim(suffix, "0123456789abcdefghijklmnopqrstuvwxyz") == ""
	if shortA == shortB || filepath.Dir(shortA) != parent || !validSuffix || shortErr != nil ||
		!shortInfo.IsDir() || (runtime.GOOS != "windows" && shortInfo.Mode().Perm() != 0o700) {
		t.Fatalf("MakeShortTemp = %q, %q", shortA, shortB)
	}
}
func TestTraceSamplesMemoryAndWritesProfiles(t *testing.T) {
	oldDirectory, oldCount, oldOn := memoryDirectory, memoryCount, traceOn
	t.Cleanup(func() { memoryDirectory, memoryCount, traceOn = oldDirectory, oldCount, oldOn })
	memoryDirectory, memoryCount, traceOn = t.TempDir(), 0, false
	Trace("stage one")
	Trace(strings.Repeat("long-label-", 12))
	log, err := os.ReadFile(filepath.Join(memoryDirectory, "memory.log"))
	entries, readErr := os.ReadDir(memoryDirectory)
	if err != nil || readErr != nil || !strings.Contains(string(log), "stage one") || len(entries) != 3 {
		t.Fatalf("memory log = %q, %v, entries = %d", log, err, len(entries))
	}
	if statusMB("VmHWM") < 0 || statusMB("NoSuchStatusField") != 0 {
		t.Fatal("statusMB misread /proc/self/status")
	}
	memoryDirectory = filepath.Join(writeFile(t), "unwritable")
	Trace("still quiet")
	traceOn = true
	Trace("visible")
}
func TestRunRecordsTheExitAndWritesTheLog(t *testing.T) {
	t.Setenv(helperVariable, "1")
	directory := t.TempDir()
	log := filepath.Join(directory, "run.log")
	arguments := commandHelper("stdout")
	receipt, err := RunReceipt(arguments, directory, log, time.Minute, nil)
	record := receipt.Record()
	if err != nil || !receipt.HasExit || receipt.Exit != 0 || receipt.Signal != nil || receipt.Timeout || receipt.Seconds <= 0 ||
		!slices.Equal(receipt.Command, arguments) || len(record) != 5 {
		t.Fatalf("receipt = %+v, %v", receipt, err)
	}
	if data, readErr := os.ReadFile(log); readErr != nil || string(data) != "  hello\n\n" {
		t.Fatalf("log = %q, %v", data, readErr)
	}
	if stage := Run(arguments, directory, filepath.Join(directory, "run2.log"), time.Minute, map[string]string{"MARKER": "value"}); stage["exit"] != int64(0) {
		t.Fatalf("Run = %v", stage)
	}
}
func TestRunTimesOutAndLeavesNoExit(t *testing.T) {
	t.Setenv(helperVariable, "1")
	directory := t.TempDir()
	receipt, err := RunReceipt(commandHelper("sleep"), directory, filepath.Join(directory, "log"), 200*time.Millisecond, nil)
	if err != nil || !receipt.Timeout || receipt.HasExit || receipt.Signal != nil {
		t.Fatalf("receipt = %+v, %v", receipt, err)
	}
}
func TestRunFailsOnAMissingProgramAndAnUnwritableLog(t *testing.T) {
	directory := t.TempDir()
	arguments := []string{"relatex-no-such-program-xyz"}
	if _, err := RunReceipt(arguments, directory, filepath.Join(directory, "log"), time.Minute, nil); err == nil ||
		!strings.Contains(err.Error(), "relatex-no-such-program-xyz") {
		t.Fatalf("err = %v", err)
	}
	if _, err := RunReceipt(arguments, directory, filepath.Join(directory, "absent", "log"), time.Minute, nil); err == nil {
		t.Fatal("an unwritable log was accepted")
	}
	expectPanic(t, "Run", func() {
		Run(arguments, directory, filepath.Join(directory, "panic.log"), time.Minute, nil)
	})
}
