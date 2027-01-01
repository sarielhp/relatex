package tables

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/printtree"
)

// textRun is text of a shipped row's own that printed between two of its cells: before is the cell that printed last (0: none yet), next
// the one that printed after it (0: none).
type textRun struct {
	row          *printtree.Entity
	before, next int64
	refs         []slotRef
	texts        []string
}

func (r *textRun) text() string { return strings.Join(r.texts, "") }

// entry is a cell of a row and the last column it covers. The text of the column template before the first column has the first cell and
// the column 0.
type entry struct{ cell, end int64 }

// templates are the texts the rows of a table print behind each column.
type templates map[int64]map[int64][]string

// settleInsertions gives the text of a column template to the cell it stands behind when cells beside it printed nothing: the point of
// `r@{.}l` before "75" belongs to the empty cell of the whole part, not to the name of the row before it. The template prints the same
// text behind a column in every row, so the rows without such a gap tell which is whose; without one the cell before it keeps the text.
func (m *Membership) settleInsertions(tree *printtree.Tree, runs []*textRun) {
	known, open := templates{}, map[*textRun][]entry{}
	for _, run := range runs {
		switch entries := run.entries(tree); len(entries) {
		case 0:
		case 1:
			known.learn(infoInt(run.row, "table"), entries[0].end, run.text())
		default:
			open[run] = entries
		}
	}
	for run, entries := range open {
		for index, cell := range run.divide(entries, known[infoInt(run.row, "table")]) {
			place := m.places[run.refs[index]]
			place.Cell = cell
			m.places[run.refs[index]] = place
		}
	}
}

func (t templates) learn(table, column int64, text string) {
	if t[table] == nil {
		t[table] = map[int64][]string{}
	}
	if !slices.Contains(t[table][column], text) {
		t[table][column] = append(t[table][column], text)
	}
}

// entries are the cells of the row the run can stand behind: the one that printed before it and the empty ones up to the next that did.
func (r *textRun) entries(tree *printtree.Tree) []entry {
	cells := []entry{}
	for _, id := range tree.Children[r.row.ID] {
		if cell := tree.Entities[id]; cell.Type == "cell" {
			column := infoInt(cell, "column")
			if column == 0 {
				return nil
			}
			cells = append(cells, entry{infoInt(cell, "cell"), column + max(infoInt(cell, "colspan"), 1) - 1})
		}
	}
	if len(cells) == 0 {
		return nil
	}
	slices.SortFunc(cells, func(a, b entry) int { return cmp.Compare(a.end, b.end) })
	cells = slices.Insert(cells, 0, entry{cells[0].cell, 0})
	first, last := 0, len(cells)
	if r.before != 0 {
		first = 1 + slices.IndexFunc(cells[1:], func(cell entry) bool { return cell.cell == r.before })
	}
	if r.next != 0 {
		last = 1 + slices.IndexFunc(cells[1:], func(cell entry) bool { return cell.cell == r.next })
	}
	if first >= last || r.before != 0 && first == 0 {
		return nil
	}
	return cells[first:last]
}

// divide is the cell of each glyph of the run, nil unless the texts known behind the entries make up all of it.
func (r *textRun) divide(entries []entry, known map[int64][]string) []int64 {
	text, at := r.text(), 0
	ends := []int{}
	for _, entry := range entries {
		longest := 0
		for _, candidate := range known[entry.end] {
			if len(candidate) > longest && strings.HasPrefix(text[at:], candidate) {
				longest = len(candidate)
			}
		}
		at += longest
		ends = append(ends, at)
	}
	if at != len(text) {
		return nil
	}
	cells, start := []int64{}, 0
	for _, glyph := range r.texts {
		index := slices.IndexFunc(ends, func(end int) bool { return start < end })
		if index < 0 {
			return nil
		}
		cells = append(cells, entries[index].cell)
		start += len(glyph)
	}
	return cells
}
