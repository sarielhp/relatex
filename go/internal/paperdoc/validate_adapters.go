package paperdoc

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/sourcealt"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func validateStyleTyped(s *Style) {
	if s == nil || len(s.Extra) > 0 ||
		s.Source == nil || s.FontName == nil || s.Encoding == nil || s.Family == nil ||
		s.Series == nil || s.Shape == nil || s.Generic == nil || s.FontID == nil || s.SizeSP == nil {
		fail("Invalid observed text font")
	}
	st := stylemodel.Style{
		Source:   *s.Source,
		FontName: *s.FontName,
		Encoding: *s.Encoding,
		Family:   *s.Family,
		Series:   *s.Series,
		Shape:    *s.Shape,
		Generic:  *s.Generic,
		FontID:   *s.FontID,
		SizeSP:   *s.SizeSP,
	}
	if err := stylemodel.ValidateStyle(st); err != nil {
		fail("%s", err.Error())
	}
}

var placementFieldKeys = []string{
	"schema_version", "page", "pagebox", "source_box_bp", "viewport_bp", "clip",
	"matrix", "width_sp", "height_sp", "depth_sp", "operations", "id",
}

func decodePlacementTyped(data map[string]any) mediamodel.Placement {
	if !sameKeys(data, placementFieldKeys) {
		fail("Unexpected media placement fields")
	}
	page, okPage := data["page"].(int64)
	if !okPage || page <= 0 {
		fail("Invalid selected PDF page")
	}
	pagebox, _ := data["pagebox"].(string)
	clip, isBool := data["clip"].(bool)
	if !isBool {
		fail("Invalid media clipping flag")
	}
	widthSP, _ := data["width_sp"].(int64)
	heightSP, _ := data["height_sp"].(int64)
	depthSP, _ := data["depth_sp"].(int64)
	sv, _ := data["schema_version"].(string)
	id, _ := data["id"].(string)
	rawOps, okOps := data["operations"].([]any)
	if !okOps {
		fail("Excessive or invalid media operations")
	}
	ops := make([]mediamodel.Operation, 0, len(rawOps))
	for _, raw := range rawOps {
		opMap, ok := raw.(map[string]any)
		if !ok {
			fail("Excessive or invalid media operations")
		}
		kind, _ := opMap["kind"].(string)
		fields := map[string]float64{}
		for key, val := range opMap {
			if key == "kind" {
				continue
			}
			num, okNum := canonjson.AsNumber(val)
			if !okNum {
				fail("Invalid native media operation coordinate")
			}
			fields[key] = num
		}
		ops = append(ops, mediamodel.Operation{Kind: kind, Fields: fields})
	}
	return mediamodel.Placement{
		SchemaVersion: sv,
		Page:          page,
		PageBox:       pagebox,
		SourceBoxBP:   floatBox(data["source_box_bp"]),
		ViewportBP:    floatBox(data["viewport_bp"]),
		Clip:          clip,
		Matrix:        floatNums(data["matrix"], 6),
		WidthSP:       widthSP,
		HeightSP:      heightSP,
		DepthSP:       depthSP,
		DepthNonZero:  depthSP != 0,
		Operations:    ops,
		ID:            id,
	}
}

func floatBox(v any) []float64 {
	list, ok := v.([]any)
	if !ok {
		fail("expected an array, got %T", v)
	}
	return geometry.Box(list)
}

func floatNums(v any, n int) []float64 {
	list, ok := v.([]any)
	if !ok {
		fail("expected an array, got %T", v)
	}
	return geometry.Numbers(list, n)
}

func simplePlacementMap(data map[string]any) bool {
	p := decodePlacementTyped(data)
	return mediamodel.SimplePlacementTyped(p)
}

func applySourceAltHintsTyped(doc *Document, hints *authorhints.Hints) {
	if hints == nil || len(hints.Sections["alt"]) == 0 {
		return
	}
	nodes := make(map[string]sourcealt.DocNode, len(doc.Nodes))
	for id, node := range doc.Nodes {
		imgCount := 0
		for _, span := range node.Content {
			if span.Type == "image" {
				imgCount++
			}
		}
		nodes[id] = sourcealt.DocNode{Type: node.Type, Children: node.Children, Images: imgCount}
	}
	labels := make(map[string]string, len(doc.Labels))
	for k, label := range doc.Labels {
		if label != nil {
			labels[k] = label.Target
		}
	}
	for _, a := range sourcealt.ResolveHints(doc.Root, nodes, labels, hints) {
		node := doc.Nodes[a.Ref.NodeID]
		if node == nil {
			continue
		}
		seen := 0
		for _, span := range node.Content {
			if span.Type != "image" {
				continue
			}
			if seen == a.Ref.ImageIndex {
				span.Decorative = nil
				span.Alt = new(a.Text)
				span.AltProvenance = new("source")
				break
			}
			seen++
		}
	}
}

