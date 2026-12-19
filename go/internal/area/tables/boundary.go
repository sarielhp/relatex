package tables

import (
	stdmaps "maps"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

// missing raises Ruby's KeyError for a Hash#fetch of name.
func missing(name any) {
	panic(stagefail.Failure{Message: "key not found: " + tablemodel.Inspect(name), Lookup: true})
}

// rescue is Ruby's rescue Failure, KeyError, TypeError: fn's failure message, or "" when
// it completed. Any other panic (an IndexError) continues.
func rescue(fn func()) (message string, failed bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			failure, ok := recovered.(stagefail.Failure)
			if !ok {
				panic(recovered)
			}
			message, failed = failure.Message, true
		}
	}()
	fn()
	return "", false
}

func equalValues(left, right any) bool   { return canonjson.Equal(left, right) }
func numberOf(value any) (float64, bool) { return canonjson.AsNumber(value) }
func isPositive(value any) bool          { return canonjson.PositiveInt(value) }
func stripSpace(text string) string      { return strings.Trim(text, rubySpace) }
func lstripSpace(text string) string     { return strings.TrimLeft(text, rubySpace) }
func rstripSpace(text string) string     { return strings.TrimRight(text, rubySpace) }
func asInt(value any) int64              { return requireType[int64](value, "an integer") }
func asList(value any) []any             { return requireType[[]any](value, "an array") }
func asString(value any) string          { return requireType[string](value, "a string") }
func asMap(value any) map[string]any     { return requireType[map[string]any](value, "an object") }

func isAreaFillRule(rule *NativeRule) bool {
	fill, err := tablemodel.AreaFillRule(modelNativeRule(rule))
	if err != nil {
		panic(err)
	}
	return fill
}

// isCellFillRule reports whether a rule is a colortbl cell fill (an area leader of running height
// and depth), which the page paints as the cell's background, not as a rule of its own.
func isCellFillRule(rule *NativeRule) bool {
	fill, err := tablemodel.CellFillRule(modelNativeRule(rule))
	if err != nil {
		panic(err)
	}
	return fill
}

func jointCover(fragment *NativeFragment, left, from, to, center float64, owners [][2]float64) float64 {
	rules := make([]*tablemodel.NativeRule, len(fragment.Rules))
	for i, rule := range fragment.Rules {
		rules[i] = modelNativeRule(rule)
	}
	cover, err := tablemodel.JointCover(rules, left, from, to, center, owners)
	if err != nil {
		panic(err)
	}
	return cover
}

func modelNativeRule(rule *NativeRule) *tablemodel.NativeRule {
	return &tablemodel.NativeRule{
		RectSP:       rule.RectSP,
		Height:       rule.Height,
		Depth:        rule.Depth,
		InRow:        truthy(rule.InRow),
		Math:         truthy(rule.Math),
		NativeLeader: truthy(rule.NativeLeader),
	}
}

func validateRichModel(root string, grid *RichGrid) [][]string {
	model, _, err := tablemodel.ReadTable(root, encodeObject(grid), nil)
	if err != nil {
		panic(err)
	}
	return model.Occupancy
}

func sameSpanContent(a, b []*Span) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !canonjson.Equal(spanToMap(a[i]), spanToMap(b[i])) {
			return false
		}
	}
	return true
}

// Each print of a retained graphic gets a fresh g-number. The collector's
// graphic_use still identifies the inclusion. Keep the use, placement,
// source, link and every other field in the full record comparison.
var graphicPrintID = regexp.MustCompile(`^g[1-9][0-9]*$`)

func sameSpansWithoutOccurrences(a, b []*Span) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		left, right := spanToMap(a[i]), spanToMap(b[i])
		if a[i].Type == "image" && b[i].Type == "image" && isPositive(left["graphic_use"]) {
			first, _ := left["id"].(string)
			second, _ := right["id"].(string)
			if graphicPrintID.MatchString(first) && graphicPrintID.MatchString(second) {
				delete(left, "id")
				delete(right, "id")
			}
		}
		if a[i].Type == "math" {
			delete(left, "occurrence")
		}
		if b[i].Type == "math" {
			delete(right, "occurrence")
		}
		if !canonjson.Equal(left, right) {
			return false
		}
	}
	return true
}

