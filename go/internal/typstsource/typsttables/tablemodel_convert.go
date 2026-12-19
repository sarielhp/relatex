package typsttables

import (
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// paperGridToModel converts a typed *paperdoc.Grid directly into a
// *tablemodel.Grid without calling grid.Map() or node.Map(). It returns
// (nil, false) when any field fails the shape constraints expected by
// tablemodel.DecodeGrid or rich-table.schema.json.
func paperGridToModel(grid *paperdoc.Grid) (*tablemodel.Grid, bool) {
	if grid == nil {
		return nil, false
	}
	g := &tablemodel.Grid{}
	if grid.SchemaVersion != nil {
		g.SchemaVersion = *grid.SchemaVersion
	}
	if grid.RowCount != nil {
		g.RowCount, g.HasRowCount = *grid.RowCount, true
	}
	if grid.ColumnCount != nil {
		g.ColumnCount, g.HasColumnCount = *grid.ColumnCount, true
	}
	convertGridExtras(g, grid)
	if !convertGridCells(g, grid) {
		return nil, false
	}
	if !convertGridFragments(g, grid.Extra) {
		return nil, false
	}
	if !convertGridIndexLists(g, grid) {
		return nil, false
	}
	if !convertGridSections(g, grid.Extra) {
		return nil, false
	}
	return g, true
}

func convertGridExtras(g *tablemodel.Grid, grid *paperdoc.Grid) {
	extra := grid.Extra
	if extra == nil {
		return
	}
	g.SourceVersion, _ = extra["source_version"].(string)
	g.NativePreamble, _ = extra["native_preamble"].(string)
	convertGridPreambleMeta(g, extra)
	if v, ok := extra["width_sp"]; ok {
		g.WidthSP, g.HasWidthSP = v, true
	}
	if v, ok := extra["column_widths_sp"]; ok {
		if list, isList := v.([]any); isList {
			g.ColumnWidthsSP, g.HasColumnWidthsSP = list, true
		} else if v != nil {
			g.InvalidColumnWidths, g.InvalidColumnWidthsVal = true, v
		}
	}
}

func convertGridPreambleMeta(g *tablemodel.Grid, extra map[string]any) {
	if nums, _, ok := strictIntList(extra, "vrules"); ok && len(nums) > 0 {
		g.VRules = nums
	}
	if v, ok := extra["rule_width_sp"].(int64); ok {
		g.RuleWidthSP = new(v)
	}
	if v, ok := extra["double_rule_sep_sp"].(int64); ok {
		g.DoubleRuleSepSP = new(v)
	}
	if bt, ok := extra["booktabs_rules"].(map[string]any); ok {
		g.BooktabsRules = tablemodel.DecodeBooktabsRules(bt)
	}
}

func convertGridCells(g *tablemodel.Grid, grid *paperdoc.Grid) bool {
	if grid.Cells == nil {
		if _, hasRaw := grid.Extra["cells"]; hasRaw {
			return false
		}
		return true
	}
	cells := make([]*tablemodel.Cell, len(grid.Cells))
	for i, cell := range grid.Cells {
		converted, ok := convertPaperCell(cell)
		if !ok {
			return false
		}
		cells[i] = converted
	}
	g.Cells = cells
	return true
}

func convertPaperCell(cell *paperdoc.Cell) (*tablemodel.Cell, bool) {
	if cell == nil {
		return nil, false
	}
	c := &tablemodel.Cell{}
	if cell.ID != nil {
		c.ID = *cell.ID
	} else if _, hasRaw := cell.Extra["id"]; hasRaw {
		return nil, false
	}
	if !convertCellCoords(c, cell) || !convertCellMetrics(c, cell) {
		return nil, false
	}
	if cell.Content != nil {
		content := make([]tablemodel.InlineSpan, len(cell.Content))
		for i, sp := range cell.Content {
			converted, ok := convertPaperSpan(sp)
			if !ok {
				return nil, false
			}
			content[i] = converted
		}
		c.Content, c.ContentValid = content, true
	}
	if cell.Extra != nil {
		borders, ok := convertVerticalBorders(cell.Extra["borders"])
		if !ok {
			return nil, false
		}
		c.Borders = borders
	}
	return c, true
}

func convertCellCoords(c *tablemodel.Cell, cell *paperdoc.Cell) bool {
	extra := cell.Extra
	if cell.Row != nil {
		c.Row, c.RowValid = *cell.Row, true
	} else if _, ok := extra["row"]; ok {
		return false
	}
	if cell.Column != nil {
		c.Column, c.ColumnValid = *cell.Column, true
	} else if _, ok := extra["column"]; ok {
		return false
	}
	if cell.Rowspan != nil {
		c.Rowspan, c.RowspanValid = *cell.Rowspan, true
	} else if _, ok := extra["rowspan"]; ok {
		return false
	}
	if cell.Colspan != nil {
		c.Colspan, c.ColspanValid = *cell.Colspan, true
	} else if _, ok := extra["colspan"]; ok {
		return false
	}
	return true
}

func convertCellMetrics(c *tablemodel.Cell, cell *paperdoc.Cell) bool {
	extra := cell.Extra
	if cell.Alignment != nil {
		c.Alignment, c.HasAlignment = *cell.Alignment, true
	} else if _, ok := extra["alignment"]; ok {
		return false
	}
	if cell.Role != nil {
		c.Role, c.HasRole = *cell.Role, true
	} else if v, ok := extra["role"]; ok && v != nil && v != false {
		c.Role, c.HasRole = ojson.ToS(v), true
	}
	if extra == nil {
		return true
	}
	if v, ok := extra["vertical_align"]; ok {
		s, isStr := v.(string)
		if !isStr {
			return false
		}
		c.VerticalAlign, c.HasVerticalAlign = s, true
	}
	if v, ok := extra["decimal_fraction"]; ok {
		c.DecimalFraction = ojson.ToS(v)
	}
	if v, ok := extra["fill"]; ok {
		s, isStr := v.(string)
		c.Fill, c.HasFill, c.FillValid = s, true, isStr
	}
	if v, ok := extra["width_sp"]; ok {
		c.WidthSP, c.HasWidthSP = v, true
	}
	if v, ok := extra["height_sp"]; ok {
		c.HeightSP, c.HasHeightSP = v, true
	}
	if v, ok := extra["depth_sp"]; ok {
		c.DepthSP, c.HasDepthSP = v, true
	}
	if v, ok := extra["padding_sp"]; ok {
		c.PaddingSP, c.HasPadding = v, true
	}
	if v, ok := extra["wrap"].(bool); ok {
		c.Wrap, c.HasWrap = v, true
	}
	if v, ok := extra["source_cell"]; ok {
		c.SourceCell, c.HasSourceCell = v, true
	}
	return true
}

func convertPaperSpan(sp *paperdoc.Span) (tablemodel.InlineSpan, bool) {
	if sp == nil {
		return tablemodel.InlineSpan{}, false
	}
	out := tablemodel.InlineSpan{}
	if sp.Type != "" {
		out.Type, out.TypeValid = sp.Type, true
	}
	if sp.Text != nil {
		out.Text, out.TextValid = *sp.Text, true
	}
	if sp.Node != nil {
		out.Node = *sp.Node
	}
	convertSpanStyle(sp, &out)
	if out.Type == "table_grid" {
		if sp.Grid != nil {
			nested, ok := paperGridToModel(sp.Grid)
			if !ok {
				return tablemodel.InlineSpan{}, false
			}
			out.HasGrid, out.Grid = true, nested
		} else if gridVal, ok := sp.Extra["grid"]; ok && gridVal != nil {
			out.GridNonObject, out.GridNonObjVal = true, gridVal
		}
	}
	return out, true
}

func convertSpanStyle(sp *paperdoc.Span, out *tablemodel.InlineSpan) {
	if sp.Style == nil {
		if _, hasRaw := sp.Extra["style"]; hasRaw {
			out.HasStyle, out.TypedStyleInvalid = true, true
		}
		return
	}
	out.HasStyle = true
	s := sp.Style
	if s.Series != nil {
		out.Series = *s.Series
	}
	complete := len(s.Extra) == 0 &&
		s.Source != nil && s.FontID != nil && s.FontName != nil &&
		s.SizeSP != nil && s.Encoding != nil && s.Family != nil &&
		s.Series != nil && s.Shape != nil && s.Generic != nil
	if !complete {
		out.TypedStyleInvalid = true
		return
	}
	out.HasTypedStyle = true
	dst := &out.TypedStyle
	dst.Source = *s.Source
	dst.FontID = *s.FontID
	dst.FontName = *s.FontName
	dst.SizeSP = *s.SizeSP
	dst.Encoding = *s.Encoding
	dst.Family = *s.Family
	dst.Series = *s.Series
	dst.Shape = *s.Shape
	dst.Generic = *s.Generic
}

func convertGridFragments(g *tablemodel.Grid, extra map[string]any) bool {
	if extra == nil {
		return true
	}
	raw, exists := extra["native_fragments"]
	if !exists {
		return true
	}
	list, ok := raw.([]any)
	if !ok {
		return false
	}
	fragments := make([]*tablemodel.NativeFragment, 0, len(list))
	for _, item := range list {
		fields, isMap := item.(map[string]any)
		if !isMap {
			return false
		}
		fragment, good := convertNativeFragment(fields)
		if !good {
			return false
		}
		fragments = append(fragments, fragment)
	}
	g.NativeFragments = fragments
	return true
}

func convertNativeFragment(fields map[string]any) (*tablemodel.NativeFragment, bool) {
	rawRows, ok := optionalListValue(fields["rows"])
	if !ok {
		return nil, false
	}
	rows := make([]*tablemodel.NativeRow, 0, len(rawRows))
	for _, item := range rawRows {
		rowMap, isMap := item.(map[string]any)
		if !isMap {
			return nil, false
		}
		row, good := convertNativeRow(rowMap)
		if !good {
			return nil, false
		}
		rows = append(rows, row)
	}
	rawRules, ok := optionalListValue(fields["rules"])
	if !ok {
		return nil, false
	}
	rules := make([]*tablemodel.NativeRule, 0, len(rawRules))
	for _, item := range rawRules {
		ruleMap, isMap := item.(map[string]any)
		if !isMap {
			return nil, false
		}
		rules = append(rules, convertNativeRule(ruleMap))
	}
	fragment := &tablemodel.NativeFragment{Page: fields["page"]}
	if len(rows) != 0 {
		fragment.Rows = rows
	}
	if len(rules) != 0 {
		fragment.Rules = rules
	}
	return fragment, true
}

func convertNativeRow(fields map[string]any) (*tablemodel.NativeRow, bool) {
	noalign := fields["noalign"] != nil && fields["noalign"] != false
	row := &tablemodel.NativeRow{
		Width:   fields["width"],
		Height:  fields["height"],
		Depth:   fields["depth"],
		Noalign: noalign,
	}
	row.Row, row.RowValid = fields["row"].(int64)
	row.OriginSP, row.OriginValid = fields["origin_sp"].([]any)
	rawCells, ok := optionalListValue(fields["cells"])
	if !ok {
		return nil, false
	}
	if len(rawCells) == 0 {
		return row, true
	}
	cells := make([]tablemodel.NativeCellEntry, 0, len(rawCells))
	for _, item := range rawCells {
		cellMap, isMap := item.(map[string]any)
		if !isMap {
			return nil, false
		}
		borders, good := convertVerticalBorders(cellMap["borders"])
		if !good {
			return nil, false
		}
		cells = append(cells, tablemodel.NativeCellEntry{
			Cell:     cellMap["cell"],
			Left:     cellMap["left"],
			Width:    cellMap["width"],
			Height:   cellMap["height"],
			Depth:    cellMap["depth"],
			FontSize: cellMap["font_size"],
			Borders:  borders,
		})
	}
	row.Cells = cells
	return row, true
}

func convertNativeRule(fields map[string]any) *tablemodel.NativeRule {
	rule := &tablemodel.NativeRule{
		Width:        fields["width"],
		Height:       fields["height"],
		Depth:        fields["depth"],
		Math:         fields["math"] != nil && fields["math"] != false,
		InRow:        fields["in_row"] != nil && fields["in_row"] != false,
		NativeLeader: fields["native_leader"] != nil && fields["native_leader"] != false,
	}
	if list, ok := fields["rect_sp"].([]any); ok {
		rule.RectSP, rule.RectValid = list, true
	}
	rule.RuleStyle, _ = fields["rule_style"].(string)
	rule.Color, _ = fields["color"].(string)
	if v, ok := fields["dash_sp"]; ok {
		rule.DashSP, rule.HasDashSP = v, true
	}
	if v, ok := fields["gap_sp"]; ok {
		rule.GapSP, rule.HasGapSP = v, true
	}
	return rule
}

func convertVerticalBorders(value any) ([]tablemodel.VerticalBorder, bool) {
	list, ok := optionalListValue(value)
	if !ok {
		return nil, false
	}
	if len(list) == 0 {
		return nil, true
	}
	borders := make([]tablemodel.VerticalBorder, 0, len(list))
	for _, item := range list {
		fields, isMap := item.(map[string]any)
		if !isMap {
			return nil, false
		}
		borders = append(borders, tablemodel.VerticalBorder{
			X:      fields["x"],
			Width:  fields["width"],
			Height: fields["height"],
			Depth:  fields["depth"],
		})
	}
	return borders, true
}

func convertGridIndexLists(g *tablemodel.Grid, grid *paperdoc.Grid) bool {
	if grid.HeaderRows != nil {
		g.HeaderRows, g.HasHeaderRows = grid.HeaderRows, true
	} else if _, hasRaw := grid.Extra["header_rows"]; hasRaw {
		return false
	}
	extra := grid.Extra
	if extra == nil {
		return true
	}
	var ok bool
	if g.FooterRows, g.HasFooterRows, ok = strictIntList(extra, "footer_rows"); !ok {
		return false
	}
	if g.DeclaredHeaderRows, _, ok = strictIntList(extra, "declared_header_rows"); !ok {
		return false
	}
	if g.AuthorHeaderRows, g.HasAuthorHeaderRows, ok = strictIntList(extra, tablemodel.AuthorHeaderRows); !ok {
		return false
	}
	if g.AuthorHeaderColumns, g.HasAuthorHeaderColumns, ok = strictIntList(extra, tablemodel.AuthorHeaderColumns); !ok {
		return false
	}
	g.BodyRows, g.RawBodyRows, g.HasBodyRows = looseIntList(extra, "body_rows")
	return true
}

func strictIntList(extra map[string]any, name string) ([]int64, bool, bool) {
	raw, exists := extra[name]
	if !exists {
		return nil, false, true
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, false, false
	}
	out := make([]int64, len(list))
	for i, item := range list {
		n, isInt := item.(int64)
		if !isInt || n < 0 {
			return nil, false, false
		}
		out[i] = n
	}
	return out, true, true
}

func looseIntList(extra map[string]any, name string) ([]int64, []any, bool) {
	raw, exists := extra[name]
	if !exists {
		return nil, nil, false
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, nil, false
	}
	out := make([]int64, 0, len(list))
	allInt := true
	for _, item := range list {
		if n, isInt := item.(int64); isInt {
			out = append(out, n)
			continue
		}
		allInt = false
	}
	if allInt {
		return out, nil, true
	}
	return out, list, true
}

func convertGridSections(g *tablemodel.Grid, extra map[string]any) bool {
	if extra == nil {
		return true
	}
	raw, exists := extra["sections"]
	if !exists {
		return true
	}
	secMap, isMap := raw.(map[string]any)
	if !isMap {
		return true
	}
	g.HasSections = true
	g.Sections = make(map[string][]int64, len(secMap))
	var rawSections map[string][]any
	for role, val := range secMap {
		list, ok := optionalListValue(val)
		if !ok {
			return false
		}
		nums := make([]int64, 0, len(list))
		allInt := true
		for _, item := range list {
			if n, isInt := item.(int64); isInt {
				nums = append(nums, n)
				continue
			}
			allInt = false
		}
		g.Sections[role] = nums
		if !allInt {
			if rawSections == nil {
				rawSections = make(map[string][]any, len(secMap))
			}
			rawSections[role] = list
		}
	}
	if rawSections != nil {
		for role, nums := range g.Sections {
			if _, exists := rawSections[role]; !exists {
				rawSections[role] = intsToAny(nums)
			}
		}
		g.RawSections = rawSections
	}
	return true
}

func intsToAny(values []int64) []any {
	out := make([]any, len(values))
	for i, n := range values {
		out[i] = n
	}
	return out
}

func optionalListValue(value any) ([]any, bool) {
	if value == nil {
		return []any{}, true
	}
	if m, ok := value.(map[string]any); ok && len(m) == 0 {
		return []any{}, true
	}
	list, ok := value.([]any)
	return list, ok
}