func applyTableHintsTyped(doc *Document, hints *authorhints.Hints) []string {
	if hints == nil || len(hints.Sections[authorhints.TablesSection]) == 0 {
		return nil
	}
	gridMap := map[*tablemodel.Grid]*Grid{}
	hintNodes := make(map[string]*tablemodel.HintNode, len(doc.Nodes))
	for id, node := range doc.Nodes {
		spans := make([]tablemodel.HintSpan, len(node.Content))
		for i, sp := range node.Content {
			hs := tablemodel.HintSpan{Type: sp.Type, ID: textOf(sp.ID), Text: textOf(sp.Text)}
			if sp.Grid != nil {
				hs.Grid = toTableModelGrid(sp.Grid, gridMap)
			}
			spans[i] = hs
		}
		hintNodes[id] = &tablemodel.HintNode{ID: node.ID, Type: node.Type, Children: node.Children, Content: spans}
	}
	hintLabels := make(map[string]tablemodel.HintLabel, len(doc.Labels))
	for k, l := range doc.Labels {
		if l != nil {
			hintLabels[k] = tablemodel.HintLabel{Target: l.Target, Number: textOf(l.Number)}
		}
	}
	unmatched, mutated := tablemodel.ApplyHints(&tablemodel.HintDocument{Nodes: hintNodes, Labels: hintLabels}, hints)
	for _, mg := range mutated {
		pg := gridMap[mg]
		if pg == nil {
			continue
		}
		if mg.HasAuthorHeaderRows {
			keepField(&pg.Extra, tablemodel.AuthorHeaderRows, mg.RawAuthorHeaderRows)
		}
		if mg.HasAuthorHeaderColumns {
			keepField(&pg.Extra, tablemodel.AuthorHeaderColumns, mg.RawAuthorHeaderColumns)
		}
	}
	return unmatched
}

func toTableModelGrid(g *Grid, track map[*tablemodel.Grid]*Grid) *tablemodel.Grid {
	if g == nil {
		return nil
	}
	tg := &tablemodel.Grid{
		SchemaVersion: textOf(g.SchemaVersion),
	}
	if track != nil {
		track[tg] = g
	}
	if g.RowCount != nil {
		tg.RowCount, tg.HasRowCount = *g.RowCount, true
	}
	if g.ColumnCount != nil {
		tg.ColumnCount, tg.HasColumnCount = *g.ColumnCount, true
	}
	if g.HeaderRows != nil {
		tg.HeaderRows, tg.HasHeaderRows = g.HeaderRows, true
		tg.RawHeaderRows = anyList(g.HeaderRows)
	}
	if g.Cells != nil {
		tg.Cells = make([]*tablemodel.Cell, len(g.Cells))
		for i, c := range g.Cells {
			tg.Cells[i] = toTableModelCell(c, track)
		}
	}
	applyTableModelGridExtras(tg, g.Extra)
	return tg
}

func applyTableModelGridExtras(tg *tablemodel.Grid, extra map[string]any) {
	if extra == nil {
		return
	}
	tg.SourceVersion, _ = extra["source_version"].(string)
	tg.NativePreamble, _ = extra["native_preamble"].(string)
	if v, ok := extra["width_sp"]; ok {
		tg.WidthSP, tg.HasWidthSP = v, true
	}
	if v, ok := extra["column_widths_sp"]; ok {
		if list, isList := v.([]any); isList {
			tg.ColumnWidthsSP, tg.HasColumnWidthsSP = list, true
		} else if v != nil {
			tg.InvalidColumnWidths, tg.InvalidColumnWidthsVal = true, v
		}
	}
	tg.FooterRows, tg.RawFooterRows, tg.HasFooterRows = intListFromExtra(extra, "footer_rows")
	tg.DeclaredHeaderRows, tg.RawDeclaredHeaderRows, _ = intListFromExtra(extra, "declared_header_rows")
	tg.AuthorHeaderRows, tg.RawAuthorHeaderRows, tg.HasAuthorHeaderRows = intListFromExtra(extra, tablemodel.AuthorHeaderRows)
	tg.AuthorHeaderColumns, tg.RawAuthorHeaderColumns, tg.HasAuthorHeaderColumns = intListFromExtra(extra, tablemodel.AuthorHeaderColumns)
	tg.BodyRows, tg.RawBodyRows, tg.HasBodyRows = intListFromExtra(extra, "body_rows")
	if secMap, ok := extra["sections"].(map[string]any); ok {
		tg.HasSections = true
		tg.Sections, tg.RawSections = decodeTableSections(secMap)
	}
	applyTableModelClassicExtras(tg, extra)
}

