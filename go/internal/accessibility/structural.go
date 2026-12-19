// Package accessibility is the accessibility report of an export (decision 080, plan
// accessibility §7.1): axe-core's verdict from the browser stage and relatex's own structural
// checks, computed from the document. Phase 0 measures: nothing here fails a conversion or
// changes a grade; the report claims conformance only when every check passes (Report).
package accessibility

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

// itemLimit is how many items a structural row lists; its count keeps them all.
const itemLimit = 50

// walk is the document read once for the structural checks: its blocks in reading order with
// their ancestors' types, and the spans of each, table cells included.
type walk struct {
	root string
	// accessible is an accessibility conversion: its page opens with the skip link and the status notice.
	accessible bool
	document   *paperdoc.Document
	nodes      map[string]*paperdoc.Node
	parents    map[string]string
	images     []placedSpan
	tables     []*paperdoc.Span
	parts      []*paperdoc.Span
	// places locates items in the author's source (decision 184).
	places *gaplocate.Locator
	input  documentRecord
}

// placedSpan is an image span, the block that holds it and the types of the nodes that hold it,
// nearest first.
type placedSpan struct {
	span      *paperdoc.Span
	block     string
	ancestors []string
}

func newWalkTyped(document *paperdoc.Document, sourceMap *sourcemap.Map, places *gaplocate.Locator) *walk {
	nodes := map[string]*paperdoc.Node{}
	if document != nil && document.Nodes != nil {
		nodes = document.Nodes
	}
	w := &walk{document: document, nodes: nodes, parents: map[string]string{}, places: places}
	var gapNodes map[string]*gaplocate.Node
	if places == nil {
		gapNodes = make(map[string]*gaplocate.Node, len(w.nodes))
	}
	for _, id := range slices.Sorted(maps.Keys(w.nodes)) {
		node := w.nodes[id]
		if node == nil {
			continue
		}
		for _, child := range node.Children {
			w.parents[child] = id
		}
		if gapNodes != nil {
			gapNodes[id] = &gaplocate.Node{Type: node.Type, Children: node.Children, Content: locateSpans(node.Content)}
		}
	}
	if w.places == nil {
		w.places = buildLocator(document, gapNodes, sourceMap)
	}
	if document != nil {
		for _, id := range document.BlockOrder {
			if node := w.nodes[id]; node != nil {
				w.spans(node.Content, id, w.ancestors(id))
			}
		}
	}
	return w
}

// ancestors are the types of node id and the nodes above it, nearest first.
func (w *walk) ancestors(id string) []string {
	types := []string{}
	for seen := 0; id != "" && seen < 1000; seen++ {
		nodeType := ""
		if node := w.nodes[id]; node != nil {
			nodeType = node.Type
		}
		types = append(types, nodeType)
		id = w.parents[id]
	}
	return types
}

func (w *walk) spans(content []*paperdoc.Span, block string, ancestors []string) {
	for _, span := range content {
		if span == nil {
			continue
		}
		if span.Lang != nil {
			w.parts = append(w.parts, span)
		}
		if span.Image != nil && span.Type == "symbol" {
			span = span.Image // a QED mark's image (decision 176) is an image of the page
		}
		switch span.Type {
		case "image":
			w.images = append(w.images, placedSpan{span: span, block: block, ancestors: ancestors})
		case "table_grid":
			w.tables = append(w.tables, span)
			// A rich grid holds its cells; a legacy grid's cells are text runs only.
			if span.Grid == nil {
				continue
			}
			for _, cell := range span.Grid.Cells {
				if cell != nil {
					w.spans(cell.Content, block, ancestors)
				}
			}
		}
	}
}

// StructuralTyped computes the typed structural rows for a typed document and source map.
func StructuralTyped(root string, document *paperdoc.Document, sourceMap *sourcemap.Map, htmlRoot string) (rows []StructuralRow, err error) {
	defer recoverMeasurement(&err)
	w := newWalkTyped(document, sourceMap, nil)
	w.root = root
	return structuralRows(w, htmlRoot)
}

