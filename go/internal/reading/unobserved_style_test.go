package reading

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"

	"github.com/sarielhp/relatex/internal/textstyle"
)

func TestUnobservedTeXFontStyleFollowsMatchingFlowOwners(t *testing.T) {
	base := map[string]any{"source": "nfss-font-id", "font_id": int64(21), "font_name": "LMRoman12-Regular", "size_sp": int64(786_432),
		"encoding": "TU", "family": "ptm", "series": "m", "shape": "n", "generic": "serif"}
	catalog := textstyle.Catalog{21: base}
	records := []map[string]any{
		{"kind": "context", "entity": int64(15), "role": "section"},
		{"kind": "font", "type": "unobserved", "font": int64(18), "font_name": "ptmb", "size_sp": int64(720_896), "first_char": int64(51)},
		{"kind": "flow_candidate", "owner": int64(334), "entity": int64(15), "role": "section", "items": []any{map[string]any{"type": "text", "text": "3"}}},
		{"kind": "flow_candidate", "owner": int64(335), "entity": int64(15), "role": "section", "items": []any{map[string]any{"type": "text", "text": "3.1 Annotation Protocol"}}},
		{"kind": "context", "entity": int64(16), "role": "paragraph"},
		{"kind": "flow_candidate", "owner": int64(336), "entity": int64(16), "role": "paragraph", "items": []any{map[string]any{"type": "text", "text": "3.1 The text"}}},
		{"kind": "context", "entity": int64(17), "role": "section"},
		{"kind": "flow_candidate", "owner": int64(337), "entity": int64(17), "role": "section",
			"items": []any{map[string]any{"type": "text", "text": "3.2. Statistics"}}},
		{"kind": "flow_candidate", "owner": int64(338), "entity": int64(18), "role": "paragraph",
			"items": []any{map[string]any{"type": "text", "text": "A paragraph with 3"}}},
	}
	styles := testOwnerStyles(t, records, catalog)
	want := map[string]any{"source": "unobserved-tex-font-id", "font_id": int64(18), "font_name": "ptmb", "size_sp": int64(720_896),
		"encoding": "unknown", "family": "ptm", "series": "b", "shape": "n", "generic": "serif"}
	if styles[int64(334)] == nil || !canonjson.Equal(styles[int64(334)].record(), want) || styles[int64(335)] == nil || !canonjson.Equal(styles[int64(335)].record(), want) {
		t.Fatalf("heading owner styles = %v", styles)
	}
	if _, found := styles[int64(336)]; found {
		t.Fatalf("style leaked to following paragraph: %v", styles[int64(336)])
	}
	if styles[int64(337)] == nil || !canonjson.Equal(styles[int64(337)].record(), want) {
		t.Fatalf("later unstyled section lost its direct TeX font: %v", styles[int64(337)])
	}
	if _, found := styles[int64(338)]; found {
		t.Fatalf("section style leaked into prose: %v", styles[int64(338)])
	}

	e := &Evidence{textStyles: testCatalog(textstyle.Catalog{}), ownerStyles: styles}
	block := &Block{}
	requireReadingSuccess(t, e.appendText(block, &FlowItem{Text: "Annotation Protocol", HasText: true, Space: "", HasSpace: true}, spanPaint{}, styles[int64(335)]))
	span := block.Content[0]
	if span.Style == nil || !canonjson.Equal(span.Style.record(), want) {
		t.Fatalf("heading text style = %v", span.Style)
	}
}

func TestUnobservedTeXFontMatchesItsDecodedFirstCharacter(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(0), "role": "paragraph"},
		{"kind": "font", "type": "unobserved", "font": int64(20), "font_name": "cmti10", "size_sp": int64(786_432),
			"first_char": int64(16), "first_text": "ı"},
		{"kind": "flow_candidate", "owner": int64(12), "entity": int64(0), "role": "paragraph",
			"items": []any{map[string]any{"type": "text", "text": "a Departamento de F\u0131sica, "}}},
	}
	styles := testOwnerStyles(t, records, textstyle.Catalog{})
	if styles[int64(12)] == nil || styles[int64(12)].record()["shape"].(string) != "it" {
		t.Fatalf("affiliation owner styles = %v", styles)
	}
}

