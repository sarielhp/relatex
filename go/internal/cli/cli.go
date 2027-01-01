// Package cli is the relatex command line (Ruby's ProductCLI): its commands, their options
// as Ruby's OptionParser reads them, the user's configuration, and the reports and failures
// as the Ruby program prints them, so the two programs answer the same command the same way.
package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// legacyCommands is ProductCLI::LEGACY_COMMANDS: the development commands of the Ruby program.
var legacyCommands = []string{"experiment", "inspect", "html", "convert-fixture"}

// Name is the name the program was run under: as rlx (a link to relatex) it publishes its products
// beside the main file like latexmk; as relatex it leaves them in the output directory.
var Name = "relatex"

// systemFailure is a Ruby SystemCallError: its message as Ruby words it.
type systemFailure struct{ message string }

func (f systemFailure) Error() string { return f.message }

// systemCall is a Go file-system error as Ruby's SystemCallError message for the call Ruby
// makes (rb_sysopen for File.read, rb_file_s_size for File.size, ...).
func systemCall(err error) systemFailure { return systemFailureAt(err, "rb_sysopen") }

func systemFailureAt(err error, function string) systemFailure {
	if path, ok := errors.AsType[*os.PathError](err); ok {
		if errno, ok := errors.AsType[syscall.Errno](path.Err); ok {
			return systemFailure{rubyErrno(errno) + " @ " + function + " - " + path.Path}
		}
	}
	if link, ok := errors.AsType[*os.LinkError](err); ok {
		if errno, ok := errors.AsType[syscall.Errno](link.Err); ok {
			return systemFailure{rubyErrno(errno) + " @ " + function + " - (" + link.Old + ", " + link.New + ")"}
		}
	}
	return systemFailure{err.Error()}
}

