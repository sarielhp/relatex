package reading

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/notes"
)

// peekNode returns the next retained node, without advancing the reading.
func (e *Evidence) peekNode() (nodeKey, error) {
	if e.mathNext >= len(e.mathNodes) {
		return nodeKey{}, failure("Unexpected mathematics in reading stream")
	}
	return e.mathNodes[e.mathNext], nil
}

func sameNode(left, right nodeKey) bool {
	return equalValues(left[0], right[0]) && equalValues(left[1], right[1]) && equalValues(left[2], right[2])
}

func (e *Evidence) tableInsideFormula(item *FlowItem) {
	table := e.activeTable
	if !truthy(table) {
		table = e.pending.table
	}
	if table == nil {
		return
	}
	for _, row := range e.diagnostics {
		if row.Code == "table_inside_formula" && equalValues(row.Table, table) {
			return
		}
	}
	e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "table_inside_formula", Table: table, HasTable: true, Formula: item.Formula})
}

func (e *Evidence) observeMath(item *FlowItem, owner *FlowCandidate, page any) error {
	actual := nodeKey{item.Formula, item.Fragment, item.Position}
	skipped, err := e.skipUnreadMathNodes(actual)
	if err != nil {
		return err
	}
	e.markTagFormula(item)
	expected, err := e.peekNode()
	if err != nil {
		return err
	}
	e.mathNext++
	if !sameNode(expected, actual) {
		return failure("Reading math differs from retained math nodes: read formula %v fragment %v position %v, retained %v %v %v",
			actual[0], actual[1], actual[2], expected[0], expected[1], expected[2])
	}
	if e.pending != nil {
		e.pending.noteEnclosing(item)
	}
	if e.pending != nil && !equalValues(e.pending.formula, item.Formula) {
		// A reference printed in a formula set inside the open one (a tabular in $..$ whose cell
		// cites \ref) is a use of the open formula: its span belongs to the open formula's block.
		if err := e.readMathReference(item, e.pending); err != nil {
			return err
		}
		return e.absorbNestedMath(item)
	}
	if e.pending == nil {
		if err := e.startMath(item, owner, page); err != nil {
			return err
		}
		e.pending.noteEnclosing(item)
	}
	pending := e.pending
	if err := e.readMathReference(item, pending); err != nil {
		return err
	}
	pending.noteCall(item)
	// Citations typeset inside a formula (a table set in math) print in its MathML, unlinked.
	if !sameCitationPrint(pending.citation, item.Citation) && !pending.citationsUnlinked {
		pending.citationsUnlinked = true
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "citation_inside_math", Formula: item.Formula})
	}
	// A formula cannot cross the cells of a table outside it: a table it crosses is set
	// inside it (a tabular in an equation) and belongs to its MathML, not to the grid.
	if !equalValues(pending.cell, e.activeCell) {
		e.tableInsideFormula(item)
	}
	if !equalValues(pending.externalLink, item.ExternalLinkRaw) {
		return failure("External link changes within native formula")
	}
	pending.block.Pages = union(pending.block.Pages, page)
	pending.remaining -= 1 + int64(skipped)
	if pending.remaining != 0 {
		return nil
	}
	return e.finishPendingMath(pending)
}

func (e *Evidence) finishPendingMath(pending *pendingMath) error {
	e.mathIndex += 1 + len(pending.nested) + pending.foreign
	e.noteMergedTagRow(pending)
	if style, known := e.tagStyles[toS(pending.formula)]; known && pending.tag != nil {
		pending.tag.Style = style
	}
	if pending.hasMarker() {
		if err := e.markerMath(); err != nil {
			return err
		}
	}
	e.hostCalls(pending)
	if len(pending.references) > 0 {
		e.mathReferences = append(e.mathReferences, &MathReferenceEntry{Occurrence: pending.occurrence, Content: pending.references, math: pending.span})
		if pending.enclosing != nil {
			if e.enclosingLinks == nil {
				e.enclosingLinks = map[any]enclosingLink{}
			}
			e.enclosingLinks[pending.occurrence] = enclosingLink{reference: pending.enclosing, span: pending.span}
		}
	}
	e.pending = nil
	return nil
}

