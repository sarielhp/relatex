package a11ylint

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/gaplocate"
)

// Tables: relatex reads a table's header rows from its source as the conversion does (decision
// 088, go/internal/tablemodel/layout_headers.go): longtable's \endhead, or the rows above a full-width
// rule under row 1 or 2 (or row 3 for a head bounded by rules, one double) that sets them apart from the body (fewer than half of the body's row
// boundaries are ruled, or the head's rule is stronger: double or thicker). A rule under the header
// row (or a bold first row) is read for HTML, EPUB and the tagged PDF alike; no
// \tagpdfsetup{table/header-rows={…}} or \DocumentMetadata{tagging=on} is needed for it. A
// \tagpdfsetup already in the source is still taken as the author's declaration.

var (
	tabular       = regexp.MustCompile(`\\begin\s*\{(tabular\*?|tabularx|tabulary|longtable|tblr|longtblr)\}`)
	tableRule     = regexp.MustCompile(`\A\s*\\(hline|midrule|cmidrule|toprule|bottomrule|hhline|Xhline|specialrule|cline|thickhline|addlinespace|noalign)\b\*?`)
	headerSetting = regexp.MustCompile(`\\tagpdfsetup\s*\{[^{}]*\btable[/-]header-rows\s*=`)
	boldCell      = regexp.MustCompile(`\A\s*(?:\\rowcolor\s*(?:\[[^\]]*\])?\s*\{[^}]*\}\s*)?(?:\\multicolumn\s*\{[^}]*\}\s*\{[^}]*\}\s*\{\s*)?(?:\\textbf\b|\{\s*\\bf(?:series)?\b|\\bf(?:series)?\b)`)
)

// ruleWeights are the rules' thicknesses in points at 10 pt (\arrayrulewidth, booktabs' defaults);
// a rule absent here (cline, cmidrule, addlinespace) is partial or no rule.
var ruleWeights = map[string]float64{"hline": 0.4, "hhline": 0.4, "midrule": 0.5, "toprule": 0.8, "bottomrule": 0.8,
	"Xhline": 1, "specialrule": 1, "thickhline": 1}

// strongerRule is how much thicker a head rule must be to set its rows apart (tablelayout's).
const strongerRule = 1.2

// rowRule is the full-width rules at a row boundary: how many lines and the thickest.
type rowRule struct {
	lines     int
	thickness float64
	partial   bool // a \cline or \cmidrule: a rule under some of the columns
}

func (r rowRule) stronger(other rowRule) bool {
	return r.lines > other.lines || r.thickness > other.thickness*strongerRule
}

// tableRow is one row of a table's body: its text, where it ends (after its \\) and the rules
// under it.
type tableRow struct {
	text  string
	end   int
	after rowRule
}

// tableContext is what the notes need from the whole paper.
type tableContext struct {
	hints              *authorhints.Hints
	measured           map[int]*exportTableFloat // source float offset to its unique measurement
	current            bool                      // the source files match the measured export
	booktabs, declared bool                      // booktabs loaded; a global header-rows setting already in the source
	macros             map[string]macro          // the commands the files define (layout.go)
}

func newTableContext(files []*File) tableContext {
	context := tableContext{macros: macros(files)}
	for index, file := range files {
		preamble := file.Text
		if match := beginDocument.FindStringIndex(preamble); match != nil {
			preamble = preamble[:match[0]]
		}
		context.declared = context.declared || index == 0 && headerSetting.MatchString(preamble)
		for _, match := range packageUse.FindAllStringSubmatch(file.Text, -1) {
			context.booktabs = context.booktabs || strings.Contains(","+strings.ReplaceAll(match[1], " ", "")+",", ",booktabs,")
		}
	}
	return context
}

// tableItems: a table marks its header rows as the conversion reads them, or declares them with
// the tagging project's setting; otherwise the note names the row that looks like the header and
// the exact rule (and setting) to add.
func tableItems(file *File, context tableContext) []Item {
	items := []Item{}
	previous := 0
	for _, match := range tabular.FindAllStringSubmatchIndex(file.Text, -1) {
		name := file.Text[match[2]:match[3]]
		end := matchingEnd(file.Text[match[1]:], name)
		if end < 0 {
			continue
		}
		body := file.Text[match[1] : match[1]+end]
		if insideDefinition(file.Text, match[0]) || insideLegend(file.Text, match[0]) {
			continue // a definition, not a table; a legend in a caption or a drawing, not a table
		}
		// A table nested in the previous one has only that table's setting before it.
		declared := context.declared || previous <= match[0] && headerSetting.MatchString(file.Text[previous:match[0]])
		previous = max(previous, match[1]+end)
		if declared || context.knownHeader(file, match[0]) || strings.Contains(body, `\endhead`) || strings.Contains(body, `\endfirsthead`) {
			continue
		}
		item, ok := tableItem(file, name, match, body, context)
		if ok {
			items = append(items, item)
		}
	}
	return items
}