func decodeTableSections(secMap map[string]any) (map[string][]int64, map[string][]any) {
	sections := make(map[string][]int64, len(secMap))
	raw := make(map[string][]any, len(secMap))
	for role, val := range secMap {
		list, okList := val.([]any)
		if !okList {
			continue
		}
		raw[role] = list
		nums := make([]int64, 0, len(list))
		for _, item := range list {
			if num, okNum := canonjson.AsNumber(item); okNum {
				nums = append(nums, int64(num))
			}
		}
		sections[role] = nums
	}
	return sections, raw
}

func applyTableModelClassicExtras(tg *tablemodel.Grid, extra map[string]any) {
	if hb, ok := extra["horizontal_borders"].([]any); ok {
		tg.HasHorizontalBorders = true
		tg.HorizontalBorders = decodeHorizontalBorders(hb)
	}
	if tg.SchemaVersion != tablemodel.Version {
		preamble, _ := extra["preamble"].(string)
		rows, _ := extra["rows"].([]any)
		tg.Classic = &tablemodel.ClassicGrid{
			Preamble: preamble, WidthSP: tg.WidthSP,
			Rows: decodeClassicRows(rows), HorizontalBorders: tg.HorizontalBorders,
		}
	}
}

func decodeMapSlice[T any](items []any, build func(map[string]any) T) []T {
	out := make([]T, 0, len(items))
	for _, item := range items {
		if m, ok := item.(map[string]any); ok {
			out = append(out, build(m))
		}
	}
	return out
}

func decodeHorizontalBorders(hb []any) []tablemodel.HorizontalBorder {
	return decodeMapSlice(hb, func(bm map[string]any) tablemodel.HorizontalBorder {
		return tablemodel.HorizontalBorder{AfterRow: bm["after_row"], Width: bm["width"], Height: bm["height"], Depth: bm["depth"]}
	})
}

func decodeClassicRows(rows []any) [][]*tablemodel.ClassicCell {
	out := make([][]*tablemodel.ClassicCell, 0, len(rows))
	for _, rowVal := range rows {
		rowList, okRow := rowVal.([]any)
		if !okRow {
			continue
		}
		out = append(out, decodeMapSlice(rowList, toTableModelClassicCell))
	}
	return out
}

func toTableModelClassicCell(cm map[string]any) *tablemodel.ClassicCell {
	lc := &tablemodel.ClassicCell{
		WidthSP: cm["width_sp"], HeightSP: cm["height_sp"], DepthSP: cm["depth_sp"], FontSizeSP: cm["font_size_sp"],
	}
	lc.Text, _ = cm["text"].(string)
	if runs, ok := cm["runs"].([]any); ok {
		lc.HasRuns = true
		lc.Runs = decodeMapSlice(runs, func(rm map[string]any) tablemodel.ClassicRun {
			t, _ := rm["text"].(string)
			st, hasSt := rm["style"]
			return tablemodel.ClassicRun{Text: t, Style: st, HasStyle: hasSt}
		})
	}
	if borders, ok := cm["borders"].([]any); ok {
		lc.Borders = toTableModelBorders(borders)
	}
	return lc
}

func toTableModelBorders(borders []any) []tablemodel.VerticalBorder {
	return decodeMapSlice(borders, func(bm map[string]any) tablemodel.VerticalBorder {
		b := tablemodel.VerticalBorder{X: bm["x"], Width: bm["width"]}
		b.Height, b.Depth = bm["height"], bm["depth"]
		return b
	})
}

func intListFromExtra(extra map[string]any, key string) ([]int64, []any, bool) {
	list, isList := extra[key].([]any)
	if !isList {
		return nil, nil, false
	}
	out := make([]int64, 0, len(list))
	for _, item := range list {
		if num, okNum := canonjson.AsNumber(item); okNum {
			out = append(out, int64(num))
		}
	}
	return out, list, true
}

