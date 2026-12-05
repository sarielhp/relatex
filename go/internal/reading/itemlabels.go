package reading

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/evidence"
)

// unobservedItemBlocks: a \label in an item of a list the collector does not observe (an
// enumitem \newlist list, such as the book's compactenumA with label=(\Alph*)) has no item
// context, only hyperref's Item.N anchor. \item sets its marker before the label runs, and the
// item's text opens the next paragraph of the label's context: the label names that paragraph
// when it opens with the label's printed marker ("(i) For any ...", "3: if ..."). An item of an
// inline list (enumitem's enumerate*, paralist's inparaenum) sets its marker in a box inside the
// running paragraph: the label names that paragraph when the box set just before the label
// prints the marker and the paragraph prints that box's text as a word of its own.
func (e *Evidence) unobservedItemBlocks(label *LabelRecord) []*Block {
	marker := evidence.LiteralNumber(label.Number)
	custom := customItemLabel(label)
	if marker == nil || *marker == "" {
		return []*Block{}
	}
	if customCounterLabel(label) {
		if counted := e.countedLabelBlocks(label, *marker); len(counted) > 0 {
			return counted
		}
	}
	if !strings.HasPrefix(label.Anchor, "Item.") && !custom {
		return []*Block{}
	}
	owner, box := e.unobservedItemOwner(label)
	if owner == nil {
		return []*Block{}
	}
	inline := printsMarker(box, *marker)
	return one(e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Owner, owner) &&
			(opensWithMarker(leadingText(block), *marker) || custom && opensWithDelimitedMarker(leadingText(block), *marker) ||
				inline && holdsWord(printedText(block), box))
	}))
}

// unobservedItemOwner finds the first paragraph owner after label in label's entity along with
// the last non-math marker box text recorded before label.
func (e *Evidence) unobservedItemOwner(label *LabelRecord) (any, string) {
	box := ""
	for _, row := range e.input.FlowCandidates {
		if !equalValues(row.Entity, label.Entity) {
			continue
		}
		if less(row.Seq, label.Seq) {
			if row.Group != "math" {
				box = markerBoxText(row)
			}
			continue
		}
		if row.Group == "paragraph" {
			return row.Owner, box
		}
	}
	return nil, box
}

// countedLabelBlocks: a label on a user counter that a statement or a figure panel prints in
// parentheses names the paragraph around it that prints the number as a word of its own: the first
// paragraph of its context after the label, else the last one before it (the label runs inside its
// paragraph, whose candidate is recorded at its start or at its end).
func (e *Evidence) countedLabelBlocks(label *LabelRecord, marker string) []*Block {
	var before, after any
	for _, row := range e.input.FlowCandidates {
		if row.Group != "paragraph" || !equalValues(row.Entity, label.Entity) {
			continue
		}
		if less(row.Seq, label.Seq) {
			before = row.Owner
		} else if after == nil {
			after = row.Owner
		}
	}
	for _, owner := range []any{after, before} {
		if owner == nil {
			continue
		}
		if blocks := one(e.blocksWhere(func(block *Block) bool {
			return equalValues(block.Owner, owner) && holdsWord(printedText(block), "("+marker+")")
		})); len(blocks) > 0 {
			return blocks
		}
	}
	// Panels set side by side share one paragraph of their context ("(a) (b)"): the one block of the
	// context that prints the number.
	return one(e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Entity, label.Entity) && holdsWord(printedText(block), "("+marker+")")
	}))
}

// printedText: the text of the block's spans that print text (its words and references; a
// formula or picture prints none).
func printedText(block *Block) string {
	return textOf(block, func(span *Span) bool { return span.HasText })
}

// markerBoxText: the text a box candidate prints ("(ii)"), or "" for another candidate.
func markerBoxText(row *FlowCandidate) string {
	if row.Group != "hbox" {
		return ""
	}
	var builder strings.Builder
	for _, item := range row.Items {
		if item.Type != "text" {
			return ""
		}
		builder.WriteString(item.Space + item.Text)
	}
	return strings.TrimSpace(builder.String())
}

// printsMarker: the box prints the item's number as a list marker: bare, in parentheses, or
// followed by a period, parenthesis or colon ("ii", "(ii)", "2.", "b)", "3:").
func printsMarker(text, marker string) bool {
	return text != "" && slices.Contains([]string{marker, "(" + marker + ")", marker + ".", marker + ")", marker + ":"}, text)
}

// holdsWord: the text prints word as a word of its own, at its start or after a space, and
// before a space, a comma, semicolon, colon or period, or its end ("(ii)" in "and (ii) the",
// not in "x(ii)").
func holdsWord(text, word string) bool {
	for start := 0; start <= len(text); {
		index := strings.Index(text[start:], word)
		if index < 0 {
			return false
		}
		index += start
		end := index + len(word)
		previous, _ := utf8.DecodeLastRuneInString(text[:index])
		next, _ := utf8.DecodeRuneInString(text[end:])
		before := index == 0 || unicode.IsSpace(previous)
		after := end == len(text) || unicode.IsSpace(next) || strings.ContainsRune(",;:.", next)
		if before && after {
			return true
		}
		start = index + 1
	}
	return false
}

