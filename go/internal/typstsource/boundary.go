package typstsource

import (
	"os"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/bibliography"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/front"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Write is TypstSourceExport.new(document, directory:).write! and its losses: main.typ, its
// images in figs/ and relatex's Typst in prefix.typ.
func Write(document map[string]any, directory, root string) (report map[string]any, losses []any) {
	return WriteWith(document, directory, root, nil)
}

// Bibliography is the Typst bibliography's inputs (decision 172), the bibliography package's type.
type Bibliography = bibliography.Bibliography

// WriteWith is Write with the conversion's bibliography inputs: a styled bibliography when they make
// one (decision 172); the report's "bibliography" records the choice.
func WriteWith(document map[string]any, directory, root string, bib *bibliography.Bibliography) (report map[string]any, losses []any) {
	return WriteWithLayout(document, nil, "", directory, root, bib)
}

// WriteWithLayout is WriteWith with the bundle's layout record: the page geometry the
// document model does not record (page size, text block, columns) is derived from the
// layout's first part (pagesetup.go), its float caption heads from every part; a nil
// or unreadable layout leaves the A4 default. owners is the directory holding the build's glyph
// owners (glyphowner.File, decision 105), "" or a directory without them when there are none: the
// pages each formula was printed on, so a display LaTeX broke across pages breaks in Typst too
// (core.Ctx.BrokenInPrint).
func WriteWithLayout(document, layout map[string]any, owners, directory, root string, bib *bibliography.Bibliography) (report map[string]any, losses []any) {
	paperdoc.Validate(document, root)
	doc := paperdoc.FromMap(document)
	typedReport, typedLosses := writeTyped(doc, layout, printedPages(owners), directory, root, bib)
	return reportToMap(typedReport), lossesToAny(typedLosses)
}

func reportToMap(r Report) map[string]any {
	m := map[string]any{
		"labels":                r.Labels,
		"frozen_references":     r.FrozenReferences,
		"unexpressed_citations": r.UnexpressedCitations,
		"losses":                r.Losses,
		"collapsed_displays":    r.CollapsedDisplays,
		"anchor_labels":         canonjson.Strings(r.AnchorLabels),
	}
	if len(r.TitleBars) > 0 {
		m["title_bars"] = canonjson.Strings(r.TitleBars)
	}
	if r.HeadsLeftOut != nil {
		m["heads_left_out"] = map[string]any{"pages": int64(len(r.HeadsLeftOut.Pages)), "reason": r.HeadsLeftOut.String()}
	}
	if len(r.SystemFont) > 0 {
		m["system_font"] = map[string]any{"characters": int64(len(r.SystemFont)), "reason": r.SystemFont.reason()}
	}
	if r.OneColumn != nil {
		m["one_column"] = map[string]any{
			"displays": int64(r.OneColumn.Displays), "widest_pt": strtext.RubyRound(r.OneColumn.Widest),
			"needed_pt": strtext.RubyRound(r.OneColumn.Needed),
			"column_pt": strtext.RubyRound(r.OneColumn.Column), "width_pt": strtext.RubyRound(r.OneColumn.Width),
			"reason": r.OneColumn.String(),
		}
	}
	if r.Bibliography != nil {
		m["bibliography"] = bibReportToMap(r.Bibliography)
	}
	return m
}

func bibReportToMap(b *bibliography.BibReport) map[string]any {
	names := make([]any, len(b.Names))
	for index, name := range b.Names {
		names[index] = name
	}
	var style any
	if b.Style != nil {
		style = map[string]any{"name": b.Style.Name, "path": b.Style.Path, "sha256": b.Style.SHA256, "origin": b.Style.Origin}
	}
	databases := make([]any, len(b.Databases))
	for index, db := range b.Databases {
		var sha any
		if db.SHA256 != nil {
			sha = *db.SHA256
		}
		databases[index] = map[string]any{"path": db.Path, "sha256": sha}
	}
	m := map[string]any{
		"status":    b.Status,
		"processor": b.Processor,
		"names":     names,
		"path":      b.Path,
		"style":     style,
		"databases": databases,
		"entries":   b.Entries,
	}
	if len(b.Differing) > 0 {
		diff := make([]any, len(b.Differing))
		for index, entry := range b.Differing {
			diff[index] = map[string]any{"key": entry.Key, "field": entry.Field, "latex": entry.Latex, "typst": entry.Typst}
		}
		m["differing"] = diff
	}
	if b.Reason != "" {
		m["reason"] = b.Reason
	}
	return m
}

func lossesToAny(losses []Loss) []any {
	result := make([]any, len(losses))
	for index, loss := range losses {
		result[index] = map[string]any{"node": loss.Node, "reason": loss.Reason}
	}
	return result
}

func decodeCitations(doc *paperdoc.Document) *core.Citations {
	calls := map[string]core.CitationCall{}
	var entries []core.CitationEntry
	if doc == nil || doc.Citations == nil {
		return core.NewCitations(calls, entries)
	}
	for _, value := range sliceOf(doc.Citations["calls"]) {
		call := markup.Object(value)
		id := markup.JSONToS(markup.Field(call, "id"))
		calls[id] = core.CitationCall{ID: id, Keys: stringListAny(markup.Field(call, "keys"))}
	}
	for _, value := range sliceOf(doc.Citations["entries"]) {
		entry := markup.Object(value)
		rawBlocks, ok := markup.Field(entry, "blocks").([]any)
		if !ok {
			stagefail.Fail("expected an array, got %T", entry["blocks"])
		}
		blocks := make([]string, 0, len(rawBlocks))
		for _, b := range rawBlocks {
			if b != nil {
				blocks = append(blocks, markup.JSONToS(b))
			}
		}
		firstBlock := ""
		if len(rawBlocks) > 0 && rawBlocks[0] != nil {
			firstBlock = markup.JSONToS(rawBlocks[0])
		}
		entries = append(entries, core.CitationEntry{
			ID:         markup.JSONToS(markup.Field(entry, "id")),
			Key:        markup.JSONToS(markup.Field(entry, "key")),
			Number:     markup.JSONToS(markup.Field(entry, "number")),
			FirstBlock: firstBlock,
			Blocks:     blocks,
		})
	}
	links := map[int64]string{}
	for _, value := range sliceOf(doc.Citations["links"]) {
		link := markup.Object(value)
		if id, err := strconv.ParseInt(markup.JSONToS(markup.Field(link, "id")), 10, 64); err == nil {
			links[id] = markup.JSONToS(markup.Field(link, "key"))
		}
	}
	return core.NewCitations(calls, entries).Linked(links)
}

func decodeFrontmatter(doc *paperdoc.Document) front.MatterData {
	record, ok := doc.FrontmatterRecord()
	// A title set by hand (decision 216) stays where the text prints it, in its own letters.
	if !ok || record[frontpage.TitleInferredKey] == true {
		return front.MatterData{}
	}
	data := front.MatterData{
		Title:          markup.JSONToS(record["title"]),
		TitleBlocks:    stringListAny(record["title_blocks"]),
		AbstractBlocks: stringListAny(record["abstract_blocks"]),
	}
	for _, value := range sliceOf(record["authors"]) {
		author := markup.Object(value)
		data.Authors = append(data.Authors, front.AuthorInfo{
			Name:         markup.JSONToS(author["name"]),
			Affiliations: stringListAny(author["affiliations"]),
			Emails:       stringListAny(author["emails"]),
		})
	}
	return data
}

func decodeLanguage(doc *paperdoc.Document) languageData {
	if doc == nil || doc.Language == nil {
		return languageData{}
	}
	return languageData{
		present: true,
		tag:     markup.JSONToS(doc.Language["tag"]),
		source:  markup.JSONToS(doc.Language["source"]),
	}
}

func sliceOf(value any) []any {
	items, _ := value.([]any)
	return items
}

func stringListAny(value any) []string {
	items := sliceOf(value)
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, markup.JSONToS(item))
	}
	return result
}

