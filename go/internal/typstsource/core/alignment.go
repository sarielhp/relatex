package core

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// alignFamilyEnvironments are the environments whose rows LaTeX numbers one by one.
var alignFamilyEnvironments = alignFamilySet()

func alignFamilySet() map[string]bool {
	set := map[string]bool{}
	names := "align align* aligned alignedat alignat alignat* flalign flalign* gather gather* gathered multline multline* eqnarray eqnarray* split"
	for name := range strings.FieldsSeq(names) {
		set[name] = true
	}
	return set
}

// AlignmentGroup is the consecutive sibling displays of one alignment environment
// instance (the same semantics entity), starting at node: an align recorded as one
// display per row (papers/0060, papers2/0252).
func (c *Ctx) AlignmentGroup(node *paperdoc.Node) []*paperdoc.Node {
	if node.Type != "display_math" || node.Semantics == nil {
		return nil
	}
	entity, ok := markup.SemanticsEntity(node.Semantics)
	if !ok || !alignFamilyEnvironments[strtext.PtrText(node.Semantics.Environment)] {
		return nil
	}
	parentID, ok := c.Parents.ID(node.ID)
	if !ok {
		return nil
	}
	parent := c.Node(parentID)
	if parent == nil {
		return nil
	}
	at := slices.Index(parent.Children, node.ID)
	if at < 0 {
		return nil
	}
	group := []*paperdoc.Node{node}
	// A follower consumed by an earlier pass's merge (the writer renders twice)
	// still belongs to the group; within one pass its own render is skipped by
	// the consumed check in renderKind.
	for _, id := range parent.Children[at+1:] {
		sibling := c.Node(id)
		if sibling == nil || sibling.Type != "display_math" || sibling.Semantics == nil {
			break
		}
		other, ok := markup.SemanticsEntity(sibling.Semantics)
		if !ok || other != entity || strtext.PtrText(sibling.Semantics.Environment) != strtext.PtrText(node.Semantics.Environment) {
			break
		}
		group = append(group, sibling)
	}
	return group
}

// BrokenInPrint reports whether LaTeX broke a display across pages: the formulas of the group's
// displays (one alignment, or one display) have glyphs on more than one page of the print PDF
// (the glyph owners; case 20261216-tall-display, papers/0060's aligns under \allowdisplaybreaks).
// A display LaTeX set whole on one page is not, nor is any display of a build without glyph
// owners. A break between the columns of one page is not seen.
func (c *Ctx) BrokenInPrint(group []*paperdoc.Node) bool {
	if c.Page.Printed == nil {
		return false
	}
	first := 0
	for _, display := range group {
		at := c.DisplayFormula(display.Content)
		if at < 0 || display.Content[at].Node == nil {
			continue
		}
		for _, page := range c.Page.Printed.Of(*display.Content[at].Node) {
			if first == 0 {
				first = page
			} else if page != first {
				return true
			}
		}
	}
	return false
}
