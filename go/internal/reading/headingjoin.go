package reading

import "strings"

// promoteHeadingCopies gives a heading context the title TeX printed for it when the copy the
// context shipped was only measured and the visible copy is read under a paragraph context:
// beamer's wildcat theme measures a frame title in a heading box (a section flow with no
// slot_fact) and sets the visible title as the first paragraph of the frame's body (a paragraph
// flow with the same text, under a context whose parent is the heading), so the heading would
// otherwise be missing from the document. The matching visible flow becomes the heading's
// block: its role is the heading's (section) and its entity the heading context.
func (e *Evidence) promoteHeadingCopies() {
	shipped, present, measured := e.measuredHeadings()
	if len(measured) == 0 {
		return
	}
	parents := map[int64]int64{}
	for _, context := range e.input.Contexts {
		if entity := intOf(context.Entity); entity != 0 {
			parents[entity] = intOf(context.Parent)
		}
	}
	e.owners.Each(func(owner any, flow *FlowCandidate) {
		if flow.Role != "paragraph" || !shipped[owner] {
			return
		}
		text := headingCopyText(flow)
		if text == "" {
			return
		}
		entity := intOf(flow.Entity)
		for index, title := range measured {
			if present[title.entity] || title.text != text || !headingContextAncestor(entity, title.entity, parents) {
				continue
			}
			flow.Role, flow.Entity = "section", title.entity
			present[title.entity] = true
			measured = append(measured[:index], measured[index+1:]...)
			return
		}
	})
}

// measuredHeading is a heading context's title text that never shipped as a flow.
type measuredHeading struct {
	entity int64
	text   string
}

// measuredHeadings sorts a partition's heading flows into the owners that shipped, the heading
// entities that are present through a shipped flow, and the measured titles that never shipped.
func (e *Evidence) measuredHeadings() (map[any]bool, map[int64]bool, []measuredHeading) {
	shipped := map[any]bool{}
	for _, row := range e.input.FlowOccurrences {
		shipped[row.Owner] = true
	}
	present := map[int64]bool{}
	measured := []measuredHeading{}
	e.owners.Each(func(owner any, flow *FlowCandidate) {
		entity := intOf(flow.Entity)
		if flow.Role != "section" || entity == 0 {
			return
		}
		if shipped[owner] {
			present[entity] = true
			return
		}
		if text := headingCopyText(flow); text != "" {
			measured = append(measured, measuredHeading{entity: entity, text: text})
		}
	})
	return shipped, present, measured
}

// headingCopyText is a flow's printed text with its whitespace collapsed (a measured title box
// and its visible paragraph copy differ only in the space each starts with).
func headingCopyText(flow *FlowCandidate) string {
	var text strings.Builder
	for _, item := range flow.Items {
		text.WriteString(item.Space)
		text.WriteString(item.Text)
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

// headingContextAncestor reports whether entity is the heading context ancestor or lies under it.
func headingContextAncestor(entity, ancestor int64, parents map[int64]int64) bool {
	for depth := 0; entity != 0 && depth < 64; depth++ {
		if entity == ancestor {
			return true
		}
		entity = parents[entity]
	}
	return false
}

// A heading's title box may set its title in more than one paragraph: a beamer frame title broken
// with \\ under a theme that sets it line by line, the frame's subtitle under it, or IEEEtran's
// class mark "Appendix A" above an appendix title. Decision 126: the title box is one heading in
// every class, a heading of several lines. Each paragraph would open a block of its own, two
// headings of one entity; the paragraph continues the heading's block instead, after a line break:
// a span of one space marked line_break, which the HTML writes as the space and a <br>, and every
// text reader (accessible name, outline, contents, PDF tags, Markdown, Typst, chapter names)
// reads as the space between the lines.

// headingContinues: the owner is a paragraph of the heading entity whose block was the last one read
// in this partition. A block holding a table is no heading: no line break joins text onto it.
func headingContinues(last *Block, owner *FlowCandidate) bool {
	return last != nil && last.Type == "section" && owner.Role == "section" &&
		equalValues(last.Entity, owner.Entity) && len(last.Content) > 0 && !holdsTable(last)
}

// titleContinues: the owner is a paragraph TeX set in the title role, and so was the last block read. The kernel's \maketitle and amsart
// set each line of `\title{One\\Two}` as a paragraph of its own; decision 213: they are one title of several lines, as those of a heading.
func (e *Evidence) titleContinues(last *Block, previousID any, owner *FlowCandidate) bool {
	if last == nil || last.Type != "paragraph" || owner.Role != "paragraph" || truthy(e.activeTable) || len(last.Content) == 0 ||
		holdsTable(last) || !e.titleOwner(owner) {
		return false
	}
	previous, ok := e.owners.Get(previousID)
	return ok && previous.Role == "paragraph" && e.titleOwner(previous) && !RepeatsTitle(blockText(last), ownerText(owner))
}

func blockText(block *Block) string {
	var text strings.Builder
	for _, span := range block.Content {
		text.WriteString(span.Text)
	}
	return text.String()
}

func ownerText(owner *FlowCandidate) string {
	var text strings.Builder
	for index := range owner.Items {
		text.WriteString(owner.Items[index].Text)
	}
	return text.String()
}

// titleOwner reports whether TeX set the items of an owner in the title role.
func (e *Evidence) titleOwner(owner *FlowCandidate) bool {
	if e.input == nil || len(owner.Items) == 0 {
		return false
	}
	if e.titleItems == nil {
		e.titleItems = markedItems(e.input.RoleFacts("title"))
	}
	id, count := intOf(owner.Owner), 0
	if len(e.titleItems) == 0 || id == 0 {
		return false
	}
	for index := range owner.Items {
		if e.titleItems[[2]int64{id, int64(index) + 1}] {
			count++
		}
	}
	return wholeRole(count, len(owner.Items))
}

// holdsTable: a span of the block is a table grid.
func holdsTable(block *Block) bool {
	for _, span := range block.Content {
		if span.Type == "table_grid" {
			return true
		}
	}
	return false
}

// lineBreak is the span between two lines of a heading; no later text merges into it.
func lineBreak() *Span {
	return &Span{Type: "text", Text: " ", HasText: true, LineBreak: true}
}
