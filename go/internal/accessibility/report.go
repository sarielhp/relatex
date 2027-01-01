package accessibility

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// SchemaVersion names schemas/accessibility-report.schema.json.
const SchemaVersion = "accessibility-0.1"

// proseWords is how many words of three or more letters make a rendered picture an image of
// prose (WCAG 1.4.5): a drawing's labels and axis titles stay below it, a box of text does not.
const proseWords = 25

// textLimit bounds one pdftotext run on a figure original.
const textLimit = 30 * time.Second

var word = regexp.MustCompile(`\p{L}{3,}`)

// ReportTyped builds the typed accessibility report from typed axe-core and structural inputs.
func ReportTyped(status, reason string, axe *AxeResult, structural []StructuralRow) (_ ReportDoc, err error) {
	defer stagefail.Recover(&err)
	axe, err = axe.resolveThemes()
	if err != nil {
		return ReportDoc{}, err
	}
	return buildReport(status, reason, snapshot(axe), snapshot(structural)), nil
}

func buildReport(status, reason string, axe *AxeResult, structural []StructuralRow) ReportDoc {
	items := openItemsTyped(axe, structural)
	var claim *string
	if status == "measured" && len(items) == 0 && measuredThemes(axe) && len(structural) > 0 {
		value := htmlkit.WCAGClaim
		claim = &value
	}
	return ReportDoc{
		SchemaVersion: SchemaVersion,
		Status:        status,
		Target:        "WCAG 2.2 AA",
		LegalBar:      "WCAG 2.1 AA",
		Claim:         claim,
		Reason:        reason,
		Axe:           axe,
		Structural:    structural,
		OpenItems:     items,
	}
}

// measuredThemes: axe-core's result holds both themes.
func measuredThemes(axe *AxeResult) bool {
	if axe == nil {
		return false
	}
	_, light := axe.Themes["light"]
	_, dark := axe.Themes["dark"]
	return light && dark
}

// openItemsTyped: one per violated axe rule (its largest count over the themes, the themes it fails in)
// and one per structural gap.
func openItemsTyped(axe *AxeResult, structural []StructuralRow) []OpenItem {
	items := []OpenItem{}
	rules := map[string]*OpenItem{}
	order := []string{}
	if axe != nil {
		for _, theme := range []string{"light", "dark"} {
			for _, violation := range axe.Themes[theme] {
				id := spanText(violation.ID)
				item, seen := rules[id]
				if !seen {
					item = &OpenItem{Source: "axe", ID: id, Themes: []string{}}
					rules[id] = item
					order = append(order, id)
				}
				item.Count = max(item.Count, violation.count())
				item.Themes = append(item.Themes, theme)
			}
		}
	}
	for _, id := range order {
		items = append(items, *rules[id])
	}
	for _, row := range structural {
		if row.Status == "gap" {
			items = append(items, OpenItem{Source: "structural", ID: row.Check, Criterion: row.Criterion, Count: row.Count})
		}
	}
	return items
}

// textImageItems: content exported as a picture (decision 080 item 3 and its amendment 1) — an
// image inside a display formula, an image that is a table float's whole body and whose PDF
// original holds prose or cannot be counted, and a picture rendered from the PDF whose own text is
// prose.
func textImageItems(w *walk, images []placedSpan, htmlRoot string) []Item {
	var displayed map[string]string
	original := func(span *paperdoc.Span) string {
		if displayed == nil {
			displayed = figurePlan(w)
		}
		return displayed[figureIdentity(w, span)]
	}
	words := func(span *paperdoc.Span) int64 { return originalWords(htmlRoot, original(span)) }
	items := textImages(w, images, words)
	describeTextImages(items, images, func(span *paperdoc.Span) string { return originalText(htmlRoot, original(span)) })
	return items
}

// textImages applies the rule with words counting an image's PDF original (-1: none, unreadable).
func textImages(w *walk, images []placedSpan, words func(*paperdoc.Span) int64) []Item {
	items := []Item{}
	bodies := map[string]bool{}
	for _, image := range images {
		kind, float := w.enclosing(image.block)
		switch {
		case kind == "math":
			items = append(items, Item{Kind: ItemTextImage, ID: copyID(image.span.ID), ImageKind: kind})
		case kind == "table":
			if item, flagged := tableImage(w, image, float, words, bodies); flagged {
				items = append(items, item)
			}
		case strings.HasPrefix(spanText(image.span.Source), "rendered/"):
			if count := words(image.span); count >= proseWords {
				items = append(items, Item{Kind: ItemTextImage, ID: copyID(image.span.ID), ImageKind: "prose", Words: count, HasWords: true})
			}
		}
	}
	return items
}

// tableImage: an image in a table float is a picture of a table only when it is the float's whole
// body (no real table beside it) and its original holds prose words, or they cannot be counted
// (a raster, a figure without its PDF): nothing unknown passes. bodies caches each float's verdict.
func tableImage(w *walk, image placedSpan, float string, words func(*paperdoc.Span) int64, bodies map[string]bool) (Item, bool) {
	held, seen := bodies[float]
	if !seen {
		held = w.holdsTable(float, 0)
		bodies[float] = held
	}
	if held {
		return Item{}, false
	}
	count := countedWords(words, image.span)
	if count >= 0 && count < proseWords {
		return Item{}, false
	}
	item := Item{Kind: ItemTextImage, ID: copyID(image.span.ID), ImageKind: "table"}
	if count >= 0 {
		item.Words, item.HasWords = count, true
	}
	return item, true
}

