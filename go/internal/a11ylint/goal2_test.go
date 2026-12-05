package a11ylint

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// The attestation line is printed for a caption whose words stand inside commands and wraps
// (\textcolor, \textbf, line breaks), where a word-for-word comparison with the exported caption
// used to fail: the lint lists the exact hints.json entry and source comment for the gap's sha.
func TestColourAttestationPrintedForCommandWrappedCaptions(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cases := []struct {
		name, source, exported, label string
		line                          int
	}{
		{"textcolor and bold",
			"\\begin{figure}\n\\includegraphics[alt={A chart}]{chart}\n\\caption{The \\textcolor{blue}{blue numbers} and the \\textbf{red dashed} line\nshow the two routes.}\n\\label{fig:traj}\n\\end{figure}\n",
			"Figure 1: The blue numbers and the red dashed line show the two routes.", "fig:traj", 2},
		{"emph and a reference",
			"\\begin{table}\n\\caption{The \\emph{blue} entries in Table~\\ref{tab:other} grow.}\n\\label{tab:complexities}\n\\begin{tabular}{ll}\na & b \\\\\n1 & 2\n\\end{tabular}\n\\end{table}\n",
			"Table 1: The blue entries in Table 2 grow.", "tab:complexities", 2},
		{"macro without braces",
			"\\begin{figure}\n\\caption{\\bluenumbers show the \\redroute.}\n\\label{fig:macro}\n\\end{figure}\n",
			"Figure 1: The blue numbers show the red route.", "fig:macro", 2},
	}
	for _, tc := range cases {
		report := &ExportReport{Structural: []ExportStructuralRow{{Check: "use_of_color", Status: "gap", Count: 1, Items: []ExportStructuralItem{
			{Block: "cap", File: "main.tex", Line: tc.line, Text: tc.exported, Caption: tc.exported,
				Colours: []string{"blue", "red"}, Label: tc.label, SHA: sha, Number: "1"},
		}}}}
		paper := Paper{Files: oneFile(t, "main.tex", tc.source)}.WithExportTyped(report, nil)
		item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour")
		wantHints := `"colour_captions": {"` + tc.label + `": "` + sha + `"}`
		wantComment := `%% relatex colour_captions: ` + tc.label + ` = "` + sha + `"`
		if !strings.Contains(item.Fix, wantHints) || !strings.Contains(item.Fix, wantComment) {
			t.Errorf("%s: fix lacks the attestation lines:\n%s", tc.name, item.Fix)
		}
	}
}

// A caption attested in the export (row status attested) is marked [attested] and advisory, not
// listed as an open author-required item again; a plainly edited caption is not.
func TestAttestedCaptionIsMarkedAndNotOpen(t *testing.T) {
	const sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	report := &ExportReport{Structural: []ExportStructuralRow{{Check: "use_of_color", Status: "attested", Count: 0,
		Attested: []ExportStructuralItem{{Block: "cap", File: "main.tex", Line: 3, Text: "Figure 1: A red and blue chart.",
			Colours: []string{"red", "blue"}, Label: "fig:chart", SHA: sha}}}}}
	source := "\\begin{figure}\n\\label{fig:chart}\n\\caption{A red and blue chart.}\n\\end{figure}\n"
	paper := Paper{Files: oneFile(t, "main.tex", source)}.WithExportTyped(report, nil)
	item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour")
	if !item.Advisory || !strings.Contains(item.Message, "[attested]") || !strings.Contains(item.Fix, sha) {
		t.Errorf("attested item: %+v", item)
	}
	edited := strings.Replace(source, "chart", "plot", 1)
	paper = Paper{Files: oneFile(t, "main.tex", edited)}.WithExportTyped(report, nil)
	item = only(t, Lint(paper, Options{Root: testRepoRoot}), "colour")
	if item.Advisory || strings.Contains(item.Message, "[attested]") {
		t.Errorf("edited caption marked attested: %+v", item)
	}
}

// A caption attested in a %% colour_captions comment with the export gap's sha is likewise marked.
func TestHintsAttestedCaptionIsMarked(t *testing.T) {
	const sha = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	source := "%% relatex colour_captions: fig:chart = \"" + sha + "\"\n" +
		"\\begin{figure}\n\\caption{A red and blue chart.}\n\\label{fig:chart}\n\\end{figure}\n"
	report := &ExportReport{Structural: []ExportStructuralRow{{Check: "use_of_color", Status: "gap", Count: 1,
		Items: []ExportStructuralItem{{Block: "cap", File: "main.tex", Line: 3, Text: "Figure 1: A red and blue chart.",
			Colours: []string{"red", "blue"}, Label: "fig:chart", SHA: sha}}}}}
	paper := Paper{Files: oneFile(t, "main.tex", source)}.WithExportTyped(report, nil)
	item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour")
	if !item.Advisory || !strings.Contains(item.Message, "[attested]") {
		t.Errorf("hints-attested item: %+v", item)
	}
}

