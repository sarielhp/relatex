package reading

// A text-mode LaTeX thin space (\thinspace, \,) is a user kern of .16667em. TeX
// reads the fraction in 16.16 fixed point and takes the em from the font's quad.
const thinSpaceFraction = 10923

// thinSpaceWidth is the width, in sp, of a thin space in a font whose quad is quad sp.
func thinSpaceWidth(quad int64) int64 {
	if quad <= 0 || quad >= 1<<30 {
		return 0
	}
	return (quad*thinSpaceFraction + (1 << 15)) >> 16
}

type textKerns struct {
	quads  map[int64]int64
	widths map[int64]map[int64]int64 // owner -> preceding slot -> kern width (sp)
}

func (k *textKerns) observe(row map[string]any) {
	switch {
	case row["kind"] == "font" && row["type"] == "source":
		font, ok := row["font"].(int64)
		params, _ := row["parameters"].(map[string]any)
		quad, measured := params["quad"].(int64)
		if ok && measured {
			if prev, seen := k.quads[font]; seen && prev != quad {
				quad = 0 // conflicting observations
			}
			k.quads[font] = quad
		}
	case row["kind"] == "slot_fact" && row["type"] == "kern":
		owner, hasOwner := row["owner"].(int64)
		slot, hasSlot := row["slot"].(int64)
		if !hasOwner || !hasSlot {
			return
		}
		width, _ := row["width"].(int64)
		if k.widths[owner] == nil {
			k.widths[owner] = map[int64]int64{}
		}
		if _, seen := k.widths[owner][slot]; seen {
			width = 0 // several kerns do not identify a single thin space
		}
		k.widths[owner][slot] = width
	}
}

// KernSlot identifies the text item immediately before a recorded user kern.
type KernSlot struct{ Owner, Slot int64 }

// ThinSpaceCandidate names the text item after a kern with the exact width
// of a thin space. Keep it only where the shipped glyphs show that gap.
type ThinSpaceCandidate struct {
	Width int64
	next  *FlowItem
}

// Keep marks the start of the following text item with the observed thin space.
func (c ThinSpaceCandidate) Keep() { c.next.Space, c.next.HasSpace = "\u2009", true }

func (k *textKerns) candidates(candidate *FlowCandidate, found map[KernSlot]ThinSpaceCandidate) {
	owner, ok := candidate.Owner.(int64)
	if !ok || candidate.Group == "math" || candidate.Role == "code" {
		return
	}
	for slot, width := range k.widths[owner] {
		if slot < 1 || slot >= int64(len(candidate.Items)) || width <= 0 {
			continue
		}
		left, right := candidate.Items[slot-1], candidate.Items[slot]
		if left.Type != "text" || right.Type != "text" || left.Text == "" || right.Text == "" || right.Space != "" {
			continue
		}
		font, styled := left.Style.(int64)
		if !styled {
			font = left.Font
		}
		if thinSpaceWidth(k.quads[font]) == width {
			found[KernSlot{owner, slot}] = ThinSpaceCandidate{Width: width, next: right}
		}
	}
}
