package html

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/programlevels"
)

// The levels of an algorithm's lines for a listener. The indentation says which lines belong to a loop, and it is only seen.
// Many algorithms also print where a block ends ("end if"); in those that do not, a line whose level differs from that of
// the line before it starts with its level, as clipped text ("level 2: ").

// leveledLine is a line of an algorithm: its words and indentation, its paragraph and its place there.
type leveledLine struct {
	programlevels.Line
	node *paperdoc.Node
	at   int
}

// programLevel is the clipped text before a line of an algorithm, empty where a listener needs none.
func (p *Paper) programLevel(node *paperdoc.Node, at int) string {
	if p.programLevels == nil {
		p.programLevels = p.readProgramLevels()
	}
	level := p.programLevels[node.ID][at]
	if level == 0 {
		return ""
	}
	language := ""
	if !p.headerEnglish(nil) {
		language = ` lang="en"`
	}
	return `<span data-program-level` + language + ` style="` + clippedStyle + `">level ` + strconv.Itoa(level) + `: </span>`
}

// readProgramLevels are the levels to say, by paragraph and line.
func (p *Paper) readProgramLevels() map[string]map[int]int {
	said := map[string]map[int]int{}
	if p.doc == nil {
		return said
	}
	for _, lines := range p.programs() {
		plain := make([]programlevels.Line, len(lines))
		for at, line := range lines {
			plain[at] = line.Line
		}
		levels := programlevels.Of(plain)
		if !programlevels.Needed(plain, levels) {
			continue
		}
		before := 1
		for at, line := range lines {
			if levels[at] == 0 || levels[at] == before {
				continue
			}
			before = levels[at]
			if said[line.node.ID] == nil {
				said[line.node.ID] = map[int]int{}
			}
			said[line.node.ID][line.at] = before
		}
	}
	return said
}

// programs are the lines of each algorithm of the document: those in one float, or in paragraphs that follow
// each other. A caption between two steps stands between two algorithms (papers3/0789 sets them side by side).
func (p *Paper) programs() [][]leveledLine {
	programs, float, open := [][]leveledLine{}, "", ""
	var walk func(id, around string)
	walk = func(id, around string) {
		node := p.doc.Nodes[id]
		if node == nil {
			return
		}
		if strings.HasSuffix(node.Type, "_float") {
			around = id
		}
		switch {
		case len(node.ProgramLines) > 0:
			if open == "" || around != float {
				programs = append(programs, nil)
			}
			open, float = id, around
			programs[len(programs)-1] = append(programs[len(programs)-1], p.leveledLines(node)...)
			return // its formulas and links stand in its lines, not between them
		case node.Type == "float_caption" || len(node.Children) == 0 && around == "":
			open = ""
		}
		for _, child := range node.Children {
			walk(child, around)
		}
	}
	walk(p.doc.Root, "")
	return programs
}

// leveledLines are the lines of a paragraph that hold words. A remark set at the right of the line above has no level.
func (p *Paper) leveledLines(node *paperdoc.Node) []leveledLine {
	lines := []leveledLine{}
	for at, content := range paperdoc.ForcedLines(node.Content) {
		if at >= len(node.ProgramLines) || !slices.ContainsFunc(content, printsWords) {
			continue
		}
		if indent := p.ems(node.ProgramLines[at].IndentSP); indent <= farEm {
			lines = append(lines, leveledLine{programlevels.Line{Text: programWords(content), Indent: indent}, node, at})
		}
	}
	return lines
}

// programWords is the text of a line behind its number, with a sign for each formula.
func programWords(content []*paperdoc.Span) string {
	var text strings.Builder
	for _, span := range content {
		switch {
		case span.Text != nil:
			text.WriteString(*span.Text)
		case span.Type != "rule":
			text.WriteString("$")
		}
	}
	return programlevels.Words(text.String())
}
