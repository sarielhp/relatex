package reading

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// The items of a reading partition: how each flow item becomes a span of its block.

func (e *Evidence) observeItem(item *FlowItem, owner *FlowCandidate, page any) error {
	if err := e.validateExternalLink(item, owner); err != nil {
		return err
	}
	e.dropRunInMark(item)
	e.dropRunInReference(item)
	if item.Citation.HasCitationLink {
		item.Reference = nil // the link of a \cite inside another link's text is the inner, nearer one
	}
	e.recordedSpaceBefore(item, owner)
	itemType := item.Type
	if (truthy(item.NoteMark) || truthy(item.NoteNumber)) && itemType != "text" && itemType != "math" {
		return failure("Non-text footnote marker is unsupported")
	}
	if truthy(item.Reference) {
		if err := e.retainReference(item, owner); err != nil {
			return err
		}
	}
	if itemType == "math" {
		return e.observeMath(item, owner, page)
	}
	if e.pending != nil {
		return e.insideOpenFormula(item, owner, page)
	}
	if handled, err := e.observeRule(item, owner, page); handled || err != nil {
		return err
	}
	if handled, err := e.rehomedPicture(item, owner, page); handled || err != nil {
		return err
	}
	block := e.proseBlock(owner, page)
	item = e.dropLeadingLabelSpace(block, owner, dropMarkerSpace(block, item))
	if handled, err := e.objectAppended(block, item, owner, page); handled || err != nil {
		return err
	}
	e.observeUnmapped(block, item)
	e.observeUnsupported(block, itemType, owner)
	if truthy(item.NoteMark) || truthy(item.NoteNumber) {
		return e.appendNoteMarker(block, item)
	}
	return e.appendItemText(block, item, spanPaint{color: e.textColor(owner), lang: e.spanLanguage(owner)}, e.fallbackStyle(owner, item))
}

// retainReference records a reference item's label once its execution precedes this record.
func (e *Evidence) retainReference(item *FlowItem, owner *FlowCandidate) error {
	reference, ok := e.references.Get(item.Reference)
	if !ok || !less(reference.Seq, owner.Seq) {
		return failure("Dangling or premature reference execution")
	}
	e.retainedRefs = union(e.retainedRefs, item.Reference)
	return nil
}

// observeUnmapped reports an item whose text the reading could not map.
func (e *Evidence) observeUnmapped(block *Block, item *FlowItem) {
	if item.Text != "[unmapped]" {
		return
	}
	d := &Diagnostic{Code: "unmapped_reading_glyph", Block: block.ID}
	if item.HasGlyphName {
		d.Name, d.HasName = item.GlyphName, true
	}
	e.diagnostics = append(e.diagnostics, d)
}

// observeUnsupported reports an unsupported item, naming the table that holds it when one does.
func (e *Evidence) observeUnsupported(block *Block, itemType string, owner *FlowCandidate) {
	if itemType != "unsupported" {
		return
	}
	d := &Diagnostic{Code: "unsupported_reading_node", Block: block.ID}
	if truthy(e.activeTable) {
		d.Table, d.HasTable, d.Owner, d.Slot = e.activeTable, true, owner.Owner, e.activeSlot
	}
	e.diagnostics = append(e.diagnostics, d)
}

// outsideTitleRef namespaces reference IDs inside e.marksOutsideTitles so they cannot collide with NoteMark IDs.
type outsideTitleRef struct{ ref any }

// dropRunInMark: a \footnote right after a run-in heading (\paragraph{Chinese:}\footnote{...}) starts the
// paragraph from its mark, so \everypar sets the heading's title inside the mark's scope and its glyphs
// carry the mark too (papers6:1491). When the mark also prints outside the title, the title is not the
// call: it reads as the heading it is. A mark printed only in the title (a \footnote inside the heading,
// slides:0013) is the title's own call and stays.
func (e *Evidence) dropRunInMark(item *FlowItem) {
	if !item.RunInTitle || !truthy(item.NoteMark) {
		return
	}
	if e.marksOutsideTitles == nil {
		e.marksOutsideTitles = marksOutsideTitles(e.input)
	}
	if e.marksOutsideTitles[item.NoteMark] {
		item.NoteMark = nil
	}
}

