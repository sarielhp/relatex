package reading

import "strings"

// tabularrayEnvironments are tabularray's table environments. tabularray builds its cells as boxes inside a
// formula (`$\vcenter{..}$`), never with \halign. The collector declares the cells of a plain tblr's final build
// (tex/relatex-rich-tables.sty), so that formula is layout and the table a grid; a nested tblr, a longtblr and a
// talltblr record no rich_table cell, row or presence: the whole table is one formula whose
// MathML is the boxes' positioned layout.
var tabularrayEnvironments = map[string]bool{"tblr": true, "longtblr": true, "talltblr": true}

// tabularrayLines are the formulas that are a tabularray table TeX set as one formula, with their source line,
// by formula id: the math record names a tabularray environment and its MathML is a positioned layout
// (`voffset`, papers/0146) or a stack of text rows (`mtable` of `mtext`, papers6/0290). A formula set in a cell
// is nested in the table's formula and never opens one of its own. Built once.
func (e *Evidence) tabularrayLines() map[string]int64 {
	if e.tabularray != nil {
		return e.tabularray
	}
	e.tabularray = map[string]int64{}
	for _, record := range e.input.Maths {
		if tabularrayEnvironments[record.SourceEnv] && (strings.Contains(record.MathML, "voffset=") || strings.Contains(record.MathML, "<mtable")) {
			e.tabularray[toS(record.Formula)] = asInt(record.SourceLine)
		}
	}
	return e.tabularray
}

// declareTabularray declares a tabularray table read as one formula (decision 196: a loss names itself): the
// table has no grid, its cell formulas are parts of its MathML. A tblr whose cells the collector records is no formula
// and is not declared.
func (e *Evidence) declareTabularray(item *FlowItem, page any) {
	line, ok := e.tabularrayLines()[toS(item.Formula)]
	if !ok {
		return
	}
	e.diagnostics = append(e.diagnostics, &Diagnostic{
		Code: "tabularray_formula", Formula: item.Formula,
		Page: page, HasPage: true, Line: line, HasLine: true,
	})
}