// noteMergedTagRow records a display formula whose mixed tag TeX set as part of the formula
// itself (books/0004 page 541: \tag{for $r = ...$} on the last align* row, inside a proof
// display the collector converts twice). No glyph of such a row is tag-marked (the shipped
// conversion's tag glyphs carry no mark, where plain text marks them and the trial conversion
// did), so the tag's math is no formula of its own beside the row: the finished MathML splices
// it into the row's label cell (mathml.MergeMixedTagFormulas at the document build). A
// tag-marked row's mixed tag keeps its tag formula, a formula of its own.
func (e *Evidence) noteMergedTagRow(pending *pendingMath) {
	if pending.block.Type != "display_math" {
		return
	}
	if _, tagged := e.taggedFormulaSet()[toS(pending.formula)]; tagged {
		return
	}
	source, err := e.formulaMathMLFor(pending.formula)
	if err != nil || !strings.Contains(source, mathml.TagFormulaClass) {
		return
	}
	if !mathml.HasMixedTagLabel(source) {
		return
	}
	if e.mergedTagRows == nil {
		e.mergedTagRows = map[string]int64{}
	}
	e.mergedTagRows[toS(pending.formula)] = asInt(pending.formula)
}

func (pending *pendingMath) hasMarker() bool {
	return truthy(pending.noteMark) || truthy(pending.noteNumber)
}

// sameCitationPrint reports whether a node of a formula prints in the citation the formula opened with:
// the same fields, or the same call without a link of its own (the brackets, comma and dash a
// superscript citation set in math prints around its numbers, in a formula the call did not open itself:
// the formula the cite package's [superscript] opens for its own numbers is read as text, each number
// linked, relatex-external-citations). One call and one link cover the whole formula, which takes the
// link of its first node.
func sameCitationPrint(first, node Citation) bool {
	if sameCitation(first, node) {
		return true
	}
	return truthy(first.Citation) && truthy(first.CitationLink) && equalValues(first.Citation, node.Citation) &&
		!truthy(node.CitationLink) && !truthy(node.BibliographyEntry) && !truthy(first.BibliographyEntry)
}

// noteCall remembers a footnote call the open formula holds (a \footnote after a matrix); a formula
// that is wholly one marker (\fnsymbol's \ensuremath) is the marker, handled by markerMath.
func (pending *pendingMath) noteCall(item *FlowItem) {
	if truthy(item.NoteMark) && !pending.hasMarker() {
		pending.calls = append(pending.calls, item.NoteMark)
	}
}

// hostCalls makes the block of a finished formula the host of the footnote calls it holds: their boxes
// are read as occurrences right after it (proseBlock).
func (e *Evidence) hostCalls(pending *pendingMath) {
	for _, note := range pending.calls {
		if e.callHosts == nil {
			e.callHosts = map[any]*Block{}
		}
		e.callHosts[note] = pending.block
	}
}

// noteEnclosing follows the reference each node of the open formula prints in: the formula lies
// wholly inside a reference's text while all of its nodes print in that one reference.
func (pending *pendingMath) noteEnclosing(item *FlowItem) {
	reference := item.Reference
	if !truthy(reference) || pending.read && !equalValues(pending.enclosing, reference) {
		reference = nil
	}
	pending.enclosing, pending.read = reference, true
}

func (e *Evidence) readMathReference(item *FlowItem, pending *pendingMath) error {
	if !truthy(item.Reference) {
		return nil
	}
	return e.recordMathReference(item, pending)
}

// recordMathReference: a reference printed inside a formula (an \eqref in its \text{}) is a
// reference span of that formula. The glyphs it covers carry their printed text, which is
// verified against the label's number like an ordinary reference. The inner and outer
// occurrences of a nested formula both read the same glyphs; one source use yields one span.
func (e *Evidence) recordMathReference(item *FlowItem, pending *pendingMath) error {
	reference := item.Reference
	if !item.HasText || item.Text == "" {
		// A piece of the reference that prints no text (the bar of an \overline linked by \hyperref inside
		// $...$) adds nothing to its span; the formula keeps it, and the span is made from the glyphs that print text.
		return nil
	}
	if position, seen := pending.referenceAt[reference]; seen {
		pending.references[position].Text += item.Text
		return nil
	}
	definition, ok := e.references.Get(reference)
	if !ok {
		return failure("Dangling reference execution")
	}
	e.referenceCnt++
	span := &Span{
		Type: "reference", ID: fmt.Sprintf("r%d", e.referenceCnt),
		Reference: reference, Text: item.Text, HasText: true, Target: definition.Target,
	}
	if pending.referenceAt == nil {
		pending.referenceAt = map[any]int{}
	}
	pending.referenceAt[reference] = len(pending.references)
	pending.references = append(pending.references, span)
	return nil
}