func sameSpanExceptText(left, right *Span) bool {
	if left.Type != "text" || right.Type != "text" {
		return false
	}
	lm, rm := spanToMap(left), spanToMap(right)
	delete(lm, "text")
	delete(rm, "text")
	return canonjson.Equal(lm, rm) && tablemodel.Inspect(lm["line_break"]) == tablemodel.Inspect(rm["line_break"])
}

func isClassicTextSpan(s *Span) bool {
	if s.Type != "text" {
		return false
	}
	for name := range spanToMap(s) {
		if name != "type" && name != "text" && name != "style" {
			return false
		}
	}
	return true
}

func setIf(m map[string]any, key string, value any, ok bool) {
	if ok {
		m[key] = value
	}
}

// DecodeClassicStream reads the collector records used by the classic table projection.
func DecodeClassicStream(root string, records []map[string]any) (_ *ClassicInput, err error) {
	defer stagefail.Recover(&err)
	return decodeClassicStream(root, records), nil
}

func decodeClassicStream(root string, records []map[string]any) *ClassicInput {
	in := &ClassicInput{
		Root:            root,
		Tables01Enabled: len(records) > 0 && stream.Enabled(records[0], "tables-0.1"),
		Styles:          newClassicStylesAdapter(records),
	}
	for _, row := range records {
		switch {
		case row["kind"] == "table" && row["type"] == "snapshot":
			in.Snapshots = append(in.Snapshots, decodeClassicSnapshot(root, row, in.Tables01Enabled))
		case row["kind"] == "table" && row["type"] == "presence":
			src, _ := row["source"].(string)
			in.Presences = append(in.Presences, ClassicPresenceEvent{
				Source: src, Page: row["page"], Table: row["table"], Glyphs: row["glyphs"],
				Rules: row["rules"], ValidKeys: sameKeys(row, presenceFields),
			})
		case row["kind"] == "flow_candidate":
			in.FlowOwners = append(in.FlowOwners, decodeFlowOwner(row))
		}
	}
	return in
}

type nonMapSentinel struct{ value any }

func decodeClassicSnapshot(root string, row map[string]any, enabled bool) ClassicSnapshotEvent {
	src, _ := row["source"].(string)
	ev := ClassicSnapshotEvent{Seq: row["seq"], Source: src, Page: row["page"], ValidKeys: sameKeys(row, snapshotFields)}
	if snap, ok := row["snapshot"].(map[string]any); ok {
		ev.SnapshotID, ev.SnapshotHasPre = snap["id"], truthy(snap["preamble"])
		if enabled && ev.SnapshotHasPre && ev.ValidKeys && src == classicSource && isPositive(ev.Page) {
			ev.snapshot, ev.snapshotError = readClassicEvidence(root, snap)
		}
	} else if row["snapshot"] != nil {
		ev.SnapshotID = nonMapSentinel{row["snapshot"]}
	}
	return ev
}

// DecodeRichStream reads the collector records used by the rich table projection.
func DecodeRichStream(records []map[string]any) (_ *RichInput, err error) {
	defer stagefail.Recover(&err)
	in := &RichInput{Tables02Enabled: len(records) > 0 && stream.Enabled(records[0], "tables-0.2")}
	decodeRichEvents(records, in)
	return in, nil
}

func decodeRichEvents(records []map[string]any, in *RichInput) {
	readSeen := map[string]bool{}
	for _, row := range records {
		decodeRichRecord(row, in, readSeen)
	}
}

