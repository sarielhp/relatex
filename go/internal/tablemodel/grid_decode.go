package tablemodel

import "github.com/sarielhp/relatex/internal/ojson"

type gridDecoder struct {
	root     string
	rawGrids map[*Grid]map[string]any
}

func newGridDecoder(root string) *gridDecoder {
	return &gridDecoder{
		root:     root,
		rawGrids: map[*Grid]map[string]any{},
	}
}

func (d *gridDecoder) validateSchema(g *Grid) error {
	raw, ok := d.rawGrids[g]
	if !ok {
		return nil
	}
	if g.SchemaVersion == Version {
		return checkSchema(d.root, raw, "rich-table.schema.json")
	}
	return checkSchema(d.root, raw, "table-grid.schema.json")
}

// DecodeGrid reads a document grid, retaining the distinction between absent and invalid fields.
func DecodeGrid(raw map[string]any) (*Grid, error) {
	grid, err := newGridDecoder("").readGrid(raw)
	return grid, recordError(err)
}

func (d *gridDecoder) readGrid(raw map[string]any) (*Grid, error) {
	if raw == nil {
		return nil, nil
	}
	g := &Grid{}
	d.rawGrids[g] = raw
	g.SchemaVersion, _ = raw["schema_version"].(string)
	g.SourceVersion, _ = raw["source_version"].(string)
	g.NativePreamble, _ = raw["native_preamble"].(string)
	decodeGridPreambleMeta(g, raw)
	if v, ok := raw["row_count"].(int64); ok {
		g.RowCount, g.HasRowCount = v, true
	}
	if v, ok := raw["column_count"].(int64); ok {
		g.ColumnCount, g.HasColumnCount = v, true
	}
	if v, ok := raw["width_sp"]; ok {
		g.WidthSP, g.HasWidthSP = v, true
	}
	decodeGridWidths(g, raw)
	if list, ok := raw["cells"].([]any); ok {
		cells, err := decodeObjects(list, d.readCell)
		if err != nil {
			return nil, err
		}
		g.Cells = cells
	}
	if err := decodeGridFragments(g, raw); err != nil {
		return nil, err
	}
	decodeGridIndexLists(g, raw)
	if err := decodeGridSections(g, raw); err != nil {
		return nil, err
	}
	if err := decodeClassicFields(g, raw); err != nil {
		return nil, err
	}
	return g, nil
}

// DecodeBooktabsRules parses a booktabs_rules object into a typed BooktabsRules struct.
// Returns nil when none of the three rule weight fields are present.
func DecodeBooktabsRules(raw map[string]any) *BooktabsRules {
	if raw == nil {
		return nil
	}
	rules := &BooktabsRules{}
	if v, isInt := raw["heavy_rule_width_sp"].(int64); isInt {
		rules.HeavyRuleWidthSP = new(v)
	}
	if v, isInt := raw["light_rule_width_sp"].(int64); isInt {
		rules.LightRuleWidthSP = new(v)
	}
	if v, isInt := raw["cmidrule_width_sp"].(int64); isInt {
		rules.CmidRuleWidthSP = new(v)
	}
	if rules.HeavyRuleWidthSP == nil && rules.LightRuleWidthSP == nil && rules.CmidRuleWidthSP == nil {
		return nil
	}
	return rules
}

// DecodePreambleMeta reads vrules, rule_width_sp, double_rule_sep_sp, and booktabs_rules
// from a map onto g.
func DecodePreambleMeta(g *Grid, raw map[string]any) {
	if nums, _, ok := decodeInt64List(raw, "vrules"); ok && len(nums) > 0 {
		g.VRules = nums
	}
	if v, ok := raw["rule_width_sp"].(int64); ok {
		g.RuleWidthSP = new(v)
	}
	if v, ok := raw["double_rule_sep_sp"].(int64); ok {
		g.DoubleRuleSepSP = new(v)
	}
	if bt, ok := raw["booktabs_rules"].(map[string]any); ok {
		g.BooktabsRules = DecodeBooktabsRules(bt)
	}
}

func decodeGridPreambleMeta(g *Grid, raw map[string]any) { DecodePreambleMeta(g, raw) }

func decodeGridWidths(g *Grid, raw map[string]any) {
	v, ok := raw["column_widths_sp"]
	if !ok {
		return
	}
	if list, isList := v.([]any); isList {
		g.ColumnWidthsSP, g.HasColumnWidthsSP = list, true
		return
	}
	if v != nil {
		g.InvalidColumnWidths, g.InvalidColumnWidthsVal = true, v
	}
}

