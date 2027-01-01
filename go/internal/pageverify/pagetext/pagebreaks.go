package pagetext

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// A longtable sets its head and foot again at every page break ("continued on the next page"). The copies are of the
// pages, as running heads are: a page that flows shows the table's own head and its last foot. TeX's records name the part
// of the table each glyph stands in.

const (
	partFirstHead = "longtable_firsthead"
	partHead      = "longtable_head"
	partFoot      = "longtable_foot"
	partPrefix    = "longtable_"
)

// PageBreaks is what the page breaks of long tables print again: its glyphs, and the pages and numbers of its formulas.
type PageBreaks struct {
	Glyphs   map[Furniture]bool
	Formulas map[[2]int]bool
}

// boxes is the tree of the boxes and scopes TeX made.
type boxes struct {
	entities map[int]entity
	// cells counts the cells of each row.
	cells map[int]int
	parts bool
}

type entity struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	Parent      int    `json:"parent"`
	ScopeParent int    `json:"scope_parent"`
}

// partGlyph is a glyph in a part of a long table.
type partGlyph struct {
	at         Furniture
	formula    int
	part       string
	table, row int
	named      bool
}

// ReadPageBreaks reads the tree of the build and, when it has long tables, the glyph records.
func ReadPageBreaks(tree, records io.Reader) (PageBreaks, error) {
	found := PageBreaks{map[Furniture]bool{}, map[[2]int]bool{}}
	read, err := readBoxes(tree)
	if err != nil || !read.parts {
		return found, err
	}
	glyphs, err := read.glyphs(records)
	if err != nil {
		return found, err
	}
	last, first, names := map[int]int{}, map[int]int{}, map[int]bool{}
	opened := read.openedTables()
	for _, glyph := range glyphs {
		last[glyph.table] = max(last[glyph.table], glyph.at.Page)
		if page, seen := first[glyph.row]; !seen || glyph.at.Page < page {
			first[glyph.row] = glyph.at.Page
		}
		if glyph.part == partFirstHead {
			names[glyph.table] = names[glyph.table] || glyph.named
		}
	}
	for _, glyph := range glyphs {
		again := glyph.at.Page > first[glyph.row]
		switch glyph.part {
		case partHead:
			again = again || opened[glyph.table] && (names[glyph.table] || !glyph.named)
		case partFoot:
			again = glyph.at.Page != last[glyph.table]
		default:
			again = false
		}
		if !again {
			continue
		}
		if glyph.at.Owner > 0 {
			found.Glyphs[glyph.at] = true
		}
		if glyph.formula > 0 {
			found.Formulas[[2]int{glyph.at.Page, glyph.formula}] = true
		}
	}
	return found, nil
}

// openedTables are the tables with a first head of their own, be it empty or a line.
func (b boxes) openedTables() map[int]bool {
	opened := map[int]bool{}
	for _, own := range b.entities {
		if own.Type == partFirstHead {
			opened[own.Parent] = true
		}
	}
	return opened
}

func readBoxes(tree io.Reader) (boxes, error) {
	read := boxes{map[int]entity{}, map[int]int{}, false}
	lines := bufio.NewReader(tree)
	for {
		line, err := lines.ReadString('\n')
		var own entity
		if strings.Contains(line, `"kind":"entity"`) && json.Unmarshal([]byte(line), &own) == nil {
			read.entities[own.ID] = own
			read.parts = read.parts || own.Type == partHead || own.Type == partFoot
			if own.Type == "cell" {
				read.cells[own.Parent]++
			}
		}
		if errors.Is(err, io.EOF) {
			return read, nil
		}
		if err != nil {
			return read, fmt.Errorf("read the boxes of the build: %w", err)
		}
	}
}

// glyphs are the glyphs in the parts of long tables.
func (b boxes) glyphs(records io.Reader) ([]partGlyph, error) {
	found := []partGlyph{}
	decoder := json.NewDecoder(records)
	for {
		var page struct {
			Page   int `json:"page"`
			Glyphs struct {
				Formula []int `json:"formula"`
				Owner   []int `json:"owner"`
				Slot    []int `json:"slot"`
				Box     []int `json:"box_entity"`
				Scope   []int `json:"scope_entity"`
			} `json:"glyphs"`
		}
		err := decoder.Decode(&page)
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read the glyph records: %w", err)
		}
		for index, scope := range page.Glyphs.Scope {
			part, ok := b.partOf(scope)
			if !ok {
				continue
			}
			row := b.rowOf(value(page.Glyphs.Box, index))
			found = append(found, partGlyph{at: Furniture{page.Page, value(page.Glyphs.Owner, index), value(page.Glyphs.Slot, index)},
				formula: value(page.Glyphs.Formula, index), part: part.Type, table: part.Parent, row: row, named: b.cells[row] > 1})
		}
	}
}

// partOf is the part of a long table a scope is in.
func (b boxes) partOf(scope int) (entity, bool) {
	for range len(b.entities) {
		own, ok := b.entities[scope]
		if !ok || strings.HasPrefix(own.Type, partPrefix) {
			return own, ok
		}
		scope = own.ScopeParent
	}
	return entity{}, false
}

// rowOf is the outermost row around a box: that of the long table itself.
func (b boxes) rowOf(box int) int {
	row := 0
	for range len(b.entities) {
		own, ok := b.entities[box]
		if !ok {
			break
		}
		if own.Type == "row" {
			row = own.ID
		}
		box = own.Parent
	}
	return row
}