// rubyErrno is strerror as Ruby's Errno messages capitalize it.
func rubyErrno(errno syscall.Errno) string {
	text := errno.Error()
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// messages is where a command warns while it runs (Kernel#warn's $stderr).
var messages io.Writer = os.Stderr

// terminalOutput is where a command's own text goes (Run's stdout), so it can read the terminal
// width and decide whether to colour.
var terminalOutput io.Writer = os.Stdout

// Run is ProductCLI#run (with bin/relatex's choice between it and the development
// commands): the exit status, after writing the report to stdout and messages to stderr.
func Run(root string, arguments []string, stdout io.Writer, stderr *os.File) (status int) {
	messages, terminalOutput = stderr, stdout
	conversionHuman = nil
	command.Trace("relatex begins")
	defer command.Trace("relatex ends")
	colour := colourful(stderr)
	defer finish(stdout, stderr, colour, &status)
	if !handles(arguments) {
		stagefail.Fail("%s was a development command of the archived Ruby relatex; relatex does not have it", arguments[0])
	}
	current := newSession(root, stdout, stderr)
	app := current.app()
	if err := app.Execute(legacySynctex(arguments)); err != nil {
		app.PrintError(err)
		if clihelp.IsUsageError(err) {
			return 2
		}
		return 1
	}
	if !current.ran {
		return 0
	}
	return current.report(stdout, stderr, colour)
}

// report prints what a command produced, its diagnostics on stderr and its report on stdout, and
// is the exit status (exitStatus).
func (s *session) report(stdout io.Writer, stderr io.Writer, colour bool) int {
	result := s.result
	switch {
	case s.convert.human:
		report := reportFile(toString(result.Get("directory")))
		write(stderr, humanErrors(result, report, colour, terminalWidth(stderr)))
		write(stdout, humanSummary(result, colour, terminalWidth(stdout))+"\n")
		write(stdout, nextStepHint(result, colour))
	default:
		if lines := diagnosticLines(result); len(lines) > 0 {
			write(stderr, diagnosticsText(lines, colour, terminalWidth(stderr))+"\n")
		}
		switch {
		case summary != "":
			write(stdout, summary+"\n")
		case s.human != nil && !s.asReport:
			write(stdout, wrapText(s.human(result), terminalWidth(stdout)))
		default:
			write(stdout, string(ojson.Pretty(result))+"\n")
		}
	}
	human := summary != "" || s.convert.human || (s.human != nil && !s.asReport)
	status := exitStatus(toString(result.Get("status")), human)
	if s.convert.verified == nil {
		return status
	}
	// The JSON run report has stdout to itself.
	out := stdout
	if !human {
		out = stderr
	}
	write(out, s.convert.verified.text)
	return cmp.Or(status, s.convert.verified.status)
}

// exitStatus is 1 for a failed run. A run that wrote its products with diagnostics is 3 in a
// machine report (--report), which the dev tools tell apart, and 0 for a person, as rlx and
// latexmk succeed when they wrote the products; the warnings are printed above.
func exitStatus(status string, human bool) int {
	switch status {
	case "failed":
		return 1
	case "diagnostic", "degraded", "unverified":
		if human {
			return 0
		}
		return 3
	}
	return 0
}

// handles is ProductCLI.handles?.
func handles(arguments []string) bool {
	if len(arguments) > 0 && arguments[0] == "inspect" {
		for _, argument := range arguments {
			if argument == "--stage" || strings.HasPrefix(argument, "--stage=") {
				return false
			}
		}
		return true
	}
	return len(arguments) == 0 || !slices.Contains(legacyCommands, arguments[0])
}

func diagnosticLines(result ojson.Object) []string {
	list, _ := result.Get("diagnostic_lines").([]any)
	lines := make([]string, 0, len(list))
	for _, line := range list {
		lines = append(lines, toString(line))
	}
	return lines
}

// finish turns what stopped a command into its output and exit status: an officious help or
// version exit, an option error (2), or a failure (1).
func finish(stdout io.Writer, stderr *os.File, colour bool, status *int) {
	recovered := recover()
	if recovered == nil {
		return
	}
	switch typed := recovered.(type) {
	case *exitRequest:
		_, err := io.WriteString(stdout, typed.stdout)
		write(stderr, typed.stderr)
		*status = typed.status
		if err != nil && typed.status == 0 {
			warn(stderr, failureOutput(fmt.Sprintf("the output was not written: %v", err), colour, terminalWidth(stderr)))
			*status = 1
		}
	case usageFailure:
		warn(stderr, "Error: "+typed.message)
		*status = 2
	case stagefail.Failure:
		warn(stderr, failureOutput(typed.Message, colour, terminalWidth(stderr)))
		*status = 1
	case systemFailure:
		warn(stderr, failureOutput(typed.message, colour, terminalWidth(stderr)))
		*status = 1
	case error:
		warn(stderr, failureOutput(typed.Error(), colour, terminalWidth(stderr)))
		*status = 1
	default:
		panic(recovered)
	}
}

// warn is Kernel#warn: the message and a newline unless it ends with one.
func warn(stderr io.Writer, message string) {
	if !strings.HasSuffix(message, "\n") {
		message += "\n"
	}
	write(stderr, message)
}

func write(out io.Writer, text string) {
	if text != "" {
		_, _ = io.WriteString(out, text)
	}
}

// version is Relatex::VERSION.
func version(root string) string {
	bytes, err := os.ReadFile(versionPath(root))
	if err != nil {
		panic(systemCall(err))
	}
	return strings.Trim(string(bytes), " \t\n\v\f\r\x00")
}

// versionPath is the file holding the program's version.
func versionPath(root string) string { return filepath.Join(root, "VERSION") }

// usageFailure is a command line that parses but cannot be run: the command's own check of its options and words.
type usageFailure struct{ message string }

// exitRequest is a command's end with its own output and status.
type exitRequest struct {
	stdout, stderr string
	status         int
}

func (e *exitRequest) Error() string { return "exit" }

// fail stops a command whose options or words do not make sense together: a usage error (status 2).
func fail(message string) { panic(usageFailure{message}) }

// realpath is File.realpath, failing as Ruby does.
func realpath(path string) string {
	resolved, err := fspath.RealAbs(path)
	if err != nil {
		panic(systemFailureAt(err, "rb_check_realpath_internal"))
	}
	return resolved
}

// readFile is File.read.
func readFile(path string) []byte {
	bytes, err := os.ReadFile(path)
	if err != nil {
		panic(systemCall(err))
	}
	return bytes
}

// readOrdered is JSON.parse(File.read(path)), keys in the file's order.
func readOrdered(path string) any {
	value, err := ojson.Decode(strings.NewReader(string(readFile(path))))
	if err != nil {
		stagefail.Fail("%s", jsonMessage(err))
	}
	return value
}

// workspaceRoot is RunWorkspace.new(root).root: the directory, made if missing, never a symlink.
func workspaceRoot(root string) string {
	path := expandPath(root)
	if err := os.MkdirAll(path, 0o755); err != nil {
		panic(systemFailureAt(err, "rb_dir_s_mkdir"))
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		stagefail.Fail("Workspace root is a symlink")
	}
	return realpath(path)
}

// helperPath is RuntimeTools.resolve: the helper's path, "" when absent.
func helperPath(name string) string {
	found := command.Resolve(name)
	if found != "" || name != "typst" {
		return found
	}
	candidates := []string{}
	if cargo := os.Getenv("CARGO_HOME"); cargo != "" {
		candidates = append(candidates, filepath.Join(cargo, "bin", name))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".cargo", "bin", name))
	}
	for _, candidate := range candidates {
		if path := command.Executable(candidate); path != "" {
			return path
		}
	}
	quarto := command.Executable("quarto")
	if quarto == "" {
		return ""
	}
	resolved, err := fspath.Real(quarto)
	if err != nil {
		return ""
	}
	return command.Executable(filepath.Join(filepath.Dir(resolved), "tools", "x86_64", name))
}