func toTableModelCell(c *Cell, track map[*tablemodel.Grid]*Grid) *tablemodel.Cell {
	tc := &tablemodel.Cell{
		ID:        textOf(c.ID),
		Alignment: textOf(c.Alignment), HasAlignment: c.Alignment != nil,
		Role: textOf(c.Role), HasRole: c.Role != nil,
	}
	if c.Row != nil {
		tc.Row, tc.RowValid = *c.Row, true
	}
	if c.Column != nil {
		tc.Column, tc.ColumnValid = *c.Column, true
	}
	if c.Rowspan != nil {
		tc.Rowspan, tc.RowspanValid = *c.Rowspan, true
	}
	if c.Colspan != nil {
		tc.Colspan, tc.ColspanValid = *c.Colspan, true
	}
	if c.Content != nil {
		tc.ContentValid = true
		tc.Content = make([]tablemodel.InlineSpan, len(c.Content))
		for i, sp := range c.Content {
			tc.Content[i] = toTableModelSpan(sp, track)
		}
	}
	if c.Extra != nil {
		tc.VerticalAlign, tc.HasVerticalAlign = c.Extra["vertical_align"].(string)
		tc.DecimalFraction, _ = c.Extra["decimal_fraction"].(string)
		tc.ContinuedFrom, _ = c.Extra["continued_from"].(string)
		applyCellSpacing(tc, c.Extra)
		if v, ok := c.Extra["wrap"].(bool); ok {
			tc.Wrap, tc.HasWrap = v, true
		}
		if v, ok := c.Extra["source_cell"]; ok {
			tc.SourceCell, tc.HasSourceCell = v, true
		}
		if borders, ok := c.Extra["borders"].([]any); ok {
			tc.Borders = toTableModelBorders(borders)
		}
	}
	return tc
}

// applyCellSpacing copies the optional spacing fields kept in the cell's extra map.
func applyCellSpacing(tc *tablemodel.Cell, extra map[string]any) {
	if v, ok := extra["width_sp"]; ok {
		tc.WidthSP, tc.HasWidthSP = v, true
	}
	if v, ok := extra["height_sp"]; ok {
		tc.HeightSP, tc.HasHeightSP = v, true
	}
	if v, ok := extra["depth_sp"]; ok {
		tc.DepthSP, tc.HasDepthSP = v, true
	}
	if v, ok := extra["padding_sp"]; ok {
		tc.PaddingSP, tc.HasPadding = v, true
	}
}

func toTableModelSpan(sp *Span, track map[*tablemodel.Grid]*Grid) tablemodel.InlineSpan {
	is := tablemodel.InlineSpan{
		Type: sp.Type, TypeValid: sp.Type != "",
		Text: textOf(sp.Text), TextValid: sp.Text != nil,
		Node: textOf(sp.Node), Grouped: tablemodel.Grouped(sp.Type, textOf(sp.AltProvenance)),
	}
	if sp.Style != nil {
		is.Style, is.HasStyle = sp.Style.Map(), true
		is.Series = textOf(sp.Style.Series)
	}
	if sp.Grid != nil {
		is.Grid, is.HasGrid = toTableModelGrid(sp.Grid, track), true
	}
	if rawGrid, has := sp.Extra["grid"]; has {
		is.HasGrid, is.GridNonObject, is.GridNonObjVal = true, true, rawGrid
	}
	return is
}

func validateTableWithModel(grid *Grid, nodes map[string]*Node) {
	model := toTableModelGrid(grid, nil)
	var err error
	if grid.Rich() {
		nodeTypes := make(map[string]string, len(nodes))
		for id, n := range nodes {
			if n != nil {
				nodeTypes[id] = n.Type
			}
		}
		_, err = tablemodel.NewTable(model, nodeTypes)
	} else {
		err = tablemodel.ValidateGrid(model)
	}
	if failure, ok := errors.AsType[tablemodel.ModelError](err); ok {
		panic(PaperError{Message: failure.Message, Lookup: failure.Lookup})
	}
	if err != nil {
		panic(err)
	}
}

func validateExtLinksTyped(doc *Document) {
	var used []extlinks.LinkedSpan
	for _, block := range doc.BlockOrder {
		node := doc.Nodes[block]
		if node == nil {
			continue
		}
		for _, span := range deepSpans(node.Content) {
			if span.ExternalLink == nil && !hasExtraKey(span.Extra, extlinks.Field) {
				continue
			}
			linkID := textOf(span.ExternalLink)
			used = append(used, extlinks.LinkedSpan{
				LinkID:          linkID,
				SpanType:        span.Type,
				HasCitationLink: span.CitationLink != nil,
				Source:          textOf(span.Source),
				WidthSP:         intOr(span.WidthSP),
				HeightSP:        intOr(span.HeightSP),
			})
		}
	}
	graph := doc.ExternalLinks
	if raw := rawExternalLinks(doc); raw != nil {
		graph = extlinks.GraphFromRecord(raw)
	}
	if err := extlinks.ValidateGraph(doc.SchemaVersion, graph, used); err != nil {
		fail("%s", err.Error())
	}
}