var environmentEdge = regexp.MustCompile(`\\(begin|end)\s*\{([^}]*)\}`)

// matchingEnd is the offset in text of the \end that closes an environment name opened just
// before it (tables of the same kind nested in its cells counted), -1 when none does.
func matchingEnd(text, name string) int {
	depth := 0
	for _, edge := range environmentEdge.FindAllStringSubmatchIndex(text, -1) {
		if text[edge[4]:edge[5]] != name {
			continue
		}
		if text[edge[2]:edge[3]] == "begin" {
			depth++
			continue
		}
		if depth == 0 {
			return edge[0]
		}
		depth--
	}
	return -1
}

// tableItem is the item of one table whose header rows are not known, false when they are (or
// the table has one row or one column).
func tableItem(file *File, name string, match []int, body string, context tableContext) (Item, bool) {
	spec, start := tableSpecification(body, name)
	top, rows := tableRows(body, start, spec)
	if len(rows) < 2 || !anyColumns(rows) {
		return Item{}, false
	}
	if pictureGrid(rows, context.macros) || itemGrid(rows) {
		return Item{}, false // a grid of figures, not a table
	}
	head, apart := ruledHead(top, rows)
	if apart || head == 0 && boldHead(rows) || groupedHead(rows, head) {
		return Item{}, false
	}
	item := Item{Kind: "table", File: file.Path, Line: file.Line(match[0]),
		Message: "a " + name + " has no rule under its first row, so no header row is known",
		Fix: `\midrule (booktabs) or \hline under the header row (read for HTML, EPUB and the tagged PDF alike); ` +
			`a table used only for layout needs none`}
	if head > 0 {
		item.Message = fmt.Sprintf("a %s rules every row alike, so the rule under row %d does not set a header row apart", name, head)
	}
	return tableNote(item, file, match[1], rows, head, context), true
}

// insideLegend: the tabular at offset sits in a caption's argument or in a drawing (a TikZ \node's
// legend): a few cells that name marks, not a data table (F7).
func insideLegend(text string, at int) bool {
	for _, match := range captionCommand.FindAllStringSubmatchIndex(text[:at], -1) {
		if group, end, ok := argument(text, match[1], '{', '}'); ok && end > at && group != "" {
			return true
		}
	}
	for _, match := range drawing.FindAllStringSubmatchIndex(text[:at], -1) {
		if length := matchingEnd(text[match[1]:], text[match[2]:match[3]]); length >= 0 && match[1]+length > at {
			return true
		}
	}
	return false
}

// groupedHead: a \cline or \cmidrule under a row above the full rule that ends the header: the header
// has two rows, the first grouping the columns of the second (\multicolumn, \cline{2-7}, the
// sub-headings, \hline), so the author has set it apart as far as a rule can (F6).
func groupedHead(rows []tableRow, head int) bool {
	for _, row := range rows[:max(head-1, 0)] {
		if row.after.partial {
			return true
		}
	}
	return false
}