func decodeGridFragments(g *Grid, raw map[string]any) error {
	list, ok := raw["native_fragments"].([]any)
	if !ok {
		return nil
	}
	g.NativeFragments = make([]*NativeFragment, 0, len(list))
	for _, item := range list {
		if item == nil || item == false {
			g.NativeFragments = append(g.NativeFragments, &NativeFragment{NilPlaceholder: true})
			continue
		}
		fields, err := decodeObject(item)
		if err != nil {
			return err
		}
		fragment, err := decodeNativeFragment(fields)
		if err != nil {
			return err
		}
		g.NativeFragments = append(g.NativeFragments, fragment)
	}
	return nil
}

func decodeGridIndexLists(g *Grid, raw map[string]any) {
	g.HeaderRows, g.RawHeaderRows, g.HasHeaderRows = decodeInt64List(raw, "header_rows")
	g.FooterRows, g.RawFooterRows, g.HasFooterRows = decodeInt64List(raw, "footer_rows")
	g.DeclaredHeaderRows, g.RawDeclaredHeaderRows, _ = decodeInt64List(raw, "declared_header_rows")
	g.AuthorHeaderRows, g.RawAuthorHeaderRows, g.HasAuthorHeaderRows = decodeInt64List(raw, AuthorHeaderRows)
	g.AuthorHeaderColumns, g.RawAuthorHeaderColumns, g.HasAuthorHeaderColumns = decodeInt64List(raw, AuthorHeaderColumns)
	g.BodyRows, g.RawBodyRows, g.HasBodyRows = decodeInt64List(raw, "body_rows")
}

func decodeInt64List(raw map[string]any, keyName string) ([]int64, []any, bool) {
	v, ok := raw[keyName]
	if !ok {
		return nil, nil, false
	}
	list, isList := v.([]any)
	if !isList {
		return nil, nil, false
	}
	out := make([]int64, 0, len(list))
	for _, item := range list {
		if num, okNum := asNumber(item); okNum {
			out = append(out, int64(num))
		}
	}
	return out, list, true
}

func decodeGridSections(g *Grid, raw map[string]any) error {
	v, ok := raw["sections"]
	if !ok {
		return nil
	}
	secMap, isMap := v.(map[string]any)
	if !isMap {
		return nil
	}
	g.HasSections = true
	g.Sections = make(map[string][]int64, len(secMap))
	g.RawSections = make(map[string][]any, len(secMap))
	for role, val := range secMap {
		list, err := decodeOptionalList(val)
		if err != nil {
			return err
		}
		g.RawSections[role] = list
		nums := make([]int64, 0, len(list))
		for _, item := range list {
			if num, okNum := asNumber(item); okNum {
				nums = append(nums, int64(num))
			}
		}
		g.Sections[role] = nums
	}
	return nil
}

func decodeClassicFields(g *Grid, raw map[string]any) error {
	if hb, ok := raw["horizontal_borders"].([]any); ok {
		g.HasHorizontalBorders = true
		borders, err := decodeObjects(hb, func(fields map[string]any) (HorizontalBorder, error) {
			return HorizontalBorder{AfterRow: fields["after_row"], Width: fields["width"], Height: fields["height"], Depth: fields["depth"]}, nil
		})
		if err != nil {
			return err
		}
		g.HorizontalBorders = borders
	}
	preamble, _ := raw["preamble"].(string)
	rows, hasRows := raw["rows"].([]any)
	if g.SchemaVersion == Version && !hasRows {
		return nil
	}
	classic := &ClassicGrid{Preamble: preamble, WidthSP: g.WidthSP, HorizontalBorders: g.HorizontalBorders}
	g.Classic = classic
	if !hasRows {
		return nil
	}
	classic.Rows = make([][]*ClassicCell, 0, len(rows))
	for _, item := range rows {
		row, err := decodeList(item)
		if err != nil {
			return err
		}
		cells, err := decodeObjects(row, decodeClassicCell)
		if err != nil {
			return err
		}
		classic.Rows = append(classic.Rows, cells)
	}
	return nil
}

func decodeClassicCell(fields map[string]any) (*ClassicCell, error) {
	borders, err := decodeVerticalBorders(fields["borders"])
	if err != nil {
		return nil, err
	}
	cell := &ClassicCell{
		WidthSP: fields["width_sp"], HeightSP: fields["height_sp"],
		DepthSP: fields["depth_sp"], FontSizeSP: fields["font_size_sp"], Borders: borders,
	}
	cell.Text, _ = fields["text"].(string)
	if runs, ok := fields["runs"].([]any); ok {
		cell.HasRuns = true
		cell.Runs, err = decodeObjects(runs, func(fields map[string]any) (ClassicRun, error) {
			text, _ := fields["text"].(string)
			style, hasStyle := fields["style"]
			return ClassicRun{Text: text, Style: style, HasStyle: hasStyle}, nil
		})
		if err != nil {
			return nil, err
		}
	}
	return cell, nil
}

