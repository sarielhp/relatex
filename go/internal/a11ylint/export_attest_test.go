package a11ylint

import (
	"strings"
	"testing"
)

// labelledExport is the export fixture with a label on the figure and the sha the report gives its
// caption (decision 188).
func labelledExport(t *testing.T, voided bool) (Paper, string) {
	t.Helper()
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	document := exportDocument()
	mapOf(document["labels"])["fig:chart"] = map[string]any{"target": "figp", "number": "1.1"}
	report := exportReport()
	item := mapOf(sliceOf(mapOf(sliceOf(report["structural"])[1])["items"])[0])
	item["sha256"] = sha
	if voided {
		item["attestation"] = "voided: the caption changed since it was attested"
	}
	paper := Paper{Files: oneFile(t, "main.tex", exportSource), SourceMap: exportWords()}
	return paper.WithExport(report, document), sha
}

// The colour item of an export gives the wording to say it with more than colour and the exact
// attestation line, with the caption's sha and the float's label; it never writes the line itself
// (no suggestion), so nothing is attested without the author.
func TestColourItemGivesTheAttestationLine(t *testing.T) {
	paper, sha := labelledExport(t, false)
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		if item.Kind != "colour" {
			continue
		}
		for _, want := range []string{"shown as dashed red line, red circles", `"colour_captions": {"fig:chart": "` + sha + `"}`,
			`%% relatex colour_captions: fig:chart = "` + sha + `"`, "voids it"} {
			if !strings.Contains(item.Fix, want) {
				t.Errorf("fix lacks %q: %s", want, item.Fix)
			}
		}
		if item.Suggestion != "" {
			t.Errorf("an attestation is never suggested for patching: %q", item.Suggestion)
		}
		return
	}
	t.Fatal("no colour item")
}

// A voided attestation is said to be void, and the new sha replaces the old one.
func TestVoidedAttestationIsSaid(t *testing.T) {
	paper, _ := labelledExport(t, true)
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		if item.Kind == "colour" && !strings.Contains(item.Fix, "attestation is void") {
			t.Errorf("fix: %s", item.Fix)
		}
	}
}

// A table inside a figure gets the exact hint line, key and position (decision 188): the float's
// label, else its number.
func TestFigureTableGetsAHintLine(t *testing.T) {
	paper, _ := labelledExport(t, false)
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		if item.Kind == "table" && strings.Contains(item.Fix, "Figure") || item.Kind == "table" && item.Line == 4 {
			if !strings.Contains(item.Fix, `%% relatex tables: fig:chart#1 = "header_rows=1"`) {
				t.Errorf("fix: %s", item.Fix)
			}
		}
	}
}

// A hint keyed label#N is quiet when the paper defines the label; one whose label is missing is an item.
func TestFigureTableHintKeyIsChecked(t *testing.T) {
	paper := hintPaper(t, "%% relatex tables:\n%%   fig:a#2 = \"header_rows=1\"\n%%   fig:gone#1 = \"header_rows=1\"\n"+
		"%%   3#1 = \"header_rows=1\"\n\\begin{figure}\\caption{x}\\label{fig:a}\\end{figure}\n")
	items := Lint(paper, Options{Root: testRepoRoot})
	if hintOf(t, items, `"fig:a#2"`) != nil || hintOf(t, items, `"3#1"`) != nil {
		t.Error("a valid figure table hint was flagged")
	}
	if hintOf(t, items, `table hint for "fig:gone#1", neither a label`) == nil {
		t.Error("no item for a position of an undefined label")
	}
}

func TestColourAtGraphicMergesOnlyWithItsOwnCaption(t *testing.T) {
	const sha = "a7a0a200eaec385f0a01faaff4f6be94cb637feac72c7e5da0aacab1965c78b8"
	files := oneFile(t, "main.tex", `\begin{figure}
\includegraphics[alt={A chart}]{chart}
\caption{The blue and red chart.}
\end{figure}
\begin{figure}
\caption{Two green curves.}
\end{figure}`)
	report := map[string]any{"structural": []any{map[string]any{
		"check": "use_of_color", "status": "gap", "count": int64(1),
		"items": []any{map[string]any{"file": "main.tex", "line": int64(2), "label": "fig:chart", "sha256": sha, "text": "The blue and red chart."}},
	}}}
	paper := Paper{Files: files}.WithExport(report, nil)

	var lines []int
	for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
		if item.Kind != "colour" {
			continue
		}
		lines = append(lines, item.Line)
		if (item.Line == 3) != strings.Contains(item.Fix, sha) {
			t.Errorf("attestation on wrong caption: %+v", item)
		}
	}
	if len(lines) != 2 || lines[0] != 3 || lines[1] != 6 {
		t.Errorf("caption lines %v, want [3 6]", lines)
	}
}

func TestSameLineColourCaptionsKeepTheirExportBlocks(t *testing.T) {
	// A macro caption's text cannot be compared word for word, but the gap's own sha and label
	// still name its attestation, so each block keeps its own sha.
	for _, tc := range []struct {
		source            string
		offersAttestation bool
	}{{`\caption{Blue dots}\caption{Red lines}`, true}, {`\caption{\first}\caption{\second}`, true}} {
		report := &ExportReport{Structural: []ExportStructuralRow{{Check: "use_of_color", Status: "gap", Count: 2, Items: []ExportStructuralItem{
			{Block: "two", File: "main.tex", Line: 1, Text: "Red lines", Colours: []string{"red"}, Label: "fig:b", SHA: "second-sha"},
			{Block: "one", File: "main.tex", Line: 1, Text: "Blue dots", Colours: []string{"blue"}, Label: "fig:a", SHA: "first-sha"},
		}}}}
		paper := Paper{Files: oneFile(t, "main.tex", tc.source)}.WithExportTyped(report, nil)
		seen := map[string]bool{}
		for _, item := range Lint(paper, Options{Root: testRepoRoot}) {
			if item.Kind != "colour" {
				continue
			}
			colour, sha := "(blue)", "first-sha"
			if item.ExportBlock == "two" {
				colour, sha = "(red)", "second-sha"
			}
			if seen[item.ExportBlock] || !strings.Contains(item.Message, colour) || strings.Contains(item.Fix, sha) != tc.offersAttestation {
				t.Errorf("crossed caption findings: %+v", item)
			}
			seen[item.ExportBlock] = true
		}
		if len(seen) != 2 || !seen["one"] || !seen["two"] {
			t.Errorf("got blocks %v for %s", seen, tc.source)
		}
	}
}

func TestEditedCaptionDoesNotOfferPreviousSHA(t *testing.T) {
	paper, sha := labelledExport(t, false)
	edited := strings.Replace(exportSource, "chart of the results", "chart of the predictions", 1)
	paper.Files = oneFile(t, "main.tex", edited)
	item := only(t, Lint(paper, Options{Root: testRepoRoot}), "colour")
	if item.Line != 8 || item.Offset < 0 || strings.Contains(item.Fix, sha) {
		t.Errorf("edited caption should keep its location without the previous attestation: %+v", item)
	}
}