// tableNote names the row that looks like the header (the first bold one of the first two, else
// the first) and the rule to add under it, at the line where that row ends. A first row that
// holds math looks like data, not a header (a notation table's first entry): no rule is suggested
// after it, so --patch never inserts one blindly there.
func tableNote(item Item, file *File, bodyStart int, rows []tableRow, head int, context tableContext) Item {
	candidate, reason := 1, "the first row"
	if !bold(rows[0].text) && bold(rows[1].text) && len(rows) > 2 {
		candidate, reason = 2, "rows 1–2, the second bold"
	} else if bold(rows[0].text) {
		reason = "the first row, bold"
	}
	rule := `\hline`
	if context.booktabs {
		rule = `\midrule`
	}
	action := "add " + rule + " after it"
	if head > 0 {
		candidate, rule, reason = head, `\hline`, "above the first rule"
		action = `make the rule under it double (add \hline after it) so it sets the header apart`
	}
	rows = rows[:candidate]
	shown := []string{}
	for _, row := range rows {
		shown = append(shown, clip(oneLine(row.text), 60))
	}
	end := bodyStart + rows[candidate-1].end
	item.NoteLine = file.Line(end - 1)
	if head == 0 && candidate == 1 && !bold(rows[0].text) && rowHasMath(rows[0].text) {
		item.Note = fmt.Sprintf("“%s” looks like data (it contains math), so no rule is suggested after it: "+
			"add a header row and a rule under it if this table has column headers, or declare the headers explicitly", strings.Join(shown, ` \\ `))
		return item
	}
	item.Suggestion = rule
	rest, _, _ := strings.Cut(file.Text[end:], "\n")
	if strings.TrimSpace(tableRule.ReplaceAllString(rest, "")) == "" && !strings.Contains(rest, "&") {
		item.Place = PlaceAfter
	}
	item.Note = fmt.Sprintf("“%s” looks like the header (%s): %s, at the end of this line", strings.Join(shown, ` \\ `), reason, action)
	return item
}

// rowHasMath: a cell of the row opens with inline math ($…$, \(…\), \[…\]), as in a notation
// table ($p(u)$ & meaning) rather than a prose header mentioning a unit ("Time ($s$)").
func rowHasMath(row string) bool {
	for _, cell := range splitTop(row) {
		trimmed := strings.TrimSpace(cell)
		if strings.HasPrefix(trimmed, "$") || strings.HasPrefix(trimmed, `\(`) || strings.HasPrefix(trimmed, `\[`) {
			return true
		}
	}
	return false
}

// tableSpecification returns the column preamble and the offset of the table body.
func tableSpecification(text, name string) (string, int) {
	offset := 0
	if name == "tabular*" || name == "tabularx" || name == "tabulary" {
		_, offset, _ = argument(text, offset, '{', '}')
	}
	_, offset, _ = argument(text, offset, '[', ']')
	spec, end, _ := argument(text, offset, '{', '}')
	return spec, end
}

// anyColumns: some row has two cells or more.
func anyColumns(rows []tableRow) bool {
	for _, row := range rows {
		if len(splitTop(row.text)) > 1 {
			return true
		}
	}
	return false
}

