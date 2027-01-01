package paperdoc

// PageGeometryDelta records a mid-document change in text dimensions or column count.
type PageGeometryDelta struct {
	Page         *int64
	TextWidthSP  *int64
	TextHeightSP *int64
	TwoColumn    *bool
}

// BeamerFrame records a Beamer frame boundary emitted by the collector (frame type:"begin").
type BeamerFrame struct {
	Frame       int64
	Page        int64
	SectionPage bool
	Entity      *int64
}

// PageGeometry holds the compiled TeX page and class geometry scalars emitted by the collector.
type PageGeometry struct {
	PaperWidthSP     *int64
	PaperHeightSP    *int64
	TextWidthSP      *int64
	TextHeightSP     *int64
	ColumnWidthSP    *int64
	ColumnSepSP      *int64
	OddSideMarginSP  *int64
	EvenSideMarginSP *int64
	TopMarginSP      *int64
	HeadHeightSP     *int64
	HeadSepSP        *int64
	FootSkipSP       *int64
	HOffsetSP        *int64
	VOffsetSP        *int64
	ParIndentSP      *int64
	ParSkipSP        *int64
	BaselineSkipSP   *int64
	TopSkipSP        *int64
	ArrayRuleWidthSP *int64
	DoubleRuleSepSP  *int64
	TabColSepSP      *int64
	FBoxRuleSP       *int64
	FBoxSepSP        *int64
	HeadRuleWidthSP  *int64
	FootRuleWidthSP  *int64
	HeavyRuleWidthSP *int64
	LightRuleWidthSP *int64
	CmidRuleWidthSP  *int64
	NormalSizeSP     *int64
	// DisplayIndentSP and EqnarrayIndentSP are there when the class sets the displays of amsmath, or an eqnarray, at the left: how far in.
	DisplayIndentSP  *int64
	EqnarrayIndentSP *int64
	TwoColumn        *bool
	TwoSide          *bool
	TagsLeft         *bool
	Beamer           *bool
	Deltas           []PageGeometryDelta
	BeamerFrames     []BeamerFrame
}

type geomIntSlot struct {
	key string
	ptr **int64
}

type geomBoolSlot struct {
	key string
	ptr **bool
}

func (g *PageGeometry) intSlots() []geomIntSlot {
	return []geomIntSlot{
		{"paper_width_sp", &g.PaperWidthSP}, {"paper_height_sp", &g.PaperHeightSP},
		{"text_width_sp", &g.TextWidthSP}, {"text_height_sp", &g.TextHeightSP},
		{"column_width_sp", &g.ColumnWidthSP}, {"column_sep_sp", &g.ColumnSepSP},
		{"odd_side_margin_sp", &g.OddSideMarginSP}, {"even_side_margin_sp", &g.EvenSideMarginSP},
		{"top_margin_sp", &g.TopMarginSP}, {"head_height_sp", &g.HeadHeightSP},
		{"head_sep_sp", &g.HeadSepSP}, {"foot_skip_sp", &g.FootSkipSP},
		{"h_offset_sp", &g.HOffsetSP}, {"v_offset_sp", &g.VOffsetSP},
		{"par_indent_sp", &g.ParIndentSP}, {"par_skip_sp", &g.ParSkipSP},
		{"baseline_skip_sp", &g.BaselineSkipSP}, {"top_skip_sp", &g.TopSkipSP},
		{"array_rule_width_sp", &g.ArrayRuleWidthSP}, {"double_rule_sep_sp", &g.DoubleRuleSepSP},
		{"tab_col_sep_sp", &g.TabColSepSP}, {"fbox_rule_sp", &g.FBoxRuleSP},
		{"fbox_sep_sp", &g.FBoxSepSP}, {"head_rule_width_sp", &g.HeadRuleWidthSP},
		{"foot_rule_width_sp", &g.FootRuleWidthSP}, {"heavy_rule_width_sp", &g.HeavyRuleWidthSP},
		{"light_rule_width_sp", &g.LightRuleWidthSP}, {"cmidrule_width_sp", &g.CmidRuleWidthSP},
		{"normal_size_sp", &g.NormalSizeSP},
		{"display_indent_sp", &g.DisplayIndentSP}, {"eqnarray_indent_sp", &g.EqnarrayIndentSP},
	}
}

func (g *PageGeometry) boolSlots() []geomBoolSlot {
	return []geomBoolSlot{
		{"two_column", &g.TwoColumn}, {"two_side", &g.TwoSide},
		{"tags_left", &g.TagsLeft}, {"beamer", &g.Beamer},
	}
}

// PageGeometryFromMap reads page_geometry into PageGeometry.
func PageGeometryFromMap(m map[string]any) *PageGeometry {
	if m == nil {
		return nil
	}
	geom := &PageGeometry{}
	for _, slot := range geom.intSlots() {
		*slot.ptr = readGeomInt(m[slot.key])
	}
	for _, slot := range geom.boolSlots() {
		if flag, ok := m[slot.key].(bool); ok {
			*slot.ptr = new(flag)
		}
	}
	geom.Deltas = geometryDeltasFromAny(m["deltas"])
	geom.BeamerFrames = beamerFramesFromAny(m["beamer_frames"])
	return geom
}