// dropRunInReference: a \ref/\hyperref right after a run-in heading (\paragraph{Slow algorithm.}
// \hyperref[...]{Lemma 1}) starts the paragraph from the reference, so \everypar sets the heading's
// title inside the reference's scope and its glyphs carry the reference too (books/0003). When the
// reference also prints outside the title, the title is not the reference: it reads as the heading
// it is. A reference printed only in the title (\paragraph{Proof of \ref{...}}) stays.
func (e *Evidence) dropRunInReference(item *FlowItem) {
	if !item.RunInTitle || !truthy(item.Reference) {
		return
	}
	if e.marksOutsideTitles == nil {
		e.marksOutsideTitles = marksOutsideTitles(e.input)
	}
	if e.marksOutsideTitles[outsideTitleRef{item.Reference}] {
		item.Reference = nil
	}
}

// marksOutsideTitles: the note marks and references some flow item outside a run-in title carries.
func marksOutsideTitles(input *StreamInput) map[any]bool {
	marks := map[any]bool{}
	if input == nil {
		return marks
	}
	for _, record := range input.FlowCandidates {
		for _, item := range record.Items {
			if item.RunInTitle {
				continue
			}
			if truthy(item.NoteMark) {
				marks[item.NoteMark] = true
			}
			if truthy(item.Reference) {
				marks[outsideTitleRef{item.Reference}] = true
			}
		}
	}
	return marks
}

// appendItemText appends a text item to the block's spans.
func (e *Evidence) appendItemText(block *Block, item *FlowItem, paint spanPaint, fallback *StyleValue) error {
	if item.HasGlyphName {
		// A named glyph without a character is a span of its own, so its name labels it alone.
		if item.Space != "" {
			spaceItem := item.Clone()
			spaceItem.Text, spaceItem.HasText, spaceItem.Space, spaceItem.HasSpace = item.Space, true, "", true
			spaceItem.GlyphName, spaceItem.HasGlyphName = "", false
			if err := e.appendText(block, spaceItem, paint, fallback); err != nil {
				return err
			}
		}
		item = item.Clone()
		item.Space, item.HasSpace = "", true
	}
	return e.appendText(block, item, paint, fallback)
}

func (e *Evidence) validateExternalLink(item *FlowItem, owner *FlowCandidate) error {
	if !item.HasExternalLink {
		return nil
	}
	id, isInt := item.ExternalLinkRaw.(int64)
	link, ok := e.externalLinks[id]
	if !isInt || !ok {
		return failure("Dangling external link")
	}
	if !less(link.Seq, owner.Seq) {
		return failure("Premature external link use")
	}
	modeled := (item.Type == "text" || item.Type == "math") &&
		item.Reference == nil && item.NoteMark == nil && item.NoteNumber == nil && !item.Citation.HasCitationLink
	if !link.HasUnsupported && (modeled || orcidLink(item, link)) {
		return nil
	}
	// A link around a graphic, inside another link, or to a target no reader can follow is
	// dropped; its content reads without it.
	item.HasExternalLink, item.ExternalLink, item.ExternalLinkRaw = false, 0, nil
	e.dropExternalLink(link, "link around a graphic or another link")
	return nil
}

// dropExternalLink records a link the reading does not keep, once; why says so for a link whose target is a good one.
func (e *Evidence) dropExternalLink(link *ExternalLink, why string) {
	if includes(e.droppedLinks, link.Link) {
		return
	}
	e.droppedLinks = append(e.droppedLinks, link.Link)
	reason := link.Unsupported
	if !link.HasUnsupported {
		reason = why
	}
	e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unsupported_external_link", Href: link.Href, Reason: reason})
}

// dropPictureReference declares, once for each place, that a picture set as a link to it (\hyperref[x]{\includegraphics..}) is none here.
func (e *Evidence) dropPictureReference(reference any) {
	definition, ok := e.references.Get(reference)
	if !ok || includes(e.droppedLinks, definition.Target) {
		return
	}
	e.droppedLinks = append(e.droppedLinks, definition.Target)
	place := strings.TrimPrefix(toS(definition.Target), handSetPrefix)
	e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unsupported_external_link", Href: place, Reason: "link around a graphic"})
}

