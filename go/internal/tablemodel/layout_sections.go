package tablemodel

import (
	"fmt"
	"slices"
	"sort"

	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

var sectionRoles = []string{"caption", "first_head", "repeat_head", "body", "repeat_foot", "last_foot"}

// NewSections builds canonical table sections from layout, pairing first and continuation variants.
func NewSections(layout *Layout) (*Sections, error) {
	s := &Sections{layout: layout, sections: map[string][]int64{}}
	rows := layout.Model.Rows
	if layout.Model.Data.HasSections {
		for role, indices := range layout.Model.Data.Sections {
			s.sections[role] = slices.Clone(indices)
		}
	} else {
		body := make([]int64, len(rows))
		for index := range rows {
			body[index] = int64(index)
		}
		s.sections["body"] = body
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	for _, row := range s.indices("caption") {
		s.Captions = append(s.Captions, rows[row]...)
	}
	first, repeat := s.indices("first_head"), s.indices("repeat_head")
	s.RepeatHead = len(repeat) > 0
	if len(first) == 0 {
		first = repeat
	}
	if len(repeat) == 0 {
		repeat = first
	}
	if err := s.addVariants(first, repeat, "header"); err != nil {
		return nil, err
	}
	if err := s.addBody(); err != nil {
		return nil, err
	}
	continuation, last := s.indices("repeat_foot"), s.indices("last_foot")
	s.RepeatFoot = len(continuation) > 0
	if len(last) == 0 {
		last = continuation
	}
	if len(continuation) == 0 {
		continuation = last
	}
	if err := s.addVariants(continuation, last, "footer"); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Sections) indices(role string) []int64 { return s.sections[role] }

func (s *Sections) validate() error {
	all := []int64{}
	for role, indices := range s.sections {
		if !slices.Contains(sectionRoles, role) {
			return stagefail.Failure{Message: "Unknown table section role"}
		}
		all = append(all, indices...)
	}
	slices.Sort(all)
	expected := make([]int64, len(s.layout.Model.Rows))
	for index := range expected {
		expected[index] = int64(index)
	}
	if !slices.Equal(all, expected) {
		return stagefail.Failure{Message: "Table sections overlap or omit logical rows"}
	}
	for _, indices := range s.sections {
		sorted := slices.Compact(slices.Sorted(slices.Values(indices)))
		if !slices.Equal(sorted, indices) {
			return stagefail.Failure{Message: "Unordered table section rows"}
		}
	}
	return nil
}

type shapeKey struct{ offset, column, rowspan, colspan int64 }

type shapeEntry struct {
	key  shapeKey
	cell *Cell
}

func (s *Sections) shape(rows []int64) ([]shapeEntry, error) {
	result := []shapeEntry{}
	for offset, row := range rows {
		for _, cell := range s.layout.Model.Rows[row] {
			rowspan := cell.Rowspan
			for step := range rowspan {
				index := int64(offset) + step
				if index >= int64(len(rows)) || rows[index] != row+step {
					return nil, stagefail.Failure{Message: fmt.Sprintf("Cell %s crosses a table section boundary", cell.ID)}
				}
			}
			result = append(result, shapeEntry{shapeKey{int64(offset), cell.Column, rowspan, cell.Colspan}, cell})
		}
	}
	return result, nil
}

func sortedKeys(entries []shapeEntry) []shapeKey {
	keys := make([]shapeKey, 0, len(entries))
	for _, entry := range entries {
		keys = append(keys, entry.key)
	}
	sort.Slice(keys, func(a, b int) bool {
		x, y := keys[a], keys[b]
		return x.offset < y.offset || x.offset == y.offset && (x.column < y.column || x.column == y.column &&
			(x.rowspan < y.rowspan || x.rowspan == y.rowspan && x.colspan < y.colspan))
	})
	return keys
}

func (s *Sections) addVariants(primary, alternate []int64, section string) error {
	if len(primary) == 0 && len(alternate) == 0 {
		return nil
	}
	if len(primary) != len(alternate) {
		return stagefail.Failure{Message: "First/repeated table sections have differing row counts"}
	}
	before, err := s.shape(primary)
	if err != nil {
		return err
	}
	after, err := s.shape(alternate)
	if err != nil {
		return err
	}
	if !slices.Equal(sortedKeys(before), sortedKeys(after)) {
		return stagefail.Failure{Message: "First/repeated table sections have incompatible cell spans"}
	}
	offset := len(s.Heights)
	for index := range primary {
		s.Heights = append(s.Heights, rubynum.Maximum(s.layout.RowHeights[primary[index]], s.layout.RowHeights[alternate[index]]))
	}
	alternates := map[shapeKey]*Cell{}
	for _, entry := range after {
		alternates[entry.key] = entry.cell
	}
	for _, entry := range before {
		s.Cells = append(s.Cells, SectionCell{Cell: entry.cell, Alternate: alternates[entry.key], Row: offset + int(entry.key.offset), Section: section})
	}
	return nil
}

func (s *Sections) addBody() error {
	rows := s.indices("body")
	offset := len(s.Heights)
	for _, row := range rows {
		s.Heights = append(s.Heights, s.layout.RowHeights[row])
	}
	entries, err := s.shape(rows)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		first := entry.key.offset == 0 && entry.cell.Column == 0
		last := entry.key.offset+entry.cell.Rowspan == int64(len(rows)) && entry.cell.Column == 0
		s.Cells = append(s.Cells, SectionCell{Cell: entry.cell, Row: offset + int(entry.key.offset), Section: "body", First: first, Last: last})
	}
	if len(rows) == 0 && (len(s.indices("repeat_head")) > 0 || len(s.indices("repeat_foot")) > 0) {
		return stagefail.Failure{Message: "Repeated table sections need body location anchors"}
	}
	return nil
}