// Bare tabulars outside a float merge with their source items: no duplicates, no bogus
// "in the float, not found in the source" text, and the summary does not call them unplaced.
func TestUnfloatedTabularsMergeWithSourceItems(t *testing.T) {
	source := "\\documentclass[english]{article}\n\\begin{document}\n" +
		"\\begin{tabular}{ll}\nName & Count \\\\\nCats & 3 \\\\\nDogs & 4\n\\end{tabular}\n" +
		"\\begin{tabular}{ll}\nSymbol & Meaning \\\\\n$x$ & a value \\\\\n$y$ & another\n\\end{tabular}\n\\end{document}\n"
	run := func(report *ExportReport) (Paper, []Item) {
		paper := Paper{Files: oneFile(t, "main.tex", source)}.WithExportTyped(report, nil)
		return paper, Lint(paper, Options{Root: testRepoRoot})
	}
	// The export could not place either tabular (no file, line or float).
	report := &ExportReport{Structural: []ExportStructuralRow{{Check: "table_headers", Status: "gap", Count: 2,
		Items: []ExportStructuralItem{{ID: "g1", Cells: 6}, {ID: "g2", Cells: 6}}}}}
	paper, items := run(report)
	tables := []Item{}
	for _, item := range items {
		if item.Kind == "table" {
			tables = append(tables, item)
		}
	}
	if len(tables) != 2 {
		t.Fatalf("table items = %+v, want the 2 source items merged, not duplicated", tables)
	}
	for _, item := range tables {
		if strings.Contains(item.Message, "not found in the source") || strings.Contains(item.Fix, "in the float") ||
			strings.Contains(item.Fix, "inside a figure") || !strings.Contains(item.Message, "table_headers check lists it") {
			t.Errorf("merged unfloated item: %+v", item)
		}
	}
	if got := ExportSummary(paper, items); strings.Contains(got, "could not place") || strings.Contains(got, "stays withdrawn") ||
		!strings.Contains(got, "2 table_headers items listed here") {
		t.Errorf("summary: %q", got)
	}
	// Placed at a cell line (as a source-map lookup reports it), the gap still finds its tabular.
	report = &ExportReport{Structural: []ExportStructuralRow{{Check: "table_headers", Status: "gap", Count: 1,
		Items: []ExportStructuralItem{{ID: "g1", Cells: 6, File: "main.tex", Line: 5}}}}}
	_, items = run(report)
	count, placed := 0, 0
	for _, item := range items {
		if item.Kind == "table" {
			count++
			if item.Line == 3 && strings.Contains(item.Message, "table_headers check lists it") {
				placed++
			}
		}
	}
	if count != 2 || placed != 1 {
		t.Errorf("table items with a cell-line gap = %d (%d placed at the tabular), want 2 and 1", count, placed)
	}
}

// A first row holding math looks like data: --patch must not insert a rule after it.
func TestMathFirstRowGetsNoTableSuggestion(t *testing.T) {
	source := "\\documentclass[english]{article}\n\\usepackage{booktabs}\n\\begin{document}\n" +
		"\\begin{tabular}{ll}\n$x$ & the variable \\\\\n$y$ & the outcome \\\\\n$z$ & the rest\n\\end{tabular}\n\\end{document}\n"
	directory := writePaper(t, map[string]string{"main.tex": source})
	paper := patchPaper(t, directory)
	item := only(t, Lint(paper, Options{Root: testRepoRoot}), "table")
	if item.Suggestion != "" || item.Place != "" || !strings.Contains(item.Note, "looks like data") ||
		!strings.Contains(item.Note, "no rule is suggested") {
		t.Errorf("math first row item: %+v", item)
	}
	if diff := patched(t, directory, []Item{item}); strings.Contains(diff, `\midrule`) || strings.Contains(diff, `\hline`) {
		t.Errorf("patch proposes a rule after a data row:\n%s", diff)
	}
}

