package pagesetup

import (
	"math"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A float LaTeX set across both columns (figure*/table*) prints its caption across the column gutter:
// a column float's caption lines stay inside one column. The layout record's caption head line ("Figure 4.
// This figure ...") shows which floats were wide when the images alone do not: papers2/0349's Fig. 4 holds
// two panels of 0.49\textwidth side by side, each narrower than a column, which stacked into one column
// ran off the page under the parent-scope Fig. 3.

// headLine is one layout line that starts with a float caption head: the head ("Figure 4"), the
// line's horizontal extent in bp and its words' text (ColumnByCaption matches it to a caption).
type headLine struct {
	head   string
	x0, x1 float64
	text   string
}

// captionHeads are the words a float caption head starts with.
var captionHeads = map[string]string{"Figure": "Figure", "Fig.": "Figure", "FIG.": "Figure", "Table": "Table", "TABLE": "Table"}

// captionHeadLines: the page's lines (by the layout's line number) whose first two words are a caption
// head and its number.
func captionHeadLines(words []LayoutWord) []headLine {
	lines := map[int][]LayoutWord{}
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

func headLineOf(line []LayoutWord) (headLine, bool) {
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
		out.text += word.Text
		for _, box := range word.Boxes {
			if len(box) == 4 {
				out.x0 = min(out.x0, box[0])
				out.x1 = max(out.x1, box[2])
			}
		}
	}
	return out, out.x1 > out.x0
}

// WideCaptionHeads are the caption heads whose line crosses the column gutter on a two-column setup, each
// as "|Figure 4|"; empty on one column. The heads are every layout part's (LayoutPages reads them
// all), so a figure* on a later page counts, not only one in the first part.
func WideCaptionHeads(heads []headLine, setup PageSetup) string {
	if setup.Columns != 2 {
		return ""
	}
	column := setup.ColumnWidthPt()
	low := setup.Left + column
	high := low + setup.Gutter
	wide := ""
	for _, line := range heads {
		if line.x0 < low && line.x1 > high && !strings.Contains(wide, "|"+line.head+"|") {
			wide += "|" + line.head + "|"
		}
	}
	return wide
}

func floatStarred(node *paperdoc.Node) bool {
	return node != nil && node.Semantics != nil && node.Semantics.Starred != nil && *node.Semantics.Starred
}

func floatWideByWidth(s PageSetup, node *paperdoc.Node) bool {
	col := s.ColumnWidthPt()
	if s.Columns <= 1 || col <= 0 || node == nil || node.Semantics == nil || node.Semantics.WidthSP == nil || *node.Semantics.WidthSP <= 0 {
		return false
	}
	return geometry.SPToBP(float64(*node.Semantics.WidthSP)) > col+float64(s.Gutter/2)
}

// WideByCaption reports whether the float is a wide two-column float (starred or wider than a
// column in the document model, or its caption head printed across the column gutter).
func (s PageSetup) WideByCaption(nodes map[string]*paperdoc.Node, node *paperdoc.Node) bool {
	if floatStarred(node) || floatWideByWidth(s, node) {
		return s.Columns > 1
	}
	if len(s.WideHeads) == 0 || node == nil {
		return false
	}
	for _, id := range node.Children {
		child := nodes[id]
		if child == nil || child.Type != "float_caption" {
			continue
		}
		printed, ok := paperdoc.CaptionHeadText(child)
		if !ok {
			continue
		}
		fields := strings.Fields(printed)
		if len(fields) < 2 {
			continue
		}
		if kind, ok := captionHeads[fields[0]]; ok && strings.Contains(s.WideHeads, "|"+kind+" "+strings.TrimRight(fields[1], ".:")+"|") {
			return true
		}
	}
	return false
}

// ColumnCaptionHeads are the caption head lines set inside one column on a two-column setup (left of the
// gutter or right of it), each compact (furnCompact) on a line of its own; empty on one column. A body
// line that happens to open with "Figure 2" lands here too: ColumnByCaption takes a line only when its
// text is the float's own caption.
func ColumnCaptionHeads(heads []headLine, setup PageSetup) string {
	if setup.Columns != 2 {
		return ""
	}
	low := setup.Left + setup.ColumnWidthPt()
	high := low + setup.Gutter
	var column strings.Builder
	for _, line := range heads {
		if line.x1 <= low || line.x0 >= high {
			column.WriteString(furnCompact(line.text) + "\n")
		}
	}
	return column.String()
}

// ColumnByCaption reports whether the float's caption is one LaTeX printed inside one column: a column
// float (figure, not figure*), whose body LaTeX set at \columnwidth. The recorded line must open with the
// caption's printed head and read, white space aside (NFKC), as the start of the caption's printed text,
// its last word allowed to break at a hyphen; a float LaTeX printed across the gutter is never one. A
// float holding several captions is never one either: side-by-side minipages of a figure* each print a
// caption within a column's width (papers/0097's Figures 4 and 5 in one float).
//
// An observed starred flag in node.Semantics is authoritative and falls back to caption-line
// measurement only when Starred is absent (TestColumnByCaptionCannotSeeTheStar pins the legacy fallback).
func (s PageSetup) ColumnByCaption(nodes map[string]*paperdoc.Node, node *paperdoc.Node) bool {
	if floatStarred(node) || floatWideByWidth(s, node) {
		return false
	}
	if len(s.ColumnHeads) == 0 || node == nil || s.WideByCaption(nodes, node) {
		return false
	}
	caption, ok := onlyCaption(nodes, node)
	if !ok {
		return false
	}
	return captionInLines(s.ColumnHeads, nodes, caption, false)
}

// captionInLines reports whether one of the compact head lines (one a line) is the caption's own: it
// opens with the caption's printed head and reads as the start of its printed text, or, with headAlone,
// it is the head alone (a caption whose class prints its head on a line of its own above its text,
// "TABLE II" in IEEEtran; the match applies to every class).
func captionInLines(lines string, nodes map[string]*paperdoc.Node, caption *paperdoc.Node, headAlone bool) bool {
	printed, _ := paperdoc.CaptionHeadText(caption)
	head := furnCompact(printed)
	rest := captionRest(head, furnCompact(captionText(nodes, caption)))
	for text := range strings.SplitSeq(strings.TrimSuffix(lines, "\n"), "\n") {
		if headAlone && text == head {
			return true
		}
		if strings.HasPrefix(text, head) && lineStartsCaption(captionRest(head, text), rest) {
			return true
		}
	}
	return false
}

// SideCaptionHeads are the ColumnCaptionHeads LaTeX set left of the column gutter and those it set right
// of it, compact, one a line; empty on one column.
func SideCaptionHeads(heads []headLine, setup PageSetup) (left, right string) {
	if setup.Columns != 2 {
		return "", ""
	}
	low := setup.Left + setup.ColumnWidthPt()
	high := low + setup.Gutter
	var lefts, rights strings.Builder
	for _, line := range heads {
		switch {
		case line.x1 <= low:
			lefts.WriteString(furnCompact(line.text) + "\n")
		case line.x0 >= high:
			rights.WriteString(furnCompact(line.text) + "\n")
		}
	}
	return lefts.String(), rights.String()
}

// CaptionsOnBothSides reports whether a float holding several captions printed them on both sides of the
// column gutter: side-by-side minipages of a table* or figure*, each caption inside a column's width
// (papers6/0823: TABLE II's head left of the gutter, TABLE III's right of it). Such a float spans the
// columns though no caption line crosses the gutter. A caption's line is its own when it opens with its
// printed head and its text, or is the head alone; a caption read on both sides counts on neither.
func (s PageSetup) CaptionsOnBothSides(nodes map[string]*paperdoc.Node, node *paperdoc.Node) bool {
	if s.LeftHeads == "" || s.RightHeads == "" || node == nil {
		return false
	}
	left, right := false, false
	for _, id := range node.Children {
		child := nodes[id]
		if child == nil || child.Type != "float_caption" {
			continue
		}
		if _, ok := paperdoc.CaptionHeadText(child); !ok {
			continue
		}
		onLeft, onRight := captionInLines(s.LeftHeads, nodes, child, true), captionInLines(s.RightHeads, nodes, child, true)
		if onLeft && onRight {
			continue // the same head on both sides tells no side
		}
		left, right = left || onLeft, right || onRight
	}
	return left && right
}

// onlyCaption is the float's one caption child with a printed head; ok is false when it holds none or
// several.
func onlyCaption(nodes map[string]*paperdoc.Node, node *paperdoc.Node) (*paperdoc.Node, bool) {
	var found *paperdoc.Node
	for _, id := range node.Children {
		child := nodes[id]
		if child == nil || child.Type != "float_caption" {
			continue
		}
		if _, hasHead := paperdoc.CaptionHeadText(child); found != nil || !hasHead {
			return nil, false
		}
		found = child
	}
	return found, found != nil
}

// captionSeparators are what LaTeX prints between a caption head and its text ("Fig. 3:", "Figure 3.",
// "Table 1 |", a dash).
const captionSeparators = ".:|-–—"

// captionRest is a compact caption text after its head and the separator, the text itself when it does
// not open with the head (a model caption that records the text alone).
func captionRest(head, text string) string {
	return strings.TrimLeft(strings.TrimPrefix(text, head), captionSeparators)
}

// lineStartsCaption reports whether a caption head line's rest is the start of the caption's rest: the
// whole line, or, when its last word breaks at a hyphen, the line up to the hyphen.
func lineStartsCaption(line, caption string) bool {
	line = strings.TrimSuffix(strings.TrimSuffix(line, "-"), "\u00ad")
	return line != "" && strings.HasPrefix(caption, line)
}

// captionText is the printed text of a float caption's paragraphs, text spans only.
func captionText(nodes map[string]*paperdoc.Node, caption *paperdoc.Node) string {
	var out strings.Builder
	for _, id := range caption.Children {
		if paragraph := nodes[id]; paragraph != nil {
			for _, span := range paragraph.Content {
				if span != nil && span.Type == "text" && span.Text != nil {
					out.WriteString(*span.Text)
				}
			}
		}
	}
	return out.String()
}