func decodeRichRecord(row map[string]any, in *RichInput, readSeen map[string]bool) {
	kind, _ := row["kind"].(string)
	eventType, _ := row["type"].(string)
	if kind == "rich_table" && slices.Contains(richTypes, eventType) {
		in.Events = append(in.Events, decodeRichEvent(row, eventType))
	}
	switch {
	case kind == "flow_candidate":
		in.FlowOwners = append(in.FlowOwners, decodeFlowOwner(row))
	case kind == "flow_occurrence" && truthy(row["owner"]):
		if k := key(row["owner"]); !readSeen[k] {
			readSeen[k] = true
			in.ReadOwners = append(in.ReadOwners, row["owner"])
		}
	case kind == "context":
		if entity, ok := row["entity"].(int64); ok {
			parent, hasParent := row["parent"].(int64)
			role, _ := row["role"].(string)
			in.Contexts = append(in.Contexts, ContextNode{Entity: entity, Parent: parent, HasParent: hasParent, Role: role})
		}
	case kind == "slot_fact" && row["type"] == "rule_paint" && row["owner"] != nil && row["slot"] != nil:
		color, _ := row["color"].(string)
		in.RulePaints = append(in.RulePaints, RulePaint{Owner: row["owner"], Slot: row["slot"], Color: color})
	}
}

func decodeRichEvent(row map[string]any, eventType string) RichEvent {
	src, _ := row["source"].(string)
	ev := RichEvent{Type: eventType, Source: src, Table: row["table"], Page: row["page"], Role: row["role"], Parent: row["parent"]}
	cell, hasCell := row["cell"]
	ev.Cell, ev.HasCell = cloneValue(cell), hasCell
	if cells, ok := row["cells"].([]any); ok {
		ev.Cells = cloneList(cells)
	}
	ev.rowsValue = row["rows"]
	ev.Rows, ev.HasRows = ev.rowsValue.(string)
	switch eventType {
	case "cell":
		cellMap, isMap := row["cell"].(map[string]any)
		if !sameKeys(row, []string{"cell", "kind", "seq", "source", "type"}) || !isMap || !sameKeys(cellMap, cellFields) {
			ev.MalformedCell = true
			return ev
		}
		k, hasK := cellMap["kind"].(string)
		ev.CellDecl = &CellDecl{
			ID: cellMap["id"], Table: cellMap["table"], Row: cellMap["row"], Column: cellMap["column"],
			Kind: k, HasKind: hasK, Colspan: cellMap["colspan"], Rowspan: cellMap["rowspan"],
			VerticalAlign: cellMap["vertical_align"], PaddingSP: cloneValue(cellMap["padding_sp"]),
		}
	case "row":
		if snap, ok := row["snapshot"].(map[string]any); ok {
			ev.RowSnapshot = decodeObject[NativeRow](cloneRecord(snap))
		}
	case "rule":
		ev.Rule = decodeCollectorRule(row)
	case "glyphs":
		ev.decodeGlyphs(row["glyphs"])
	case "presence":
		if c, ok := row["counts"].(map[string]any); ok {
			ev.Counts = &PresenceCounts{Glyphs: c["glyphs"], Rules: c["rules"], RowGlyphs: c["row_glyphs"], RowRules: c["row_rules"]}
		}
	case "preamble":
		ev.PreambleMeta = decodePreambleMeta(row)
	}
	return ev
}

func decodePreambleMeta(row map[string]any) *TablePreambleMeta {
	meta := &TablePreambleMeta{}
	meta.Preamble, _ = row["preamble"].(string)
	if raw, ok := row["vrules"].([]any); ok && len(raw) > 0 {
		vrules := make([]int64, 0, len(raw))
		for _, item := range raw {
			if n, isInt := item.(int64); isInt && n >= 0 {
				vrules = append(vrules, n)
			}
		}
		if len(vrules) == len(raw) {
			meta.VRules = vrules
		}
	}
	if v, ok := row["rule_width_sp"].(int64); ok {
		meta.RuleWidthSP = new(v)
	}
	if v, ok := row["double_rule_sep_sp"].(int64); ok {
		meta.DoubleRuleSepSP = new(v)
	}
	if bt, ok := row["booktabs_rules"].(map[string]any); ok {
		meta.BooktabsRules = tablemodel.DecodeBooktabsRules(bt)
	}
	return meta
}