func (e *Evidence) appendSpace(block *Block, item *FlowItem) error {
	if item.Space != "" {
		return e.appendText(block, &FlowItem{Type: "text", Text: item.Space, HasText: true, Space: "", HasSpace: true}, spanPaint{}, nil)
	}
	return nil
}

// objectAppended: symbols, images and pictures are single spans, not text.
func (e *Evidence) objectAppended(block *Block, item *FlowItem, owner *FlowCandidate, page any) (bool, error) {
	if item.Type == "image" || item.Type == "graphic" {
		e.dropPictureReference(item.Reference)
	}
	switch item.Type {
	case "symbol":
		return true, e.appendSymbol(block, item, owner)
	case "image":
		if err := e.appendSpace(block, item); err != nil {
			return true, err
		}
		span, err := e.media.graphicSpan(item.Image, owner)
		if err != nil {
			return true, err
		}
		push(block, e.rememberTableSpan(span))
		return true, nil
	case "graphic":
		return true, e.appendRendered(block, item, page)
	default:
		return false, nil
	}
}

// insideOpenFormula: without a recorded position the picture stays unsupported; its
// diagnostic remains. Text inside an open formula is the formula's own \text{}; its MathML
// already holds it. A picture there (\tikz beside or inside a formula) is no MathML: it
// reads in the block, and so does an included image (a QED image ending a display, an
// adjustbox valign=c graphic in a formula), which the formula's MathML leaves blank.
func (e *Evidence) insideOpenFormula(item *FlowItem, owner *FlowCandidate, page any) error {
	switch item.Type {
	case "graphic":
		return e.appendRendered(e.pending.block, item, page)
	case "image":
		_, err := e.objectAppended(e.pending.block, item, owner, page)
		return err
	}
	return nil
}

func (e *Evidence) appendRendered(block *Block, item *FlowItem, page any) error {
	span, err := e.media.renderedSpan(item, page)
	if err != nil || span == nil {
		return err
	}
	if err := e.appendSpace(block, item); err != nil {
		return err
	}
	e.orcidSpan(span, item)
	push(block, e.rememberTableSpan(span))
	return nil
}

func (e *Evidence) appendSymbol(block *Block, item *FlowItem, owner *FlowCandidate) error {
	id := item.Symbol
	definition, ok := e.symbols.Get(id)
	if !ok || !less(definition.Seq, owner.Seq) {
		return failure("Dangling or premature symbol execution")
	}
	shape := []any{item.Width, item.Height, item.Depth, item.Rules}
	depth, _ := numberOf(shape[2])
	// The pinned open square is drawn from four rules; an author's QED mark (decision 176) is whatever its
	// one box holds: glyphs, an image or rules.
	mark := equalValues(definition.Name, "qed")
	if !(positive(shape[0]) && positive(shape[1]) && depth >= 0 && (mark || equalValues(shape[3], int64(4)))) {
		return failure("Incomplete or unsupported QED box")
	}
	if known, seen := e.symbolShapes.Get(id); seen && !equalValues(known, shape) {
		return failure("Copied symbol geometry changed")
	}
	e.symbolShapes.Set(id, shape)
	e.symbolCount++
	if err := e.appendSpace(block, item); err != nil {
		return err
	}
	symbol := &Span{Type: "symbol", ID: fmt.Sprintf("s%d", e.symbolCount), Symbol: id, Name: definition.Name}
	if mark {
		if err := e.qedMark(symbol, item, owner); err != nil {
			return err
		}
	}
	push(block, e.rememberTableSpan(symbol))
	return nil
}

// qedMark keeps what the author's QED box draws (decision 176): its glyphs' text, or its one image as an image
// span the mark shows without alt text; a box of rules is a drawn mark and keeps neither.
func (e *Evidence) qedMark(symbol *Span, item *FlowItem, owner *FlowCandidate) error {
	if item.HasText && item.Text != "" {
		symbol.Text, symbol.HasText = item.Text, true
	}
	if item.Image != nil {
		var err error
		symbol.Image, err = e.media.graphicSpan(item.Image, owner)
		return err
	}
	return nil
}

