package core

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// MathRows parses an aligned display's MathML rows, recovering a stage failure
// into a loss so an unsupported inner element degrades instead of aborting export.
func (c *Ctx) MathRows(nodeID, mathml string) (cells [][]string, ok bool) {
	if !c.withoutLoss(nodeID, func() { cells, ok = c.Math.Rows(mathml) }) {
		return nil, false
	}
	c.LeftOut(nodeID)
	return cells, ok
}

// LabelForms is a formula's equation-label cells as Typst writes them (typstmath.LabelForms); none when one of them holds something Typst
// cannot express, a recorded loss: its tag is then printed as text.
func (c *Ctx) LabelForms(nodeID, mathml string) (forms []string) {
	if !c.withoutLoss(nodeID, func() { forms = c.Math.LabelForms(mathml) }) {
		return nil
	}
	return forms
}

// withoutLoss runs a step of the math writer. False when the formula holds something Typst cannot express, which is recorded as a loss.
func (c *Ctx) withoutLoss(nodeID string, step func()) (whole bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			message, isLoss := markup.RecoverLoss(recovered)
			if !isLoss {
				panic(recovered)
			}
			c.Losses.Lose(nodeID, message)
			whole = false
		}
	}()
	step()
	return true
}

// MergedRows is one display's printed cells row by row, its recorded math rows and the index of
// its formula among its spans: what a merged display (blocks.mergedDisplay) prints. False when the
// formula or its rows are not there one by one.
func (c *Ctx) MergedRows(display *paperdoc.Node) ([][]string, []*paperdoc.Node, int, bool) {
	index := c.DisplayFormula(display.Content)
	if index < 0 {
		return nil, nil, 0, false
	}
	math := c.Node(markup.ReqStr(display.Content[index].Node, "node"))
	if math == nil {
		return nil, nil, 0, false
	}
	mathRows := []*paperdoc.Node{}
	for _, id := range math.Children {
		if child := c.Node(id); child != nil && child.Type == "math_row" {
			mathRows = append(mathRows, child)
		}
	}
	cells, ok := c.MathRows(math.ID, c.Math.WithPictures(math.ID, markup.ReqStr(math.MathML, "mathml")))
	if !ok || len(cells) == 0 || len(cells) != len(mathRows) {
		return nil, nil, 0, false
	}
	return cells, mathRows, index, true
}

// GroupBreaks reports whether a merged display of group breaks across pages in Typst: LaTeX broke
// it across pages (BrokenInPrint) and it stands outside a float, a table and a note (LaTeX breaks
// none there, and a breakable block inside a page float crashes Typst 0.15.1).
func (c *Ctx) GroupBreaks(env Env, group []*paperdoc.Node) bool {
	return env.FloatDepth == 0 && env.TableDepth == 0 && env.NoteDepth == 0 && c.BrokenInPrint(group)
}

// DisplayBreaks is GroupBreaks for the display node as blocks.Display prints it: its alignment
// group when that merges, else the display alone when it merges (more than one numbered row), else
// it does not break (an Equation is kept as before). The lead-in before it (blocks.StickyLeadIn)
// and the proof around it (theorems.displayRowsTall) read the same answer.
func (c *Ctx) DisplayBreaks(env Env, node *paperdoc.Node) bool {
	if group := c.AlignmentGroup(node); len(group) > 1 && c.merges(group) {
		return c.GroupBreaks(env, group)
	}
	single := []*paperdoc.Node{node}
	if !c.merges(single) || !c.numberedRows(node) {
		return false
	}
	return c.GroupBreaks(env, single)
}

// merges: every display of group gives its rows one by one.
func (c *Ctx) merges(group []*paperdoc.Node) bool {
	for _, display := range group {
		if _, _, _, ok := c.MergedRows(display); !ok {
			return false
		}
	}
	return true
}

// numberedRows: the display's formula has more than one row with a tag (blocks.Display merges such
// a display alone).
func (c *Ctx) numberedRows(node *paperdoc.Node) bool {
	_, rows, _, _ := c.MergedRows(node)
	tagged := 0
	for _, row := range rows {
		if strtext.Strip(strtext.PtrText(row.Tag)) != "" {
			tagged++
		}
	}
	return tagged > 1
}