func clip(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// bold: every non-empty cell of the row starts bold (\textbf, \bfseries, {\bf …}).
func bold(row string) bool {
	cells := 0
	for _, cell := range splitTop(row) {
		if strings.TrimSpace(cell) == "" {
			continue
		}
		if !boldCell.MatchString(cell) {
			return false
		}
		cells++
	}
	return cells > 0
}

// boldHead: the first row is bold and fewer than half of the body's cells are, which the
// conversion reads as the header row (decision 111).
func boldHead(rows []tableRow) bool {
	if !bold(rows[0].text) {
		return false
	}
	cells, bolds := 0, 0
	for _, row := range rows[1:] {
		for _, cell := range splitTop(row.text) {
			if strings.TrimSpace(cell) != "" {
				cells++
				bolds += boolInt(boldCell.MatchString(cell))
			}
		}
	}
	return cells > 0 && bolds*2 < cells
}

// ruledHead finds the first full rule under a possible header. A three-row head needs a
// rule on both sides, with at least one double rule (tablemodel's doubleRuledHead).
func ruledHead(top rowRule, rows []tableRow) (int, bool) {
	for _, head := range []int{1, 2, 3} {
		if head >= len(rows) || rows[head-1].after.lines == 0 {
			continue
		}
		if head == 3 && (top.lines == 0 || max(top.lines, rows[head-1].after.lines) < 2) {
			break
		}
		return head, setApart(top, rows, head)
	}
	return 0, false
}

// setApart is tablelayout's rule: a single body row needs a head rule thinner than the top rule
// (\midrule under \toprule); more need fewer than half of their boundaries ruled, or the head's
// rule stronger than each of theirs.
func setApart(top rowRule, rows []tableRow, head int) bool {
	headRule := rows[head-1].after
	if head+1 >= len(rows) {
		return top.lines > 0 && headRule.thickness < top.thickness
	}
	others, ruled, weaker := 0, 0, 0
	for boundary := head + 1; boundary < len(rows); boundary++ {
		others++
		if rows[boundary-1].after.lines == 0 {
			continue
		}
		ruled++
		if headRule.stronger(rows[boundary-1].after) {
			weaker++
		}
	}
	return ruled*2 < others || weaker == ruled
}

// tableRows splits a table's body (from its \begin, the column specification ending at skip) into
// rows at the \\ outside braces: the rules above the first row, then each row with the rules under it.
func tableRows(body string, skip int, spec string) (rowRule, []tableRow) {
	position := min(skip, len(body))
	top, position := rulesAt(body, position, spec)
	rows := []tableRow{}
	for position < len(body) {
		end, next := rowEnd(body, position)
		text := body[position:end]
		if strings.TrimSpace(text) == "" && next >= len(body) {
			break
		}
		row := tableRow{text: text, end: next}
		row.after, position = rulesAt(body, next, spec)
		rows = append(rows, row)
	}
	return top, rows
}

// rowEnd is where the row starting at position ends (its \\ or \tabularnewline, or the body's
// end) and where the next part starts (after the row end and its optional [space]).
func rowEnd(body string, position int) (int, int) {
	depth := 0
	for index := position; index < len(body); index++ {
		switch body[index] {
		case '{':
			depth++
		case '}':
			depth--
		case '\\':
			if index+1 >= len(body) {
				continue
			}
			if body[index+1] == '\\' && depth <= 0 {
				return index, skipSpace(body, index+2)
			}
			if depth <= 0 && strings.HasPrefix(body[index:], `\tabularnewline`) {
				return index, skipSpace(body, index+len(`\tabularnewline`))
			}
			// A table or other environment in a cell holds its own rows.
			depth += boolInt(strings.HasPrefix(body[index:], `\begin{`)) - boolInt(strings.HasPrefix(body[index:], `\end{`))
			index++ // an escaped character or the first letter of a command
		}
	}
	return len(body), len(body)
}

// skipSpace skips an optional [length] after a row end.
func skipSpace(body string, position int) int {
	if _, after, has := argument(body, position, '[', ']'); has {
		return after
	}
	return position
}

// rulesAt reads the rule commands at position: the full rules' lines and thickest weight, and the
// position after them (their arguments included).
func rulesAt(body string, position int, spec string) (rowRule, int) {
	rule := rowRule{}
	for {
		match := tableRule.FindStringSubmatchIndex(body[position:])
		if match == nil {
			return rule, position
		}
		name := body[position+match[2] : position+match[3]]
		position += match[1]
		rule.partial = rule.partial || name == "cline" || name == "cmidrule"
		if weight, full := ruleWeights[name]; full {
			lines := 1
			if name == "hhline" {
				pattern, _, _ := argument(body, position, '{', '}')
				lines = hhlineLines(spec, pattern)
			}
			if lines > 0 {
				rule.lines += lines
				rule.thickness = max(rule.thickness, weight)
			}
		}
		position = skipRuleArguments(body, position)
	}
}

// For an hhline to separate a header, every declared column needs a stroke.
// Count only preambles whose width can be established from the literal source.
var columnFormat = regexp.MustCompile(`\s+|\||[!@><]\s*\{[^{}]*\}`)
var literalColumn = regexp.MustCompile(`[lrcXS]|[pmb]\s*\{[^{}]*\}`)
var hhlineJunction = regexp.MustCompile(`[|:#tb\s]+`)
var repeatedColumns = regexp.MustCompile(`^\*\{([0-9]+)\}\{([c=-]+)\}`)

func hhlineLines(spec, pattern string) int {
	columns := literalColumn.ReplaceAllString(columnFormat.ReplaceAllString(spec, ""), "c")
	strokes := hhlineJunction.ReplaceAllString(pattern, "")
	width := patternWidth(columns, "c")
	if width <= 0 || patternWidth(strokes, "=-") != width {
		return 0
	}
	return 1 + boolInt(!strings.Contains(strokes, "-"))
}

// Count literal columns and *{n}{...} repetitions without expanding the input.
func patternWidth(pattern, allowed string) int {
	total := 0
	for pattern != "" {
		if strings.IndexByte(allowed, pattern[0]) >= 0 && total < math.MaxInt {
			total++
			pattern = pattern[1:]
			continue
		}
		repeat := repeatedColumns.FindStringSubmatch(pattern)
		if repeat == nil || strings.Trim(repeat[2], allowed) != "" {
			return -1
		}
		n, err := strconv.Atoi(repeat[1])
		if err != nil || n > (math.MaxInt-total)/len(repeat[2]) {
			return -1
		}
		total += n * len(repeat[2])
		pattern = pattern[len(repeat[0]):]
	}
	return total
}

// skipRuleArguments skips a rule's optional and required arguments: [..], (..) and {..}.
func skipRuleArguments(body string, position int) int {
	for {
		start := position
		for start < len(body) && strings.IndexByte(" \t\r\n", body[start]) >= 0 {
			start++
		}
		if start >= len(body) {
			return position
		}
		switch body[start] {
		case '[':
			_, position, _ = argument(body, start, '[', ']')
		case '{':
			_, position, _ = argument(body, start, '{', '}')
		case '(':
			end := strings.IndexByte(body[start:], ')')
			if end < 0 {
				return position
			}
			position = start + end + 1
		default:
			return position
		}
		if position <= start {
			return start
		}
	}
}

// splitTop splits text at separator outside braces and outside environments (a table nested in a
// cell keeps its own cells).
func splitTop(text string) []string {
	parts := []string{}
	depth, start := 0, 0
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '{':
			depth++
		case '}':
			depth--
		case '\\':
			// \begin{x} opens one level more than its braces close; \end{x} closes it.
			depth += boolInt(strings.HasPrefix(text[index:], `\begin{`)) - boolInt(strings.HasPrefix(text[index:], `\end{`))
			index++
		case '&':
			if depth == 0 {
				parts = append(parts, text[start:index])
				start = index + 1
			}
		}
	}
	return append(parts, text[start:])
}

