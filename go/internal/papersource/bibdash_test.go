package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestParseAndMatchBibDashRule(t *testing.T) {
	trace := []byte(`<document><page number="101">
<stroke_path linewidth=".398" colorspace="DeviceGray" color="0" transform="1 0 0 -1 144.492 398.79">
<moveto x="0" y="0"/><lineto x="23.91" y="0"/>
</stroke_path>
<stroke_path linewidth=".398" colorspace="DeviceGray" color="0" transform="1 0 0 -1 100 500">
<moveto x="0" y="0"/><lineto x="300" y="0"/>
</stroke_path>
</page></document>`)
	rules := parseTraceHorizontalRules(trace)
	if len(rules[101]) != 2 {
		t.Fatalf("got %d rules, want 2", len(rules[101]))
	}
	entryID := int64(8)
	lead, rest := "[Bei87b] ,", " On the derived category"
	node := &paperdoc.Node{
		ID: "b8", Type: "paragraph",
		Content: []*paperdoc.Span{
			{Type: "text", Text: &lead, BibliographyEntry: &entryID},
			{Type: "text", Text: &rest, BibliographyEntry: &entryID},
		},
	}
	doc := &paperdoc.Document{
		Nodes: map[string]*paperdoc.Node{"b8": node},
		Citations: map[string]any{
			"status": "projected", "qualified": false,
			"entries": []any{map[string]any{"id": entryID, "key": "B", "number": "Bei87b", "blocks": []any{"b8"}}},
		},
	}
	cands := bibDashCandidates(doc)
	cand, ok := cands["b8"]
	if !ok {
		t.Fatal("expected b8 to be a bib-dash candidate")
	}
	line := &bibLine{
		page: 101, y: 398.989, fontSize: 7.97,
		glyphs: []bibGlyph{
			{left: 100.3, right: 130.322, y: 398.989, runes: 8},
			{left: 169.731, right: 172.082, y: 398.989, runes: 1},
		},
	}
	ruleSpan, matched := matchBibDashRule(cand, line, line.glyphs, rules[101])
	if !matched {
		t.Fatal("expected rule in [Bei87b] gap to match")
	}
	if ruleSpan.Type != "rule" || *ruleSpan.WidthSP < 1560000 || *ruleSpan.WidthSP > 1580000 || *ruleSpan.DepthSP != 0 {
		t.Fatalf("unexpected rule span: %+v", ruleSpan)
	}
	insertBibDashRule(node, cand, ruleSpan)
	if len(node.Content) != 5 || *node.Content[0].Text != "[Bei87b]" || *node.Content[1].Text != " " ||
		node.Content[2].Type != "rule" || node.Content[2].BibliographyEntry != nil || *node.Content[3].Text != "," {
		t.Fatalf("unexpected content after insert: %+v", node.Content)
	}
}

func TestBibDashRejectsUnderlineAndExistingRule(t *testing.T) {
	entryID := int64(4)
	lbl, sp, comma := "[Bei87d]", " ", ","
	w, h, d := int64(1572864), int64(26214), int64(0)
	existing := &paperdoc.Node{
		ID: "b4", Type: "paragraph",
		Content: []*paperdoc.Span{
			{Type: "text", Text: &lbl, BibliographyEntry: &entryID},
			{Type: "text", Text: &sp},
			{Type: "rule", WidthSP: &w, HeightSP: &h, DepthSP: &d},
			{Type: "text", Text: &comma, BibliographyEntry: &entryID},
		},
	}
	doc := &paperdoc.Document{
		Nodes: map[string]*paperdoc.Node{"b4": existing},
		Citations: map[string]any{
			"status": "projected", "qualified": false,
			"entries": []any{map[string]any{"id": entryID, "key": "D", "number": "Bei87d", "blocks": []any{"b4"}}},
		},
	}
	if cands := bibDashCandidates(doc); len(cands) != 0 {
		t.Fatalf("entry with existing rule should not be candidate, got %d", len(cands))
	}
	// An underline under glyphs on the same baseline must be rejected.
	cand := bibCandidate{labelled: true, labelRunes: 8}
	line := &bibLine{
		page: 1, y: 200, fontSize: 10,
		glyphs: []bibGlyph{
			{left: 50, right: 80, y: 200, runes: 8},
			{left: 120, right: 125, y: 200, runes: 1},
		},
	}
	pageGlyphs := append(append([]bibGlyph{}, line.glyphs...), bibGlyph{left: 90, right: 110, y: 200, runes: 4})
	underline := []pdfHorizRule{{left: 88, top: 201, right: 112, bottom: 201.4}}
	if _, matched := matchBibDashRule(cand, line, pageGlyphs, underline); matched {
		t.Fatal("underline beneath glyphs must not match as bib dash")
	}
}