// The table is read from the paragraph holding it, whose items name no font; the cell's own
// owner printed the direct font, so the cell's unstyled items take its style (paper 139).
func TestUnobservedTeXFontStylesTheCellsItsOwnersPrint(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(0), "role": "paragraph"},
		{"kind": "font", "type": "unobserved", "font": int64(20), "font_name": "cmti10", "size_sp": int64(786_432),
			"first_char": int64(16), "first_text": "ı"},
		{"kind": "flow_candidate", "owner": int64(17), "entity": int64(0), "role": "paragraph",
			"items": []any{map[string]any{"type": "text", "text": "ı", "table": int64(1), "table_cell": int64(2)}}},
		{"kind": "flow_candidate", "owner": int64(31), "entity": int64(0), "role": "paragraph", "items": []any{
			map[string]any{"type": "text", "text": "A", "style": int64(51), "table": int64(1), "table_cell": int64(1)},
			map[string]any{"type": "text", "text": "a", "table": int64(1), "table_cell": int64(2)}}},
	}
	input := testInput(records)
	e := &Evidence{ownerStyles: testOwnerStyles(t, records, nil)}
	e.cellStyles = unobservedCellStyles(input.FlowCandidates, e.ownerStyles)
	owner := input.FlowCandidates[1]
	if style := e.fallbackStyle(owner, owner.Items[1]); style == nil || style.record()["shape"].(string) != "it" {
		t.Fatalf("cell item style = %v", style)
	}
	if style := e.fallbackStyle(owner, owner.Items[0]); style != nil {
		t.Fatalf("a cell outside the font got %v", style)
	}
}

// {\uno Abstract}. We ...: the first owner mixes the direct font with declared ones; its
// unstyled items carry the direct font (paper 139).
func TestUnobservedTeXFontStylesTheUnstyledItemsOfAMixedFirstOwner(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(0), "role": "paragraph"},
		{"kind": "font", "type": "unobserved", "font": int64(19), "font_name": "cmcsc10", "size_sp": int64(786_432),
			"first_char": int64(65), "first_text": "A"},
		{"kind": "flow_candidate", "owner": int64(30), "entity": int64(0), "role": "paragraph", "items": []any{
			map[string]any{"type": "text", "text": "A"}, map[string]any{"type": "text", "text": ".", "style": int64(17)}}},
	}
	input := testInput(records)
	e := &Evidence{ownerStyles: testOwnerStyles(t, records, nil)}
	owner := input.FlowCandidates[0]
	if style := e.fallbackStyle(owner, owner.Items[0]); style == nil || style.record()["shape"].(string) != "sc" {
		t.Fatalf("abstract heading style = %v", style)
	}
}

// A heading that mixes Times bold with its small-caps face (paper 0593) has no single owner
// style: each item names its own font, so the caps word keeps its shape and the rest does not.
func TestUnobservedDirectFontsKeepTheirRunsApart(t *testing.T) {
	records := []map[string]any{
		{"kind": "font", "type": "unobserved", "font": int64(51), "font_name": "ptmb",
			"size_sp": int64(786_432), "first_char": int64(51)},
		{"kind": "font", "type": "unobserved", "font": int64(54), "font_name": "ptmbc",
			"size_sp": int64(786_432), "first_char": int64(87)},
		{"kind": "flow_candidate", "owner": int64(80), "role": "section", "items": []any{
			map[string]any{"type": "text", "text": "3.5 The ", "space": "", "font": int64(51)},
			map[string]any{"type": "text", "text": "Waveguide", "space": "", "font": int64(54)},
			map[string]any{"type": "text", "text": " Plan Space", "space": "", "font": int64(51)}}},
	}
	e := &Evidence{}
	if err := e.inferStyles(records, newStyleCatalog(nil)); err != nil {
		t.Fatal(err)
	}
	if style := e.ownerStyles[int64(80)]; style != nil {
		t.Fatalf("mixed heading owner style = %v", style)
	}
	owner := testInput(records).FlowCandidates[0]
	shapes := []string{}
	for _, item := range owner.Items {
		shapes = append(shapes, e.fallbackStyle(owner, item).record()["shape"].(string))
	}
	if len(shapes) != 3 || shapes[0] != "n" || shapes[1] != "sc" || shapes[2] != "n" {
		t.Fatalf("run shapes = %v", shapes)
	}
	block := &Block{}
	for _, item := range owner.Items {
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, e.fallbackStyle(owner, item)))
	}
	if len(block.Content) != 3 || block.Content[1].Style.record()["shape"].(string) != "sc" {
		t.Fatalf("heading spans = %v", block.Content)
	}
}

// A formula item has no text: the owner search reads past it.
func TestUnobservedTeXFontSearchReadsPastFormulaItems(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(0), "role": "paragraph"},
		{"kind": "font", "type": "unobserved", "font": int64(19), "font_name": "cmcsc10", "size_sp": int64(786_432),
			"first_char": int64(65), "first_text": "A"},
		{"kind": "flow_candidate", "owner": int64(29), "entity": int64(0), "role": "paragraph", "items": []any{
			map[string]any{"type": "math", "formula": int64(5), "space": ""}}},
		{"kind": "flow_candidate", "owner": int64(30), "entity": int64(0), "role": "paragraph", "items": []any{
			map[string]any{"type": "text", "text": "A"}}},
	}
	if styles := testOwnerStyles(t, records, textstyle.Catalog{}); styles[int64(30)] == nil {
		t.Fatalf("styles = %v", styles)
	}
}
