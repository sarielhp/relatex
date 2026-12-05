package a11ylint

import (
	"cmp"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/sourcemap"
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

// gapItem is the lint item of a gap: where it is in the source and how to close it.
func gapItem(gap ExportGap, files []*File, hints *authorhints.Hints) Item {
	file := fileNamed(files, gap.File)
	if gap.Check == "use_of_color" {
		return colourGapItem(gap, file, files)
	}
	return tableGapItem(gap, file, files, hints)
}

func fileNamed(files []*File, name string) *File {
	for _, file := range files {
		if file.Path == name {
			return file
		}
	}
	return nil
}

// gapKey is the attestation key of a gap: its float's \label, else its caption number.
func gapKey(gap ExportGap) string {
	if gap.Label != "" {
		return gap.Label
	}
	return gap.Number
}

// colourGapItem: the \caption command whose argument holds the caption's first words.
func colourGapItem(gap ExportGap, file *File, files []*File) Item {
	item := Item{Kind: "colour", ExportBlock: gap.Block, Offset: -1, Fix: colourRewordText,
		Message: fmt.Sprintf("the caption names colours (%s); colour may be the only thing that tells them apart"+exportMark,
			strings.Join(gap.Colours, ", "), gap.Check)}
	if file == nil {
		if gap.SHA != "" && gapKey(gap) != "" {
			item.Fix = colourReword(gap)
		}
		return unplaced(item, gap, files)
	}
	item.File, item.Line = file.Path, gap.Line
	offset, verified := captionOffset(file, gap)
	item.Offset = offset
	if item.Offset >= 0 {
		item.Line = file.Line(item.Offset)
	}
	if verified || gap.Voided && gap.SHA != "" && gapKey(gap) != "" ||
		gap.SHA != "" && gapKey(gap) != "" && captionUnverifiable(file, gap) {
		item.Fix = colourReword(gap)
	}
	return item
}

// captionUnverifiable: the caption the gap points at cannot be compared word for word with the
// exported text because a command or macro stands in it (or no \caption there could be found to
// compare, but the float's \label is in the source). The attestation line is the gap's own, so it
// names this caption; a plainly edited caption (no command, a \caption found) is not unverifiable.
func captionUnverifiable(file *File, gap ExportGap) bool {
	candidates := captionCandidates(file, gap)
	for _, candidate := range candidates {
		if strings.Contains(candidate.raw, `\`) {
			return true
		}
	}
	if len(candidates) > 0 {
		return false
	}
	key := gapKey(gap)
	if key == "" || gap.Label == "" {
		return false
	}
	for _, match := range captionLabel.FindAllStringSubmatch(file.Text, -1) {
		if strings.TrimSpace(match[1]) == key {
			return true
		}
	}
	return false
}

// unplaced is an item whose float the source map did not find: it names the float in the first file.
func unplaced(item Item, gap ExportGap, files []*File) Item {
	if len(files) > 0 {
		item.File = files[0].Path
	}
	name := floatName(gap)
	if gap.Check == "table_headers" && gap.Float == "" {
		name = "a table outside a float"
	}
	if caption := strings.TrimSpace(clip(gap.Caption, 60)); caption != "" {
		item.Message += fmt.Sprintf(" (%s, not found in the source: search for its caption %q)", name, caption)
	} else {
		item.Message += fmt.Sprintf(" (%s, not found in the source)", name)
	}
	return item
}

// captionCandidate is one \caption the gap may point at: where it starts and its argument's text.
type captionCandidate struct {
	at  int
	raw string
}

// captionCandidates prefers captions on the reported line, then captions in the enclosing float.
func captionCandidates(file *File, gap ExportGap) []captionCandidate {
	if gap.Line < 1 || gap.Line > len(file.lines) {
		return nil
	}
	float := enclosingFloat(file.Text, file.lines[gap.Line-1])
	var onLine, inFloat []captionCandidate
	for _, match := range caption.FindAllStringIndex(file.Text, -1) {
		raw, end, ok := argument(file.Text, match[1], '{', '}')
		if !ok {
			continue
		}
		candidate := captionCandidate{at: match[0], raw: raw}
		if file.Line(match[0]) <= gap.Line && gap.Line <= file.Line(end-1) {
			onLine = append(onLine, candidate)
		} else if float != nil && float.start <= match[0] && match[0] < float.end {
			inFloat = append(inFloat, candidate)
		}
	}
	if len(onLine) == 0 {
		return inFloat
	}
	return onLine
}

// Prefer captions on the reported line, then captions in the enclosing float.
// A unique location can place the finding. Only matching text can verify its attestation.
func captionOffset(file *File, gap ExportGap) (int, bool) {
	candidates := captionCandidates(file, gap)
	printed := captionCompareTokens(gap.Caption, true)
	truncated := strings.HasSuffix(strings.TrimSpace(gap.Caption), "…") || strings.HasSuffix(strings.TrimSpace(gap.Caption), "...")
	found := -1
	for _, candidate := range candidates {
		if !captionTokensMatch(printed, captionCompareTokens(candidate.raw, false), truncated) {
			continue
		}
		if found >= 0 {
			return -1, false
		}
		found = candidate.at
	}
	if found < 0 && len(candidates) == 1 {
		return candidates[0].at, false
	}
	return found, found >= 0
}

func floatName(gap ExportGap) string {
	name := "the float"
	switch {
	case gap.Float == "table_float" && gap.Number != "":
		name = "Table " + gap.Number
	case gap.Float == "figure_float" && gap.Number != "":
		name = "Figure " + gap.Number
	case gap.Float == "table_float":
		name = "a table float"
	case gap.Float == "figure_float":
		name = "a figure float"
	}
	return name
}

// tableGapItem: the \begin of the table among the tabulars of the float's environment.
func tableGapItem(gap ExportGap, file *File, files []*File, hints *authorhints.Hints) Item {
	item := Item{Kind: "table"}
	item.Message = fmt.Sprintf("a table of the export has no header cells (table_headers; %d cells, %s)"+exportMark,
		gap.Cells, tablePosition(gap), gap.Check)
	item.Fix = tableGapFix(gap)
	for _, key := range []string{gap.Label, gap.Number} {
		if hasTableHint(hints, key, gap.Table, gap.Float == "table_float") {
			item.Fix = "check the declared header counts and convert again to verify the exported header cells"
			break
		}
	}
	if file == nil {
		return unplaced(item, gap, files)
	}
	item.File, item.Line, item.CropLine = file.Path, tableLine(file, gap), gap.Line
	return item
}

// tablePosition says which table of which float it is.
func tablePosition(gap ExportGap) string {
	if gap.Float == "" {
		return "in the source (not in a float)"
	}
	position := floatName(gap)
	if gap.Of > 1 {
		position = fmt.Sprintf("table %d of %d in %s", gap.Table, gap.Of, position)
	} else {
		position = "in " + position
	}
	return position
}

// tableGapFix is the exact way to give the table a header the export reads (decision 131), or to
// make a grid of figures read as a layout (decision 167 point 6).
func tableGapFix(gap ExportGap) string {
	rule := `\midrule (booktabs) or \hline under the header row, or a bold first row`
	if gap.Float == "table_float" {
		key := gap.Label
		if key == "" {
			key = gap.Number
		}
		hint := `a hint in the source: %% relatex tables: ` + key + ` = "header_rows=1" (or "header_columns=1" when the first column names the rows)`
		if key == "" {
			hint = `a tables hint (relatex/hints.json), which needs the table's \label or caption number`
		}
		return rule + "; or " + hint
	}
	if gap.Float == "" {
		return rule
	}
	fix := rule + figureTableHint(gap)
	if gap.Panel != "" {
		fix = "the table holds figures and is read as a table because " + gap.Panel +
			"; make it an arrangement of figures (a row of \\includegraphics, each label in a row directly under its picture, " +
			"or inside the picture) so it reads as a layout; if it is a data table instead, " + fix
	}
	return fix
}

// figureTableHint is the hint line for a table inside a figure float (decision 188): the float's
// \label, else its caption number, and the table's position in it. The hint says only what the author
// writes: the table's first row is a header row, so the author must mean it.
func figureTableHint(gap ExportGap) string {
	key := gap.Label
	if key == "" {
		key = gap.Number
	}
	if key == "" || gap.Table < 1 {
		return "; a tables hint (relatex/hints.json) names a table inside a figure by the figure's \\label or caption number and the table's position, which this one lacks"
	}
	return fmt.Sprintf(`; or a hint in the source, if its first row is a header row: %%%% relatex tables: %s#%d = "header_rows=1" `+
		`(or "header_columns=1" when the first column names the rows)`, key, gap.Table)
}

// floatEnvironment is a float's \begin.
var floatEnvironment = regexp.MustCompile(`\\begin\s*\{(figure\*?|table\*?|sidewaysfigure|sidewaystable|wrapfigure|wraptable)\}`)

// tableLine is the line of the \begin of the gap's table: the tabulars of the smallest float environment
// holding the gap's line, the one at the table's position when their number is the float's, else the
// first; for a table outside any float, the tabular holding the gap's line; the gap's own line when
// there is none.
func tableLine(file *File, gap ExportGap) int {
	if gap.Line < 1 || gap.Line > len(file.lines) {
		return gap.Line
	}
	at := file.lines[gap.Line-1]
	float := enclosingFloat(file.Text, at)
	if float == nil {
		for _, match := range tabular.FindAllStringSubmatchIndex(file.Text, -1) {
			if match[0] > at {
				break
			}
			end := matchingEnd(file.Text[match[1]:], file.Text[match[2]:match[3]])
			if end >= 0 && at < match[1]+end && !insideDefinition(file.Text, match[0]) {
				return file.Line(match[0])
			}
		}
		return gap.Line
	}
	starts := float.tableOffsets(file.Text)
	switch {
	case len(starts) == 0:
		return gap.Line
	case gap.Table > 0 && gap.Table <= len(starts) && gap.Of == len(starts):
		return file.Line(starts[gap.Table-1])
	}
	return file.Line(starts[0])
}

// ExportSummary says, after the items, whether the export would earn the WCAG claim or what is left;
// "" when the lint read no export.
func ExportSummary(paper Paper, items []Item) string {
	export := paper.Export
	if export == nil {
		return ""
	}
	if export.Claimed {
		switch {
		case export.Stale:
			return "Export: the saved export is older than the source; convert again to recheck the WCAG claim."
		case len(items) > 0:
			return "Export: it already holds the WCAG claim; these source items did not block it, and converting again after editing the source will apply them."
		}
		return "Export: it holds the WCAG claim already."
	}
	var left []string
	for _, open := range export.Other {
		if count := paper.unmatched(open, items); count > 0 {
			left = append(left, fmt.Sprintf("%s (%d)", open.ID, count))
		}
	}
	if export.Unlisted > 0 {
		left = append(left, fmt.Sprintf("%d more table_headers or use_of_color items the export's report does not list", export.Unlisted))
	}
	for _, gap := range export.Gaps {
		if gap.File == "" {
			left = append(left, unplacedGapLabel(gap))
		}
	}
	if len(left) > 0 {
		return "Export: the claim stays withdrawn after these items; also open, with no source item here: " + strings.Join(left, ", ") + "."
	}
	if len(export.Other) > 0 || len(export.Gaps) == 0 {
		return "Export: convert again after the source edits to recheck the WCAG claim."
	}
	checks := gapChecks(export.Gaps)
	if len(export.Gaps) == 1 {
		return fmt.Sprintf("Export: its open item is the 1 %s item listed here; "+
			"when it is fixed as its fix says, the export earns the WCAG claim.", checks[0])
	}
	return fmt.Sprintf("Export: its open items are the %d %s items listed here; "+
		"when each is fixed as its fix says, the export earns the WCAG claim.", len(export.Gaps), strings.Join(checks, " and "))
}

// unplacedGapLabel formats an unplaced export gap without a dangling colon when its caption is empty.
func unplacedGapLabel(gap ExportGap) string {
	detail := gap.Check
	if caption := strings.TrimSpace(clip(gap.Caption, 40)); caption != "" {
		detail += ": " + caption
	}
	return "an item the source map could not place (" + detail + ")"
}

// gapChecks is the distinct checks of the gaps, table_headers and use_of_color first, then any other
// in name order.
func gapChecks(gaps []ExportGap) []string {
	seen := map[string]bool{}
	for _, gap := range gaps {
		seen[gap.Check] = true
	}
	checks := make([]string, 0, len(seen))
	for _, name := range []string{"table_headers", "use_of_color"} {
		if seen[name] {
			checks = append(checks, name)
			delete(seen, name)
		}
	}
	other := make([]string, 0, len(seen))
	for name := range seen {
		other = append(other, name)
	}
	slices.Sort(other)
	return append(checks, other...)
}

type exportImage struct {
	key, source string
}

func (im exportImage) coveredBy(items []Item) bool {
	for _, item := range items {
		if item.recordedSource != "" {
			if item.recordedSource == im.source {
				return true
			}
			continue
		}
		if im.source == "" && item.Target == "" || sameFile(item.Target, im.source) ||
			sameFile(cleanName(item.Target), im.source) || item.convertedEPS && convertedEPS(item.Target, im.source) {
			return true
		}
		// A macro-wrapped name (\File{figs/plot}) that names only the file's stem still
		// reconciles by basename stem: the macro, not the source, supplied the directory.
		if strings.Contains(item.Target, `\`) && im.source != "" &&
			pathBaseStem(cleanName(item.Target)) == pathBaseStem(im.source) {
			return true
		}
	}
	return false
}

// pathBaseStem is a path's base name without its extension.
func pathBaseStem(name string) string {
	base := path.Base(name)
	return strings.TrimSuffix(base, path.Ext(base))
}

// Each reported image span counts once, even if several source findings share its key.
func (paper Paper) unmatched(open ExportOpenItem, items []Item) int64 {
	byKey := map[string][]Item{}
	for _, item := range items {
		if sourceCheck(item.Kind) == open.ID {
			byKey[item.Key] = append(byKey[item.Key], item)
		}
	}
	matched := map[string]bool{}
	for _, finding := range paper.Export.findings[open.ID] {
		switch open.ID {
		case "language_declared":
			if finding.Problem == "undeclared" && len(byKey[""]) > 0 {
				matched[finding.Problem] = true
			}
		case "image_alternatives", "image_drafts_reviewed":
			if image := paper.images[finding.ID]; finding.ID != "" && image.key != "" && image.coveredBy(byKey[image.key]) {
				matched[finding.ID] = true
			}
		}
	}
	return open.Count - int64(len(matched))
}

func sourceCheck(kind string) string {
	switch kind {
	case "language":
		return "language_declared"
	case "figure", "drawing":
		return "image_alternatives"
	case "draft":
		return "image_drafts_reviewed"
	}
	return ""
}

// A source float ends at its matching end, including when multiple floats share a line.
type sourceFloat struct {
	start, end int
	name       string
}

func enclosingFloat(text string, at int) *sourceFloat {
	matches := floatEnvironment.FindAllStringSubmatchIndex(text, -1)
	for _, match := range slices.Backward(matches) {
		if match[0] > at {
			continue
		}
		if float := floatFromMatch(text, match); float != nil && at <= float.end {
			return float
		}
	}
	return nil
}

func floatFromMatch(text string, match []int) *sourceFloat {
	name := text[match[2]:match[3]]
	length := matchingEnd(text[match[1]:], name)
	if length < 0 {
		return nil
	}
	return &sourceFloat{match[0], match[1] + length, name}
}

func (f sourceFloat) tableOffsets(text string) []int {
	var starts []int
	for _, match := range tabular.FindAllStringIndex(text[f.start:f.end], -1) {
		at := f.start + match[0]
		if !insideDefinition(text, at) {
			starts = append(starts, at)
		}
	}
	return starts
}

// A complete table_headers row identifies both the passing and the open grids. Keep their
// positions so a neighbouring table or a table added since conversion retains its own finding.
type exportTableFloat struct {
	place  gaplocate.Place
	passed []bool
}

func measuredTableFloats(row ExportStructuralRow, doc *paperdoc.Document, places *gaplocate.Locator) []exportTableFloat {
	if doc == nil || row.Status != "pass" && row.Status != "gap" || int64(len(row.Items)) != row.Count {
		return nil
	}
	open := map[string]bool{}
	for _, item := range row.Items {
		if item.ID == "" {
			return nil
		}
		open[item.ID] = true
	}
	var floats []exportTableFloat
	for id, node := range doc.Nodes {
		if node == nil || node.Type != "table_float" && node.Type != "figure_float" {
			continue
		}
		ids := places.FloatTables(id)
		if len(ids) == 0 {
			continue
		}
		measured := exportTableFloat{place: places.Float(id)}
		for _, grid := range ids {
			measured.passed = append(measured.passed, !open[grid])
		}
		floats = append(floats, measured)
	}
	return floats
}