// markerMath: a footnote marker typeset as math (\fnsymbol's \ensuremath{\ast}) is the
// marker: its formula's text replaces the formula, whose occurrence is then not a formula
// of its own.
func (e *Evidence) markerMath() error {
	pending := e.pending
	items := pending.block.Content
	index := -1
	for position := range slices.Backward(items) {
		if items[position] == pending.span {
			index = position
			break
		}
	}
	if index < 0 || index != len(items)-1 {
		return failure("Footnote marker formula moved")
	}
	pending.block.Content = items[:len(items)-1]
	payload, err := e.formulaMathMLFor(pending.formula)
	if err != nil {
		return err
	}
	text := notes.RemoveSpace(notes.MathMLText(payload))
	if err := e.appendNoteMarker(pending.block, &FlowItem{
		NoteMark: pending.noteMark, NoteNumber: pending.noteNumber,
		Text: text, HasText: true, Space: "", HasSpace: true,
	}); err != nil {
		return err
	}
	e.nestedMath = append(e.nestedMath, pending.occurrence)
	return nil
}

func (e *Evidence) formulaMathMLFor(formula any) (string, error) {
	if e.formulaMathML == nil {
		e.formulaMathML = map[any]string{}
		for _, record := range e.input.Maths {
			e.formulaMathML[record.Formula] = record.MathML
		}
	}
	body, ok := e.formulaMathML[formula]
	if !ok {
		return "", missingIdentity(formula)
	}
	return body, nil
}

func (e *Evidence) occurrence(index int) (RetentionOccurrence, error) {
	if index < 0 || index >= len(e.retention.Occurrences) {
		return RetentionOccurrence{}, failure("index out of range: %d", index)
	}
	return e.retention.Occurrences[index], nil
}

func (e *Evidence) formulaNodes(occurrence RetentionOccurrence) (int64, error) {
	total := int64(0)
	for _, id := range occurrence.Fragments {
		fragment, ok := e.fragments.Get(id)
		if !ok {
			return 0, missingIdentity(id)
		}
		total += fragment.Nodes
	}
	return total, nil
}

// absorbNestedMath: a formula printed inside an open formula (math inside its \text{}) is
// part of the outer formula's reading. Its occurrence started after the outer one, so it
// follows it in the retained order and is consumed with it.
func (e *Evidence) absorbNestedMath(item *FlowItem) error {
	nested := e.pending.nested
	formula := item.Formula
	if _, ok := nested[formula]; !ok {
		occurrence, err := e.occurrence(e.mathIndex + 1 + len(nested) + e.pending.foreign)
		if err != nil {
			return err
		}
		if !equalValues(occurrence.Formula, formula) {
			return failure("Reading formula identity mismatch")
		}
		nodes, err := e.formulaNodes(occurrence)
		if err != nil {
			return err
		}
		nested[formula] = nodes
		e.nestedMath = append(e.nestedMath, occurrence.ID)
	}
	nested[formula]--
	if nested[formula] < 0 {
		return failure("Nested formula exceeds its retained nodes")
	}
	return nil
}

// skipUnreadMathNodes: a retained formula node the flow did not read (a glyph of a table set
// in math) is still in the formula's MathML; the reading continues at the next node of the
// same fragment.
func (e *Evidence) skipUnreadMathNodes(actual nodeKey) (int, error) {
	skipped := 0
	for {
		expected, err := e.peekNode()
		if err != nil {
			return 0, err
		}
		if sameNode(expected, actual) || !equalValues(expected[0], actual[0]) || !equalValues(expected[1], actual[1]) {
			break
		}
		before, err := orderedNumbers(expected[2], actual[2])
		if err != nil {
			return 0, err
		}
		if !before {
			break
		}
		e.mathNext++
		skipped++
	}
	if skipped > 0 {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unread_math_nodes", Formula: actual[0], Nodes: int64(skipped), HasNodes: true})
	}
	return skipped, nil
}

