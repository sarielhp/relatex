package a11ylint

import (
	"cmp"
	"fmt"
	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"os"
	"path/filepath"
	"strings"
)

// The export's open structural items (decision 184). An export's accessibility.json lists the tables
// without header cells and the captions that name colours it found, by node id; the lint reads them
// from the export in --output, places each one in the source and merges it with the item the source
// scan has for the same place, so an author who does what the lint lists knows whether the export
// earns the claim, or why not.

// ExportReport is the typed view of an export's accessibility.json used by the lint.
type ExportReport struct {
	Claimed    bool
	OpenItems  []ExportOpenItem
	Structural []ExportStructuralRow
	// Stale: the report describes an earlier conversion than the source, so its claim cannot be
	// trusted (WithExportFile sets it from the files' modification times).
	Stale bool
}

// ExportOpenItem is one entry in accessibility.json's open_items list.
type ExportOpenItem struct {
	ID    string
	Count int64
}

// ExportStructuralRow is one structural row of accessibility.json.
type ExportStructuralRow struct {
	Check  string
	Status string
	Count  int64
	Items  []ExportStructuralItem
	// Attested are the row's attested items (a use_of_color row whose captions the author
	// attested, decision 188): closed, never gaps.
	Attested []ExportStructuralItem
}

// ExportStructuralItem is one table_headers or use_of_color finding in a structural row.
type ExportStructuralItem struct {
	ID                   string
	Block, Problem       string
	Cells                int
	Colours              []string
	SHA                  string
	Attestation          string
	File                 string
	Line                 int
	Caption              string
	Text                 string
	Float, Label, Number string
	Table, Of            int
	// Head is a table's first words (table_headers).
	Head string
}

// ExportGap is one open structural item of an export, located in the source when the conversion's
// source map knows it.
type ExportGap struct {
	Block string // export caption block, for use_of_color
	Check string // table_headers or use_of_color
	// File and Line: the caption of the float holding the item (the first figure of a table when the
	// caption is not found); File is "" when the item has no place.
	File string
	Line int
	// Float is figure_float or table_float; Caption, Number and Label name the float.
	Float, Caption, Number, Label string
	// Table is the table's position among the float's tables and Of their number; Cells its cells.
	Table, Of, Cells int
	// Head is the words of the first row of a table that has any (table_headers).
	Head string
	// Colours are the colour words of a caption; Panel says why a grid of figures is read as a table.
	Colours []string
	Panel   string
	// SHA is the sha256 of the float caption's text a use_of_color item carries (the value of an
	// attestation, decision 188) and Voided says an attestation of the float no longer matches it.
	SHA    string
	Voided bool
}

// Export is what the lint takes from an export's accessibility.json.
type Export struct {
	Gaps []ExportGap
	// Attested are the use_of_color captions the export holds as attested (closed), placed like gaps.
	Attested []ExportGap
	// Claimed: the export holds the claim already.
	Claimed bool
	// Unlisted counts open table_headers and use_of_color items the report holds beyond the ones it lists.
	Unlisted int
	// Other holds open checks other than the two with located export gaps.
	Other []ExportOpenItem
	// Stale: a source file or author hint is newer than the saved accessibility.json, so the report
	// describes an earlier conversion and its claim cannot be trusted.
	Stale    bool
	tables   []exportTableFloat
	findings map[string][]ExportStructuralItem
}

// exportStale says whether a paper source file or an author hint is newer than the saved report.
func (paper Paper) exportStale(path string) bool {
	saved, err := os.Stat(path)
	if err != nil {
		return false
	}
	for _, name := range paper.stalenessInputs() {
		info, err := os.Stat(filepath.Join(paper.Directory, name))
		if err != nil {
			continue
		}
		if info.ModTime().After(saved.ModTime()) {
			return true
		}
	}
	return false
}

// stalenessInputs are the files the report depends on: the source files and the author hints.
func (paper Paper) stalenessInputs() []string {
	if paper.Directory == "" {
		return nil
	}
	names := make([]string, 0, len(paper.Files)+2)
	for _, file := range paper.Files {
		names = append(names, file.Path)
	}
	return append(names, authorhints.FileName, filepath.Join("relatex", "alt.toml"))
}

