package headings

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// A heading context's place is its first title entity, with its section's counter and run-in flag; a context with no
// title entity has none; a build without entities is untreed.
func TestHeadingPlaces(t *testing.T) {
	entities := []printtree.Entity{
		{ID: 1, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "section", "context": float64(4)}},
		{ID: 2, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": float64(4), "section": float64(1)}},
		{ID: 3, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "paragraph", "context": float64(6), "runin": true}},
		{ID: 5, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": float64(6), "section": float64(3)}},
		{ID: 7, Type: "heading_title", Class: printtree.ClassBox, Info: map[string]any{"context": float64(6), "section": float64(3)}},
		{ID: 8, Type: "section", Class: printtree.ClassScope, Info: map[string]any{"counter": "section", "context": float64(9)}},
	}
	h := New(entities)
	if !h.Treed() {
		t.Fatal("entities are a tree")
	}
	if got, ok := h.Heading(4); !ok || got != (areas.HeadingPlace{Context: 4, Section: 1, Title: 2, Counter: "section"}) {
		t.Errorf("displayed: %+v %v", got, ok)
	}
	if got, ok := h.Heading(6); !ok || got != (areas.HeadingPlace{Context: 6, Section: 3, Title: 5, Counter: "paragraph", RunIn: true}) {
		t.Errorf("run in: %+v %v", got, ok)
	}
	if _, ok := h.Heading(9); ok {
		t.Error("a section without a title entity is placed")
	}
	if New(nil).Treed() {
		t.Error("no entities is a tree")
	}
}
