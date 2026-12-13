package typstsource

import (
	"math"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A float LaTeX set across both columns (figure*/table*) prints its caption across the column gutter:
// a column float's caption lines stay inside one column. The layout record's caption head line ("Figure 4.
// This figure ...") shows which floats were wide when the images alone do not: papers2/0349's Fig. 4 holds
// two panels of 0.49\textwidth side by side, each narrower than a column, which stacked into one column
// ran off the page under the parent-scope Fig. 3.

// headLine is one layout line that starts with a float caption head: the head ("Figure 4") and the
// line's horizontal extent in bp.
type headLine struct {
	head   string
	x0, x1 float64
}

// captionHeads are the words a float caption head starts with.
var captionHeads = map[string]string{"Figure": "Figure", "Fig.": "Figure", "FIG.": "Figure", "Table": "Table", "TABLE": "Table"}

// captionHeadLines: the page's lines (by the layout's line number) whose first two words are a caption
// head and its number.
func captionHeadLines(words []layoutWord) []headLine {
	lines := map[int][]layoutWord{}
	for _, word := range words {
		if word.Line > 0 && len(word.Boxes) > 0 {
			lines[word.Line] = append(lines[word.Line], word)
		}
	}
	numbers := make([]int, 0, len(lines))
	for number := range lines {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	out := []headLine{}
	for _, number := range numbers {
		if line, ok := headLineOf(lines[number]); ok {
			out = append(out, line)
		}
	}
	return out
}

func headLineOf(line []layoutWord) (headLine, bool) {
	if len(line) < 2 {
		return headLine{}, false
	}
	sort.SliceStable(line, func(a, b int) bool { return line[a].Boxes[0][0] < line[b].Boxes[0][0] })
	kind, ok := captionHeads[line[0].Text]
	number := strings.TrimRight(line[1].Text, ".:")
	if !ok || number == "" || !strings.ContainsAny(number, "0123456789") && strings.Trim(number, "IVXLC") != "" {
		return headLine{}, false
	}
	out := headLine{head: kind + " " + number, x0: math.Inf(1), x1: math.Inf(-1)}
	for _, word := range line {
		for _, box := range word.Boxes {
			if len(box) == 4 {
				out.x0 = min(out.x0, box[0])
				out.x1 = max(out.x1, box[2])
			}
		}
	}
	return out, out.x1 > out.x0
}

// wideCaptionHeads: the caption heads whose line crosses the column gutter on a two-column setup, each
// as "|Figure 4|"; empty on one column. The heads are every layout part's (layoutPages reads them
// all), so a figure* on a later page counts, not only one in the first part.
func wideCaptionHeads(heads []headLine, setup pageSetup) string {
	if setup.columns != 2 {
		return ""
	}
	column := setup.columnWidthPt()
	low := setup.left + column
	high := low + setup.gutter
	wide := ""
	for _, line := range heads {
		if line.x0 < low && line.x1 > high && !strings.Contains(wide, "|"+line.head+"|") {
			wide += "|" + line.head + "|"
		}
	}
	return wide
}

// wideByCaption reports whether the float's caption head is one LaTeX printed across the gutter.
func (e *exporter) wideByCaption(node *paperdoc.Node) bool {
	if len(e.page.wideHeads) == 0 || node == nil {
		return false
	}
	for _, id := range node.Children {
		child := e.nodes[id]
		if child == nil || child.Type != "float_caption" || child.Semantics == nil || child.Semantics.PrintedHead == nil {
			continue
		}
		fields := strings.Fields(*child.Semantics.PrintedHead)
		if len(fields) < 2 {
			continue
		}
		if kind, ok := captionHeads[fields[0]]; ok && strings.Contains(e.page.wideHeads, "|"+kind+" "+strings.TrimRight(fields[1], ".:")+"|") {
			return true
		}
	}
	return false
}
