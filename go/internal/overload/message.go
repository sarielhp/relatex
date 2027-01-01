package overload

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// moment is when relatex noticed the overload.
type moment int

const (
	momentStart moment = iota
	momentRunning
)

// summary is the message in one line. It comes first and last, as many readers (an AI agent, a log's
// tail) see only one end of the output.
func summary(when moment) string {
	what := "relatex stopped itself"
	if when == momentStart {
		what = "relatex did not start"
	}
	return what + " because this computer is overloaded. Your document is fine. Run fewer jobs at once; do not just try again."
}

// tell prints the message and notes the stop in the log. The summary goes out first, alone: on a
// computer in trouble the rest may take too long.
func tell(out io.Writer, when moment, seen reading, limits Limits) {
	_, _ = fmt.Fprintf(out, "\n%s\n", summary(when))
	path := ""
	if hooks.LogPath != nil {
		path = note(hooks.LogPath(), when, seen)
	}
	_, _ = io.WriteString(out, explanation(when, seen, limits, memoryHolders(procRoot()), path))
	_, _ = fmt.Fprintf(out, "%s (exit status %d)\n", summary(when), ExitStatus)
}

func explanation(when moment, seen reading, limits Limits, holders []holder, log string) string {
	var text strings.Builder
	text.WriteString("\nHello! Sorry for the interruption. Nothing is wrong with your document, and nothing is wrong with\n" +
		"relatex. This computer has more work than it can handle, and relatex would rather give up its own\n" +
		"run than help to bring the whole computer down.\n\n")
	fmt.Fprintf(&text, "What relatex saw at %s:\n", time.Now().Format("15:04:05 on 2006-01-02"))
	if limits.LoadPerCore > 0 {
		fmt.Fprintf(&text, "  - Load over the last minute: %.2f. The limit is %.1f (%g for each of the %d processors).%s\n",
			seen.load, seen.loadLimit(limits), limits.LoadPerCore, seen.cores, mark(seen.overLoad(limits)))
	}
	if limits.FreeMemoryPercent > 0 {
		fmt.Fprintf(&text, "  - Memory still available: %.1f of %.1f GB, %.0f%%. The limit is %g%%.%s\n",
			seen.available, seen.total, seen.freePercent(), limits.FreeMemoryPercent, mark(seen.overMemory(limits)))
	}
	text.WriteString(holderTable(holders))
	text.WriteString("\nWhy relatex does not simply wait:\n" +
		"  A computer this busy can stop answering altogether: programs freeze, the network drops, and\n" +
		"  somebody has to walk over and restart it by hand. Everything running on it is then lost, not only\n" +
		"  this run. Stopping early is much cheaper.\n\nWhat was lost:\n")
	if when == momentStart {
		text.WriteString("  Nothing. relatex had not started yet.\n")
	} else {
		text.WriteString("  Only this run. relatex also stopped the programs it had started, such as LaTeX. Your LaTeX files\n" +
			"  are as they were.\n")
	}
	text.WriteString("\nWhat to do now:\n" +
		"  1. Do not start the same work again as it was: it would end the same way.\n" +
		"  2. See what else is running (the list above, or the program top) and let it finish or stop it.\n" +
		"  3. Then run less at the same time: fewer papers or tests side by side, large books alone.\n" +
		"  4. Give it a few minutes. The load falls slowly after the work ends, and until it is below the\n" +
		"     limit relatex will not start.\n\n" +
		"If you are a script or an AI agent: this is not a failed document, so do not record it as one, and do\n" +
		"not retry in a loop. Plan the work again with fewer jobs at once, and tell the person you work for.\n\n")
	fmt.Fprintf(&text, "This check is a setting, \"overload_stop\" in %s:\n"+
		"  change its limits there, or turn it off with \"enabled\": false.\n", ConfigPath())
	if log != "" {
		fmt.Fprintf(&text, "This stop is noted in %s.\n", log)
	}
	text.WriteString("\n")
	return text.String()
}

func mark(over bool) string {
	if over {
		return "  <-- too much"
	}
	return ""
}

func holderTable(holders []holder) string {
	if len(holders) == 0 {
		return ""
	}
	var text strings.Builder
	text.WriteString("  - The programs using the most memory:\n")
	for _, one := range holders {
		noun := "processes"
		if one.processes == 1 {
			noun = "process"
		}
		fmt.Fprintf(&text, "      %-16s %6.1f GB in %d %s\n", one.name, one.gigabytes, one.processes, noun)
	}
	return text.String()
}

// note adds one line on the stop to the log; it returns the log's path, or "" when it cannot be written.
func note(path string, when moment, seen reading) string {
	if path == "" || os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return ""
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return ""
	}
	event := "stopped"
	if when == momentStart {
		event = "did not start"
	}
	directory, _ := os.Getwd()
	_, err = fmt.Fprintf(file, "%s pid %d %s: load %.1f on %d processors, %.1f of %.1f GB available; in %s: %s\n",
		time.Now().Format(time.RFC3339), os.Getpid(), event, seen.load, seen.cores, seen.available, seen.total,
		directory, strings.Join(os.Args, " "))
	if closeErr := file.Close(); err != nil || closeErr != nil {
		return ""
	}
	return path
}