func structuralRows(w *walk, htmlRoot string) ([]StructuralRow, error) {
	// A page that cannot be read has no formulas or headings to measure: the language row says so.
	page, _ := os.ReadFile(filepath.Join(htmlRoot, "index.html"))
	rows := []StructuralRow{
		languageRow(w.document, htmlRoot),
		makeRow("3.1.2", "language_parts", partItems(w.parts)),
		imageRow(w.images),
		draftRow(w.images),
		makeRow("1.1.1", "formula_alternatives", formulaItems(page)),
	}
	tables, err := tableRow(w.tables, w)
	if err != nil {
		return nil, err
	}
	return append(rows, tables,
		makeRow("2.4.6", "heading_levels", headingItems(page)),
		makeRow("2.4.2", "document_title", titleItems(w.document, page)),
		makeRow("1.4.5", "images_of_text", textImageItems(w, w.images, htmlRoot)),
		makeRow("1.3.1", "landmarks", landmarkItems(w.landmarkDocument(), page, w.accessible)),
		makeRow("1.3.1", "named_groups", groupItems(page)),
		makeRow("2.4.7", "focus_visible", styleItems("focus_visible", page)),
		makeRow("2.3.3", "reduced_motion", styleItems("reduced_motion", page)),
		makeRow("1.4.11", "forced_colors", styleItems("forced_colors", page)),
		makeRow("1.4.11", "non_text_contrast", contrastItems(page)),
		colourRow(w.document, w)), nil
}

func makeRow(criterion, check string, items []Item) StructuralRow {
	status := "pass"
	if len(items) > 0 {
		status = "gap"
	}
	listed := items
	if len(listed) > itemLimit {
		listed = listed[:itemLimit]
	}
	return StructuralRow{Criterion: criterion, Check: check, Status: status, Count: int64(len(items)), Items: listed}
}

// colourRow is the use_of_color row: the captions that name colours and nothing else says, as
// gaps, and the ones the author attested (decision 188) as attested, which are listed and never a
// gap. A row with attested captions and no gap has the status attested.
func colourRow(document *paperdoc.Document, w *walk) StructuralRow {
	gaps, attested := colourItems(document, w)
	result := makeRow("1.4.1", "use_of_color", gaps)
	if len(attested) > 0 {
		result.Attested = attested
		if len(gaps) == 0 {
			result.Status = "attested"
		}
	}
	return result
}

var htmlLang = regexp.MustCompile(`<html\b[^>]*\blang="([^"]*)"`)

// tableRow is the table_headers row with how the tables' headers are known (decision 111).
func tableRow(tables []*paperdoc.Span, w *walk) (StructuralRow, error) {
	items, headers, err := tableItems(tables, w)
	if err != nil {
		return StructuralRow{}, err
	}
	result := makeRow("1.3.1", "table_headers", items)
	if len(headers) > 0 {
		result.Headers = headers
	}
	return result, nil
}

// languageRow is the language_declared row with where the language came from (decision 111: a
// language detected with certainty counts, and the row says it was detected).
func languageRow(document *paperdoc.Document, htmlRoot string) StructuralRow {
	_, source, _ := docLanguage(document)
	result := makeRow("3.1.1", "language_declared", languageItems(document, htmlRoot))
	result.Source = source
	return result
}

// languageItems: the source declares its language (babel, polyglossia or a class option), it is
// known, and the page's <html lang> is that language.
func languageItems(document *paperdoc.Document, htmlRoot string) []Item {
	tag, source, name := docLanguage(document)
	items := []Item{}
	if source == "" || source == "default" {
		items = append(items, Item{Kind: ItemLanguage, Problem: "undeclared", Tag: tag})
	}
	if tag == "und" {
		items = append(items, Item{Kind: ItemLanguage, Problem: "unknown", Name: name})
	}
	page, err := os.ReadFile(filepath.Join(htmlRoot, "index.html"))
	declared := ""
	if match := htmlLang.FindSubmatch(page); err == nil && match != nil {
		declared = string(match[1])
	}
	if declared != tag {
		items = append(items, Item{Kind: ItemLanguage, Problem: "page_language", Page: declared, Document: tag})
	}
	return items
}

// partItems: every span in another language names a known one.
func partItems(parts []*paperdoc.Span) []Item {
	items := []Item{}
	for _, span := range parts {
		if spanText(span.Lang) == "und" {
			items = append(items, Item{Kind: ItemPart, ID: copyID(span.ID), Text: clip(spanText(span.Text), 80)})
		}
	}
	return items
}

