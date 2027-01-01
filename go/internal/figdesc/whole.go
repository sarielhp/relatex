package figdesc

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// CoversFigure is the value of an entry's key covers: its text describes the whole figure the picture stands in (decision 256).
const CoversFigure = "figure"

// Group is the provenance of a picture that is silent because the first picture of its figure has the description of them all.
const Group = "group"

// wholeFrom is the number of pictures from which a figure without descriptions is described as a whole.
const wholeFrom = 9

// wholeSuffix ends the identity of a whole figure, which is of all its pictures, their order and the words printed beside them.
const wholeSuffix = "#all"

// groupByFloat gives each figure the pictures of the figure float it stands in, itself among them, in reading order.
func groupByFloat(listed []*Figure, floatOf, labelsOf func(string) string) {
	groups := map[string][]*Figure{}
	for _, figure := range listed {
		if float := floatOf(figure.block); float != "" && !figure.InferredDecoration() {
			groups[float] = append(groups[float], figure)
		}
	}
	for float, group := range groups {
		labels := labelsOf(float)
		for _, figure := range group {
			figure.group, figure.labels = group, labels
		}
	}
}

// printedLabels are the words that a figure float prints beside its pictures, heads of rows and columns and labels, without its caption. A text
// for all the pictures rests on them: with "A" and "B" exchanged it tells the wrong thing of each picture.
func printedLabels(rawNodes map[string]any, float string) string {
	words := []string{}
	var read func(id string, depth int)
	var spans func(content any)
	spans = func(content any) {
		for _, item := range listOf(content) {
			span, _ := item.(map[string]any)
			switch text, _ := span["text"].(string); {
			case span["type"] == "image":
				words = append(words, "\x00") // where a picture stands among them
			case text != "":
				words = append(words, strings.Fields(text)...)
			}
			if grid, ok := span["grid"].(map[string]any); ok {
				for _, value := range listOf(grid["cells"]) {
					cell, _ := value.(map[string]any)
					spans(cell["content"])
				}
			}
		}
	}
	read = func(id string, depth int) {
		node, _ := rawNodes[id].(map[string]any)
		if node["type"] == "float_caption" || depth > 50 {
			return
		}
		spans(node["content"])
		for _, child := range listOf(node["children"]) {
			name, _ := child.(string)
			read(name, depth+1)
		}
	}
	read(float, 0)
	return strings.Join(words, " ")
}

// Whole tells whether the figure stands for all the pictures of its figure float.
func (f *Figure) Whole() bool { return f.whole }

// Members are the pictures of the figure float the figure stands in; nil for a picture outside of one.
func (f *Figure) Members() []*Figure { return f.group }

// wholeIdentity is the identity of all the pictures of the figure float and of the words beside them together.
func (f *Figure) wholeIdentity() string {
	identities := make([]string, len(f.group), len(f.group)+1)
	for index, member := range f.group {
		identities[index] = member.pictureIdentity()
	}
	identities = append(identities, f.labels)
	sum := sha256.Sum256([]byte(strings.Join(identities, "\n")))
	return hex.EncodeToString(sum[:]) + wholeSuffix
}

// describedWhole tells whether the document describes the pictures of the group by its first one.
func describedWhole(group []*Figure) bool {
	return len(group) > 1 && Normalize(group[0].meta.Alt) != "" &&
		!slices.ContainsFunc(group[1:], func(member *Figure) bool { return member.meta.AltProvenance != Group })
}

// wantsWhole tells whether the pictures of a group are to be described together: many, none of them described, and most without a label
// of their own. Forty descriptions of the cells of a comparison help nobody (papers3/0615).
func wantsWhole(group []*Figure) bool {
	if len(group) < wholeFrom || slices.ContainsFunc(group, (*Figure).Described) {
		return false
	}
	labelled := 0
	for _, member := range group {
		if member.Panel.Subcaption != "" {
			labelled++
		}
	}
	return 2*labelled < len(group)
}

// together tells whether the pictures of a group are, or are to be, described by one text.
func together(group []*Figure) bool { return describedWhole(group) || wantsWhole(group) }