// knownHeader checks the declaration for this particular table and the matching exported grid.
func (c tableContext) knownHeader(file *File, at int) bool {
	if (c.hints == nil || len(c.hints.Sections[authorhints.TablesSection]) == 0) && len(c.measured) == 0 {
		return false
	}
	float := enclosingFloat(file.Text, at)
	if float == nil {
		return false
	}
	offsets := float.tableOffsets(file.Text)
	index := slices.Index(offsets, at)
	if index < 0 {
		return false
	}
	labels := captionLabel.FindAllStringSubmatch(file.Text[float.start:float.end], -1)
	isTable := strings.Contains(float.name, "table")
	for _, label := range labels {
		if hasTableHint(c.hints, strings.TrimSpace(label[1]), index+1, isTable) {
			return true
		}
	}
	measured := c.measured[float.start]
	if measured == nil || len(measured.passed) != len(offsets) {
		return false
	}
	return c.current && measured.passed[index] || hasTableHint(c.hints, measured.place.Number, index+1, isTable)
}

// A measured float identifies a source float only when the match is unique in both directions.
func (e *Export) matchTableFloats(file *File) map[int]*exportTableFloat {
	if e == nil || len(e.tables) == 0 {
		return nil
	}
	matched := map[int]*exportTableFloat{}
	uses := map[*exportTableFloat]int{}
	for _, start := range floatEnvironment.FindAllStringSubmatchIndex(file.Text, -1) {
		float := floatFromMatch(file.Text, start)
		if float == nil || insideDefinition(file.Text, float.start) {
			continue
		}
		labels := captionLabel.FindAllStringSubmatch(file.Text[float.start:float.end], -1)
		for i := range e.tables {
			grid := &e.tables[i]
			if !float.matches(file, grid.place, labels) {
				continue
			}
			uses[grid]++
			if _, seen := matched[float.start]; seen {
				matched[float.start] = nil
				continue
			}
			matched[float.start] = grid
		}
	}
	for start, grid := range matched {
		if uses[grid] != 1 {
			delete(matched, start)
		}
	}
	return matched
}

func (f sourceFloat) matches(file *File, place gaplocate.Place, labels [][]string) bool {
	if strings.Contains(f.name, "table") != (place.Float == "table_float") {
		return false
	}
	if place.Label != "" && len(labels) > 0 {
		return slices.ContainsFunc(labels, func(label []string) bool { return strings.TrimSpace(label[1]) == place.Label })
	}
	return place.File == file.Path && file.Line(f.start) <= place.Line && place.Line <= file.Line(f.end)
}

func hasTableHint(hints *authorhints.Hints, key string, position int, isTable bool) bool {
	if key == "" {
		return false
	}
	hint, ok := hints.Table(fmt.Sprintf("%s#%d", key, position))
	if !ok && isTable {
		hint, ok = hints.Table(key)
	}
	return ok && (hint.Rows != nil && *hint.Rows > 0 || hint.Columns != nil && *hint.Columns > 0)
}