// opensWithMarker: the text begins with the marker as a word of its own.
func opensWithMarker(text, marker string) bool {
	rest, found := strings.CutPrefix(strings.TrimLeft(text, " \t\n\v\f\r"), marker)
	return found && (rest == "" || strings.ContainsAny(rest[:1], " \t\n\v\f\r"))
}

// customItemLabel: a class's own item counter (papers5/1242's \algitem: \refstepcounter{MYitem} and a
// bold "3)") records an anchor of that counter ending in the item's number (MYitem.1.3), not
// hyperref's Item.N. Without hyperref (siamltex's remunerate, 1212.1200) the anchor is empty.
func customItemLabel(label *LabelRecord) bool {
	counter, number, anchor := label.Counter, label.Number, label.Anchor
	return counter != "" && number != "" && !standardCounters[counter] &&
		(anchor == "" || strings.HasPrefix(anchor, counter+".") && strings.HasSuffix(anchor, "."+number))
}

// customCounterLabel: a label on a user counter (\refstepcounter{blackwellcondition}\label{..}(\theblackwellcondition)
// inside a statement, arXiv hunt 2609.14724) records an anchor of that counter, whatever number it prints:
// the label names the paragraph that prints the number in parentheses as a word of its own. beamer anchors every
// label at its own name (\hypertarget{name}), so there the anchor names no counter; the counter is still the one
// \refstepcounter set last (slides/0005: \refstepcounter{myexample}\label{Eg:9-1} in a user environment).
func customCounterLabel(label *LabelRecord) bool {
	counter, anchor := label.Counter, label.Anchor
	return counter != "" && !standardCounters[counter] && (strings.HasPrefix(anchor, counter+".") || anchor == toS(label.Name))
}

// standardCounters are LaTeX's own counters, whose labels name their own elements.
var standardCounters = map[string]bool{"part": true, "chapter": true, "section": true, "subsection": true,
	"subsubsection": true, "paragraph": true, "subparagraph": true, "equation": true, "figure": true, "table": true,
	"footnote": true, "mpfootnote": true, "enumi": true, "enumii": true, "enumiii": true, "enumiv": true, "page": true}

var listItemCounters = map[string]bool{"enumi": true, "enumii": true, "enumiii": true, "enumiv": true}

// listItemEntity clears a stale list-item TargetEntity from an earlier closed list when a label
// sits inside an unobserved/inline list (enumitem's enumerate*, paralist's inparaenum) whose
// entity is neither TargetEntity nor a descendant of it (books/0003 item:obvious_affine_a/b).
func (e *Evidence) listItemEntity(label *LabelRecord, entity any) any {
	if !listItemCounters[label.Counter] || entity == nil || !positive(entity) || label.Entity == nil || !positive(label.Entity) {
		return entity
	}
	if e.isEntityAncestor(entity, label.Entity) {
		return entity
	}
	return int64(0)
}

func (e *Evidence) isEntityAncestor(ancestor, entity any) bool {
	seen := map[any]bool{}
	for current := entity; current != nil && positive(current) && !seen[current]; current = e.parents[current] {
		if equalValues(current, ancestor) {
			return true
		}
		seen[current] = true
	}
	return false
}

// algorithmicLineNumber is the number algorithmic prints before a numbered line ("15: ").
var algorithmicLineNumber = regexp.MustCompile(`\A` + rubySpace + `*\d+:` + rubySpace + `+`)

// opensWithDelimitedMarker: the text begins with the number closed by ")" or "." as a word of
// its own ("3) Based on"), also after the line number of an algorithmic line ("15: 5) Update").
func opensWithDelimitedMarker(text, marker string) bool {
	if number := algorithmicLineNumber.FindString(text); number != "" && opensWithDelimitedMarker(text[len(number):], marker) {
		return true
	}
	for _, closing := range []string{")", "."} {
		if opensWithMarker(text, marker+closing) {
			return true
		}
	}
	return false
}

