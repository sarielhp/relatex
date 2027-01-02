package figscan

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// traceCases are real figures without Ipe source (decision 123, step 4): books/0003's cairo,
// Asymptote, Ghostscript and dvips figures and a pdfTeX bitmap wrapper, and paper figures
// from matplotlib, gnuplot, Inkscape, Mathematica and a relatex-cut TeX drawing; papers5/1403 Fig15
// is a matplotlib scatter whose circle markers each sit in their own clip and transparency group.
var traceCases = []struct {
	file, source string
}{
	{"cairo-smiley", SourceTrace}, {"asymptote-fr_curves_s", SourceTrace}, {"ghostscript-quadratic", SourceTrace},
	{"dvips-draw_ball", SourceTrace}, {"bitmap-fd_single", SourceBitmap}, {"cairo-normalization", SourceTrace},
	{"matplotlib-surv_slice", SourceTrace}, {"gnuplot-Fig3", SourceTrace}, {"inkscape-frey12", SourceTrace},
	{"mathematica-fg_nonAbelian", SourceTrace}, {"tex-fig-1", SourceTrace},
	{"matplotlib-scatter-Fig15", SourceTrace},
}

// TestTraceGolden compares the trace fallback's text and JSON forms with the checked outputs
// (checked by eye against pdftocairo renders). FIGSCAN_UPDATE=1 rewrites them.
func TestTraceGolden(t *testing.T) {
	t.Parallel()
	for _, c := range traceCases {
		figure := scanCase(t, c.file, 1)
		if figure.Source != c.source {
			t.Fatalf("%s: source %q, want %q", c.file, figure.Source, c.source)
		}
		base := filepath.Join("testdata", "golden", c.file+"-1")
		compareGolden(t, base+".txt", []byte(figure.Text()))
		compareGolden(t, base+".json", figure.JSON())
	}
}

// TestTraceDeterministic scans each traced figure twice: the same bytes both times.
func TestTraceDeterministic(t *testing.T) {
	t.Parallel()
	for _, c := range traceCases {
		first, second := scanCase(t, c.file, 1), scanCase(t, c.file, 1)
		if !bytes.Equal(first.JSON(), second.JSON()) || first.Text() != second.Text() {
			t.Fatalf("%s: two scans differ", c.file)
		}
	}
}

// TestTracePastEnd: mutool clamps a page past the end to the last one; Scan reports it instead.
func TestTracePastEnd(t *testing.T) {
	if _, err := Scan(mustRead(t, "gnuplot-Fig3"), 2, nil); err == nil {
		t.Fatal("page 2 of a one-page PDF scanned")
	}
}

// TestShowFile prints the text form of $FIGSCAN_FILE page 1 (a survey aid, skipped without it).
func TestShowFile(t *testing.T) {
	path := os.Getenv("FIGSCAN_FILE")
	if path == "" {
		t.Skip("FIGSCAN_FILE not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	figure, err := Scan(data, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + figure.Text())
}

// TestTracePageUsesRunScratch verifies mutool trace writes its temporary PDF under RELATEX_RUNS_DIR
// via command.Scratch and removes it on return (decision 138 E).
func TestTracePageUsesRunScratch(t *testing.T) {
	base, bin := t.TempDir(), t.TempDir()
	t.Setenv("RELATEX_RUNS_DIR", base)
	seen := filepath.Join(t.TempDir(), "seen")
	stubMutool(t, bin, seen)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := tracePage([]byte("%PDF-1.4\n"), 1); err != nil {
		t.Fatalf("tracePage: %v", err)
	}
	recorded, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(string(recorded))
	resolved, _ := filepath.EvalSymlinks(base)
	if !strings.HasPrefix(path, base) && !strings.HasPrefix(path, resolved) {
		t.Fatalf("tracePage wrote %s outside RELATEX_RUNS_DIR %s", path, base)
	}
	if left, _ := filepath.Glob(filepath.Join(base, "figscan-*")); len(left) != 0 {
		t.Fatalf("tracePage left temporary directories: %v", left)
	}
}

func stubMutool(t *testing.T, bin, seen string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		path := filepath.Join(bin, "mutool.bat")
		body := "@echo off\r\nif \"%~1\"==\"show\" (\r\n  echo %~2> \"" + seen + "\"\r\n  echo 1\r\n  exit /b 0\r\n)\r\necho ^<document^>^<page/^>^</document^>\r\n"
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	path := filepath.Join(bin, "mutool")
	body := "#!/bin/sh\nif [ \"$1\" = \"show\" ]; then\n  printf '%s\\n' \"$2\" > \"" + seen + "\"\n  echo 1\n  exit 0\nfi\necho '<document><page/></document>'\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestTraceScatterMarks: a traced filled circle is a closed shape, so its fill is kept and alike
// markers collapse into one run that counts every marker drawn, coincident ones too. mutool trace
// of papers5/1403 Fig15 paints 386 blue sample markers (339 distinct places at 0.1 units) and 6
// red centre dots; before the fix every circle lost its fill and stayed a separate path.
func TestTraceScatterMarks(t *testing.T) {
	figure := scanCase(t, "matplotlib-scatter-Fig15", 1)
	want := map[string][2]int{"#1f77b4": {386, 339}, "#ff0000": {6, 0}}
	for _, n := range flatten(figure.Nodes) {
		if n.Count == 0 || want[n.Fill] == [2]int{} {
			continue
		}
		if got := [2]int{n.Count, n.Positions}; got != want[n.Fill] {
			t.Fatalf("%s run: count, positions %v, want %v", n.Fill, got, want[n.Fill])
		}
		if n.Fill == "#1f77b4" {
			checkSamplePanels(t, n.Fits)
		}
		delete(want, n.Fill)
	}
	if len(want) > 0 {
		t.Fatalf("no collapsed run for %v", want)
	}
}

// checkSamplePanels: the sample markers of Fig15's two right-hand panels lie around the dashed
// circle of each (radius about 10 units, centred on the red dot); every marker is in one fit.
func checkSamplePanels(t *testing.T, fits []Fit) {
	t.Helper()
	markers := 0
	for _, fit := range fits {
		markers += fit.Markers
		if fit.Panel == nil || fit.Curve != "circle" || math.Abs(fit.Radius-10) > 0.5 || fit.In+fit.Off != fit.Markers {
			t.Fatalf("sample panel fit %+v", fit)
		}
	}
	if len(fits) != 2 || markers != 386 {
		t.Fatalf("%d fits over %d markers, want 2 over 386", len(fits), markers)
	}
}