// failureOutput is a failure as it is printed: for a person during a conversion that prints for one.
func failureOutput(message string, colour bool, widths ...int) string {
	width := firstWidth(widths)
	if conversionHuman != nil {
		return withTeXNotice(message, humanFailure(message, colour, width), colour)
	}
	return withTeXNotice(message, failureText(message, colour, width), colour)
}

// Package-private stagefail and JSON decoding helpers.
func failRuntime(format string, args ...any) { stagefail.Fail(format, args...) }

func lookupFail(format string, args ...any) {
	panic(stagefail.Failure{Message: fmt.Sprintf(format, args...), Lookup: true})
}

// failureMessage is a recovered Relatex::Failure's message; anything else panics on.
func failureMessage(recovered any) (string, bool) {
	if recovered == nil {
		return "", false
	}
	if failure, ok := recovered.(stagefail.Failure); ok && !failure.Lookup {
		return failure.Message, true
	}
	panic(recovered)
}

// anyFailureMessage reports whether recovered is any stagefail.Failure (including Lookup).
func anyFailureMessage(recovered any) (string, bool) {
	if recovered == nil {
		return "", false
	}
	if failure, ok := recovered.(stagefail.Failure); ok {
		return failure.Message, true
	}
	return "", false
}

func toString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func equalValue(a, b any) bool           { return canonjson.Equal(a, b) }
func inspectString(text string) string   { return ojson.InspectString(text) }
func asNumber(value any) (float64, bool) { return rubynum.Number(value) }

func requireString(value any) string {
	text, ok := value.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", value)
	}
	return text
}

func requireMap(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	return m
}

func requireList(value any) []any {
	list, ok := value.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", value)
	}
	return list
}

func requireInt(value any) int64 {
	number, ok := value.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", value)
	}
	return number
}

func fetchValue(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		panic(stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true})
	}
	return value
}

func fetchMap(m map[string]any, key string) map[string]any { return requireMap(fetchValue(m, key)) }
func fetchList(m map[string]any, key string) []any         { return requireList(fetchValue(m, key)) }
func fetchString(m map[string]any, key string) string      { return requireString(fetchValue(m, key)) }

func requireNode(nodes map[string]any, id string) map[string]any {
	node, ok := nodes[id].(map[string]any)
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + ojson.InspectString(id), Lookup: true})
	}
	return node
}
