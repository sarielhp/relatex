package papersource

import (
	"strings"

	"github.com/sarielhp/relatex/internal/reading"
)

// A fill (\hfill) of a paragraph is recorded as a space between two words before its line is set. It may be left no room at all:
// algorithm2e sets "Output\hfill:" as wide as its longest name, and the longest one has its colon close behind it (papers4/1031).

// closeFills takes the space before a stop away where the shipped glyphs touch, in every copy.
func (s *Source) closeFills(flows []*reading.FlowCandidate) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	behind := map[reading.KernSlot]*reading.FlowItem{}
	for _, flow := range flows {
		if owner, ok := flow.Owner.(int64); ok && flow.Group != "math" && flow.Role != "code" {
			for _, slot := range fillPlaces(flow.Items) {
				behind[reading.KernSlot{Owner: owner, Slot: int64(slot)}] = flow.Items[slot]
			}
		}
	}
	if len(behind) == 0 {
		return nil
	}
	touching := map[reading.KernSlot]bool{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		g := page.Glyphs
		for at, owner := range g.Owner[:min(len(g.Owner), len(g.Slot))] {
			key := reading.KernSlot{Owner: owner, Slot: g.Slot[at]}
			if behind[key] == nil || page.sameItem(at) {
				continue
			}
			gap, measured := page.gapAfter(at, false)
			before, seen := touching[key]
			touching[key] = measured && max(gap, -gap) <= closedFill && (!seen || before)
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	for key, touches := range touching {
		if touches {
			behind[key].Space = ""
		}
	}
	return nil
}

// closedFill is how far apart, in sp, two glyphs may stand that touch: TeX rounds a fill's width.
const closedFill = 1 << 10

// fillPlaces are the items a fill may stand before: a colon or another stop behind a word, wherever the text goes on after it.
func fillPlaces(items []*reading.FlowItem) (places []int) {
	for at, item := range items {
		if at > 0 && item.Space == " " && item.Type == "text" && items[at-1].Type == "text" && len(item.Text) == 1 && strings.Contains(":;,.)", item.Text) {
			places = append(places, at)
		}
	}
	return places
}