func decodeFlowOwner(row map[string]any) FlowOwner {
	owner := FlowOwner{Seq: row["seq"], Owner: row["owner"]}
	rawItems, _ := row["items"].([]any)
	owner.Items = make([]FlowItem, len(rawItems))
	for i, val := range rawItems {
		m, ok := val.(map[string]any)
		if !ok {
			continue
		}
		item := FlowItem{OnlyTextFields: sameKeysExcept(m, "style", textFields)}
		item.Type, _ = m["type"].(string)
		text, hasText := m["text"]
		space, hasSpace := m["space"]
		item.setTextFields(text, hasText, space, hasSpace)
		item.Style, item.HasStyle = m["style"]
		item.Table, item.HasTable = m["table"]
		item.TableCell, item.HasTableCell = m["table_cell"]
		owner.Items[i] = item
	}
	return owner
}

func sameKeysExcept(m map[string]any, omit string, names []string) bool {
	count := 0
	for k := range m {
		if k == omit {
			continue
		}
		if !slices.Contains(names, k) {
			return false
		}
		count++
	}
	return count == len(names)
}

func decodeSpan(m map[string]any) *Span {
	s := &Span{Raw: m, Occurrence: m["occurrence"]}
	s.Type, _ = m["type"].(string)
	s.ID, _ = m["id"].(string)
	s.Text, s.HasText = m["text"].(string)
	if lb, ok := m["line_break"]; ok {
		s.LineBreak, s.HasLineBreak = lb.(bool)
	}
	s.TargetBlock, s.HasTargetBlock = m["target_block"]
	if style, ok := m["style"].(map[string]any); ok {
		s.HasStyle = true
		s.StyleSizeSP, _ = canonjson.AsNumber(style["size_sp"])
	} else if _, has := m["style"]; has {
		s.HasStyle = true
	}
	if s.Type == "table_grid" {
		if gm, ok := m["grid"].(map[string]any); ok {
			s.Raw = stdmaps.Clone(m)
			delete(s.Raw, "grid")
			if gm["schema_version"] == tablemodel.Version {
				s.Grid = decodeObject[RichGrid](gm)
			} else {
				s.ClassicGrid = decodeObject[ClassicGrid](gm)
			}
		}
	}
	return s
}

// SpanRecord encodes a table projection span or grid for the reading report.
func SpanRecord(s *Span) map[string]any { return cloneRecord(spanToMap(s)) }

func spanToMap(s *Span) map[string]any {
	m := map[string]any{"type": s.Type}
	if fields := s.publishedFields(); fields != nil {
		m = stdmaps.Clone(fields)
	} else {
		setIf(m, "id", s.ID, s.ID != "")
		setIf(m, "occurrence", s.Occurrence, s.Occurrence != nil)
	}
	if s.style != nil {
		m["style"] = stylemodel.StyleToMap(*s.style)
	}
	setIf(m, "text", s.Text, s.HasText)
	setIf(m, "line_break", s.LineBreak, s.HasLineBreak)
	setIf(m, "target_block", s.TargetBlock, s.HasTargetBlock)
	if s.Grid != nil {
		m["grid"] = encodeObject(s.Grid)
	} else if s.ClassicGrid != nil {
		m["grid"] = encodeObject(s.ClassicGrid)
	}
	return m
}

// DiagnosticRecord encodes a table projection diagnostic.
func DiagnosticRecord(d *Diagnostic) map[string]any {
	if d.Raw != nil {
		return d.Raw
	}
	m := map[string]any{"code": d.Code}
	setIf(m, "source", d.Source, d.Source != "")
	setIf(m, "reason", d.Reason, d.Reason != "")
	setIf(m, "table", d.Table, d.HasTable)
	setIf(m, "cell", d.Cell, d.Cell != nil)
	setIf(m, "row", d.Row, d.Row != nil)
	setIf(m, "column", d.Column, d.Column != nil)
	setIf(m, "rowspan", d.Rowspan, d.Rowspan != nil)
	setIf(m, "kept", d.Kept, d.Kept != nil)
	setIf(m, "printed_row", d.PrintedRow, d.PrintedRow != nil)
	setIf(m, "rule_after", d.RuleAfter, d.RuleAfter != nil)
	setIf(m, "columns", d.Columns, d.Columns != nil)
	return m
}

// ProjectRichChecked exposes stream rejections from the rich projection as errors.
func ProjectRichChecked(in *RichInput) (_ *RichOutput, err error) {
	defer stagefail.Recover(&err)
	return ProjectRichTyped(in), nil
}
