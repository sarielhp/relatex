package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/a11ylint"
)

func TestVisibleWidthIgnoresANSI(t *testing.T) {
	coloured := paint("error", "31", true) + ": " + paint("long text", "2", true)
	if got := visibleWidth(coloured); got != len("error: long text") {
		t.Errorf("visibleWidth = %d, want %d (%q)", got, len("error: long text"), coloured)
	}
	if visibleWidth("plain") != 5 {
		t.Error("plain width")
	}
}

func TestWrapHangingKeepsItsIndentAndWidth(t *testing.T) {
	text := "the quick brown fox jumps over the lazy dog and keeps on running past the fence"
	for _, width := range []int{40, 60, 80, 120} {
		got := wrapHanging("  fix: ", "       ", text, width)
		lines := strings.Split(got, "\n")
		if !strings.HasPrefix(lines[0], "  fix: ") {
			t.Errorf("%d: first line %q", width, lines[0])
		}
		for _, line := range lines[min(1, len(lines)):] {
			if !strings.HasPrefix(line, "       ") {
				t.Errorf("%d: continuation %q lacks its indent", width, line)
			}
			if visibleWidth(line) > width {
				t.Errorf("%d: line %q is %d wide", width, line, visibleWidth(line))
			}
		}
		wrapped := strings.Join(strings.Fields(strings.TrimPrefix(got, "  fix: ")), " ")
		if wrapped != strings.Join(strings.Fields(text), " ") {
			t.Errorf("%d: words changed: %q", width, got)
		}
	}
}

func TestWrapHangingKeepsALongTokenWhole(t *testing.T) {
	path := "~/.cache/relatex/err/" + strings.Repeat("a", 80)
	got := wrapHanging("Evidence: ", "          ", "the report is at "+path, 40)
	if !strings.Contains(got, path) {
		t.Errorf("long token split:\n%s", got)
	}
	if strings.Contains(got, strings.Repeat("a", 40)+"\n") {
		t.Errorf("long token broken at the width:\n%s", got)
	}
}

func TestWrapHangingKeepsExplicitLinesAndBlanks(t *testing.T) {
	got := wrapHanging("", "", "first\n\nsecond line", 40)
	if got != "first\n\nsecond line" {
		t.Errorf("wrapHanging = %q", got)
	}
}

func TestWrapHangingWithoutAWidthChangesNothing(t *testing.T) {
	text := "a long line that would be wrapped if a width were given at all"
	if got := wrapHanging("> ", "  ", text, 0); got != "> "+text {
		t.Errorf("width 0 = %q", got)
	}
	if got := wrapText(text, 0); got != text {
		t.Errorf("wrapText width 0 = %q", got)
	}
}

func TestWrapTextWrapsLongLinesAndLeavesShortOnes(t *testing.T) {
	text := "short\n  a longer line that has to wrap around the terminal boundary here"
	got := wrapText(text, 40)
	lines := strings.Split(got, "\n")
	if lines[0] != "short" {
		t.Errorf("short line changed: %q", lines[0])
	}
	for _, line := range lines[min(1, len(lines)):] {
		if !strings.HasPrefix(line, "  ") {
			t.Errorf("indent lost: %q", line)
		}
		if visibleWidth(line) > 40 {
			t.Errorf("line %q is %d wide", line, visibleWidth(line))
		}
	}
}

func TestTerminalWidthHonoursColumnsAndClamps(t *testing.T) {
	t.Setenv("COLUMNS", "100")
	if got := terminalWidth(&bytes.Buffer{}); got != 100 {
		t.Errorf("COLUMNS 100 = %d", got)
	}
	t.Setenv("COLUMNS", "12")
	if got := terminalWidth(&bytes.Buffer{}); got != minTerminalWidth {
		t.Errorf("narrow COLUMNS = %d, want %d", got, minTerminalWidth)
	}
	t.Setenv("COLUMNS", "not a number")
	if got := terminalWidth(&bytes.Buffer{}); got != 0 {
		t.Errorf("invalid COLUMNS = %d, want 0", got)
	}
}

func TestFailureTextWrapsOnlyWhenGivenAWidth(t *testing.T) {
	message := "A failure whose explanation is long enough to need more than one terminal line of its own"
	if got, want := failureText(message, false), "relatex: error: "+message; got != want {
		t.Errorf("width 0 = %q, want %q", got, want)
	}
	got := failureText(message, false, 48)
	for _, line := range strings.Split(got, "\n") {
		if visibleWidth(line) > 48 {
			t.Errorf("line %q is %d wide", line, visibleWidth(line))
		}
	}
	if !strings.Contains(got, "error") {
		t.Error("level word lost")
	}
}

func TestLintReportWrapsFixesAndNotesAtTheTerminalWidth(t *testing.T) {
	t.Setenv("COLUMNS", "60")
	item := a11ylint.Item{File: "main.tex", Line: 3, Kind: "figure", Message: "a figure has no description",
		Fix: strings.Repeat("word ", 20), Note: strings.Repeat("note ", 20), NoteLine: 3}
	text := lintReport([]a11ylint.Item{item}, "", false)
	for _, line := range strings.Split(text, "\n") {
		if visibleWidth(line) > 60 {
			t.Errorf("line %q is %d wide", line, visibleWidth(line))
		}
	}
	if !strings.Contains(text, "  fix: ") {
		t.Errorf("fix line lost:\n%s", text)
	}
}
