package htmlkit

import (
	"testing"
)

// captionOf is a float caption holding one text run, with the document nodes it needs.
func captionOf(text string) (map[string]any, map[string]any) {
	nodes := map[string]any{"b": map[string]any{"id": "b", "type": "paragraph",
		"content": []any{map[string]any{"type": "text", "text": text}}}}
	return map[string]any{"id": "c", "type": "float_caption", "children": []any{"b"}}, nodes
}

func TestCaptionLabelIsTheTypesetLabel(t *testing.T) {
	for _, test := range []struct{ caption, want string }{
		{"Figure 3: A plot of the error.", "Figure 3"},
		{"Fig. 5: Accuracy of our neural net.", "Fig. 5"},
		{"Figure 2. Intersection of an oblique line.", "Figure 2"},
		{"Table 12: Super learner libraries.", "Table 12"},
		{"TABLE I: Detailed overview.", "TABLE I"},
		{"Algorithm 2: Greedy matching.", "Algorithm 2"},
		{"A caption with no label.", ""},
		{"Overview of the 3 methods.", ""},
		{"Plot of mild growth.", ""},
		{"Figure did not converge.", ""},
	} {
		caption, nodes := captionOf(test.caption)
		if got := CaptionLabel(caption, nodes); got != test.want {
			t.Errorf("CaptionLabel(%q) = %q, want %q", test.caption, got, test.want)
		}
	}
	if got := CaptionLabel(nil, map[string]any{}); got != "" {
		t.Errorf("CaptionLabel outside a float = %q, want empty", got)
	}
}

// The caption-head switch: a caption whose head the collector saw print is labelled by it (a word the text pattern
// does not know, a head the text does not open with); a sub-label or a head observed empty labels nothing.
func TestCaptionLabelIsThePrintedHead(t *testing.T) {
	for _, test := range []struct{ printed, text, want string }{
		{"Abbildung 3", "Abbildung 3: Ein Bild.", "Abbildung 3"},
		{"Figure  1", "Caption text after a rule.", "Figure 1"},
		{"Figure 3a", "Figure 3a: Left.", "Figure 3a"},
		{"(a)", "Figure 3: misread.", ""},
		{"", "Figure 3: misread.", ""},
	} {
		caption, nodes := captionOf(test.text)
		caption["semantics"] = map[string]any{"kind": "caption", "printed_head": test.printed}
		if got := CaptionLabel(caption, nodes); got != test.want {
			t.Errorf("printed %q: %q, want %q", test.printed, got, test.want)
		}
	}
}

// TestImageAlternative: a description wins; an undescribed image in a captioned float takes the
// caption's label; anywhere else it says so, as the biography photos outside a float do.
func TestImageAlternative(t *testing.T) {
	described := map[string]any{"type": "image", "alt": "A plot of the error."}
	if Undescribed(described) || ImageAlt(described, "Figure 3") != "A plot of the error." {
		t.Errorf("a described image lost its description")
	}
	decorative := map[string]any{"type": "image", "decorative": true}
	if Undescribed(decorative) {
		t.Errorf("a decorative image is not undescribed")
	}
	captioned := map[string]any{"type": "image"}
	if !Undescribed(captioned) || ImageAlt(captioned, "Figure 3") != "Figure 3" {
		t.Errorf("an undescribed image in a captioned float takes the caption's label")
	}
	invisible := map[string]any{"type": "image", "alt": "\u2066\u200b\u2069"}
	if !Undescribed(invisible) || ImageAlt(invisible, "Figure 3") != "Figure 3" || ImageAlt(invisible, "") != UndescribedImage {
		t.Error("invisible text displaced the missing-image warning")
	}
	outside := map[string]any{"type": "image"}
	if !Undescribed(outside) || ImageAlt(outside, "") != "Undescribed image" {
		t.Errorf("an undescribed image outside a float says so")
	}
}