// imageItems: images without an author's alternative text. The page's alt is then a placeholder.
// The ORCID logo needs none: its link is named "ORCID iD <iD>" and the logo inside is decorative.
func imageItems(images []placedSpan) []Item {
	items := []Item{}
	for _, image := range images {
		if image.span.ExternalLink != nil {
			continue
		}
		if htmlkit.UndescribedSpan(image.span) {
			items = append(items, Item{Kind: ItemImage, ID: copyID(image.span.ID)})
		}
	}
	return items
}

// imageRow is the image_alternatives row with how many images are decorative (decision 096): an
// empty alternative the author asked for (artifact, alt={}) is no gap, nor a mark relatex inferred
// (decision 111), counted apart.
func imageRow(images []placedSpan) StructuralRow {
	result := makeRow("1.1.1", "image_alternatives", imageItems(images))
	decorative, inferred := int64(0), int64(0)
	for _, image := range images {
		if image.span.Decorative != nil && *image.span.Decorative {
			decorative++
			inferred += boolCount(spanText(image.span.AltProvenance) == "inferred")
		}
	}
	result.HasDecorative = true
	result.Decorative = decorative
	result.Inferred = inferred
	return result
}

// draftItems: images whose alternative is a model's draft nobody has reviewed (decision 086). They
// have a text, so image_alternatives passes them, but no claim may rest on an unreviewed draft.
func draftItems(images []placedSpan) []Item {
	items := []Item{}
	for _, image := range images {
		if spanText(image.span.AltProvenance) == "model" {
			items = append(items, Item{Kind: ItemDraft, ID: copyID(image.span.ID), Alt: clip(spanText(image.span.Alt), 80)})
		}
	}
	return items
}

func clip(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func boolCount(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func spanText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func buildLocator(doc *paperdoc.Document, gapNodes map[string]*gaplocate.Node, sm *sourcemap.Map) *gaplocate.Locator {
	var gapDoc *gaplocate.Document
	if doc != nil {
		labels := make(map[string]string, len(doc.Labels))
		for name, entry := range doc.Labels {
			if entry != nil {
				labels[name] = entry.Target
			}
		}
		gapDoc = &gaplocate.Document{Nodes: gapNodes, Labels: labels}
	}
	return gaplocate.NewTyped(gapDoc, locateWords(sm))
}

func locateSpans(content []*paperdoc.Span) []gaplocate.Span {
	if len(content) == 0 {
		return nil
	}
	spans := make([]gaplocate.Span, 0, len(content))
	for _, span := range content {
		if span == nil {
			continue
		}
		spans = append(spans, locateSpan(span))
	}
	return spans
}

func locateSpan(span *paperdoc.Span) gaplocate.Span {
	out := gaplocate.Span{Type: span.Type}
	switch span.Type {
	case "text", "reference":
		out.Text = spanText(span.Text)
	case "table_grid":
		out.ID = spanText(span.ID)
		if span.Grid != nil {
			out.Cells = make([][]gaplocate.Span, len(span.Grid.Cells))
			for at, cell := range span.Grid.Cells {
				if cell != nil {
					out.Cells[at] = locateSpans(cell.Content)
				}
			}
		}
	}
	if span.SourceFile != nil && span.SourceLine != nil {
		out.SourceFile, out.SourceLine = *span.SourceFile, int(*span.SourceLine)
	}
	return out
}

func locateWords(sm *sourcemap.Map) []gaplocate.Word {
	if sm == nil {
		return nil
	}
	words := make([]gaplocate.Word, len(sm.Words))
	for index, word := range sm.Words {
		item := gaplocate.Word{Text: word.Text}
		for _, origin := range word.Origins {
			if origin.File != "" && origin.Line > 0 {
				item.File, item.Line = origin.File, int(origin.Line)
				break
			}
		}
		words[index] = item
	}
	return words
}

// draftRow is the image_drafts_reviewed row: the unreviewed drafts as gaps, and how many drafts are
// closed as reviewed by AI and sampled by the author (decision 202), which are no gap.
func draftRow(images []placedSpan) StructuralRow {
	result := makeRow("1.1.1", "image_drafts_reviewed", draftItems(images))
	for _, image := range images {
		if spanText(image.span.AltProvenance) == "sampled" {
			result.Sampled++
		}
	}
	return result
}