// printedPages is the pages each owning node's glyphs were printed on, in page order, with its
// highest glyph baseline on its first page, from the glyph owners in directory; nil when directory
// is "" or holds none.
func printedPages(directory string) *pagesetup.PrintedPages {
	if directory == "" {
		return nil
	}
	owners, err := glyphowner.Read(directory)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		stagefail.Fail("%v", err)
	}
	tally := printTally{pages: map[string][]int{}, tops: map[string]float64{}, counts: map[string]map[float64]int{}}
	glyphs := map[string][]pagesetup.Glyph{}
	for _, page := range owners.Pages {
		seen := map[string]bool{}
		for index := range page.Leaf {
			owner := owners.Owner(page, index)
			if owner == "" {
				continue
			}
			if !seen[owner] {
				seen[owner] = true
				tally.pages[owner] = append(tally.pages[owner], page.Number)
			}
			if index < len(page.Y) {
				glyphs[owner] = append(glyphs[owner], pagesetup.Glyph{Page: page.Number, X: page.X[index], Y: page.Y[index], Text: glyphText(page, index)})
				if tally.pages[owner][0] == page.Number {
					tally.firstPageGlyph(owner, page.Y[index])
				}
			}
		}
	}
	pictures := map[string]pagesetup.Picture{}
	for _, picture := range owners.Pictures {
		pictures[picture.Node] = pagesetup.Picture{Page: picture.Page, Box: picture.Box}
	}
	return pagesetup.NewPrintedPages(tally.pages).WithTops(tally.tops).WithBaselines(dominantBaselines(tally.counts)).
		WithGlyphs(glyphs).WithPictures(pictures)
}

// glyphText is the printed text of a page's glyph, "" when it has none.
func glyphText(page glyphowner.Page, index int) string {
	if index >= len(page.Text) {
		return ""
	}
	return page.Text[index]
}

// printTally gathers, per owning node, its print pages and its glyph baselines on its first page.
type printTally struct {
	pages  map[string][]int
	tops   map[string]float64
	counts map[string]map[float64]int
}

// firstPageGlyph records one glyph baseline y of owner on its first print page.
func (t printTally) firstPageGlyph(owner string, y float64) {
	if top, found := t.tops[owner]; !found || y < top {
		t.tops[owner] = y
	}
	if t.counts[owner] == nil {
		t.counts[owner] = map[float64]int{}
	}
	t.counts[owner][y]++
}

// dominantBaselines: per owner, the baseline holding most of its glyphs on its first page (the
// higher one on a tie): a formula's own baseline, not a raised script's.
func dominantBaselines(counts map[string]map[float64]int) map[string]float64 {
	baselines := make(map[string]float64, len(counts))
	for owner, byY := range counts {
		best, most := 0.0, 0
		for y, count := range byY {
			if count > most || count == most && y < best {
				best, most = y, count
			}
		}
		baselines[owner] = best
	}
	return baselines
}