// withWholes puts one figure in the place of the pictures of each group that is, or is to be, described together. It is named after the
// first of its pictures whose name no other figure of the list has.
func withWholes(listed []*Figure) []*Figure {
	done := map[*Figure]bool{}
	taken := map[string]bool{}
	for _, figure := range listed {
		if !together(figure.group) {
			taken[figure.Key] = true
		}
	}
	figures := make([]*Figure, 0, len(listed))
	for _, figure := range listed {
		if done[figure] {
			continue
		}
		group := figure.group
		if !together(group) {
			figures = append(figures, figure)
			continue
		}
		whole := *group[0]
		whole.whole, whole.IDs, whole.Places, whole.Panel = true, nil, nil, Panel{InFigure: true, Count: len(group)}
		if free := slices.IndexFunc(group, func(member *Figure) bool { return !taken[member.Key] }); free >= 0 {
			whole.Key = group[free].Key
		}
		taken[whole.Key] = true
		for _, member := range group {
			done[member] = true
			whole.IDs = append(whole.IDs, member.IDs...)
			whole.Places = append(whole.Places, member.Places...)
		}
		figures = append(figures, &whole)
	}
	return figures
}

// covering is the entry whose text describes the figure float of these pictures: any of them may have it. Of several the one written for the
// pictures as they are now counts, else the author's, else the first.
func (s *Sidecar) covering(group []*Figure) *Entry {
	var found *Entry
	rank := func(entry *Entry) int {
		switch {
		case entry.Matches(group[0].wholeIdentity()):
			return 2
		case entry.Provenance != Model:
			return 1
		}
		return 0
	}
	for _, member := range group {
		if entry := s.Entries[member.Key]; entry != nil && entry.Covers && (found == nil || rank(entry) > rank(found)) {
			found = entry
		}
	}
	return found
}

// NameWholes names each whole figure after the picture whose entry describes it, where there is one: a review then shows and changes that
// entry, and writes no second one for the same pictures.
func (s *Sidecar) NameWholes(figures []*Figure) []*Figure {
	count := map[string]int{}
	for _, figure := range figures {
		count[figure.Key]++
	}
	for _, figure := range figures {
		if !figure.whole {
			continue
		}
		if entry := s.covering(figure.group); entry != nil && entry.Key != figure.Key && count[entry.Key] == 0 {
			count[figure.Key]--
			count[entry.Key]++
			figure.Key = entry.Key
		}
	}
	return figures
}

// wholeTarget returns the picture group that a whole figure's entry is for: the first of its key, or the first whose pictures it was
// written for; nil where no figure of its key has a group.
func wholeTarget(entry *Entry, figs []*Figure) *Figure {
	var target *Figure
	for _, figure := range figs {
		if figure.Key != entry.Key || len(figure.group) == 0 {
			continue
		}
		if target == nil || entry.Matches(figure.wholeIdentity()) && !entry.Matches(target.wholeIdentity()) {
			target = figure
		}
	}
	return target
}

// applyWhole gives the text of an entry that covers a whole figure to the first picture of the figure and silences the others. It
// reports whether the entry was applied, and whether it was written for other pictures.
func (s *Sidecar) applyWhole(entry *Entry, figs []*Figure, alts map[string]AppliedFields) (applied, stale bool) {
	target := wholeTarget(entry, figs)
	if target == nil || s.covering(target.group) != entry {
		return false, false
	}
	stale = entry.SHA256 != "" && !entry.Matches(target.wholeIdentity())
	text := Normalize(entry.Alt)
	if text == "" || stale && entry.Provenance == Model || slices.ContainsFunc(target.group, (*Figure).FromSource) {
		return false, stale
	}
	for index, member := range target.group {
		fields := AppliedFields{Decorative: true, Provenance: Group}
		if index == 0 {
			fields = AppliedFields{Alt: text, Provenance: entry.Provenance, Long: Normalize(entry.Long)}
			if fields.Long != "" {
				fields.Details = Normalize(entry.Details)
			}
		}
		for _, id := range member.IDs {
			alts[id] = fields
		}
	}
	return true, stale
}