// ruleSize: a rule outside a table is a painted bar (\rule, a tree or frame line): its
// width, height, depth, fill color and overlay margins. Shipout records a running size (its
// box's), a color other than black and the margins of a rule painted under what follows; a
// copy shipped twice differently stays unsupported. Table rules stay the table's borders.
func (e *Evidence) ruleSize(item *FlowItem, owner *FlowCandidate) []any {
	if item.Type != "unsupported" || truthy(e.activeTable) || !item.HasWidth {
		return nil
	}
	shipped := [][]any{}
	for _, paint := range e.rulePaint[ruleKey{owner.Owner, e.activeSlot}] {
		if !slices.ContainsFunc(shipped, func(seen []any) bool { return reflect.DeepEqual(seen, paint) }) {
			shipped = append(shipped, paint)
		}
	}
	if len(shipped) > 1 {
		return nil
	}
	size := []any{item.Width, item.Height, item.Depth}
	if len(shipped) == 1 {
		size = shipped[0]
	}
	if includes(size, int64(runningSize)) {
		return nil
	}
	return size
}

func paints(size []any) bool {
	height, _ := numberOf(size[1])
	depth, _ := numberOf(size[2])
	return positive(size[0]) && height+depth > 0
}

func (e *Evidence) observeRule(item *FlowItem, owner *FlowCandidate, page any) (bool, error) {
	size := e.ruleSize(item, owner)
	if size == nil {
		return false, nil
	}
	if !paints(size) {
		return true, nil
	}
	return true, e.appendRule(e.proseBlock(owner, page), item, size)
}

func (e *Evidence) appendRule(block *Block, item *FlowItem, size []any) error {
	// As in TeX, a rule without positive width and height plus depth paints nothing.
	if !paints(size) {
		return nil
	}
	if itemMarkerTaken(block, item, size) {
		return nil
	}
	if err := e.appendSpace(block, item); err != nil {
		return err
	}
	span := &Span{Type: "rule", WidthSP: size[0], HeightSP: size[1], DepthSP: size[2]}
	if len(size) > 3 && truthy(size[3]) {
		span.Color = toS(size[3])
	}
	if len(size) > 4 && truthy(size[4]) {
		span.MarginLeftSP, span.MarginRightSP, span.HasMargins = size[4], size[5], true
	}
	push(block, span)
	return nil
}

func (e *Evidence) proseBlock(owner *FlowCandidate, page any) *Block {
	if host := e.callHosts[noteCall(owner)].block; host != nil {
		host.Pages = union(host.Pages, page)
		return host
	}
	if host := e.fragmentHost(owner); host != nil {
		host.Pages = union(host.Pages, page)
		return host
	}
	part := e.readingPartition(owner)
	last := e.lastBlocks[part]
	id := owner.Owner
	key := blockKey{id, e.ownerUses[id]}
	origin := e.labelOwner(owner)
	previous, ok := e.lastKeys[part]
	ends := last == nil || !ok || !equalValues(previous.owner, key.owner) || previous.uses != key.uses ||
		last.Type == "display_math" || (owner.leadingLabel != nil && last.Entity != e.floatOf(origin.Entity))
	if ends && !e.goesOn(last, previous.owner, ok, owner) {
		previousBlock := last
		last = e.newBlock(origin.Role, owner, page)
		if previousBlock != nil && !opensWithLabel(owner) {
			adoptOverlayRules(previousBlock, last)
		}
		if previousBlock != nil {
			e.retireFillBlock(previousBlock, last)
		}
	}
	e.lastKeys[part] = key
	e.lastBlocks[part] = last
	last.Pages = union(last.Pages, page)
	return last
}