// WithExportTyped reads a typed accessibility report and places its structural gaps using the typed
// document and source map.
func (paper Paper) WithExportTyped(report *ExportReport, document *paperdoc.Document) Paper {
	return paper.withExport(report, document, gaplocate.NewTyped(gapDocument(document), gapWords(paper.TypedSourceMap)))
}

func gapWords(sm *sourcemap.Map) []gaplocate.Word {
	if sm == nil {
		return nil
	}
	words := make([]gaplocate.Word, 0, len(sm.Words))
	for _, word := range sm.Words {
		file, line := wordOrigin(word.Origins)
		words = append(words, gaplocate.Word{Text: word.Text, File: file, Line: line})
	}
	return words
}

func wordOrigin(origins []sourcemap.Origin) (string, int) {
	for _, origin := range origins {
		if origin.File != "" && origin.Line > 0 {
			return origin.File, int(origin.Line)
		}
	}
	return "", 0
}

func gapDocument(doc *paperdoc.Document) *gaplocate.Document {
	if doc == nil {
		return nil
	}
	nodes := make(map[string]*gaplocate.Node, len(doc.Nodes))
	for id, node := range doc.Nodes {
		if node == nil {
			continue
		}
		nodes[id] = &gaplocate.Node{Type: node.Type, Children: node.Children, Content: gapSpans(node.Content)}
	}
	labels := make(map[string]string, len(doc.Labels))
	for name, entry := range doc.Labels {
		if entry != nil {
			labels[name] = entry.Target
		}
	}
	return &gaplocate.Document{Nodes: nodes, Labels: labels}
}

func gapSpans(content []*paperdoc.Span) []gaplocate.Span {
	if len(content) == 0 {
		return nil
	}
	spans := make([]gaplocate.Span, len(content))
	for index, span := range content {
		if span == nil {
			continue
		}
		line := 0
		if span.SourceLine != nil {
			line = int(*span.SourceLine)
		}
		out := gaplocate.Span{
			Type: span.Type, ID: ptrString(span.ID), Text: ptrString(span.Text),
			SourceFile: ptrString(span.SourceFile), SourceLine: line,
		}
		if span.Type == "table_grid" && span.Grid != nil {
			out.Grid = span.Grid
			out.Cells = make([][]gaplocate.Span, len(span.Grid.Cells))
			for at, cell := range span.Grid.Cells {
				if cell != nil {
					out.Cells[at] = gapSpans(cell.Content)
				}
			}
		}
		spans[index] = out
	}
	return spans
}

func ptrString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (paper Paper) withExport(report *ExportReport, document *paperdoc.Document, places *gaplocate.Locator) Paper {
	if report == nil {
		return paper
	}
	export := &Export{Claimed: report.Claimed, Stale: report.Stale, findings: map[string][]ExportStructuralItem{}}
	for _, item := range report.OpenItems {
		if item.ID != "table_headers" && item.ID != "use_of_color" {
			export.Other = append(export.Other, item)
		}
	}
	for _, row := range report.Structural {
		if row.Status == "gap" {
			export.findings[row.Check] = row.Items
		}
		if row.Check == "table_headers" {
			export.tables = measuredTableFloats(row, document, places)
		}
		if row.Check == "use_of_color" {
			for _, entry := range row.Attested {
				export.Attested = append(export.Attested, exportGap(row.Check, entry, places))
			}
		}
		if row.Check != "table_headers" && row.Check != "use_of_color" || row.Status != "gap" {
			continue
		}
		export.Unlisted += max(int(row.Count)-len(row.Items), 0)
		for _, entry := range row.Items {
			export.Gaps = append(export.Gaps, exportGap(row.Check, entry, places))
		}
	}
	paper.Export = export
	return paper
}

// exportGap is one structural item of the report, with the place it gives or the document finds.
func exportGap(check string, item ExportStructuralItem, places *gaplocate.Locator) ExportGap {
	gap := ExportGap{Check: check, Block: item.Block, Cells: item.Cells}
	var place gaplocate.Place
	switch check {
	case "table_headers":
		gap.Head = item.Head
		place = places.Table(item.ID)
		if grid := places.GridValue(item.ID); grid != nil {
			gap.Panel = panelReason(grid)
		}
	default:
		place = places.Caption(item.Block)
		if len(item.Colours) > 0 {
			gap.Colours = append([]string{}, item.Colours...)
		}
		gap.SHA, gap.Voided = item.SHA, item.Attestation != ""
	}
	if item.File != "" {
		place.File, place.Line = item.File, item.Line
	}
	gap.File, gap.Line = place.File, place.Line
	gap.Float, gap.Label, gap.Number = cmp.Or(item.Float, place.Float), cmp.Or(item.Label, place.Label), cmp.Or(item.Number, place.Number)
	gap.Caption = cmp.Or(place.Caption, item.Caption, item.Text)
	gap.Table, gap.Of = cmp.Or(item.Table, place.Index), cmp.Or(item.Of, place.Of)
	return gap
}