func readGeomInt(v any) *int64 {
	switch n := v.(type) {
	case int64:
		return new(n)
	case int:
		return new(int64(n))
	default:
		return nil
	}
}

func readGeomBool(v any) *bool {
	if flag, ok := v.(bool); ok {
		return new(flag)
	}
	return nil
}

func geometryDeltaFromMap(m map[string]any) PageGeometryDelta {
	return PageGeometryDelta{
		Page:         readGeomInt(m["page"]),
		TextWidthSP:  readGeomInt(m["text_width_sp"]),
		TextHeightSP: readGeomInt(m["text_height_sp"]),
		TwoColumn:    readGeomBool(m["two_column"]),
	}
}

func geometryDeltasFromAny(raw any) []PageGeometryDelta {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil
	}
	out := make([]PageGeometryDelta, 0, len(list))
	for _, item := range list {
		if m, isMap := item.(map[string]any); isMap {
			out = append(out, geometryDeltaFromMap(m))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func beamerFrameFromMap(m map[string]any) (BeamerFrame, bool) {
	frame := readGeomInt(m["frame"])
	if frame == nil {
		return BeamerFrame{}, false
	}
	var page int64
	if p := readGeomInt(m["page"]); p != nil {
		page = *p
	}
	secPage, _ := m["section_page"].(bool)
	return BeamerFrame{
		Frame:       *frame,
		Page:        page,
		SectionPage: secPage,
		Entity:      readGeomInt(m["entity"]),
	}, true
}

func beamerFramesFromAny(raw any) []BeamerFrame {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil
	}
	out := make([]BeamerFrame, 0, len(list))
	for _, item := range list {
		m, isMap := item.(map[string]any)
		if !isMap {
			continue
		}
		if frame, valid := beamerFrameFromMap(m); valid {
			out = append(out, frame)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Map serializes PageGeometry back into its JSON object form.
func (g *PageGeometry) Map() map[string]any {
	if g == nil {
		return nil
	}
	m := map[string]any{}
	for _, slot := range g.intSlots() {
		set(m, slot.key, *slot.ptr)
	}
	for _, slot := range g.boolSlots() {
		set(m, slot.key, *slot.ptr)
	}
	if len(g.Deltas) > 0 {
		deltas := make([]any, len(g.Deltas))
		for i, d := range g.Deltas {
			entry := map[string]any{}
			set(entry, "page", d.Page)
			set(entry, "text_width_sp", d.TextWidthSP)
			set(entry, "text_height_sp", d.TextHeightSP)
			set(entry, "two_column", d.TwoColumn)
			deltas[i] = entry
		}
		m["deltas"] = deltas
	}
	if len(g.BeamerFrames) > 0 {
		frames := make([]any, len(g.BeamerFrames))
		for i, f := range g.BeamerFrames {
			entry := map[string]any{"frame": f.Frame, "page": f.Page}
			if f.SectionPage {
				entry["section_page"] = true
			}
			set(entry, "entity", f.Entity)
			frames[i] = entry
		}
		m["beamer_frames"] = frames
	}
	return m
}

func decodeBeamerFrames(typedRows []map[string]any) []BeamerFrame {
	type frameKey struct{ frame, page int64 }
	index := map[frameKey]int{}
	var frames []BeamerFrame
	for _, row := range typedRows {
		if row["kind"] != "frame" {
			continue
		}
		frameID := readGeomInt(row["frame"])
		if frameID == nil {
			continue
		}
		var page int64
		if p := readGeomInt(row["page"]); p != nil {
			page = *p
		}
		key := frameKey{frame: *frameID, page: page}
		switch row["type"] {
		case "begin":
			secPage, _ := row["section_page"].(bool)
			if pos, exists := index[key]; exists {
				frames[pos].SectionPage = frames[pos].SectionPage || secPage
				continue
			}
			index[key] = len(frames)
			frames = append(frames, BeamerFrame{Frame: *frameID, Page: page, SectionPage: secPage})
		case "page":
			if pos, exists := index[key]; exists {
				if entity := readGeomInt(row["entity"]); entity != nil {
					frames[pos].Entity = entity
				}
			}
		}
	}
	return frames
}

func decodePageGeometry(typedRows []map[string]any) *PageGeometry {
	var found *PageGeometry
	var deltas []PageGeometryDelta
	for _, row := range typedRows {
		if row["kind"] != "page" {
			continue
		}
		switch row["type"] {
		case "geometry":
			found = PageGeometryFromMap(row)
		case "geometry_delta":
			deltas = append(deltas, geometryDeltaFromMap(row))
		}
	}
	frames := decodeBeamerFrames(typedRows)
	if found == nil && (len(deltas) > 0 || len(frames) > 0) {
		found = &PageGeometry{}
	}
	if found != nil {
		if len(deltas) > 0 {
			found.Deltas = deltas
		}
		if len(frames) > 0 {
			found.BeamerFrames = frames
		}
	}
	return found
}