// goesOn reports whether the text of another owner still belongs to the last block, whose own text was previousID if one is known, and
// makes the block ready for it: a line of a heading begins a new line, and the rest of a paragraph is no start of one.
func (e *Evidence) goesOn(last *Block, previousID any, known bool, owner *FlowCandidate) bool {
	switch {
	case known && (e.canJoinCellBox(last, previousID, owner) || e.endsFormulaBox(last, previousID, owner) ||
		e.canJoinTabbingRow(last, previousID, owner) || e.continuesBoxedLine(last, previousID, owner)):
		return true
	case headingContinues(last, owner), known && e.titleContinues(last, previousID, owner):
		push(last, lineBreak())
		return true
	case known && e.continuesUnboxedTail(last, previousID, owner):
		e.paragraphStart, e.captionStart = false, nil
		return true
	}
	return false
}

// canJoinCellBox reports whether owner is an inline box (an \hbox such as \textsuperscript in a tabular set inside a
// vertical-mode \hbox) continuing the same cell's inline run without a paragraph break.
func (e *Evidence) canJoinCellBox(last *Block, previousID any, owner *FlowCandidate) bool {
	if last == nil || last.Type == "display_math" || !truthy(e.activeTable) || !truthy(e.activeCell) || e.paragraphStart {
		return false
	}
	previous, ok := e.owners.Get(previousID)
	if !ok || owner.Role != previous.Role || owner.Role == "list_item" || !equalValues(owner.Entity, previous.Entity) {
		return false
	}
	if !inlineCellGroup(owner.Group) || !inlineCellGroup(previous.Group) || (owner.Group != "hbox" && previous.Group != "hbox") {
		return false
	}
	lastSp := lastSpan(last)
	if lastSp == nil {
		return false
	}
	orig := e.origins[lastSp]
	return orig != nil && orig.HasTable && orig.HasCell && orig.HasCopy &&
		equalValues(orig.Table, e.activeTable) && equalValues(orig.Cell, e.activeCell) && orig.Copy == e.activeCopy
}

func inlineCellGroup(group string) bool {
	return group == "align_set" || group == "hbox"
}

// noteCall is the note id of an owner that is the box of one footnote call (a \footnote's mark),
// the box a formula holding the call also read; nil for any other owner.
func noteCall(owner *FlowCandidate) any {
	if len(owner.Items) != 1 {
		return nil
	}
	return owner.Items[0].NoteMark
}

// opensWithLabel: the owner is a list item, whose paragraph opens with its label (printed or
// drawn). The fills the paragraph before it ends with stay there: an item never opens with a rule
// before its label (a metropolis block=fill body around a list, slides/0027; case
// 20261124-block-fill-rule-item).
func opensWithLabel(owner *FlowCandidate) bool {
	return owner.Role == "list_item"
}

// adoptOverlayRules moves the fill rules a block sits on from the end of the block before it
// into it (a heading, or a beamer block title or body, set on a colorbox): beamer sets a frame
// title on a beamercolorbox, a rule the box ships under the text with margin_right = -width
// (overlay), and the title text, owned by its section, is cut into a block of its own after it. Left behind, the rule paints a stray bar at the end of the previous
// paragraph and the title loses its fill. A paragraph that would be left empty keeps them.
func adoptOverlayRules(from, to *Block) {
	content := from.Content
	keep := len(content)
	for keep > 0 && overlayFill(content[keep-1]) {
		keep--
	}
	if keep == 0 || keep == len(content) {
		return
	}
	to.Content = append(slices.Clone(content[keep:]), to.Content...)
	from.Content = slices.Clone(content[:keep])
}

// retireFillBlock: a block of nothing but overlay fills, read just before a heading, is the
// heading's title box (beamer's frame title on a beamercolorbox, the first frame of a document,
// where no paragraph is read before the fill to hold it): its fills move into the heading and the
// block leaves the reading, so the heading opens its section (slides/0031; case
// 20261124-beamer-frametitle-fill-first-frame). Its number stays unused, like a continuing
// multline's.
func (e *Evidence) retireFillBlock(previous, heading *Block) {
	count := len(e.blocks)
	content := previous.Content
	if heading.Type != "section" || count < 2 || e.blocks[count-2] != previous || len(content) == 0 {
		return
	}
	for _, span := range content {
		if !overlayFill(span) {
			return
		}
	}
	for _, block := range e.lastBlocks {
		if block == previous {
			return
		}
	}
	heading.Content = append(slices.Clone(content), heading.Content...)
	e.blocks = append(e.blocks[:count-2], heading)
	e.multline.retired++
}