// algorithmicLineBlocks: a \label on a line of an algorithmic environment outside a float
// (\STATE x \label{l:thin}) records the line's number with no item context. The line is the
// paragraph of its context that opens with that number and a colon ("3: if ..."), the nearest to
// the label in the source order; none is returned when two lines are equally near, so the
// target is never a guess between lines.
func (e *Evidence) algorithmicLineBlocks(label *LabelRecord) []*Block {
	number := evidence.LiteralNumber(label.Number)
	anchor := label.Anchor
	counter := label.Counter
	if number == nil || *number == "" || counter != "" && counter != "ALC@unique" ||
		!strings.HasPrefix(anchor, "ALC@unique.") && !strings.HasPrefix(anchor, "algorithm.") {
		return []*Block{}
	}
	opening := regexp.MustCompile(`\A` + rubySpace + `*` + regexp.QuoteMeta(*number) + `:`)
	var owner any
	best := int64(-1)
	for _, row := range e.input.FlowCandidates {
		if row.Group != "paragraph" || !equalValues(row.Entity, label.Entity) || !opening.MatchString(leadingItemText(row)) {
			continue
		}
		distance := seqDistance(row.Seq, label.Seq)
		if best >= 0 && distance == best && !equalValues(owner, row.Owner) {
			owner = nil
		} else if best < 0 || distance < best {
			owner, best = row.Owner, distance
		}
	}
	if owner == nil {
		return []*Block{}
	}
	return one(e.blocksWhere(func(block *Block) bool { return equalValues(block.Owner, owner) }))
}

// leadingItemText is the text of a flow candidate's opening run of text items.
func leadingItemText(row *FlowCandidate) string {
	var builder strings.Builder
	for _, item := range row.Items {
		if item.Type != "text" {
			break
		}
		builder.WriteString(item.Space + item.Text)
	}
	return builder.String()
}

func seqDistance(left, right any) int64 {
	a, _ := left.(int64)
	b, _ := right.(int64)
	if a > b {
		return a - b
	}
	return b - a
}

// TeX can pack two pending item labels into a single paragraph. The first box
// belongs to the outer item (or a statement opening with a list), the second
// to the paragraph's own context. Consume the pair at the first paragraph.
func bindLeadingLabels(input *StreamInput) {
	parents := map[any]any{}
	for _, context := range input.Contexts {
		parents[context.Entity] = context.Parent
	}
	var first, second *FlowCandidate
	for _, flow := range input.FlowCandidates {
		if (flow.ItemLabel || flow.Role == "theorem") && flow.Group == "hbox" {
			first, second = second, flow
		}
		if flow.Group != "paragraph" {
			continue
		}
		if foreignLabelPrefix(flow, first, second, parents) {
			flow.leadingLabel = first
		} else if second != nil && second.ItemLabel && second.Role == "list_item" && flow.Role == "theorem" &&
			parents[flow.Entity] == second.Entity && len(flow.Items) == len(second.Items) && labelStarts(flow.Items, second.Items) {
			flow.leadingLabel = second
		}
		first, second = nil, nil
	}
}

func foreignLabelPrefix(flow, first, second *FlowCandidate, parents map[any]any) bool {
	if first == nil || second == nil || first.Entity == flow.Entity || second.Entity != flow.Entity ||
		!nestedLabelBoxes(first, second, parents) {
		return false
	}
	return labelStarts(flow.Items, first.Items) && labelStarts(flow.Items[len(first.Items):], second.Items)
}

// An untyped remark and the list it opens can share a structural parent
// (papers2/0414). A typed theorem and item have an explicit nesting relation.
func nestedLabelBoxes(outer, inner *FlowCandidate, parents map[any]any) bool {
	parent, ok := parents[inner.Entity]
	if !ok {
		return false
	}
	if inner.Role == "theorem" {
		return outer.Role == "list_item" && parent == outer.Entity
	}
	container, ok := parents[parent]
	return inner.Role == "list_item" && ok && outer.Role == "paragraph" && container == parents[outer.Entity]
}

// Each box must match the printed text and font, including spacing within the
// box. TeX can insert glue between boxes when it packs them.
func labelStarts(items, box []*FlowItem) bool {
	if len(box) == 0 || len(items) < len(box) {
		return false
	}
	for i, glyph := range box {
		item := items[i]
		if glyph.Type != "text" || item.Type != "text" || glyph.Text != item.Text ||
			!equalValues(glyph.Style, item.Style) || glyph.Font != item.Font || (i > 0 && glyph.Space != item.Space) {
			return false
		}
	}
	return true
}

func (e *Evidence) labelOwner(owner *FlowCandidate) *FlowCandidate {
	if box := owner.leadingLabel; box != nil && e.activeSlot <= int64(len(box.Items)) {
		return box
	}
	return owner
}

// dropLeadingLabelSpace drops inter-box glue TeX inserted between a packed
// outer label box and the start of the following split block.
func (e *Evidence) dropLeadingLabelSpace(block *Block, owner *FlowCandidate, item *FlowItem) *FlowItem {
	if owner.leadingLabel == nil || len(block.Content) > 0 || item.Space == "" ||
		e.activeSlot != int64(len(owner.leadingLabel.Items))+1 {
		return item
	}
	trimmed := item.Clone()
	trimmed.Space, trimmed.HasSpace = "", true
	return trimmed
}
