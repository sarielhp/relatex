package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

const programEm = 10 * 65536

// printed is a line of an algorithm as TeX set it: the glyphs of its first row at places in tenths of the type size.
func printed(text string, left, down int64) []programGlyph {
	glyphs := []programGlyph{}
	for at, letter := range text {
		if letter == ' ' {
			continue
		}
		x := left*programEm/10 + int64(at)*programEm/2
		glyphs = append(glyphs, programGlyph{page: 1, left: x, right: x + programEm/2, base: down * programEm, size: programEm, text: string(letter)})
	}
	glyphs[len(glyphs)-1].ends = true
	return glyphs
}

func programText(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }

func programRule(width, height, depth int64) *paperdoc.Span {
	return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
}

func programNode(id string, content ...*paperdoc.Span) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Content: content}
}

func placedProgram(rows map[string][]programGlyph, nodes ...*paperdoc.Node) (lines []*programLine, unplaced, omitted int) {
	set := map[string][]programRow{}
	for id, glyphs := range rows {
		set[id] = typesetRows(glyphs)
	}
	lines = programLines(nodes, set)
	placeLines(lines)
	return lines, inheritPlaces(lines), drawBars(lines)
}

func indents(lines []*programLine) []int64 {
	result := []int64{}
	for _, line := range lines {
		result = append(result, line.line.IndentSP*10/programEm)
	}
	return result
}

func TestProgramLinesStandWhereTeXSetThem(t *testing.T) {
	wrapped := slices.Concat(printed("2: go on and", 0, 2), printed("on", 15, 3))
	rows := map[string][]programGlyph{"a": printed("Input", 0, 0), "b": printed("1: while", 0, 1), "c": wrapped, "d": printed("  end", 5, 4)}
	lines, unplaced, _ := placedProgram(rows, programNode("a", programText("Input")), programNode("b", programText("1:"), programText(" while")),
		programNode("c", programText("2: go on and on")), programNode("d", programText("end")), programNode("e", programText("lost")))
	if got := indents(lines); !slices.Equal(got, []int64{0, 15, 15, 15, 15}) || unplaced != 1 {
		t.Fatalf("indents %v, unplaced %d", got, unplaced)
	}
	number := lines[1].line
	if number.NumberSP == nil || *number.NumberSP != 0 || number.NumberLength != 2 || lines[0].line.NumberSP != nil {
		t.Fatalf("number %+v", number)
	}
}

// An algorithm that goes on in the next column keeps its indentation there by its numbers.
func TestProgramLinesOfTheNextColumn(t *testing.T) {
	rows := map[string][]programGlyph{"a": printed("1: if", 0, 50), "b": printed("2:  go", 300, 1), "c": printed("3: end", 300, 2)}
	lines, _, _ := placedProgram(rows, programNode("a", programText("1: if")), programNode("b", programText("2: go")), programNode("c", programText("3: end")))
	if got := indents(lines); !slices.Equal(got, []int64{15, 20, 15}) {
		t.Fatalf("indents %v", got)
	}
}

func TestBarsReachDownToTheirDepth(t *testing.T) {
	bar := programRule(26214, programEm, 2*programEm)
	inner := programRule(26214, programEm, programEm/4)
	tick := programRule(5*65536, 13107, 13107)
	rows := map[string][]programGlyph{"a": printed("for", 0, 0), "b": printed("if", 15, 1), "c": printed("go", 30, 2), "d": printed("on", 15, 3), "e": printed("end", 0, 4)}
	lines, _, omitted := placedProgram(rows, programNode("a", programText("for"), bar), programNode("b", programText("if"), inner),
		programNode("c", programText("go"), tick), programNode("d", programText("on"), tick), programNode("e", programText("end"), bar))
	if omitted != 1 {
		t.Fatalf("omitted %d", omitted)
	}
	counts, feet := []int{}, []int{}
	for at, line := range lines {
		counts = append(counts, len(line.line.Bars))
		if slices.ContainsFunc(line.line.Bars, func(bar paperdoc.ProgramBar) bool { return bar.Foot }) {
			feet = append(feet, at)
		}
	}
	if !slices.Equal(counts, []int{0, 1, 2, 1, 0}) || !slices.Equal(feet, []int{2, 3}) {
		t.Fatalf("bars %v, feet %v", counts, feet)
	}
	if at := lines[2].line.Bars[1].AtSP * 100 / programEm; at != 225 {
		t.Fatalf("the inner bar stands at %d", at)
	}
}

// A body of forced lines opens its blocks at the start of their first line.
func TestForcedLinesOfABody(t *testing.T) {
	blank := " "
	end := &paperdoc.Span{Type: "text", Text: &blank, LineBreak: true}
	node := programNode("a", programText("for x do"), end, programRule(26214, programEm, programEm/4), programText("go"), end, programText("end"))
	if !opensBlocks(node) || opensBlocks(programNode("b", programText("for"), end, programText("go"))) {
		t.Fatal("a body with a block's bar is an algorithm")
	}
	rows := map[string][]programGlyph{"a": slices.Concat(printed("for x do", 0, 0), printed("go", 15, 1), printed("end", 0, 2))}
	lines, unplaced, omitted := placedProgram(rows, node)
	if got := indents(lines); !slices.Equal(got, []int64{0, 15, 0}) || unplaced+omitted != 0 || len(lines[1].line.Bars) != 1 || len(lines[2].line.Bars) != 0 {
		t.Fatalf("indents %v, unplaced %d, omitted %d", got, unplaced, omitted)
	}
}

func TestProgramHintsNameTheEnvironment(t *testing.T) {
	hints := readProgramHints([]OwnerStreamRecord{{Kind: "flow_candidate", Owner: 1}, {Kind: "range", Name: algorithmRange, Type: "begin", Owner: 7},
		{Kind: "flow_candidate", Owner: 2, BoxEntity: 4}, {Kind: "range", Name: algorithmRange, Type: "end", Owner: 7}, {Kind: "flow_candidate", Owner: 3}})
	if len(hints.environments) != 1 || hints.environments[2] != "range 7" || !slices.Equal(hints.boxes[2], []int64{4}) {
		t.Fatalf("hints %+v", hints)
	}
}

// The bar of a loop reaches a little below its last line, but not beside the "end" that closes it (papers3/0687).
func TestNoBarGoesThroughWords(t *testing.T) {
	bar := programRule(26214, programEm, 2*programEm)
	rows := map[string][]programGlyph{"a": printed("for", 0, 0), "b": printed("go", 15, 1), "c": printed("end", 0, 2), "d": printed("on", 0, 3)}
	lines, _, omitted := placedProgram(rows, programNode("a", programText("for"), bar), programNode("b", programText("go")),
		programNode("c", programText("end")), programNode("d", programText("on")))
	if omitted != 0 || len(lines[1].line.Bars) != 1 || len(lines[2].line.Bars)+len(lines[3].line.Bars) != 0 {
		t.Fatalf("omitted %d, lines %+v %+v", omitted, lines[1].line, lines[2].line)
	}
}
