package figdesc

import (
	"fmt"
	"strings"
	"testing"
)

// wall is a list of the pictures of one float, named by keys, and one picture after it that stands alone.
func wall(keys ...string) []*Figure {
	var listed []*Figure
	add := func(key, block string) {
		listed = append(listed, &Figure{Key: key, File: "figs/" + key + ".png", SHA256: "sha-" + key, IDs: []string{fmt.Sprintf("i%d", len(listed))}, block: block, hasSpan: true})
	}
	for _, key := range keys {
		add(key, "cells")
	}
	add("a", "alone")
	groupByFloat(listed, func(block string) string { return map[string]string{"cells": "float"}[block] }, func(string) string { return "" })
	return listed
}

func nineKeys() []string { return strings.Fields("a b c d e f g h k") }

func TestManyUndescribedPicturesAreOneFigure(t *testing.T) {
	figures := withWholes(wall(nineKeys()...))
	if len(figures) != 2 || !figures[0].Whole() || figures[0].Key != "b" || len(figures[0].IDs) != 9 || !strings.HasSuffix(figures[0].Identity(), "#all") {
		t.Fatalf("%d figures, the first %+v", len(figures), figures[0])
	}
	if figures[1].Whole() || figures[1].Key != "a" {
		t.Errorf("the lone picture is %+v", figures[1])
	}
	if few := withWholes(wall(nineKeys()[:8]...)); len(few) != 9 {
		t.Errorf("eight pictures: %d figures", len(few))
	}
	labelled := wall(nineKeys()...)
	for _, member := range labelled[:5] {
		member.Panel.Subcaption = "(a) A picture."
	}
	if figures := withWholes(labelled); len(figures) != 10 {
		t.Errorf("pictures with labels of their own: %d figures", len(figures))
	}
	described := wall(nineKeys()...)
	described[4].meta.Alt = "A tree."
	if figures := withWholes(described); len(figures) != 10 {
		t.Errorf("a described picture among them: %d figures", len(figures))
	}
}

// The text for a whole figure is for its pictures with the labels they have: exchanged labels make another figure, another caption does not.
func TestLabelsBelongToAWholeFigure(t *testing.T) {
	labels := func(first, second, caption string) string {
		text := func(words string) map[string]any { return map[string]any{"type": "text", "text": words} }
		picture := map[string]any{"type": "image", "id": "i"}
		grid := map[string]any{"cells": []any{map[string]any{"content": []any{text(second), picture}}}}
		return printedLabels(map[string]any{
			"float":   map[string]any{"type": "figure_float", "children": []any{"row", "caption"}},
			"row":     map[string]any{"type": "paragraph", "content": []any{text(first), picture, map[string]any{"type": "table_grid", "grid": grid}}},
			"caption": map[string]any{"type": "float_caption", "content": []any{text(caption)}},
		}, "float")
	}
	if labels("A:", "B:", "Two.") != labels("A:", "B:", "Two samples.") || labels("A:", "B:", "Two.") == labels("B:", "A:", "Two.") {
		t.Errorf("labels %q, exchanged %q", labels("A:", "B:", "Two."), labels("B:", "A:", "Two."))
	}
	figure := &Figure{SHA256: "s", labels: "A: B:"}
	figure.group = []*Figure{figure}
	other := &Figure{SHA256: "s", labels: "B: A:"}
	other.group = []*Figure{other}
	if figure.wholeIdentity() == other.wholeIdentity() {
		t.Error("the identity of a whole figure has no labels")
	}
}

// A picture printed in other proportions than its file's is another view of it; a little is not seen.
func TestAStretchedPictureIsAnotherView(t *testing.T) {
	for want, matrix := range map[string][]any{
		"s": {2.0, 0.0, 0.0, 2.1, 0.0, 0.0}, "s#stretch6": {4.0, 0.0, 0.0, 1.0, 0.0, 0.0}, "s#stretch-3": {0.0, 1.0, -2.0, 0.0, 0.0, 0.0},
	} {
		figure := &Figure{SHA256: "s", meta: ImageSpanMeta{Placement: &PlacementMeta{Page: 1, Stretch: stretchSteps(matrix)}}}
		if got := figure.pictureIdentity(); got != want {
			t.Errorf("%v: %s, want %s", matrix, got, want)
		}
	}
}

func TestTheTextOfAWholeFigure(t *testing.T) {
	listed := wall("a", "b", "c", "d")
	entry := &Entry{Key: "c", Alt: "Four trees.", Provenance: Author, Covers: true}
	sidecar := &Sidecar{Entries: map[string]*Entry{"c": entry, "a": {Key: "a", Alt: "One tree.", Provenance: Author}}}
	summary, alts := ComputeApplications(listed, sidecar)
	if alts["i0"].Alt != "Four trees." || alts["i4"].Alt != "One tree." || summary.Author != 2 || len(summary.Unmatched) != 0 {
		t.Errorf("texts %+v, summary %+v", alts, summary)
	}
	for _, id := range []string{"i1", "i2", "i3"} {
		if !alts[id].Decorative || alts[id].Provenance != Group {
			t.Errorf("%s is not silent: %+v", id, alts[id])
		}
	}
	// The next conversion's document says so itself: the four pictures are one figure of the list.
	for index, member := range listed[:4] {
		fields := alts[member.IDs[0]]
		listed[index].meta.Alt, listed[index].meta.AltProvenance, listed[index].meta.Decorative = fields.Alt, fields.Provenance, fields.Decorative
	}
	if figures := withWholes(listed); len(figures) != 2 || !figures[0].Whole() {
		t.Errorf("%d figures after the conversion", len(figures))
	}
	entry.SHA256, entry.Provenance = "of-other-pictures#all", Model
	if summary, alts := ComputeApplications(listed, sidecar); len(summary.Stale) != 1 || alts["i1"].Decorative {
		t.Errorf("a draft of other pictures was used: %+v", summary)
	}
}

func TestCoversInTheFile(t *testing.T) {
	sidecar, err := Parse("[figs.b]\nalt = \"Four trees.\"\ncovers = \"figure\"\n")
	if err != nil || !sidecar.Entries["b"].Covers {
		t.Fatalf("covers was not read: %v", err)
	}
	if lines := strings.Join(renderEntry(*sidecar.Entries["b"]), "\n"); !strings.HasSuffix(lines, "\ncovers = \"figure\"") {
		t.Errorf("written as %s", lines)
	}
	for _, wrong := range []string{"covers = \"page\"", "covers = true", "decorative = true\ncovers = \"figure\""} {
		if _, err := Parse("[figs.b]\n" + wrong + "\n"); err == nil {
			t.Errorf("%s was accepted", wrong)
		}
	}
}
