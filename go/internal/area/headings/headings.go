// Package headings is the headings area: the heading titles TeX set, read from the print tree (decision 200, plan
// step E2 "headings and labels") and plugged into the kernel's passes through the area registry (areas.Headings,
// wired in go/internal/pipeline/areas.go).
//
// The collector opens a heading_title box entity for each heading context it records (info.context, that context;
// info.section, the section scope the heading opens), when a displayed heading begins or when a run-in title is set
// with its paragraph; its glyphs are the title as it printed (number, title, math in it). A label records the heading
// whose reference state it carries (the label record's tree_heading, a heading context: tex/relatex.lua
// label_heading); the reading asks here whether the tree holds that heading's title.
package headings

import (
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// Entity types the headings area reads.
const (
	typeTitle   = "heading_title"
	typeSection = "section"
)

// Headings is the heading titles of one pass, by heading context.
type Headings struct {
	treed     bool
	byContext map[int64]areas.HeadingPlace
}

// New reads the heading titles of a pass's print-tree entities: the first title entity of each heading context (a
// run-in or beamer title set again re-enters the same entity, never a second one).
func New(entities []printtree.Entity) *Headings {
	h := &Headings{treed: len(entities) > 0, byContext: map[int64]areas.HeadingPlace{}}
	sections := map[int64]*printtree.Entity{}
	for i := range entities {
		if entities[i].Type == typeSection {
			sections[entities[i].ID] = &entities[i]
		}
	}
	for i := range entities {
		title := &entities[i]
		context := title.Context()
		if _, seen := h.byContext[context]; title.Type != typeTitle || context == 0 || seen {
			continue
		}
		place := areas.HeadingPlace{Context: context, Section: title.InfoInt("section"), Title: title.ID}
		if section := sections[place.Section]; section != nil {
			place.Counter, _ = section.Info["counter"].(string)
			place.RunIn = section.Info["runin"] == true
		}
		h.byContext[context] = place
	}
	return h
}

// Treed reports whether the build wrote a print tree (a build without the tree file has no entities).
func (h *Headings) Treed() bool { return h.treed }

// Heading is the title the tree holds for a heading context; false when it holds none.
func (h *Headings) Heading(context int64) (areas.HeadingPlace, bool) {
	place, ok := h.byContext[context]
	return place, ok
}