// recordedSpaceBefore fills an item's space from the one an enclosing box recorded ahead of it
// (math_space) when its own flow knows none: a formula's first glyph (spaceBeforeMath) or the glyph
// of a text box read again (\textsuperscript in a cell), whose space the reading puts before its text.
func (e *Evidence) recordedSpaceBefore(item *FlowItem, owner *FlowCandidate) {
	if item.Space == "" {
		item.Space = e.mathSpace[ruleKey{owner.Owner, e.activeSlot}]
	}
}

// spaceBeforeMath is the word space ahead of the formula at the active slot: its own item's, else the
// one the box that reads the formula again recorded (math_space), as in a one-line caption.
func (e *Evidence) spaceBeforeMath(item *FlowItem, owner *FlowCandidate) string {
	if item.Space != "" {
		return item.Space
	}
	return e.mathSpace[ruleKey{owner.Owner, e.activeSlot}]
}

func (e *Evidence) startMath(item *FlowItem, owner *FlowCandidate, page any) error {
	occurrence, err := e.occurrence(e.mathIndex)
	if err != nil {
		return err
	}
	if !equalValues(occurrence.Formula, item.Formula) {
		return failure("Reading formula identity mismatch")
	}
	definition, ok := e.formulas.Get(item.Formula)
	if !ok {
		return missingIdentity(item.Formula)
	}
	display := definition.Display
	var block *Block
	// An IEEEeqnarray cell is an inline formula TeX set in a display (cellrows.go): its row is
	// a display block, and its span is displayed though its own MathML is inline.
	cell := false
	if display {
		block, err = e.multlineContinuation(item, owner, page, occurrence.ID)
		if err != nil {
			return err
		}
		if block == nil {
			block = e.newBlock("display_math", owner, page)
		}
	} else if cellBlock := e.cellRowBlock(item, owner, page, occurrence.ID); cellBlock != nil {
		block, cell = cellBlock, true
	} else {
		block = e.inlineMathBlock(owner, page)
	}
	if space := e.spaceBeforeMath(item, owner); !display && space != "" {
		if err = e.appendText(block, &FlowItem{Citation: item.Citation, Text: space, HasText: true, Space: "", HasSpace: true}, spanPaint{}, e.ownerStyles[owner.Owner]); err != nil {
			return err
		}
	}
	span := &Span{Type: "math", Occurrence: occurrence.ID, Formula: item.Formula, Citation: item.Citation, Display: cell}
	if item.HasExternalLink {
		span.ExternalLink, span.HasExternalLink = item.ExternalLinkRaw, true
	}
	push(block, e.rememberTableSpan(span))
	e.declareTabularray(item, page)
	nodes, err := e.formulaNodes(occurrence)
	if err != nil {
		return err
	}
	e.pending = &pendingMath{
		block: block, remaining: nodes, citation: item.Citation,
		cell: e.activeCell, table: e.activeTable, externalLink: item.ExternalLinkRaw,
		formula: item.Formula, nested: map[any]int64{}, span: lastSpan(block),
		occurrence: occurrence.ID, noteMark: item.NoteMark, noteNumber: item.NoteNumber,
	}
	if tag := e.displayTag(item.Formula); display && tag != "" {
		e.pending.tag = e.tagSpan(tag, item.Formula)
		push(block, e.pending.tag)
	}
	return nil
}

// inlineMathBlock: a formula an hbox holds (a one-line caption typeset in a box) is observed
// as an owner of its own between two runs of the hbox: it belongs to the hbox's open block,
// which the hbox resumes after it.
func (e *Evidence) inlineMathBlock(owner *FlowCandidate, page any) *Block {
	part := e.readingPartition(owner)
	last, key := e.lastBlocks[part], e.lastKeys[part]
	if last == nil || owner.Group != "math" || last.Type == "display_math" ||
		!equalValues(last.Entity, owner.Entity) {
		return e.proseBlock(owner, page)
	}
	host, found := e.owners.Get(key.owner)
	progress, _ := e.ownerProgress.Get(key.owner)
	if !found || host.Group != "hbox" || (progress >= int64(len(host.Items)) && !e.insideReadAgainBox(owner)) {
		return e.proseBlock(owner, page)
	}
	last.Pages = union(last.Pages, page)
	return last
}

