package a11ylint

import (
	"fmt"
	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"path"
	"regexp"
	"slices"
	"strings"
)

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
	item := Item{Kind: "table", Table: tablePosition(gap)}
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
	if gap.Number == "" && gap.Head != "" {
		position += fmt.Sprintf(", beginning %q", gap.Head)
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
		return rule + " (a tables hint cannot name a table outside a float: it has no \\label or caption number)"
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