// \includegraphics{\File{...}} reconciles with the export's imaged figure: no false
// "the claim stays withdrawn ... image_alternatives (1)" summary.
func TestMacroWrappedFigureReconcilesWithExport(t *testing.T) {
	source := "\\documentclass[english]{article}\n\\begin{document}\n" +
		"\\includegraphics{\\File{figs/neighborhood}}\n\\end{document}\n"
	paper := Paper{Files: oneFile(t, "main.tex", source),
		Included: []IncludedFigure{{Key: "neighborhood", Source: "figs/neighborhood.pdf",
			Places: []figdesc.Place{{File: "main.tex", Line: 3}}}},
		images: map[string]exportImage{"img1": {"neighborhood", "figs/neighborhood.pdf"}}}
	paper = paper.WithExportTyped(&ExportReport{
		OpenItems: []ExportOpenItem{{"image_alternatives", 1}},
		Structural: []ExportStructuralRow{{Check: "image_alternatives", Status: "gap", Count: 1,
			Items: []ExportStructuralItem{{ID: "img1"}}}},
	}, nil)
	items := Lint(paper, Options{Root: testRepoRoot})
	if item := only(t, items, "figure"); item.Key != "neighborhood" {
		t.Fatalf("macro figure item: %+v", item)
	}
	if got := ExportSummary(paper, items); strings.Contains(got, "stays withdrawn") || strings.Contains(got, "image_alternatives (1)") {
		t.Errorf("summary after macro reconciliation: %q", got)
	}
	// A macro naming only the stem reconciles by basename stem; a plainly written other
	// directory's file does not (the graphics search path stays one file, not the other).
	macro := Item{Kind: "figure", Key: "neighborhood", Target: `\File{neighborhood}`}
	if !paper.images["img1"].coveredBy([]Item{macro}) {
		t.Error("macro stem item does not cover the export image")
	}
	plain := Item{Kind: "figure", Key: "neighborhood", Target: "other/neighborhood.pdf"}
	if paper.images["img1"].coveredBy([]Item{plain}) {
		t.Error("another directory's plain file covers the export image")
	}
}

func TestGoal2ReviewEdgeCases(t *testing.T) {
	const sha = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	report := &ExportReport{Structural: []ExportStructuralRow{{Check: "use_of_color", Status: "attested", Count: 0,
		Attested: []ExportStructuralItem{{Block: "cap", File: "main.tex", Line: 3, Text: "Figure 1: A red and blue chart.",
			Colours: []string{"red", "blue"}, Label: "fig:chart", SHA: sha}}}}}
	// Appending or deleting sentences in the source must NOT verify a stale attestation.
	appended := "\\begin{figure}\n\\label{fig:chart}\n\\caption{A red and blue chart. Extra sentence.}\n\\end{figure}\n"
	paper := Paper{Files: oneFile(t, "main.tex", appended)}.WithExportTyped(report, nil)
	if item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour"); item.Advisory {
		t.Errorf("appended caption must not stay attested: %+v", item)
	}
	shortened := "\\begin{figure}\n\\label{fig:chart}\n\\caption{A red and blue}\n\\end{figure}\n"
	paper = Paper{Files: oneFile(t, "main.tex", shortened)}.WithExportTyped(report, nil)
	if item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour"); item.Advisory {
		t.Errorf("shortened caption must not stay attested: %+v", item)
	}
	// Optional [RGB] arg in \textcolor, \hyperref[label]{text}, and leading "Figure" in source caption must still match.
	rgb := "\\begin{figure}\n\\label{fig:rgb}\n\\caption{Figure showing \\textcolor[RGB]{255,0,0}{red} bars in \\hyperref[sec:intro]{Section 1}.}\n\\end{figure}\n"
	rgbReport := &ExportReport{Structural: []ExportStructuralRow{{Check: "use_of_color", Status: "gap", Count: 1,
		Items: []ExportStructuralItem{{Block: "cap", File: "main.tex", Line: 3, Text: "Figure 1: Figure showing red bars in Section 1.",
			Caption: "Figure 1: Figure showing red bars in Section 1.", Colours: []string{"red"}, Label: "fig:rgb", SHA: sha}}}}}
	paper = Paper{Files: oneFile(t, "main.tex", rgb)}.WithExportTyped(rgbReport, nil)
	if item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour"); !strings.Contains(item.Fix, sha) {
		t.Errorf("optional [RGB] + hyperref + leading Figure caption lacked sha: %+v", item)
	}
	// Prose header with inline math unit still gets a \midrule suggestion.
	if rowHasMath(`Time ($s$) & Value ($m$)`) {
		t.Error("prose header with unit math should not be treated as a math-data row")
	}
	if !rowHasMath(`$p(u)$ & spline value`) {
		t.Error("math-led notation row must be treated as a math-data row")
	}
}
