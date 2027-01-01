package reading

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// A gap of an em or more that the author set between two words, by \quad or \hspace, is recorded with its width (relatex-wide-space.lua,
// decision 226): the space before the word behind it is that wide on the page, so that "5. \quad for each" keeps its indent (papers6/0933).

type wideGap struct{ width, quad int64 }

// entryNumber is the number of a contents entry. LaTeX writes the one of a part with \hspace{1em} behind it, and with \numberline when it tags the
// document: the gap is the layout of the list, as behind the other numbers.
var entryNumber = regexp.MustCompile(`^(?:[0-9]+|[A-Z]|[IVXLCDM]+)(?:\.[0-9]+)*\.?$`)

const (
	wordSpace   = 1.0 / 3 // of an em, in most text fonts
	mostHalfEms = 20      // a wider gap would leave the narrow page of a phone
	leastWide   = 0.9     // of an em: as in relatex-wide-space.lua
)

// spaces are a word space and as many em and en spaces as come nearest to the gap.
func (g wideGap) spaces() string {
	halves := min(int(math.Round((float64(g.width)/float64(g.quad)-wordSpace)*2)), mostHalfEms)
	return " " + strings.Repeat("\u2003", halves/2) + strings.Repeat("\u2002", halves%2)
}

// before is the gap measured in the font of the next letter, where the blank in the gap has a font that no text is set in: ocgx2 opens its links
// with a blank of a hundredth of a point (books/0005), in which each word space is hundreds of ems wide. A word space is no wide gap.
func (k *textKerns) before(items []*FlowItem, slot KernSlot) (wideGap, bool) {
	const noText = 10 // times smaller than the text
	gap, wide := k.wide[slot]
	if !wide {
		return gap, false
	}
	letter := slices.IndexFunc(items, func(item *FlowItem) bool { return k.quads[fontOf(item)] > 0 })
	if letter < 0 {
		return gap, true
	}
	if own := k.quads[fontOf(items[letter])]; own > noText*gap.quad {
		gap.quad = own
	}
	return gap, float64(gap.width) >= leastWide*float64(gap.quad)
}

func (k *textKerns) observeWide(row recordView) {
	owner, hasOwner := row.optInt("owner")
	slot, hasSlot := row.optInt("slot")
	width, _ := row.optInt("width")
	quad, _ := row.optInt("quad")
	if hasOwner && hasSlot && width > 0 && quad > 0 {
		k.wide[KernSlot{owner, slot}] = wideGap{width, quad}
		if k.inContents {
			k.entries[owner] = true
		}
	}
}

// observeContents keeps whether the records are those of a contents list.
func (k *textKerns) observeContents(row recordView) {
	switch row.get("type") {
	case "begin", "entry":
		k.inContents = true
	case "end":
		k.inContents = false
	}
}

// widenAll gives the items of the flows their wide spaces.
func (k *textKerns) widenAll(flows []*FlowCandidate) {
	var label *FlowCandidate
	for _, flow := range flows {
		if flow.ItemLabel && (flow.Group == "hbox" || flow.Group == "math") {
			label = flow
		}
		k.widen(flow, label)
		if flow.Group == "paragraph" {
			label = nil
		}
	}
}

// widen leaves out the number of a heading, the label of an item and code, which have places of their own.
func (k *textKerns) widen(flow, label *FlowCandidate) {
	owner, ok := flow.Owner.(int64)
	if !ok || flow.Group == "math" || flow.ItemLabel || flow.Role == "code" || flow.Role == "section" {
		return
	}
	labelEnd := -1
	for at, item := range flow.Items {
		// The gaps around the label of a list that opens a statement ("Theorem 1. (1) Let") are the layout of the list.
		if label != nil && labelEnd < 0 && opensWith(flow.Items[at:], label.Items) {
			labelEnd = at + len(label.Items)
		}
		if gap, wide := k.before(flow.Items[at:], KernSlot{owner, int64(at + 1)}); wide && item.Space == " " && at > labelEnd && !(k.entries[owner] && entryNumber.MatchString(itemsText(flow.Items[:at]))) {
			item.Space = gap.spaces()
		}
	}
}

// opensWith is whether items begin with a label: its text, or the formula it is ($\scriptstyle\bullet$ of IEEEtran, papers4/0991).
func opensWith(items, label []*FlowItem) bool {
	if len(label) == 1 && len(items) > 0 && label[0].Type == "math" {
		return items[0].Type == "math" && label[0].Formula != nil && equalValues(items[0].Formula, label[0].Formula)
	}
	return labelStarts(items, label)
}

func itemsText(items []*FlowItem) string {
	var text strings.Builder
	for _, item := range items {
		text.WriteString(item.Space + item.Text)
	}
	return text.String()
}