// insideReadAgainBox: the box that reads this formula again recorded it (math_space), so the formula
// is inside the box even when it is the box's last item and the box has no text left to read ("inside $S_j$").
func (e *Evidence) insideReadAgainBox(owner *FlowCandidate) bool {
	_, ok := e.mathSpace[ruleKey{owner.Owner, e.activeSlot}]
	return ok
}

// displayTag is the printed number a flush-left display carries inside its formula, which reads
// as a text span after the formula (mathml.SplitEquationTag).
func (e *Evidence) displayTag(formula any) string {
	if e.payloads == nil {
		e.payloads = map[string]string{}
		for _, record := range e.input.Maths {
			key := toS(record.Formula)
			if _, seen := e.payloads[key]; !seen {
				e.payloads[key] = record.MathML
			}
		}
	}
	_, tagged := e.taggedFormulaSet()[toS(formula)]
	_, tag := mathml.SplitEquationTag(e.payloads[toS(formula)], tagged)
	return tag
}

func (e *Evidence) finishCoverage() error {
	if e.mathIndex != len(e.retention.Occurrences) || e.pending != nil || e.foreignPending != nil {
		return failure("Missing mathematics in reading stream")
	}
	e.ownerProgress.Each(func(id any, last int64) {
		owner, _ := e.owners.Get(id)
		size := int64(len(owner.Items))
		if owner.Group != "paragraph" || last == size || e.neverShipped(owner, last+1, size) {
			return
		}
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "incomplete_reading_paragraph", Owner: id})
	})
	return nil
}

// foreignToOpenFormula: a formula broken across a page or column break stays open while the page ships a float set
// at its top: that flow, set neither inside the formula nor around it (the print tree, areas.Formulas.Foreign), is no
// \text{} of the formula. Without the tree (or for a formula the tree does not place) no flow is foreign: the open
// formula reads on (declared, formula_membership_untreed).
func (e *Evidence) foreignToOpenFormula(owner *FlowCandidate) bool {
	if e.pending == nil {
		return false
	}
	foreign, known := e.formulaTree.Foreign(asInt(e.pending.formula), asInt(owner.Entity))
	return known && foreign
}

// foreignFlowOf is the flow a foreign owner reads in: the float its context was set in (the floats area), else its
// context.
func (e *Evidence) foreignFlowOf(owner *FlowCandidate) any {
	context := asInt(owner.Entity)
	if float, ok := e.floatTree.FloatOf(context); ok && float != 0 && !e.floatTree.IsFloat(context) {
		return float
	}
	return context
}

// besideOpenFormula: the foreign flow reads on its own, its formulas after the open
// formula's own occurrences; the open formula then resumes, counting the occurrences the
// foreign flow used. A formula of the foreign flow that a line break leaves open (an inline
// formula over two lines of a float's text) waits for the flow's next line, read beside the
// same open formula; the open formula resumes its own reading only after that one closed. Only
// a flow of the float (else the context) that left it open resumes it: another flow between its
// lines is refused.
func (e *Evidence) besideOpenFormula(flow any, read func() error) error {
	if e.foreignPending != nil && !equalValues(e.foreignFlow, flow) {
		return failure("Formula left open inside a flow beside an open formula")
	}
	suspended := e.pending
	base := e.mathIndex
	first := base + 1 + len(suspended.nested) + suspended.foreign
	e.pending, e.foreignPending = e.foreignPending, nil
	e.mathIndex = first
	if err := read(); err != nil {
		return err
	}
	e.foreignPending, e.foreignFlow = e.pending, flow
	suspended.foreign += e.mathIndex - first
	e.mathIndex = base
	e.pending = suspended
	return nil
}

// declareUntreedFormulas: a stream with formulas and no print tree (a build without the tree file) cannot place
// them: a multline the collector finished in parts reads as several displays, an unlabelled gather row has no row
// of its own, a label names the row it recorded, a flow beside an open formula is read into it. Declared once
// (formula_membership_untreed, math.untreed), never a failure.
func (e *Evidence) declareUntreedFormulas() {
	if e.formulaTree.Treed() || e.formulas.Len() == 0 {
		return
	}
	e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "formula_membership_untreed", Formulas: int64(e.formulas.Len()), HasForms: true})
}
