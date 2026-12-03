package paperdoc

import (
	"testing"
)

// DrawnRule is 113m's drawn rule ornament: a rule span without text that paints; LeadingRules counts those a block
// opens with.
func TestLeadingRules(t *testing.T) {
	rule := map[string]any{"type": "rule", "width_sp": int64(473625), "height_sp": int64(473625), "depth_sp": int64(0)}
	text := map[string]any{"type": "text", "text": "Figure 1"}
	textRule := map[string]any{"type": "rule", "text": "", "width_sp": int64(1), "height_sp": int64(1), "depth_sp": int64(0)}
	unpainted := map[string]any{"type": "rule", "width_sp": int64(1), "height_sp": int64(0), "depth_sp": int64(0)}
	for name, test := range map[string]struct {
		spans []map[string]any
		want  int
	}{
		"one rule":       {[]map[string]any{rule, text}, 1},
		"two rules":      {[]map[string]any{rule, rule, text}, 2},
		"text first":     {[]map[string]any{text, rule}, 0},
		"rule with text": {[]map[string]any{textRule, text}, 0},
		"unpainted rule": {[]map[string]any{unpainted, text}, 0},
		"no dimensions":  {[]map[string]any{{"type": "rule"}, text}, 0},
		"an image":       {[]map[string]any{{"type": "image"}, text}, 0},
	} {
		if got := LeadingRules(test.spans); got != test.want {
			t.Errorf("%s: %d, want %d", name, got, test.want)
		}
	}
}

// PrintedHeadSpan places a printed head at the opening of a block's text, white space aside on both sides and the
// collector's fold applied to the text (a typographic apostrophe); a leading mark (a drawn rule) is skipped and a mark
// inside stands for the printed characters up to the text's next one (a footnote mark in a note), or for the rest.
func TestPrintedHeadSpan(t *testing.T) {
	const mark = "\x00"
	for _, test := range []struct {
		name, text, printed string
		start, end          int
		found               bool
	}{
		{"plain", "Theorem 2 (Informal version). For", "Theorem 2", 0, 9, true},
		{"spaces", "  Lemma  3.  Let", "Lemma 3.", 2, 11, true},
		{"ornament", "▶ Lemma 2.1. Let", "▶ Lemma 2.1.", 0, 14, true},
		{"apostrophe folded", "Theorem 1 (Mertens’ theorem). Let", "Theorem 1 (Mertens' theorem).", 0, 31, true},
		{"mark before a head without an ornament", mark + "Figure 1 Caption", "Figure 1", 0, 0, false},
		{"ornament as a formula", mark + " Lemma 2.1. Let", "▶ Lemma 2.1.", 0, 12, true},
		{"note mark", "Theorem 3 (Cantor" + mark + "). Let", "Theorem 3 (Cantor ∗ ).", 0, 20, true},
		{"anchor mark", "Lemma" + mark + " 4. Let", "Lemma 4.", 0, 9, true},
		{"mark ends it", "Theorem 5" + mark + " Let", "Theorem 5 ∗", 0, 10, true},
		{"another head", "Lemma 3. Let", "Lemma 4.", 0, 0, false},
		{"empty", "Lemma 3.", "", 0, 0, false},
		{"text too short", "Lemma", "Lemma 3.", 0, 0, false},
	} {
		start, end, found := PrintedHeadSpan(test.text, test.printed, rune(mark[0]))
		if found != test.found || (found && (start != test.start || end != test.end)) {
			t.Errorf("%s: span %d-%d %v, want %d-%d %v", test.name, start, end, found, test.start, test.end, test.found)
		}
	}
}

func TestHeadOrnamentEnd(t *testing.T) {
	for head, want := range map[string]int{"▶ Lemma 2.1.": len("▶ "), "Lemma 2.1.": 0, "(a)": 0, "[Smith] Theorem": 0, "": 0} {
		if got := HeadOrnamentEnd(head); got != want {
			t.Errorf("%q: %d, want %d", head, got, want)
		}
	}
}
