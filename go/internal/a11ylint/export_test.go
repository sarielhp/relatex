package a11ylint

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

const exportSource = `\documentclass{article}
\begin{document}
\begin{figure}
  \begin{tabular}{cc}
    a & b \\
    c & d
  \end{tabular}
  \caption{A red and blue chart of the results.}
\end{figure}

\begin{table}
  \begin{tabular}{ll}
    Name & Count \\
    Cats & 3 \\
    Dogs & 4
  \end{tabular}
  \caption{Pets in the street.}
  \label{tab:pets}
\end{table}
\end{document}
`

func textSpan(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

// exportCell is one cell of a plain text grid.
func exportCell(row, column int64, text string) any {
	return map[string]any{"row": row, "column": column, "content": []any{textSpan(text)}}
}

func exportGrid(id string, cells ...any) map[string]any {
	return map[string]any{"type": "table_grid", "id": id, "grid": map[string]any{"row_count": int64(2), "column_count": int64(2), "cells": cells}}
}

// exportDocument is a figure holding a table and a table float, each with a caption in a paragraph
// inside a float_caption, as the export writes them.
func exportDocument() map[string]any {
	nodes := map[string]any{
		"fig": map[string]any{"id": "fig", "type": "figure_float", "children": []any{"figp", "figcap"}},
		"figp": map[string]any{"id": "figp", "type": "paragraph", "children": []any{}, "content": []any{
			exportGrid("g-fig", exportCell(0, 0, "a"), exportCell(0, 1, "b"), exportCell(1, 0, "c"), exportCell(1, 1, "d"))}},
		"figcap":  map[string]any{"id": "figcap", "type": "float_caption", "children": []any{"figcapp"}},
		"figcapp": map[string]any{"id": "figcapp", "type": "paragraph", "children": []any{}, "content": []any{textSpan("Figure 1.1: A red and blue chart of the results.")}},
		"tab":     map[string]any{"id": "tab", "type": "table_float", "children": []any{"tabp", "tabcap"}},
		"tabp": map[string]any{"id": "tabp", "type": "paragraph", "children": []any{}, "content": []any{
			exportGrid("g-tab", exportCell(0, 0, "Name"), exportCell(0, 1, "Count"), exportCell(1, 0, "Cats"), exportCell(1, 1, "3"))}},
		"tabcap":  map[string]any{"id": "tabcap", "type": "float_caption", "children": []any{"tabcapp"}},
		"tabcapp": map[string]any{"id": "tabcapp", "type": "paragraph", "children": []any{}, "content": []any{textSpan("Table 2.1: Pets in the street.")}},
	}
	return map[string]any{"nodes": nodes, "labels": map[string]any{"tab:pets": map[string]any{"target": "tabp", "number": "2.1"}}}
}

// exportWords are the source map's words of the two captions, each with its line.
func exportWords() map[string]any {
	words := []any{}
	add := func(line int64, texts ...string) {
		for _, text := range texts {
			words = append(words, map[string]any{"text": text, "origins": []any{map[string]any{"file": "main.tex", "line": line}}})
		}
	}
	add(8, "A", "red", "and", "blue", "chart", "of", "the", "results.")
	add(17, "Pets", "in", "the", "street.")
	return map[string]any{"words": words}
}

func exportReport() map[string]any {
	return map[string]any{
		"claim":      nil,
		"open_items": []any{map[string]any{"id": "table_headers", "count": int64(2)}, map[string]any{"id": "use_of_color", "count": int64(1)}},
		"structural": []any{
			map[string]any{"check": "table_headers", "status": "gap", "count": int64(2), "items": []any{
				map[string]any{"id": "g-fig", "cells": int64(4)}, map[string]any{"id": "g-tab", "cells": int64(4)}}},
			map[string]any{"check": "use_of_color", "status": "gap", "count": int64(1), "items": []any{
				map[string]any{"block": "figcapp", "colours": []any{"red", "blue"}, "text": "Figure 1.1: A red and blue chart"}}},
		},
	}
}

func exportPaper(t *testing.T, report map[string]any) Paper {
	t.Helper()
	paper := Paper{Files: oneFile(t, "main.tex", exportSource), SourceMap: exportWords()}
	return paper.WithExport(report, exportDocument())
}

// The export's open items become lint items at their source lines: each table at its \begin{tabular},
// found through its float's caption, with the fix for its float's kind.
func TestExportTablesAreLocatedAtTheirTabular(t *testing.T) {
	paper := exportPaper(t, exportReport())
	items := Lint(paper, Options{Root: testRepoRoot})
	byLine := map[int]Item{}
	for _, item := range items {
		if item.Kind == "table" {
			byLine[item.Line] = item
		}
	}
	figure, table := byLine[4], byLine[12]
	if !strings.Contains(figure.Fix, "in Figure 1.1") || !strings.Contains(figure.Fix, `relatex tables: 1.1#1 = "header_rows=1"`) {
		t.Errorf("figure table item: %+v", figure)
	}
	if !strings.Contains(table.Fix, "in Table 2.1") || !strings.Contains(table.Fix, `relatex tables: tab:pets = "header_rows=1"`) {
		t.Errorf("table float item: %+v", table)
	}
}

// A caption the source scan already lists is marked, not listed twice, and its fix says what closes
// the export's check.
func TestExportColourMergesWithTheSourceItem(t *testing.T) {
	items := Lint(exportPaper(t, exportReport()), Options{Root: testRepoRoot})
	colours := []Item{}
	for _, item := range items {
		if item.Kind == "colour" {
			colours = append(colours, item)
		}
	}
	if len(colours) != 1 || colours[0].Line != 8 {
		t.Fatalf("colour items: %+v", colours)
	}
	if !strings.Contains(colours[0].Message, "use_of_color check lists it") || !strings.Contains(colours[0].Fix, "closes when the caption names none") {
		t.Errorf("merged item: %+v", colours[0])
	}
}

// The summary names what is left: nothing but the listed items gives the claim; another open item or
// an item without a place does not.
func TestExportSummary(t *testing.T) {
	if got := ExportSummary(exportPaper(t, exportReport()), nil); !strings.Contains(got, "earns the WCAG claim") || !strings.Contains(got, "3 table_headers and use_of_color") {
		t.Errorf("summary: %q", got)
	}
	report := exportReport()
	report["open_items"] = append(report["open_items"].([]any), map[string]any{"id": "color-contrast", "count": int64(2), "source": "axe"})
	if got := ExportSummary(exportPaper(t, report), nil); !strings.Contains(got, "stays withdrawn") || !strings.Contains(got, "color-contrast (2)") {
		t.Errorf("summary with an axe item: %q", got)
	}
	report = exportReport()
	report["claim"] = "WCAG 2.1 AA"
	if got := ExportSummary(exportPaper(t, report), nil); !strings.Contains(got, "holds the WCAG claim") {
		t.Errorf("summary of a claimed export: %q", got)
	}
	if got := ExportSummary(Paper{}, nil); got != "" {
		t.Errorf("summary without an export: %q", got)
	}
}

// An item the product placed itself keeps its file and line; one the source map cannot place is
// listed in the first file and the summary says the claim is not reachable from the lint's items.
func TestExportItemsWithoutAPlace(t *testing.T) {
	paper := Paper{Files: oneFile(t, "main.tex", exportSource)}.WithExport(exportReport(), exportDocument())
	items := Lint(paper, Options{Root: testRepoRoot})
	found := false
	for _, item := range items {
		found = found || item.Kind == "table" && strings.Contains(item.Message, "not found in the source")
	}
	if !found {
		t.Errorf("no unplaced table item in %+v", items)
	}
	if got := ExportSummary(paper, nil); !strings.Contains(got, "could not place") {
		t.Errorf("summary: %q", got)
	}
}

// WithExportFile reads accessibility.json from disk, and does nothing without one.
func TestWithExportFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "accessibility.json")
	if paper := (Paper{}).WithExportFile(path, exportDocument()); paper.Export != nil {
		t.Errorf("a missing report gave %+v", paper.Export)
	}
	if err := os.WriteFile(path, []byte(`{"claim": null, "open_items": [], "structural": [{"check": "table_headers", "status": "gap", "count": 1, "items": [{"id": "g-tab", "cells": 4, "file": "main.tex", "line": 17}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	paper := Paper{Files: oneFile(t, "main.tex", exportSource)}.WithExportFile(path, exportDocument())
	if paper.Export == nil || len(paper.Export.Gaps) != 1 || paper.Export.Gaps[0].Line != 17 {
		t.Fatalf("export read from file: %+v", paper.Export)
	}
	if _, err := ojson.ReadFile(path); err != nil {
		t.Fatal(err)
	}
}

// A source item the drop rules of decision 167's amendment B3 remove stays when the export's own check
// still lists it (decision 184): the lint merges the export's gaps after the rules.
func TestExportGapsSurviveTheDropRules(t *testing.T) {
	source := "\\documentclass[english]{article}\n\\begin{document}\n\\begin{figure}\n\\includegraphics[alt={A hall}]{hall}\n" +
		"\\caption{Follow the red carpet to the door.}\n\\end{figure}\n" +
		"\\begin{figure}\n\\begin{tikzpicture}[alt={Legend}]\\node{\\begin{tabular}{ll}\na & b \\\\\nc & d\n\\end{tabular}};\\end{tikzpicture}\n" +
		"\\caption{Legend.}\n\\end{figure}\n\\end{document}\n"
	paper := Paper{Files: oneFile(t, "main.tex", source)}
	if items := Lint(paper, Options{Root: testRepoRoot}); len(items) != 0 {
		t.Fatalf("source items without an export: %+v", items)
	}
	paper.Export = &Export{Gaps: []ExportGap{
		{Check: "use_of_color", File: "main.tex", Line: 5, Colours: []string{"red"}},
		{Check: "table_headers", File: "main.tex", Line: 12, Float: "figure_float", Table: 1, Of: 1, Cells: 4},
	}}
	kinds := []string{}
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		kinds = append(kinds, item.Kind+":"+itoa(item.Line))
	}
	if strings.Join(kinds, ",") != "colour:5,table:8" {
		t.Errorf("items with the export's gaps = %v, want colour:5 and table:8", kinds)
	}
}

func TestSummaryUsesTheItemsActuallyReported(t *testing.T) {
	report := &ExportReport{OpenItems: []ExportOpenItem{
		{"language_declared", 1}, {"image_alternatives", 4}, {"color-contrast", 2},
	}, Structural: []ExportStructuralRow{
		{Check: "language_declared", Status: "gap", Items: []ExportStructuralItem{{Problem: "undeclared"}}},
		{Check: "image_alternatives", Status: "gap", Items: []ExportStructuralItem{{ID: "i1"}, {ID: "i2"}, {ID: "i3"}, {ID: "i4"}}},
	}}
	paper := Paper{images: map[string]exportImage{"i1": {key: "cat"}, "i2": {"dog", "dog.pdf"}, "i3": {"horse", "a/horse.pdf"}, "i4": {key: "bird"}}}.WithExportTyped(report, nil)
	items := []Item{{Kind: "language"}, {Kind: "drawing", Key: "cat"}, {Kind: "figure", Key: "dog", Target: "dog.pdf"},
		{Kind: "figure", Key: "dog", Target: "dog"}, {Kind: "figure", Key: "horse", Target: "b/horse.pdf"}, {Kind: "draft", Key: "horse"}}
	if summary := ExportSummary(paper, items); !strings.Contains(summary, "with no source item here: image_alternatives (2), color-contrast (2).") {
		t.Fatal(summary)
	}
	paper.Export.Other = paper.Export.Other[:2]
	if got := ExportSummary(paper, append(items, Item{Kind: "figure", Key: "horse", Target: "a/horse"}, Item{Kind: "drawing", Key: "bird"})); strings.Contains(got, "no source item") {
		t.Errorf("all identifiable findings are covered: %s", got)
	}
	report.Structural = nil
	if got := ExportSummary(paper.WithExportTyped(report, nil), items); !strings.Contains(got, "language_declared (1), image_alternatives (4)") {
		t.Errorf("missing identities changed the counts: %s", got)
	}
}

func TestPassingExportTableKeepsNeighbouringOpenTable(t *testing.T) {
	report := exportReport()
	row := mapOf(sliceOf(report["structural"])[0])
	row["count"], row["items"] = int64(1), sliceOf(row["items"])[:1]
	paper := exportPaper(t, report)
	paper.SourceMap["source_files"] = map[string]any{"main.tex": fmt.Sprintf("%x", sha256.Sum256([]byte(exportSource)))}
	item := only(t, Lint(paper, Options{Root: testRepoRoot}), "table")
	if item.Line != 4 || !strings.Contains(item.Message, "table_headers") {
		t.Fatalf("wanted only the figure's open grid, got %+v", item)
	}
}

func TestCachedTablePassRequiresCurrentSource(t *testing.T) {
	original := strings.Replace(exportSource, "Name & Count", `\textbf{Name} & \textbf{Count}`, 1)
	paper := Paper{Files: oneFile(t, "main.tex", original), SourceMap: exportWords()}
	paper.SourceMap["source_files"] = map[string]any{"main.tex": fmt.Sprintf("%x", sha256.Sum256([]byte(original)))}
	paper = paper.WithExport(map[string]any{"structural": []any{map[string]any{"check": "table_headers", "status": "pass", "count": int64(0)}}}, exportDocument())
	paper.Files = oneFile(t, "main.tex", exportSource)
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		if item.Kind == "table" && item.Line == 12 && item.Suggestion != "" {
			return
		}
	}
	t.Fatal("removing the bold header from tab:pets did not reopen its source finding")
}

func TestCachedTablePassChecksHintsFile(t *testing.T) {
	const original = `{"tables":{"tab:pets":{"header_rows":1}}}`
	for _, tc := range []struct {
		name, current         string
		recorded, wantFinding bool
	}{
		{"unchanged", original, true, false},
		{"edited", "{}", true, true},
		{"deleted", "", true, true},
		{"added", "{}", false, true},
		{"absent", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{}
			if tc.current != "" {
				files[authorhints.FileName] = tc.current
			}
			paper := Paper{Directory: writeTree(t, files), Files: oneFile(t, "main.tex", exportSource), SourceMap: exportWords()}
			raw := map[string]any{"main.tex": fmt.Sprintf("%x", sha256.Sum256([]byte(exportSource)))}
			typed := map[string]string{"main.tex": strOf(raw["main.tex"])}
			if tc.recorded {
				typed[authorhints.FileName] = fmt.Sprintf("%x", sha256.Sum256([]byte(original)))
				raw[authorhints.FileName] = typed[authorhints.FileName]
			}
			paper.SourceMap["source_files"] = raw
			paper = paper.WithExport(map[string]any{"structural": []any{map[string]any{"check": "table_headers", "status": "pass"}}}, exportDocument())
			for _, sm := range []*sourcemap.Map{nil, {SourceFiles: typed}} {
				paper.TypedSourceMap = sm
				items := Lint(paper, Options{Root: testRepoRoot})
				for _, line := range []int{4, 12} {
					found := slices.ContainsFunc(items, func(it Item) bool { return it.Kind == "table" && it.Line == line })
					if found != tc.wantFinding {
						t.Errorf("typed %t, line %d: table finding = %t, want %t", sm != nil, line, found, tc.wantFinding)
					}
				}
			}
		})
	}
}

func TestCachedTablePassRequiresUniqueFloat(t *testing.T) {
	const float = `\begin{table}\begin{tabular}{cc}Name & Count \\ Cats & 3\end{tabular}\end{table}`
	const source = float + float
	pass := exportTableFloat{place: gaplocate.Place{Float: "table_float", File: "main.tex", Line: 1}, passed: []bool{true}}
	open := exportTableFloat{place: pass.place, passed: []bool{false}}
	for _, measurements := range [][]exportTableFloat{{pass}, {pass, open}, {open, pass}} {
		paper := Paper{Files: oneFile(t, "main.tex", source), Export: &Export{tables: measurements},
			TypedSourceMap: &sourcemap.Map{SourceFiles: map[string]string{"main.tex": fmt.Sprintf("%x", sha256.Sum256([]byte(source)))}}}
		var findings int
		for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
			if item.Kind == "table" {
				findings++
			}
		}
		if findings != 2 {
			t.Errorf("%v: got %d table findings, want both ambiguous tables", measurements, findings)
		}
	}
}

func TestSummaryMatchesRecordedGraphicsPath(t *testing.T) {
	const source = `\graphicspath{{images/}}
\includegraphics{
plot.pdf}`
	paper := Paper{Files: oneFile(t, "main.tex", source),
		Included: []IncludedFigure{{Key: "plot", Source: "images/plot.pdf", Places: []figdesc.Place{{File: "main.tex", Line: 3}}}},
		images:   map[string]exportImage{"image": {"plot", "images/plot.pdf"}, "other": {"plot", "other/plot.pdf"}}}
	paper = paper.WithExportTyped(&ExportReport{OpenItems: []ExportOpenItem{{"image_alternatives", 2}},
		Structural: []ExportStructuralRow{{Check: "image_alternatives", Status: "gap", Count: 2,
			Items: []ExportStructuralItem{{ID: "image"}, {ID: "other"}}}}}, nil)
	items := Lint(paper, Options{Root: testRepoRoot})
	if it := only(t, items, "figure"); it.Target != "plot.pdf" {
		t.Fatalf("literal finding = %+v", it)
	}
	if got := ExportSummary(paper, items); !strings.Contains(got, "image_alternatives (1)") {
		t.Errorf("expected only the other directory's image to remain unmatched: %s", got)
	}
}

// The summary names only the checks the export's gaps actually hold, singular for one item.
func TestExportSummaryNamesOnlyTheOpenChecks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		gaps    []ExportGap
		want    []string
		notWant []string
	}{
		{
			name:    "one use_of_color",
			gaps:    []ExportGap{{Check: "use_of_color", File: "main.tex", Line: 8, Colours: []string{"red"}}},
			want:    []string{"its open item is the 1 use_of_color item listed here", "when it is fixed as its fix says"},
			notWant: []string{"table_headers"},
		},
		{
			name:    "one table_headers",
			gaps:    []ExportGap{{Check: "table_headers", File: "main.tex", Line: 12}},
			want:    []string{"its open item is the 1 table_headers item listed here", "when it is fixed as its fix says"},
			notWant: []string{"use_of_color"},
		},
		{
			name: "both",
			gaps: []ExportGap{{Check: "use_of_color", File: "main.tex", Line: 8},
				{Check: "table_headers", File: "main.tex", Line: 12}},
			want: []string{"its open items are the 2 table_headers and use_of_color items listed here", "when each is fixed as its fix says"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paper := Paper{Files: oneFile(t, "main.tex", exportSource), Export: &Export{Gaps: tc.gaps}}
			got := ExportSummary(paper, nil)
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("summary %q lacks %q", got, want)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(got, notWant) {
					t.Errorf("summary %q mentions %q", got, notWant)
				}
			}
		})
	}
}

// A source file newer than the saved report makes the claimed export stale, so the summary warns
// instead of asserting the claim (F3).
func TestExportStaleAfterSourceEdit(t *testing.T) {
	directory := writeTree(t, map[string]string{
		"accessibility.json": `{"claim": "WCAG 2.1 AA", "open_items": [], "structural": []}`,
		"main.tex":           exportSource,
	})
	exportPath := filepath.Join(directory, "accessibility.json")
	old, fresh := time.Now().Add(-time.Hour), time.Now()
	if err := os.Chtimes(exportPath, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(directory, "main.tex"), fresh, fresh); err != nil {
		t.Fatal(err)
	}
	paper := Paper{Directory: directory, Files: oneFile(t, "main.tex", exportSource)}.WithExportFile(exportPath, exportDocument())
	if paper.Export == nil || !paper.Export.Stale {
		t.Fatalf("export with an edited source = %+v, want stale", paper.Export)
	}
	if got := ExportSummary(paper, nil); !strings.Contains(got, "saved export is older than the source") {
		t.Errorf("stale summary: %q", got)
	}
}

// A current report still holds the claim with no source items; source items found afterwards warn.
func TestExportSummaryClaimedWithSourceItems(t *testing.T) {
	directory := writeTree(t, map[string]string{
		"accessibility.json": `{"claim": "WCAG 2.1 AA", "open_items": [], "structural": []}`,
		"main.tex":           exportSource,
	})
	exportPath := filepath.Join(directory, "accessibility.json")
	old, fresh := time.Now().Add(-time.Hour), time.Now()
	if err := os.Chtimes(filepath.Join(directory, "main.tex"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(exportPath, fresh, fresh); err != nil {
		t.Fatal(err)
	}
	paper := Paper{Directory: directory, Files: oneFile(t, "main.tex", exportSource)}.WithExportFile(exportPath, exportDocument())
	if paper.Export == nil || paper.Export.Stale {
		t.Fatalf("export with an unchanged source = %+v, want current", paper.Export)
	}
	if got := ExportSummary(paper, nil); !strings.Contains(got, "holds the WCAG claim already") {
		t.Errorf("fresh claimed summary: %q", got)
	}
	if got := ExportSummary(paper, []Item{{Kind: "table"}}); !strings.Contains(got, "it already holds the WCAG claim") {
		t.Errorf("claimed summary with items: %q", got)
	}
	uncaptioned := Paper{Export: &Export{Gaps: []ExportGap{{Check: "table_headers"}}}}
	if got := ExportSummary(uncaptioned, nil); !strings.Contains(got, "(table_headers)") || strings.Contains(got, "(table_headers: )") {
		t.Errorf("uncaptioned unplaced summary: %q", got)
	}
	unplacedItem := unplaced(Item{Message: "missing header"}, ExportGap{Check: "table_headers"}, nil)
	if strings.Contains(unplacedItem.Message, `caption ""`) || !strings.Contains(unplacedItem.Message, "(a table outside a float, not found in the source)") {
		t.Errorf("uncaptioned unplaced item: %q", unplacedItem.Message)
	}
}
