package pdftag

import (
	"encoding/json"
	"testing"
)

// TestFiguresAreNamedAsOnThePage: an undescribed image has its float's label and its panel, an image outside floats says that
// it is undescribed; the file's name is the title only.
func TestFiguresAreNamedAsOnThePage(t *testing.T) {
	var doc document
	if err := json.Unmarshal([]byte(`{"root":"d","language":{"tag":"en-US"},"nodes":{
		"d":{"id":"d","type":"document","children":["one","two","p"]},
		"one":{"id":"one","type":"figure_float","children":["b1","c1"]},
		"b1":{"id":"b1","type":"paragraph","content":[{"type":"image","id":"i1","source":"figs/model-1.pdf"}]},
		"c1":{"id":"c1","type":"float_caption","semantics":{"printed_head":"Fig. 1: ","caption_parts":{"head":"Fig. 1"}}},
		"two":{"id":"two","type":"figure_float","children":["b2","c2"],"semantics":{"panels":[{"sub":1,"caption":"s","images":["i3"]}]}},
		"b2":{"id":"b2","type":"paragraph","content":[{"type":"image","id":"i2","source":"a.png"},{"type":"image","id":"i3","source":"b.png"},
			{"type":"image","id":"i4","source":"c.png","alt":"A circle"}]},
		"s":{"id":"s","type":"paragraph","content":[{"type":"text","text":"(b) Regret"}]},
		"c2":{"id":"c2","type":"float_caption","semantics":{"printed_head":"Figure 2."}},
		"p":{"id":"p","type":"paragraph","content":[{"type":"image","id":"i5","source":"logo.pdf"}]}}}`), &doc); err != nil {
		t.Fatal(err)
	}
	b := newBuilder(&doc)
	b.build("d")
	for id, want := range map[string][2]string{"i1": {"Fig. 1", "Image model-1"}, "i2": {"Figure 2, panel 1 of 3", "Image a"},
		"i3": {"Figure 2(b): Regret", "Image b"}, "i4": {"A circle", ""}, "i5": {"Undescribed image", "Image logo"}} {
		if figure := b.leaves[id]; figure == nil || figure.alt != want[0] || figure.title != want[1] {
			t.Errorf("%s: %+v, want %v", id, figure, want)
		}
	}
	if len(b.undescribe) != 4 {
		t.Errorf("undescribed %v", b.undescribe)
	}
}