func decodeVerticalBorders(value any) ([]VerticalBorder, error) {
	list, err := decodeOptionalList(value)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return decodeObjects(list, func(fields map[string]any) (VerticalBorder, error) {
		return VerticalBorder{X: fields["x"], Width: fields["width"], Height: fields["height"], Depth: fields["depth"]}, nil
	})
}

func (d *gridDecoder) readCell(fields map[string]any) (*Cell, error) {
	cell := &Cell{}
	cell.ID, _ = fields["id"].(string)
	decodeCellCoords(cell, fields)
	decodeCellMetrics(cell, fields)
	if list, ok := fields["content"].([]any); ok {
		content, err := decodeObjects(list, d.readInlineSpan)
		if err != nil {
			return nil, err
		}
		cell.ContentValid, cell.Content = true, content
	}
	borders, err := decodeVerticalBorders(fields["borders"])
	if err != nil {
		return nil, err
	}
	cell.Borders = borders
	return cell, nil
}

func decodeCellCoords(c *Cell, cm map[string]any) {
	if v, ok := cm["row"].(int64); ok {
		c.Row, c.RowValid = v, true
	} else if num, okNum := asNumber(cm["row"]); okNum {
		c.Row = int64(num)
	}
	if v, ok := cm["column"].(int64); ok {
		c.Column, c.ColumnValid = v, true
	} else if num, okNum := asNumber(cm["column"]); okNum {
		c.Column = int64(num)
	}
	if v, ok := cm["rowspan"].(int64); ok {
		c.Rowspan, c.RowspanValid = v, true
	}
	if v, ok := cm["colspan"].(int64); ok {
		c.Colspan, c.ColspanValid = v, true
	}
}

func decodeCellMetrics(c *Cell, cm map[string]any) {
	if v, ok := cm["alignment"]; ok {
		c.Alignment, c.HasAlignment = ojson.ToS(v), true
	}
	if v, ok := cm["vertical_align"]; ok {
		c.VerticalAlign, c.HasVerticalAlign = ojson.ToS(v), true
	}
	if v, ok := cm["role"]; ok && v != nil && v != false {
		c.Role, c.HasRole = ojson.ToS(v), true
	}
	if v, ok := cm["decimal_fraction"]; ok {
		c.DecimalFraction = ojson.ToS(v)
	}
	if v, ok := cm["fill"]; ok {
		s, isStr := v.(string)
		c.Fill, c.HasFill, c.FillValid = s, true, isStr
	}
	if v, ok := cm["width_sp"]; ok {
		c.WidthSP, c.HasWidthSP = v, true
	}
	if v, ok := cm["height_sp"]; ok {
		c.HeightSP, c.HasHeightSP = v, true
	}
	if v, ok := cm["depth_sp"]; ok {
		c.DepthSP, c.HasDepthSP = v, true
	}
	if v, ok := cm["padding_sp"]; ok {
		c.PaddingSP, c.HasPadding = v, true
	}
	if v, ok := cm["wrap"].(bool); ok {
		c.Wrap, c.HasWrap = v, true
	}
	if v, ok := cm["source_cell"]; ok {
		c.SourceCell, c.HasSourceCell = v, true
	}
}

func (d *gridDecoder) readInlineSpan(sm map[string]any) (InlineSpan, error) {
	sp := InlineSpan{}
	if v, ok := sm["type"].(string); ok {
		sp.Type, sp.TypeValid = v, true
	}
	if v, ok := sm["text"].(string); ok {
		sp.Text, sp.TextValid = v, true
	}
	sp.Node, _ = sm["node"].(string)
	if sp.Type == "image" {
		alt, _ := sm["alt"].(string)
		provenance, _ := sm["alt_provenance"].(string)
		sp.Grouped = Grouped(sp.Type, provenance)
		sp.ImageLabel = sm["decorative"] != true && namedImage(alt, provenance)
	}
	if style, ok := sm["style"]; ok {
		sp.Style, sp.HasStyle = style, true
		if styleMap, isMap := style.(map[string]any); isMap {
			sp.Series, _ = styleMap["series"].(string)
		}
	}
	for k := range sm {
		if k != "type" && k != "text" && k != "style" {
			sp.ExtraKeys = true
			break
		}
	}
	if sp.Type == "table_grid" {
		if err := d.readInlineGrid(&sp, sm); err != nil {
			return InlineSpan{}, err
		}
	}
	return sp, nil
}

