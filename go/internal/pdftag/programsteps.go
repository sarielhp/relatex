package pdftag

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/programlevels"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// The steps of an algorithm as nested lists (decision 105, "Algorithms"). The indentation says which steps belong to a loop,
// and it is only seen; a reader says how deep a list is in others. The web page says "level 2: " in those algorithms that
// print no word where a block ends (html/programlevels.go), and only they have lists here. Nothing moves on the page.

// farIndent is an indentation, in ems, that no nesting reaches: a remark set at the right of the line above.
const farIndent = 12

// programStep is a line of an algorithm and its element.
type programStep struct {
	programlevels.Line
	element *selem
}

// markPrograms makes nested lists of the algorithms whose levels are only seen.
func (b *builder) markPrograms(root *selem) {
	programs := b.programs()
	if len(programs) == 0 {
		return
	}
	parents := map[*selem]*selem{}
	adoptAll(root, parents)
	for _, steps := range programs {
		lines := make([]programlevels.Line, len(steps))
		for at, step := range steps {
			lines[at] = step.Line
		}
		levels := programlevels.Of(lines)
		if !programlevels.Needed(lines, levels) {
			continue
		}
		deep := map[*selem]int{}
		for at, step := range steps {
			if levels[at] > 0 {
				deep[step.element] = levels[at]
			}
		}
		b.nestSteps(steps, deep, parents)
	}
}

// nestSteps puts the steps that stand beside each other in one element into lists, each step in as many as its level.
func (b *builder) nestSteps(steps []programStep, deep map[*selem]int, parents map[*selem]*selem) {
	var parent *selem
	for _, step := range steps {
		holder := parents[step.element]
		if deep[step.element] > 0 && (holder == nil || parent != nil && parent != holder) {
			return
		}
		if deep[step.element] > 0 {
			parent = holder
		}
	}
	isStep := func(kid *selem) bool { return deep[kid] > 0 }
	first := slices.IndexFunc(parent.kids, isStep)
	last := first
	for at, kid := range parent.kids {
		if isStep(kid) {
			last = at + 1
		}
	}
	parent.kids = slices.Concat(parent.kids[:first], nestedSteps(parent.kids[first:last], deep), parent.kids[last:])
}

// nestedSteps are elements as nested lists; one without a level, a remark or a drawn line, goes to the step before it, and
// a float or caption between two steps ends the lists.
func nestedSteps(kids []*selem, deep map[*selem]int) []*selem {
	var out, lists []*selem
	for _, kid := range kids {
		level := deep[kid]
		switch {
		case level == 0 && (wholeRoles[kid.role] || len(lists) == 0):
			out, lists = append(out, kid), nil
			continue
		case level == 0:
			body := lastBody(lists[len(lists)-1])
			body.kids = append(body.kids, kid)
			continue
		}
		lists = lists[:min(level, len(lists))]
		for len(lists) < level {
			list := &selem{role: "L", unmarked: true}
			if len(lists) == 0 {
				out = append(out, list)
			} else {
				body := lastBody(lists[len(lists)-1])
				body.kids = append(body.kids, list)
			}
			lists = append(lists, list)
			if len(lists) < level {
				list.kids = append(list.kids, &selem{role: "LI", kids: []*selem{{role: "LBody"}}})
			}
		}
		list := lists[len(lists)-1]
		list.kids = append(list.kids, &selem{role: "LI", kids: []*selem{{role: "LBody", kids: []*selem{kid}}}})
	}
	return out
}

func lastBody(list *selem) *selem { return list.kids[len(list.kids)-1].kids[0] }

// programs are the steps of each algorithm of the document: those in one float, or in paragraphs that follow
// each other. A caption between two steps stands between two algorithms (papers3/0789 sets them side by side).
func (b *builder) programs() [][]programStep {
	var programs [][]programStep
	base, float, open := int64(0), "", false
	var walk func(id, around string)
	walk = func(id, around string) {
		n, ok := b.doc.Nodes[id]
		if !ok {
			return
		}
		if strings.HasSuffix(n.Type, "_float") {
			around = id
		}
		if len(n.ProgramLines) > 0 {
			if base == 0 {
				base = b.doc.bodySize()
			}
			if !open || around != float {
				programs = append(programs, nil)
			}
			open, float = true, around
			programs[len(programs)-1] = append(programs[len(programs)-1], b.programSteps(n, base)...)
			return // its formulas stand in its lines, not between them
		}
		open = open && n.Type != "float_caption" && (len(n.Children) > 0 || around != "")
		for _, child := range n.Children {
			walk(child, around)
		}
	}
	walk(b.doc.Root, "")
	return programs
}

// programSteps are the lines of a paragraph that print words; a remark at the right of the line above is none.
func (b *builder) programSteps(n node, base int64) []programStep {
	var steps []programStep
	runs := b.split(n)
	for at, run := range runs {
		if at >= len(n.ProgramLines) || !slices.ContainsFunc(run.items, printsWords) {
			continue
		}
		element := b.leaves[runID(n, len(runs), at)]
		if indent := float64(n.ProgramLines[at].IndentSP) / float64(max(base, 1)); element != nil && indent <= farIndent {
			steps = append(steps, programStep{programlevels.Line{Text: stepWords(run.items), Indent: indent}, element})
		}
	}
	return steps
}

func printsWords(item contentItem) bool {
	return item.Type != "rule" && !item.LineBreak && (item.Type != "text" || strings.ContainsFunc(item.Text, func(r rune) bool { return !unicode.IsSpace(r) }))
}

// stepWords is the text of a line behind its number, with a sign for each formula.
func stepWords(items []contentItem) string {
	var text strings.Builder
	for _, item := range items {
		switch {
		case item.Text != "":
			text.WriteString(item.Text)
		case item.Type != "rule" && item.Type != "text":
			text.WriteString("$")
		}
	}
	return programlevels.Words(text.String())
}

// splitLines cuts a paragraph with several lines of an algorithm behind each forced break.
func splitLines(items []contentItem) []run {
	var runs []run
	start := 0
	for at, item := range items {
		if item.LineBreak {
			runs, start = append(runs, run{items: items[start : at+1]}), at+1
		}
	}
	if start < len(items) || len(runs) == 0 {
		runs = append(runs, run{items: items[start:]})
	}
	return runs
}

// bodySize is the type size of the document's text, as the web page takes it.
func (d *document) bodySize() int64 {
	var spans []stylemodel.StyledText
	for _, n := range d.Nodes {
		for _, item := range n.Content {
			if item.Style.SizeSP > 0 {
				spans = append(spans, stylemodel.StyledText{SizeSP: item.Style.SizeSP, Text: item.Text})
			}
		}
	}
	return stylemodel.BaseSizeOf(spans)
}
