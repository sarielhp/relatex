package typstmath

import (
	"slices"
	"strings"
)

// Brackets over the lines of an alignment, ( … \\ … )^2. Typst pairs a bracket with the one that closes it in a later line. The
// pair is one piece then, and with an index or a power after it a piece cannot be broken: its lines became a stack of their own beside
// the equation, the power over it (papers3/0602). Each bracket is written as large as what stands beside it in its own line.

// lineBrackets are the brackets of a line without a partner in it, and the places where its cells begin and end.
type lineBrackets struct {
	runes  []rune
	open   []int
	closed []int
	cells  []int // the places of the & between the cells
	bare   []int // the , and ; outside every pair of the line
}

// bracketsOf reads a line; what is quoted or escaped is no bracket.
func bracketsOf(line string) lineBrackets {
	found := lineBrackets{runes: []rune(line)}
	pairs := [][2]int{}
	marks := []int{}
	quoted := false
	for at, char := range found.runes {
		if escapedAt(found.runes, at) {
			continue
		}
		if char == '"' {
			quoted = !quoted
		}
		if quoted {
			continue
		}
		switch {
		case strings.ContainsRune("([{", char):
			found.open = append(found.open, at)
		case strings.ContainsRune(")]}", char) && len(found.open) == 0:
			found.closed = append(found.closed, at)
		case strings.ContainsRune(")]}", char):
			last := len(found.open) - 1
			pairs = append(pairs, [2]int{found.open[last], at})
			found.open = found.open[:last]
		case strings.ContainsRune("&,;", char):
			marks = append(marks, at)
		}
	}
	for _, at := range marks {
		if slices.ContainsFunc(pairs, func(pair [2]int) bool { return pair[0] < at && at < pair[1] }) {
			continue
		}
		if found.runes[at] == '&' {
			found.cells = append(found.cells, at)
		} else {
			found.bare = append(found.bare, at)
		}
	}
	return found
}

// scripted reports whether an index or a power follows a bracket that closes one of an earlier line.
func (line lineBrackets) scripted() bool {
	return slices.ContainsFunc(line.closed, func(at int) bool {
		return at+1 < len(line.runes) && strings.ContainsRune("^_", line.runes[at+1])
	})
}

// apart writes the line with each of its lone brackets in a group of its own: from the start of the cell to a closing one,
// from an opening one to the end of the cell.
func (line lineBrackets) apart() string {
	before, after := map[int]string{}, map[int]string{}
	groups := [][2]int{}
	for _, at := range line.closed {
		start := 0
		for _, cell := range line.cells {
			if cell < at {
				start = cell + 1
			}
		}
		before[start] = " lr(" + before[start]
		before[at], after[at] = before[at]+"\\", " )"
		groups = append(groups, [2]int{start, at})
	}
	for _, at := range line.open {
		end := len(line.runes)
		for _, cell := range slices.Backward(line.cells) {
			if cell > at {
				end = cell
			}
		}
		before[at] += "lr(\\"
		before[end] = " ) " + before[end]
		groups = append(groups, [2]int{at, end})
	}
	for _, at := range line.bare {
		if slices.ContainsFunc(groups, func(group [2]int) bool { return group[0] <= at && at < group[1] }) {
			before[at] += "\\"
		}
	}
	written := strings.Builder{}
	for at, char := range line.runes {
		written.WriteString(before[at])
		written.WriteRune(char)
		written.WriteString(after[at])
	}
	written.WriteString(before[len(line.runes)])
	return strings.TrimRight(written.String(), " ")
}

// quotedBrackets are the brackets of a pair in two lines as the writer of the displays quotes them (blocks.bracketQuoter).
var quotedBrackets = strings.NewReplacer(`"["`, "[", `"]"`, "]")

// JoinLines joins the lines of an alignment.
func JoinLines(lines []string) string {
	read := make([]lineBrackets, len(lines))
	depth, broken := 0, false
	for at, line := range lines {
		read[at] = bracketsOf(quotedBrackets.Replace(line))
		broken = broken || read[at].scripted() && depth > 0
		depth += len(read[at].open) - len(read[at].closed)
	}
	if !broken || depth != 0 {
		return strings.Join(lines, " \\\n  ")
	}
	written := make([]string, len(lines))
	for at := range read {
		written[at] = read[at].apart()
	}
	return strings.Join(written, " \\\n  ")
}
