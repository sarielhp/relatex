package paperdoc

import (
	"errors"
	"fmt"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// FrontmatterRecord returns the front matter in document.json form.
func (doc *Document) FrontmatterRecord() (map[string]any, bool) {
	if doc == nil {
		return nil, false
	}
	if raw, present := doc.Extra["frontmatter"]; present {
		record, ok := raw.(map[string]any)
		return record, ok
	}
	return doc.Frontmatter.Map(), doc.Frontmatter != nil
}

// FrontpageView projects the nodes and order needed to bind title and abstract blocks.
func (doc *Document) FrontpageView(order []string) frontpage.DocumentView {
	view := frontpage.DocumentView{
		InputSHA256: doc.Identity.InputSHA256, BlockOrder: order, HasBlockOrder: order != nil,
		Nodes: make(map[string]frontpage.DocNode, len(doc.Nodes)),
	}
	for id, node := range doc.Nodes {
		if node == nil {
			continue
		}
		key := node.Provenance.InspectionKey
		if key == "" {
			raw, _ := node.Extra["provenance"].(map[string]any)
			key, _ = raw["inspection_key"].(string)
		}
		view.Nodes[id] = frontpage.DocNode{
			ID: node.ID, Type: node.Type, MathML: textOf(node.MathML), InspectionKey: key,
			Content: frontpageSpans(node.Content),
		}
	}
	return view
}

func frontpageSpans(content []*Span) []frontpage.DocSpan {
	if content == nil {
		return nil
	}
	spans := make([]frontpage.DocSpan, len(content))
	for i, span := range content {
		if span != nil {
			spans[i] = frontpage.DocSpan{
				Type: span.Type, Text: textOf(span.Text), Node: textOf(span.Node), HasCitationLink: span.CitationLink != nil,
			}
		}
	}
	return spans
}

// CheckFrontpage checks newly assembled front matter.
func (doc *Document) CheckFrontpage() error {
	if hasFrontpageWireOverrides(doc) {
		return frontpage.CheckNew(doc.Map())
	}
	view := doc.FrontpageView(doc.BlockOrder)
	view.HasBlockOrder = true // document.json always writes block_order as an array.
	view.Frontmatter, view.PageDecorations = doc.Frontmatter, doc.PageDecorations
	view.HasPageDecorations = doc.PageDecorations != nil
	return frontpage.CheckProduced(view, doc.resolveFrontpageSpan)
}

// KeepPageDecorations checks and retains a standalone page-decoration inventory.
func (doc *Document) KeepPageDecorations(rows []frontpage.Decoration) error {
	rows = frontpage.NormalizeProducedDecorations(rows)
	var err error
	if hasFrontpageWireOverrides(doc) {
		err = frontpage.CheckDecorationRecords(doc.Map(), rows)
	} else {
		err = frontpage.CheckDecorations(rows, doc.FrontpageView(doc.BlockOrder))
	}
	if err != nil {
		return err
	}
	for i := range rows {
		row := &rows[i]
		for j := range row.Runs {
			run := &row.Runs[j]
			if run.Style != nil {
				style := *run.Style
				run.Style = &style
			}
		}
	}
	doc.PageDecorations = rows
	delete(doc.Extra, "page_decorations")
	return nil
}

func validateFrontPageTyped(doc *Document) {
	if doc.Frontmatter != nil {
		err := doc.CheckFrontpage()
		var failure stagefail.Failure
		if errors.As(err, &failure) && failure.Lookup {
			lookupFail(failure.Message)
		}
		if err != nil {
			fail("%s", err.Error())
		}
		return
	}
	rows := doc.PageDecorations
	if raw, present := doc.Extra["page_decorations"]; present {
		// The stored JSON gets its strict shape check after the other document checks.
		rows = frontpage.PreviewDecorationRecords(raw)
	}
	if len(rows) == 0 {
		return
	}
	if err := frontpage.CheckDecorations(rows, doc.FrontpageView(doc.BlockOrder)); err != nil {
		fail("%s", err.Error())
	}
}

type frontpagePlace struct {
	location frontpage.TextSpanLoc
	span     *Span
}

// ProjectFrontpageLinks binds declarations against the typed document and its executed links.
func (doc *Document) ProjectFrontpageLinks(root string, declarations []frontpage.LinkDeclaration) ([]frontpage.ExternalLink, error) {
	if hasFrontpageWireOverrides(doc) {
		return frontpage.ProjectLinkRecords(root, declarations, doc.Map(), doc.ExternalLinks == nil)
	}
	view := doc.FrontpageView(doc.BlockOrder)
	view.HasBlockOrder = true // document.json writes block_order as an array even when it is empty.
	places, err := doc.frontpagePlaces(root)
	if err != nil {
		return nil, err
	}
	locations := make([]frontpage.TextSpanLoc, len(places))
	for i, place := range places {
		locations[i] = place.location
	}
	native, err := doc.frontpageNativeLinks(places)
	if err != nil {
		return nil, err
	}
	return frontpage.ProjectLinksTyped(declarations, view, locations, native, doc.ExternalLinks == nil)
}

func (doc *Document) frontpagePlaces(root string) ([]frontpagePlace, error) {
	var places []frontpagePlace
	for _, id := range doc.BlockOrder {
		node, ok := doc.Nodes[id]
		if !ok {
			return nil, frontpageRecordKey(id)
		}
		if node == nil || node.Content == nil {
			return nil, frontpageLookup("content")
		}
		for i, span := range node.Content {
			if span == nil {
				return nil, frontpageObjectError(nil)
			}
			if span.Type != "table_grid" {
				places = append(places, frontpagePlace{textSpanLocation(id, int64(i), span), span})
				continue
			}
			if !span.Grid.Rich() {
				continue
			}
			cellPlaces, err := frontpageCellPlaces(root, id, span.Grid)
			if err != nil {
				return nil, err
			}
			places = append(places, cellPlaces...)
		}
	}
	return places, nil
}

func frontpageCellPlaces(root, block string, grid *Grid) ([]frontpagePlace, error) {
	// Read the table through its schema boundary to retain the grid's own refusals and row order.
	table, records, err := tablemodel.ReadTable(root, grid.Map(), nil)
	if err != nil {
		return nil, err
	}
	var places []frontpagePlace
	for _, row := range table.Rows {
		for _, cell := range row {
			model := CellFromMap(records.CellRecord(cell.ID))
			for i, span := range model.Content {
				location := textSpanLocation(block, int64(i), span)
				location.Cell, location.HasCell, location.CellNil = textOf(model.ID), true, model.ID == nil
				places = append(places, frontpagePlace{location, span})
			}
		}
	}
	return places, nil
}

func textSpanLocation(block string, index int64, span *Span) frontpage.TextSpanLoc {
	_, rawCitation := span.Extra["citation_link"]
	return frontpage.TextSpanLoc{
		Block: block, Span: index, Type: span.Type, Text: textOf(span.Text),
		HasCitationLink: span.CitationLink != nil || rawCitation,
	}
}

func (doc *Document) frontpageNativeLinks(places []frontpagePlace) ([]frontpage.NativeLink, error) {
	var native []frontpage.NativeLink
	if doc.ExternalLinks == nil {
		return native, nil
	}
	for _, place := range places {
		span := place.span
		if span.ExternalLink == nil {
			continue
		}
		if err := checkFrontpageNativeHref(doc.ExternalLinks, *span.ExternalLink); err != nil {
			return nil, err
		}
		link, err := doc.frontpageNativeLink(place)
		if err != nil {
			return nil, err
		}
		native = append(native, link)
	}
	return native, nil
}

func (doc *Document) frontpageNativeLink(place frontpagePlace) (frontpage.NativeLink, error) {
	span := place.span
	loc := place.location
	switch span.Type {
	case "math":
		if span.Node == nil {
			return frontpage.NativeLink{}, frontpageLookup("node")
		}
		node := doc.Nodes[*span.Node]
		if node == nil {
			return frontpage.NativeLink{}, frontpageRecordKey(*span.Node)
		}
		if node.MathML == nil {
			return frontpage.NativeLink{}, frontpageLookup("mathml")
		}
		text, err := extlinks.MathTextOf(*node.MathML)
		if err != nil {
			return frontpage.NativeLink{}, stagefail.Failure{Message: err.Error()}
		}
		return frontpage.NativeLink{Text: text}, nil
	case "image":
		loc.Text = ""
	default:
		if span.Text == nil {
			return frontpage.NativeLink{}, frontpageLookup("text")
		}
	}
	return frontpage.NativeLink{Block: loc.Block, Cell: loc.Cell, HasCell: loc.HasCell && !loc.CellNil,
		Span: loc.Span, HasStart: true, Text: loc.Text}, nil
}

func (doc *Document) resolveFrontpageSpan(link frontpage.ExternalLink) (frontpage.TextSpanLoc, error) {
	node := doc.Nodes[link.Block]
	if node == nil {
		return frontpage.TextSpanLoc{}, frontpageRecordKey(link.Block)
	}
	if node.Content == nil {
		return frontpage.TextSpanLoc{}, frontpageLookup("content")
	}
	if !link.HasCell {
		return frontpageSpanAt(node.Content, link)
	}
	for _, span := range node.Content {
		if span == nil {
			return frontpage.TextSpanLoc{}, frontpageObjectError(nil)
		}
		if span.Type != "table_grid" {
			continue
		}
		content, found, err := frontpageCellContent(span.Grid, link)
		if err != nil {
			return frontpage.TextSpanLoc{}, err
		}
		if found {
			return frontpageSpanAt(content, link)
		}
	}
	return frontpage.TextSpanLoc{}, stagefail.Failure{Message: "External link has no owned table cell"}
}

func frontpageCellContent(grid *Grid, link frontpage.ExternalLink) ([]*Span, bool, error) {
	if grid == nil {
		return nil, false, frontpageLookup("grid")
	}
	if grid.Cells == nil {
		return nil, false, frontpageLookup("cells")
	}
	for _, cell := range grid.Cells {
		if cell == nil {
			return nil, false, frontpageObjectError(nil)
		}
		if cell.ID == nil {
			return nil, false, frontpageLookup("id")
		}
		if !link.CellNil && *cell.ID == link.Cell {
			if cell.Content == nil {
				return nil, false, frontpageLookup("content")
			}
			return cell.Content, true, nil
		}
	}
	return nil, false, nil
}

func frontpageSpanAt(content []*Span, link frontpage.ExternalLink) (frontpage.TextSpanLoc, error) {
	if link.Span < 0 || link.Span >= int64(len(content)) {
		return frontpage.TextSpanLoc{}, stagefail.Failure{Lookup: true,
			Message: fmt.Sprintf("index %d outside of array bounds: %d...%d", link.Span, -len(content), len(content))}
	}
	span := content[link.Span]
	if span == nil {
		return frontpage.TextSpanLoc{}, frontpageObjectError(nil)
	}
	return textSpanLocation(link.Block, link.Span, span), nil
}

func frontpageLookup(key string) error {
	return stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
}