// readInlineGrid reads the inline span's optional grid object.
func (d *gridDecoder) readInlineGrid(sp *InlineSpan, sm map[string]any) error {
	gridVal, ok := sm["grid"]
	if !ok || gridVal == nil {
		return nil
	}
	gm, isMap := gridVal.(map[string]any)
	if !isMap {
		sp.GridNonObject, sp.GridNonObjVal = true, gridVal
		return nil
	}
	sp.HasGrid = true
	grid, err := d.readGrid(gm)
	if err != nil {
		return err
	}
	sp.Grid = grid
	return nil
}

func decodeNativeFragment(fields map[string]any) (*NativeFragment, error) {
	rows, err := decodeOptionalList(fields["rows"])
	if err != nil {
		return nil, err
	}
	nativeRows, err := decodeObjects(rows, decodeNativeRow)
	if err != nil {
		return nil, err
	}
	rules, err := decodeOptionalList(fields["rules"])
	if err != nil {
		return nil, err
	}
	nativeRules, err := decodeObjects(rules, func(fields map[string]any) (*NativeRule, error) {
		return DecodeNativeRule(fields), nil
	})
	if err != nil {
		return nil, err
	}
	fragment := &NativeFragment{Page: fields["page"]}
	if len(nativeRows) != 0 {
		fragment.Rows = nativeRows
	}
	if len(nativeRules) != 0 {
		fragment.Rules = nativeRules
	}
	markTakenRows(fragment, fields["glyphs"])
	return fragment, nil
}

func decodeNativeRow(fields map[string]any) (*NativeRow, error) {
	row := &NativeRow{Width: fields["width"], Height: fields["height"], Depth: fields["depth"], Noalign: truthy(fields["noalign"])}
	row.Row, row.RowValid = fields["row"].(int64)
	row.OriginSP, row.OriginValid = fields["origin_sp"].([]any)
	cells, err := decodeOptionalList(fields["cells"])
	if err != nil {
		return nil, err
	}
	if len(cells) == 0 {
		return row, nil
	}
	row.Cells, err = decodeObjects(cells, decodeNativeCell)
	if err != nil {
		return nil, err
	}
	return row, nil
}

func decodeNativeCell(fields map[string]any) (NativeCellEntry, error) {
	borders, err := decodeVerticalBorders(fields["borders"])
	if err != nil {
		return NativeCellEntry{}, err
	}
	return NativeCellEntry{
		Cell: fields["cell"], Left: fields["left"], Width: fields["width"],
		Height: fields["height"], Depth: fields["depth"], FontSize: fields["font_size"], Borders: borders,
	}, nil
}

// DecodeNativeRule reads one printed line of a table as the collector records it.
func DecodeNativeRule(rm map[string]any) *NativeRule {
	nr := &NativeRule{
		Width:        rm["width"],
		Height:       rm["height"],
		Depth:        rm["depth"],
		Math:         truthy(rm["math"]),
		InRow:        truthy(rm["in_row"]),
		NativeLeader: truthy(rm["native_leader"]),
	}
	if list, ok := rm["rect_sp"].([]any); ok {
		nr.RectSP, nr.RectValid = list, true
	}
	nr.RuleStyle, _ = rm["rule_style"].(string)
	nr.Color, _ = rm["color"].(string)
	nr.Part, _ = rm["part"].(string)
	if v, ok := rm["dash_sp"]; ok {
		nr.DashSP, nr.HasDashSP = v, true
	}
	if v, ok := rm["gap_sp"]; ok {
		nr.GapSP, nr.HasGapSP = v, true
	}
	return nr
}

func decodeNodeTypes(nodes map[string]any) map[string]string {
	if nodes == nil {
		return nil
	}
	result := make(map[string]string, len(nodes))
	for id, value := range nodes {
		if nm, ok := value.(map[string]any); ok {
			t, _ := nm["type"].(string)
			result[id] = t
		}
	}
	return result
}

func decodeObjects[T any](list []any, decode func(map[string]any) (T, error)) ([]T, error) {
	result := make([]T, 0, len(list))
	for _, value := range list {
		fields, err := decodeObject(value)
		if err != nil {
			return nil, err
		}
		entry, err := decode(fields)
		if err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, nil
}

func decodeObject(value any) (map[string]any, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, modelError("expected an object, got %T", value)
	}
	return fields, nil
}

func decodeList(value any) ([]any, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, modelError("expected an array, got %T", value)
	}
	return list, nil
}

func decodeOptionalList(value any) ([]any, error) {
	if value == nil {
		return []any{}, nil
	}
	if fields, ok := value.(map[string]any); ok && len(fields) == 0 {
		return []any{}, nil
	}
	return decodeList(value)
}