// Keep a noncanonical index record in Extra so decoding never changes its bytes
// or raises an index refusal ahead of an earlier document check.
func readStoredIndex(f *fields) *bookindex.Graph {
	raw, ok := f.rest["index"].(map[string]any)
	if !ok {
		return nil
	}
	if raw == nil {
		delete(f.rest, "index")
		return nil
	}
	graph, err := readIndexGraph(raw)
	if err == nil && reflect.DeepEqual(raw, graph.Record()) {
		delete(f.rest, "index")
		return graph
	}
	return nil
}

func readIndexGraph(raw map[string]any) (_ *bookindex.Graph, err error) {
	defer returnFailure(&err)
	if !sameKeys(raw, []string{"anchors", "indexes", "schema_version"}) || raw["schema_version"] != bookindex.Version {
		fail("Index graph is malformed")
	}
	return decodeBookIndexGraph(raw), nil
}

func validateBookIndexTyped(doc *Document) {
	graph := doc.Index
	if raw, ok := doc.Extra["index"].(map[string]any); ok && raw != nil {
		decoded, err := readIndexGraph(raw)
		if err != nil {
			panic(err)
		}
		graph = decoded
	}
	if graph == nil {
		return
	}
	nodes := make(map[string]bookindex.DocNode, len(doc.Nodes))
	for id, node := range doc.Nodes {
		if node == nil {
			continue
		}
		spans := make([]bookindex.SpanInput, len(node.Content))
		for i, sp := range node.Content {
			spans[i] = bookindex.SpanInput{Type: sp.Type, Text: textOf(sp.Text)}
		}
		nodes[id] = bookindex.DocNode{Type: node.Type, Content: spans}
	}
	if err := bookindex.ValidateGraph(nodes, graph); err != nil {
		fail("%s", err.Error())
	}
}

func decodeBookIndexGraph(raw map[string]any) *bookindex.Graph {
	g := &bookindex.Graph{SchemaVersion: strField(raw, "schema_version")}
	decodeBookAnchors(raw, g)
	decodeBookIndexes(raw, g)
	return g
}

func decodeBookAnchors(raw map[string]any, g *bookindex.Graph) {
	anchors, ok := raw["anchors"].([]any)
	if !ok {
		return
	}
	for _, v := range anchors {
		am, isMap := v.(map[string]any)
		if !isMap || !sameKeys(am, []string{"block", "id", "key", "page", "span"}) {
			fail("Index anchor is malformed")
		}
		span, okSpan := am["span"].(int64)
		page, okPage := am["page"].(string)
		if !okSpan || !okPage {
			fail("Index anchor is malformed")
		}
		g.Anchors = append(g.Anchors, bookindex.AnchorRecord{
			ID: asString(am["id"]), Block: asString(am["block"]), Span: span, Page: page, Key: asString(am["key"]),
		})
	}
}

func decodeBookIndexes(raw map[string]any, g *bookindex.Graph) {
	indexes, ok := raw["indexes"].([]any)
	if !ok {
		return
	}
	for _, v := range indexes {
		im, isMap := v.(map[string]any)
		if !isMap || !sameKeys(im, []string{"entries", "source", "status"}) {
			fail("Index entry list is malformed")
		}
		idx := bookindex.IndexRecord{Source: asString(im["source"]), Status: asString(im["status"])}
		if entries, okEntries := im["entries"].([]any); okEntries {
			for _, ev := range entries {
				idx.Entries = append(idx.Entries, decodeBookIndexEntry(ev))
			}
		}
		g.Indexes = append(g.Indexes, idx)
	}
}