// exportMark ends the message of a source item the export's check also lists.
const exportMark = " [the export's %s check lists it]"

// colourRewordText is the fix for a caption the export's use_of_color check lists: the check reads the
// caption's words only and has no way to see a cue beside the colour, so the item closes when the
// caption names no colour, or when the author attests it (decision 188).
const colourRewordText = "the export's use_of_color check lists every float caption that names a colour and cannot see another cue, " +
	"so it closes when the caption names none: say it with more than colour, e.g. shown as dashed red line, red circles, " +
	"or with a letter, a label or a line style " +
	`("the dashed edges", "the edges marked a") in the figure and the caption (WCAG 1.4.1)`

// colourReword is colourRewordText and, where the figure already says it with more than colour (line
// styles, markers, labels), the exact line that attests the caption as it stands: its key is the
// float's \label, else its caption number, and the sha binds it to the caption's text, so an edit
// voids it. The lint never writes the line itself: only the author knows the figure.
func colourReword(gap ExportGap) string {
	key := gap.Label
	if key == "" {
		key = gap.Number
	}
	if key == "" || gap.SHA == "" {
		return colourRewordText
	}
	line := fmt.Sprintf(`"colour_captions": {%q: %q} in relatex/hints.json, or the source comment %%%% relatex colour_captions: %s = "%s"`,
		key, gap.SHA, key, gap.SHA)
	if gap.Voided {
		return colourRewordText + "; the caption was attested and has changed since, so the attestation is void: if the figure still says " +
			"it with more than colour, replace the sha in " + line
	}
	return colourRewordText + "; or, if the figure already says it with more than colour, attest the caption as it stands: add " + line +
		" (an edit to the caption voids it)"
}

// mergeExport adds the export's gaps to the source items: a gap at the place of an item of the same
// kind marks it; any other becomes an item of its own.
func mergeExport(items []Item, paper Paper, hints *authorhints.Hints) []Item {
	if paper.Export == nil {
		return items
	}
	sourceItems := items
	mergedCaptions := map[int]bool{}
	mergedTables := map[int]bool{}
	for gapAt, gap := range paper.Export.Gaps {
		item := gapItem(gap, paper.Files, hints)
		found := findExportMatch(sourceItems, item, mergedCaptions)
		if found < 0 && gap.Check == "table_headers" && gap.File == "" && gap.Float == "" {
			// A bare tabular outside a float: the export could not place it, so match the
			// source's unfloated tables in order, merging instead of duplicating them.
			found = unfloatedTableItem(sourceItems, paper.Files, mergedTables)
			if found >= 0 {
				paper.Export.Gaps[gapAt].File, paper.Export.Gaps[gapAt].Line = items[found].File, items[found].Line
			}
		}
		if found < 0 {
			items = append(items, item)
			continue
		}
		mergedTables[found] = true
		applyExportMerge(&items[found], gap, item, mergedCaptions, found)
	}
	return markAttestedColour(items, paper, hints)
}

func findExportMatch(sourceItems []Item, item Item, mergedCaptions map[int]bool) int {
	for index, other := range sourceItems {
		if item.Kind == "colour" && (item.Offset < 0 || item.Offset != other.Offset || mergedCaptions[index]) {
			continue
		}
		if other.Kind == item.Kind && other.File == item.File && other.Line == item.Line {
			return index
		}
	}
	return -1
}

