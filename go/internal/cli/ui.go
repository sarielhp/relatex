package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
)

func uiSpec() commandSpec {
	var output string
	var port int64
	var noOpen bool
	options := []clihelp.Option{
		integerFlag("--port <n>", "TCP port on 127.0.0.1 (0 picks a free port)", func(value int64) { port = value }),
		switchFlag("--no-open", "Do not automatically open the browser", func() { noOpen = true }),
		textFlag("-o, --output <dir>", "Explicit output directory passed to relatex", &output),
	}
	return commandSpec{
		name:        "ui",
		description: "Open the local guided web workspace (relatex-ui) for a paper",
		long:        "Starts the local 127.0.0.1 guided web workspace (relatex-ui) for the paper, prints every exact command executed to the terminal, and opens the browser.",
		usage:       Name + " ui [TEX_FILE_OR_DIR] [--port N] [--no-open] [-o DIR]",
		options:     options,
		args:        clihelp.MaximumNArgs(1),
		run: func(rest []string) ojson.Object {
			target := "."
			if len(rest) == 1 {
				target = rest[0]
			}
			return launchUI(target, output, port, noOpen)
		},
	}
}

func launchUI(target, output string, port int64, noOpen bool) ojson.Object {
	bin := resolveUIBinary()
	args := []string{}
	if exe, err := os.Executable(); err == nil && exe != "" {
		args = append(args, "--relatex", exe)
	}
	if port > 0 {
		args = append(args, "--port", strconv.FormatInt(port, 10))
	}
	if noOpen {
		args = append(args, "--no-open")
	}
	if output != "" {
		args = append(args, "-o", output)
	}
	args = append(args, target)

	cmd := overload.Command(bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		failRuntime("relatex-ui failed: %v", err)
	}
	summary = "relatex-ui stopped"
	return ojson.Object{{"status", "success"}}
}

// uiInstalled is whether relatex-ui, a program of its own, is there to be named.
func uiInstalled() bool {
	_, err := exec.LookPath(resolveUIBinary())
	return err == nil
}

func resolveUIBinary() string {
	name := "relatex-ui"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		sibling := filepath.Join(filepath.Dir(exe), name)
		if info, statErr := os.Stat(sibling); statErr == nil && !info.IsDir() {
			return sibling
		}
	}
	return name
}