// overlayFill: a rule painted under what follows (margin_right = -width, no left margin), a
// background: a coloured fill, or a bar at least as wide as it is tall. A rule in the text colour
// that is taller than wide is a stroke kerned back over, the edge of a drawing (chessboard's frame
// at the end of a beamer column, slides/0013 and 0015; decision 144): it stays where TeX set it and
// no list item or listing after it opens with it.
func overlayFill(span *Span) bool {
	if span.Type != "rule" || !span.HasMargins {
		return false
	}
	left, _ := numberOf(span.MarginLeftSP)
	right, hasRight := numberOf(span.MarginRightSP)
	width, _ := numberOf(span.WidthSP)
	if !hasRight || left != 0 || width <= 0 || right != -width {
		return false
	}
	height, _ := numberOf(span.HeightSP)
	depth, _ := numberOf(span.DepthSP)
	return span.Color != "" || width >= height+depth
}

func (e *Evidence) newBlock(kind string, owner *FlowCandidate, page any) *Block {
	if kind == "unordered_list" || kind == "ordered_list" || kind == "description_list" || kind == "list_item" || kind == "code" {
		kind = "paragraph"
	}
	block := &Block{
		ID:      fmt.Sprintf("b%d", len(e.blocks)+1+e.multline.retired),
		Type:    kind,
		Owner:   owner.Owner,
		Entity:  e.floatOf(e.labelOwner(owner).Entity),
		Pages:   []any{page},
		Content: []*Span{},
	}
	e.blocks = append(e.blocks, block)
	e.lastBlocks[e.readingPartition(owner)] = block
	return block
}

func lastSpan(block *Block) *Span {
	if len(block.Content) == 0 {
		return nil
	}
	return block.Content[len(block.Content)-1]
}

func (e *Evidence) appendNoteMarker(block *Block, item *FlowItem) error {
	if e.notes == nil {
		return failure("Footnote marker without notes extension")
	}
	if truthy(item.NoteMark) && truthy(item.NoteNumber) {
		return failure("Conflicting footnote marker roles")
	}
	isMark := truthy(item.NoteMark)
	kind := "note_number"
	id := item.NoteNumber
	if isMark {
		kind = "note_reference"
		id = item.NoteMark
	}
	place := e.callPlace(block, item)
	last := spanBefore(block, place)
	text := noteMarkerSpace(item, last) + item.Text
	var style *StyleValue
	if e.textStyles != nil {
		var err error
		style, err = e.textStyles.itemStyle(item)
		if err != nil {
			return err
		}
	}
	if last != nil && last.Type == kind && equalValues(noteMarkerID(last, isMark), id) && sameStyle(last.Style, style) &&
		e.sameTableOrigin(last) {
		last.Text += text
		return nil
	}
	span := &Span{Type: kind, Text: text, HasText: true, Style: style}
	if isMark {
		span.Mark = id
		if printer, ok := e.activeOwner.(int64); ok {
			e.notes.CallOwner(span, printer)
		}
	} else {
		span.Note = id
	}
	block.Content = slices.Insert(block.Content, place, e.rememberTableSpan(span))
	return nil
}

// noteMarkerSpace is the space a note marker's text opens with. A \footnote swallows the word
// space that follows it, so a marker right after another marker prints solid even when the
// source sets a space between them ("a star and a dagger, no gap"). The flow still records that
// space before the next marker, set in another font than the mark's (the collector's
// space_style); it is not printed and is no part of the marker's text (papers4/1138).
func noteMarkerSpace(item *FlowItem, last *Span) string {
	if item.HasSpaceStyle && last != nil && (last.Type == "note_reference" || last.Type == "note_number") {
		return ""
	}
	return item.Space
}

func noteMarkerID(sp *Span, isMark bool) any {
	if isMark {
		return sp.Mark
	}
	return sp.Note
}
