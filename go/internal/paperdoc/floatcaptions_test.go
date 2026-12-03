package paperdoc

import (
	"testing"
)

func captionBlock(text string) []*blockIn {
	return []*blockIn{{content: []*spanIn{{kind: "text", text: &text}}}}
}

// A table captioned above its subtables: "Table 3" is its own caption although the subcaptions, printing no head,
// come after it (papers4/1090); with no named caption the last one is (a subfigure's caption comes first).
func TestOwnCaption(t *testing.T) {
	caption := func(entity int64) CaptionIn { return CaptionIn{Entity: entity, Numbered: true} }
	f := &floats{byEntity: map[int64][]*blockIn{
		94: captionBlock("Table 3: Top 10 feature importance."),
		95: captionBlock("Long LOS"),
		96: captionBlock("Mortality"),
	}}
	captions := []CaptionIn{caption(94), caption(95), caption(96)}
	if own, ok := f.ownCaption(captions, f.namedCaptions(captions)); !ok || own.Entity != 94 {
		t.Fatalf("own caption %v, want entity 94", own)
	}
	if own, ok := f.ownCaption(captions[1:], f.namedCaptions(captions[1:])); !ok || own.Entity != 96 {
		t.Fatalf("own caption %v, want the last (96)", own)
	}
}

func TestNamedCaptions(t *testing.T) {
	caption := func(entity int64, numbered bool) CaptionIn {
		return CaptionIn{Entity: entity, Numbered: numbered}
	}
	f := &floats{byEntity: map[int64][]*blockIn{
		1: captionBlock("Figure 2: First caption."),
		2: captionBlock("(a) Left sub"),
		3: captionBlock("Fig. 3. Second caption."),
		4: captionBlock("TABLE IV Results"),
		5: captionBlock("Figure 9: not numbered"),
	}}
	cases := map[string]struct {
		captions []CaptionIn
		want     int
	}{
		"two captions of a float":        {[]CaptionIn{caption(1, true), caption(3, true)}, 2},
		"a subcaption is not one":        {[]CaptionIn{caption(2, true), caption(1, true)}, 1},
		"roman numbered table caption":   {[]CaptionIn{caption(4, true)}, 1},
		"an unnumbered caption":          {[]CaptionIn{caption(5, false)}, 0},
		"a caption with no block at all": {[]CaptionIn{caption(7, true)}, 0},
	}
	for name, test := range cases {
		if got := len(f.namedCaptions(test.captions)); got != test.want {
			t.Errorf("%s: %d named captions, want %d", name, got, test.want)
		}
	}
	// The caption-head switch: the head the collector saw print decides where it was observed (a sub-label printed
	// before text that reads like a head, a head the text does not open with); elsewhere the text does.
	f.b = &builder{semantics: map[string]*Semantics{
		"1": SemanticsFromMap(map[string]any{"kind": "caption", "printed_head": "(a)"}),
		"2": SemanticsFromMap(map[string]any{"kind": "caption", "printed_head": "Figure 4"}),
	}}
	if got := len(f.namedCaptions([]CaptionIn{caption(1, true), caption(2, true), caption(3, true)})); got != 2 {
		t.Errorf("printed heads: %d named captions, want 2 (the second and the third)", got)
	}
}