func decodeBookIndexEntry(ev any) bookindex.IndexEntry {
	em, ok := ev.(map[string]any)
	if !ok {
		fail("Index entry is malformed")
	}
	level, okLevel := em["level"].(int64)
	if !okLevel {
		fail("Index entry is malformed")
	}
	entry := bookindex.IndexEntry{Level: level, Term: asString(em["term"]), Block: strField(em, "block")}
	if locs, okLocs := em["locators"].([]any); okLocs {
		for _, lv := range locs {
			lm, okL := lv.(map[string]any)
			if !okL {
				fail("Index locator is malformed")
			}
			loc := bookindex.PlacedLocator{Kind: strField(lm, "kind"), Target: strField(lm, "target"), Text: strField(lm, "text")}
			if page, okP := lm["page"].(string); okP {
				loc.Page = page
			}
			if block, okB := lm["block"].(string); okB {
				loc.Placed = true
				loc.Block = block
				loc.Span, _ = lm["span"].(int64)
				loc.Start, _ = lm["start"].(int64)
			}
			if anchors, okA := lm["anchors"].([]any); okA {
				for _, a := range anchors {
					loc.Anchors = append(loc.Anchors, asString(a))
				}
			}
			entry.Locators = append(entry.Locators, loc)
		}
	}
	return entry
}

func validateFontModelTyped(doc *Document) {
	fontsRaw, ok := doc.Extra["fonts"]
	if !ok || fontsRaw == nil || fontsRaw == false {
		return
	}
	fontsMap, ok := fontsRaw.(map[string]any)
	if !ok {
		fail("Invalid fonts record")
	}
	rawItems, _ := fontsMap["items"].([]any)
	items := make([]fontmodel.FontItem, 0, len(rawItems))
	for _, v := range rawItems {
		fm, ok := v.(map[string]any)
		if !ok {
			continue
		}
		item := fontmodel.FontItem{FontName: strField(fm, "font_name"), CSSFamily: strField(fm, "css_family")}
		if file, linked := fm["file"].(map[string]any); linked {
			item.File = &fontmodel.LinkedFont{Name: strField(file, "name"), SHA256: strField(file, "sha256")}
		}
		items = append(items, item)
	}
	var usedNames []string
	for _, id := range sortedKeys(doc.Nodes) {
		node := doc.Nodes[id]
		if node == nil {
			continue
		}
		for _, span := range deepSpans(node.Content) {
			if span.Style != nil && span.Style.FontName != nil {
				usedNames = append(usedNames, *span.Style.FontName)
			}
		}
	}
	if err := fontmodel.ValidateItems(items, usedNames); err != nil {
		fail("%s", err.Error())
	}
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

func validateAssetsInventoryTyped(doc *Document, images []*Span) {
	images = append(images, decorationImageSpans(doc)...)
	assets := doc.AssetsRecord()
	status, _ := assets["status"].(string)
	items, isMap := assets["items"].(map[string]any)
	if len(images) == 0 && sameKeys(assets, []string{"status"}) && status == "unverified" {
		return
	}
	if !sameKeys(assets, []string{"items", "status"}) || status != "source_verified" || !isMap {
		fail("Paper images require verified source assets")
	}
	expected := map[string]bool{}
	for _, img := range images {
		expected[textOf(img.Asset)] = true
	}
	if len(expected) != len(items) {
		fail("Paper asset inventory differs from retained images")
	}
	validateAssetKeys(items, expected)
	validateAssetPlacements(images, items)
}

// validateAssetKeys checks that the inventory holds exactly the retained images and that each
// entry is keyed by its own digest.
func validateAssetKeys(items map[string]any, expected map[string]bool) {
	for _, digest := range sortedKeys(items) {
		if !expected[digest] {
			fail("Paper asset inventory differs from retained images")
		}
		desc, ok := items[digest].(map[string]any)
		if !ok || desc["sha256"] != digest {
			fail("Paper asset digest key mismatch")
		}
	}
}

// validateAssetPlacements checks that each retained image's placement is recorded: a placement-aware
// occurrence keeps its placement, and a placed one names a placement the inventory holds.
func validateAssetPlacements(images []*Span, items map[string]any) {
	for _, img := range images {
		desc, ok := items[textOf(img.Asset)].(map[string]any)
		if !ok {
			fail("Paper asset inventory differs from retained images")
		}
		placements, _ := desc["placements"].(map[string]any)
		placementList, _ := desc["placements"].([]any)
		placed := img.Placement != nil
		if (len(placements) > 0 || len(placementList) > 0) && !placed {
			fail("Placement-aware media occurrence lost its placement")
		}
		if placed && desc["schema_version"] == mediaVersion {
			p := decodePlacementTyped(img.Placement)
			mediamodel.ValidatePlacementTyped(p)
			if pid, _ := img.Placement["id"].(string); pid == "" || (placements != nil && placements[pid] == nil) {
				lookupFail(fmt.Sprintf("key not found: %q", pid))
			}
		}
	}
}
