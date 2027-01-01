package tablemodel

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// printedHeaderCases are tables of the papers (named in the comments), in small, with the header cells a reader of the
// printed page sees in them (judged by eye, 2026-12-27; decision 186, amendment 2).
func printedHeaderCases() []headerCase {
	number := func(texts ...string) []cell {
		cells := make([]cell, len(texts))
		for index, text := range texts {
			cells[index].Text = text
		}
		return cells
	}
	booktabs := func(head, count int) []rule {
		return append(horizontal(tablefixture.Heavy, 0, count), horizontal(tablefixture.Light, head)...)
	}
	passage := strings.Repeat("Employed hand-crafted rules to extract feature vectors. ", 4)
	return []headerCase{
		// papers2/0425: the names of the data set, the tracker and the training set stand under an empty corner of three columns.
		{name: "corner_of_two_columns", rows: [][]cell{
			{{}, {}, {Text: "MOTA"}, {Text: "IDs"}},
			{{Text: "MOT17", Rowspan: 2}, {Text: "Plain"}, {Text: "61.8"}, {Text: "5558"}},
			number("Ours", "62.9", "4332"),
		}, rules: booktabs(1, 3), headerRows: []int{0}, rowSource: HeaderBooktabs, headerColumns: []int{0, 1}, columnSource: HeaderFirstColumnCorner},
		// papers5/1187: a row label that spans both columns of the corner.
		{name: "corner_with_a_spanning_row_label", rows: [][]cell{
			{{}, {}, {Text: "Eco-HAB"}, {Text: "SLEAP"}},
			{{Text: "Data acquisition", Colspan: 2}, {Text: "yes"}, {Text: "no"}},
			{{Text: "Tracking", Rowspan: 2}, {Text: "Video"}, {Text: "no"}, {Text: "yes"}},
			number("RFID", "yes", "no"),
		}, rules: booktabs(1, 4), headerRows: []int{0}, rowSource: HeaderBooktabs, headerColumns: []int{0, 1}, columnSource: HeaderFirstColumnCorner},
		// A column of numbers whose head is empty is data.
		{name: "corner_over_numbers", rows: [][]cell{{{}, {Text: "Yes"}, {Text: "No"}}, number("1", "a", "b"), number("2", "c", "d")},
			rules: booktabs(1, 3), headerRows: []int{0}, rowSource: HeaderBooktabs},
		// papers4/0991, table 2: one label beside the corner, every row ruled.
		{name: "corner_beside_one_label", rows: [][]cell{{{}, {Text: "Mean Square Error"}}, number("caricNet-Vertex", "274.0"), number("caricNet", "245.1"),
			number("caricNet-side", "60.1")}, rules: append(horizontal(tablefixture.Array, 0, 1, 2, 3, 4), vertical(0, 1, 2)...),
			headerRows: []int{0}, rowSource: HeaderCorner, headerColumns: []int{0}, columnSource: HeaderFirstColumnCorner},
		{name: "corner_beside_one_word", rows: [][]cell{{{}, {Text: "a first line"}}, number("name", "words"), number("other", "words")}},
		// papers4/0999, table 2: the rule lies between the ranges and the types, and a p-value stands for both types.
		{name: "ruled_group_head_over_shared_numbers", rows: [][]cell{
			{{}, {Text: "z<1", Colspan: 2}, {Text: "z>1", Colspan: 2}},
			{{}, {Text: "type 1"}, {Text: "type 2"}, {Text: "type 1"}, {Text: "type 2"}},
			number("log SFR", "1.60", "0.76", "2.16", "1.86"),
			{{Text: "p-value"}, {Text: "0.03", Colspan: 2}, {Text: "0.08", Colspan: 2}},
		}, rules: horizontal(tablefixture.Array, 0, 1, 4), headerRows: []int{0, 1}, rowSource: HeaderRule,
			headerColumns: []int{0}, columnSource: HeaderFirstColumnCorner},
		// papers4/0999, table 3: a row of narrower ranges lies between.
		{name: "ruled_group_head_of_three_rows", rows: [][]cell{
			{{}, {Text: "z<1", Colspan: 4}},
			{{}, {Text: "faint", Colspan: 2}, {Text: "bright", Colspan: 2}},
			{{}, {Text: "type 1"}, {Text: "type 2"}, {Text: "type 1"}, {Text: "type 2"}},
			number("log SFR", "1.60", "0.76", "2.16", "1.86"),
			number("log M", "10.60", "10.76", "11.16", "11.86"),
		}, rules: horizontal(tablefixture.Array, 0, 1, 5), headerRows: []int{0, 1, 2}, rowSource: HeaderRule,
			headerColumns: []int{0}, columnSource: HeaderFirstColumnCorner},
		// Numbers right under a group, in a row that has a name under the own label of its column, are the first row of the body.
		{name: "group_head_right_over_the_body", rows: [][]cell{
			{{Text: "Day"}, {Text: "Replicates", Colspan: 2}, {Text: "Mean"}},
			number("Monday", "2", "4", "3"),
			number("Tuesday", "4", "6", "5"),
		}, headerRows: []int{0}, rowSource: HeaderSpan, headerColumns: []int{0}, columnSource: HeaderFirstColumnInferred},
		// The same numbers under a corner are labels: the years of a group.
		{name: "group_head_over_years", rows: [][]cell{
			{{}, {Text: "Exports", Colspan: 2}, {}},
			number("Country", "2019", "2020", "Mean"),
			number("France", "4", "6", "5"),
			number("Spain", "5", "7", "6"),
		}, headerRows: []int{0, 1}, rowSource: HeaderSpan, headerColumns: []int{0}, columnSource: HeaderFirstColumnInferred},
		// papers4/0999, table 4: the labels under the ranges are formulas (<10^23), the last row is blank.
		{name: "group_head_over_formula_labels", rows: [][]cell{
			{{}, {Text: "z<1", Colspan: 2}},
			{{Text: "log N"}, {Math: true}, {Math: true}},
			number("log SFR", "1.60", "0.76"),
			number("log M", "10.60", "10.76"),
			make([]cell, 3),
		}, headerRows: []int{0, 1}, rowSource: HeaderSpan, headerColumns: []int{0}, columnSource: HeaderFirstColumnInferred},
		// papers4/1014, table 2: formulas head the pairs of columns.
		{name: "formula_group_headings", rows: [][]cell{
			{{}, {Math: true, Colspan: 2}, {Math: true, Colspan: 2}},
			number("", "Alg. 2", "Alg. 17", "Alg. 2", "Alg. 17"),
			number("500", "0.0018", "0.0095", "0.0021", "0.0099"),
			number("1000", "0.0029", "0.0324", "0.0033", "0.0321"),
		}, headerRows: []int{0, 1}, rowSource: HeaderSpan},
		// papers3/0830: a row of formulas over rows of formulas is a row of the body.
		{name: "group_head_over_formula_body", rows: [][]cell{
			{{Text: "State"}, {Text: "Couplings", Colspan: 2}},
			{{Math: true}, {Math: true}, {Math: true}}, {{Math: true}, {Math: true}, {Math: true}}, {{Math: true}, {Math: true}, {Math: true}},
		}, rules: booktabs(1, 4), headerRows: []int{0}, rowSource: HeaderBooktabs},
		// papers4/0999, table 1: thin spaces divide the thousands.
		{name: "numbers_with_thin_spaces", rows: [][]cell{number("field", "type 1", "type 2"), number("eFEDS", "2\u2009696", "1\u2009147"),
			number("COSMOS", "3\u2009353", "1\u2009116")}, rules: horizontal(tablefixture.Array, 0, 1, 2, 3),
			headerRows: []int{0}, rowSource: HeaderNumeric, headerColumns: []int{0}, columnSource: HeaderFirstColumnInferred},
		// papers/0069, table 1: a list of names and values, divided by rules.
		{name: "ruled_list_of_pairs", rows: [][]cell{number("Project code", "31_072"), number("Observation date", "26 Feb 2017"), number("", "27 Mar 2017"),
			number("Bandwidth", "400 MHz"), number("Channels", "2048"), number("Correlations", "RR RL")},
			rules: append(double(0), horizontal(tablefixture.Array, 3, 6)...), headerColumns: []int{0}, columnSource: HeaderFirstColumnPairs},
		// papers2/0309, table 1: two columns of passages with a rule between them.
		{name: "two_columns_of_passages", rows: [][]cell{number("Rules", "Computational"), number(passage, passage), number(passage, passage)},
			rules: append(booktabs(1, 3), vertical(1)...), headerRows: []int{0}, rowSource: HeaderBooktabs},
		// papers3/0640: a bold title over a bold row of labels.
		{name: "bold_title_over_bold_labels", rows: emboldenRow(emboldenRow(titled(plain(3, 3)), 0), 1), headerRows: []int{0, 1}, rowSource: HeaderBold},
		// papers6/0538, table 2: a list of symbols under the names of its columns.
		{name: "words_over_a_column_of_formulas", rows: [][]cell{number("amplitude", "units", "Description"),
			{{Math: true}, {Text: "mm"}, {Text: "imposed"}}, {{Math: true}, {Text: "mm"}, {Text: "averaged"}}}, headerRows: []int{0}, rowSource: HeaderInferred},
	}
}

// A table set in a cell under a line that names it is a panel of an arrangement (papers4/1086, figure 3); a stacked label is not.
func TestTitledTableIsAPanel(t *testing.T) {
	arrangement := func(rows, columns int64) map[string]any {
		nested := func() map[string]any {
			return map[string]any{"type": "table_grid", "grid": map[string]any{"row_count": rows, "column_count": columns, "cells": []any{}}}
		}
		grid := panelCells([]string{"", ""}, []string{"t", "t"})
		cells := grid["cells"].([]any)
		cells[0].(map[string]any)["content"] = []any{nested()}
		cells[1].(map[string]any)["content"] = []any{map[string]any{"type": "text", "text": "Reduced table"}, nested()}
		return grid
	}
	if !PresumedLayout(testGrid(t, arrangement(3, 3))) {
		t.Fatal("two tables over their captions are no layout")
	}
	if PresumedLayout(testGrid(t, arrangement(3, 1))) {
		t.Fatal("a stacked label beside words makes a layout")
	}
}