// countedWords is words(span), or -1 when the figure cannot be identified.
func countedWords(words func(*paperdoc.Span) int64, span *paperdoc.Span) (count int64) {
	defer func() {
		if recover() != nil {
			count = -1
		}
	}()
	return words(span)
}

// enclosing is "math" for an image inside a display formula, "table" and the float for one in a
// table float (not in a figure inside it), else "".
func (w *walk) enclosing(block string) (kind, float string) {
	for id, seen := block, 0; id != "" && seen < 1000; id, seen = w.parents[id], seen+1 {
		node := w.nodes[id]
		if node == nil {
			continue
		}
		switch node.Type {
		case "display_math":
			return "math", ""
		case "figure_float":
			return "", ""
		case "table_float":
			return "table", id
		}
	}
	return "", ""
}

// holdsTable: node id, outside its caption, holds a real table — a grid with content of its own.
func (w *walk) holdsTable(id string, depth int) bool {
	node := w.nodes[id]
	if node == nil || node.Type == "float_caption" || depth > 1000 {
		return false
	}
	for _, span := range node.Content {
		if span != nil && span.Type == "table_grid" && w.realGrid(span, depth) {
			return true
		}
	}
	for _, child := range node.Children {
		if w.holdsTable(child, depth+1) {
			return true
		}
	}
	return false
}

// realGrid: a grid with a cell of text, math or another real grid; a tabular that only wraps
// images is no table. A legacy grid's cells are text runs.
func (w *walk) realGrid(span *paperdoc.Span, depth int) bool {
	if span.Grid == nil {
		return true
	}
	for _, cell := range span.Grid.Cells {
		if cell == nil {
			continue
		}
		for _, content := range cell.Content {
			if w.substantive(content, depth) {
				return true
			}
		}
		for _, child := range cell.Children {
			if w.holdsContent(child, depth+1) {
				return true
			}
		}
	}
	return false
}

// holdsContent: node id or a node below it has content other than images and blanks.
func (w *walk) holdsContent(id string, depth int) bool {
	node := w.nodes[id]
	if node == nil || depth > 1000 {
		return false
	}
	for _, span := range node.Content {
		if w.substantive(span, depth) {
			return true
		}
	}
	for _, child := range node.Children {
		if w.holdsContent(child, depth+1) {
			return true
		}
	}
	return false
}

// substantive: a span that is content of its own, not an image, a blank text run or a line break.
func (w *walk) substantive(span *paperdoc.Span, depth int) bool {
	switch {
	case span == nil || span.Type == "image" || span.Image != nil || span.LineBreak:
		return false
	case span.Type == "text":
		return strings.TrimSpace(spanText(span.Text)) != ""
	case span.Type == "table_grid":
		return w.realGrid(span, depth+1)
	}
	return true
}

// originalWords counts the words of three or more letters of a figure's PDF original; -1 when
// there is none to read.
func originalWords(htmlRoot, relative string) int64 {
	text, read := readOriginal(htmlRoot, relative)
	if !read {
		return -1
	}
	return int64(len(word.FindAll(text, -1)))
}

// readOriginal is the text of a figure's PDF original, and whether it could be read.
func readOriginal(htmlRoot, relative string) ([]byte, bool) {
	if relative == "" {
		return nil, false
	}
	original := filepath.Join(htmlRoot, strings.TrimSuffix(relative, filepath.Ext(relative))+".pdf")
	tool := command.Resolve("pdftotext")
	if _, err := os.Stat(original); err != nil || tool == "" {
		return nil, false
	}
	limited, cancel := overload.WithRunningTime(context.Background(), textLimit)
	defer cancel()
	run := overload.CommandContext(limited, tool, "-q", "-enc", "UTF-8", original, "-")
	run.Env = command.Environment(nil)
	var output bytes.Buffer
	run.Stdout = &output
	if run.Run() != nil {
		return nil, false
	}
	return output.Bytes(), true
}

// Violations counts violating elements, distinct axe rules and structural gaps for the export diagnostic.
func (r ReportDoc) Violations() (nodes int64, rules, gaps int, err error) {
	nodes, err = NodesTyped(r.Axe)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, item := range r.OpenItems {
		if item.Source == "axe" {
			rules++
		} else {
			gaps++
		}
	}
	return nodes, rules, gaps, nil
}

// NodesTyped is the number of violating elements over all measured themes.
func NodesTyped(axe *AxeResult) (_ int64, err error) {
	defer stagefail.Recover(&err)
	if axe == nil {
		return 0, nil
	}
	axe, err = axe.resolveThemes()
	if err != nil {
		return 0, err
	}
	total := int64(0)
	for _, violations := range axe.Themes {
		for _, violation := range violations {
			total += violation.count()
		}
	}
	return total, nil
}