func applyExportMerge(target *Item, gap ExportGap, item Item, mergedCaptions map[int]bool, found int) {
	mark := fmt.Sprintf(exportMark, gap.Check)
	if !strings.Contains(target.Message, mark) {
		target.Message += mark
	}
	switch gap.Check {
	case "use_of_color":
		mergedCaptions[found] = true
		target.ExportBlock = gap.Block
		target.Fix = item.Fix
	case "table_headers":
		target.CropLine = max(target.CropLine, item.CropLine)
		target.Table = item.Table
		target.Message = strings.Replace(target.Message, mark, " ("+item.Table+")"+mark, 1)
		target.Fix += fmt.Sprintf(" (for the export, %s: %s)", tablePosition(gap), item.Fix)
	}
}

// unfloatedTableItem is the first source table item (not yet merged) whose tabular stands outside
// any float environment.
func unfloatedTableItem(sourceItems []Item, files []*File, merged map[int]bool) int {
	for index, other := range sourceItems {
		if merged[index] || other.Kind != "table" {
			continue
		}
		file := fileNamed(files, other.File)
		if file == nil || other.Line < 1 || other.Line > len(file.lines) {
			continue
		}
		if enclosingFloat(file.Text, file.lines[other.Line-1]) == nil {
			return index
		}
	}
	return -1
}

// markAttestedColour marks a colour item whose caption the author already attested (closed in
// the export's attested list, or present in the hints with the export's sha) as [attested] and
// advisory: it is not an open author-required item again.
func markAttestedColour(items []Item, paper Paper, hints *authorhints.Hints) []Item {
	for index := range items {
		if items[index].Kind != "colour" || items[index].Advisory {
			continue
		}
		key, sha, ok := attestedColour(items[index], paper, hints)
		if !ok {
			continue
		}
		items[index].Message += " [attested]"
		items[index].Advisory = true
		items[index].Fix = fmt.Sprintf("attested (%s = %q in relatex/hints.json, or the %%%% relatex colour_captions: comment): "+
			"the caption names colours but already says it with more than colour, so the export's use_of_color check is closed for it; "+
			"convert again after editing the source to recheck", key, sha)
	}
	return items
}

// attestedColour is the attestation key and sha closing item's caption, when there is one.
func attestedColour(item Item, paper Paper, hints *authorhints.Hints) (string, string, bool) {
	file := fileNamed(paper.Files, item.File)
	if file == nil {
		return "", "", false
	}
	label := floatLabelAt(file, item)
	hintSHA := ""
	if hints != nil && label != "" {
		if hint, ok := hints.Get(authorhints.ColourCaptionsSection, label); ok {
			hintSHA, _ = authorhints.ColourAttestation(hint.Value)
		}
	}
	for _, attested := range paper.Export.Attested {
		if attested.SHA == "" {
			continue
		}
		attestedFile := cmp.Or(fileNamed(paper.Files, attested.File), file)
		resolved := colourGapItem(attested, attestedFile, paper.Files)
		if !attestedMatches(attested, resolved, item, label) {
			continue
		}
		if hintSHA != "" && !strings.EqualFold(hintSHA, attested.SHA) {
			continue
		}
		if !strings.Contains(resolved.Fix, attested.SHA) {
			continue
		}
		return cmp.Or(gapKey(attested), label), attested.SHA, true
	}
	if hintSHA == "" || label == "" {
		return "", "", false
	}
	for _, gap := range paper.Export.Gaps {
		if gap.Check == "use_of_color" && !gap.Voided && gap.Label == label && strings.EqualFold(gap.SHA, hintSHA) {
			return label, hintSHA, true
		}
	}
	return "", "", false
}

func attestedMatches(attested ExportGap, resolved, item Item, label string) bool {
	if item.ExportBlock != "" && attested.Block == item.ExportBlock {
		return true
	}
	if label != "" {
		return attested.Label == label
	}
	return attested.Label == "" && resolved.File == item.File &&
		(resolved.Line == item.Line || resolved.Offset >= 0 && resolved.Offset == item.Offset)
}

// floatLabelAt is the first \label of the float holding item ("" when there is none).
func floatLabelAt(file *File, item Item) string {
	offset := item.Offset
	if offset < 0 {
		if item.Line < 1 || item.Line > len(file.lines) {
			return ""
		}
		offset = file.lines[item.Line-1]
	}
	float := enclosingFloat(file.Text, offset)
	if float == nil {
		return ""
	}
	for _, match := range captionLabel.FindAllStringSubmatch(file.Text[float.start:float.end], -1) {
		if label := strings.TrimSpace(match[1]); label != "" {
			return label
		}
	}
	return ""
}
