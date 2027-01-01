package notes

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/structure"
)

func validMarkIDs(marks []int64) bool {
	seen := map[int64]bool{}
	for _, mark := range marks {
		if mark <= 0 || seen[mark] {
			return false
		}
		seen[mark] = true
	}
	return true
}

func (n *Notes) collectLabels(block *Block, note int64, hasNote bool) error {
	kept := make([]*Span, 0, len(block.Content))
	for _, span := range block.Content {
		if span == nil {
			return failError("missing note projection span")
		}
		if span.Type != "note_number" {
			kept = append(kept, span)
			continue
		}
		if !hasNote && span.HasNote && n.untreed[span.Note] {
			replaceWithText(span)
			kept = append(kept, span)
			continue
		}
		body, err := n.body(note)
		if err != nil {
			return err
		}
		owner, err := n.ownerOf(block.Owner, block.HasOwner)
		if err != nil {
			return err
		}
		if !hasNote || !span.HasNote || note != span.Note || body.Seq >= owner.Seq {
			return failError("Foreign or premature footnote body label")
		}
		v, err := n.view(note)
		if err != nil {
			return err
		}
		v.labels = append(v.labels, Label{Block: block.ID, Text: span.Text, Style: span.Style, HasStyle: span.HasStyle})
	}
	block.Content = kept
	return nil
}

// dropRepeatedMark empties a single-span block repeating an already-called footnote mark.
func (n *Notes) dropRepeatedMark(block *Block, called map[int64]bool) {
	for _, span := range block.Content {
		if span.Type != "note_reference" || !span.HasMark {
			continue
		}
		if len(block.Content) == 1 && called[span.Mark] {
			block.Content = []*Span{}
			return
		}
		called[span.Mark] = true
	}
}

func (n *Notes) resolveCallsites(block *Block, callOwners map[*Span]int64) error {
	for _, span := range block.Content {
		if span.Type != "note_reference" {
			continue
		}
		if err := n.resolveCallsite(block, span, callOwners); err != nil {
			return err
		}
	}
	return nil
}

func (n *Notes) resolveCallsite(block *Block, span *Span, callOwners map[*Span]int64) error {
	mark, ok := n.markOf(span)
	owner, err := n.callsiteOwner(block, span, callOwners)
	if err != nil {
		return err
	}
	if !ok || mark.Seq >= owner.Seq {
		return failError("Dangling or premature footnote call site")
	}
	n.callCount++
	span.ID = fmt.Sprintf("fn%d", n.callCount)
	note, hasNote, expected, err := n.target(mark)
	if err != nil {
		return err
	}
	if !hasNote && mark.Label == "" {
		note, hasNote, expected = n.typedTarget(span)
	}
	var v *view
	var verr error
	if hasNote {
		v, verr = n.view(note)
	}
	if !hasNote || verr != nil || (len(v.blocks) == 0 && n.untreed[note]) {
		n.diagnostics = append(n.diagnostics, Diagnostic{Code: "unresolved_footnote_call", Mark: span.Mark, HasMark: true})
		replaceWithText(span)
		return nil
	}
	if len(v.blocks) == 0 {
		if twin := cmp.Or(n.titleTwin(v, mark), n.bodyTwin(v, mark)); twin != nil {
			note, v = twin.id, twin
		}
	}
	if len(v.blocks) == 0 {
		// The mark prints and hyperref links it, but the body's insert never reaches the page (a \footnote in a
		// theorem's head set in an \hbox): TeX still printed a call, so the document keeps the call to an empty note
		// rather than losing it. The note has no body text to print.
		n.diagnostics = append(n.diagnostics, Diagnostic{Code: "footnote_body_unshipped", Mark: span.Mark, HasMark: true})
	}
	if !evidence.SameMark(stripSpace(span.Text), markReading(mark.Printed, expected)) {
		n.diagnostics = append(n.diagnostics, Diagnostic{Code: "footnote_call_number_mismatch", Mark: span.Mark, HasMark: true})
	}
	span.Note, span.HasNote = note, true
	if len(v.blocks) > 0 {
		span.TargetBlock = v.blocks[0].ID
	}
	v.callsites = append(v.callsites, Callsite{ID: span.ID, Mark: span.Mark, Block: block.ID})
	return nil
}

func (n *Notes) callsiteOwner(block *Block, span *Span, callOwners map[*Span]int64) (OwnerRec, error) {
	if span.HasCallOwner {
		return n.ownerOf(span.CallOwner, true)
	}
	if printer, named := callOwners[span]; named {
		return n.ownerOf(printer, true)
	}
	return n.ownerOf(block.Owner, block.HasOwner)
}

func (n *Notes) markOf(span *Span) (MarkRec, bool) {
	if !span.HasMark {
		return MarkRec{}, false
	}
	return n.marks.Get(span.Mark)
}

func replaceWithText(span *Span) {
	span.Type = "text"
	span.ID = ""
	span.Note, span.HasNote = 0, false
	span.Mark, span.HasMark = 0, false
	span.TargetBlock = ""
	span.ReplacedWithText = true
}

func (n *Notes) target(mark MarkRec) (int64, bool, string, error) {
	if mark.Label == "" {
		note, ok := n.links[mark.Mark]
		return note, ok, mark.Number, nil
	}
	var matched []LabelRec
	for _, label := range n.data.Labels {
		if label.Name == mark.Label {
			matched = append(matched, label)
		}
	}
	if len(matched) != 1 {
		return 0, false, "", nil
	}
	note, hasNote := n.NoteOfContext(matched[0].Entity)
	if linked, ok := n.links[mark.Mark]; ok && (!hasNote || linked != note) {
		return 0, false, "", failError("Conflicting native footnote target")
	}
	return note, hasNote, matched[0].Number, nil
}

func unmarked(v *view) bool {
	return len(v.labels) == 0 && len(v.callsites) == 0 && blankMark(v.number)
}

// blankMark: a mark that prints nothing has no call.
func blankMark(number string) bool {
	if slices.Contains(unmarkedNumbers, stripSpace(number)) {
		return true
	}
	for index := 0; index < len(number); index++ {
		if skip := silentCommand(number[index:]); skip > 0 {
			index += skip - 1
			continue
		}
		if !strings.ContainsRune("$ \t\n\v\f\r{}", rune(number[index])) {
			return false
		}
	}
	return true
}

func silentCommand(text string) int {
	if loc := hskipMark.FindStringIndex(text); loc != nil {
		return loc[1]
	}
	for _, name := range []string{`\protect`, `\relax`, `\hbox`, `\mbox`, `\null`, `\ensuremath`} {
		if !strings.HasPrefix(text, name) {
			continue
		}
		if len(text) == len(name) || !isLetter(text[len(name)]) {
			return len(name)
		}
	}
	return 0
}

func isLetter(c byte) bool { return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') }

func (n *Notes) printedMark(v *view, expected *string) bool {
	if len(v.labels) != 0 || expected == nil || *expected == "" {
		return false
	}
	var text strings.Builder
	if len(v.blocks) > 0 {
		for _, span := range v.blocks[0].Content {
			if span.Type != "text" && span.Type != "math" {
				break
			}
			text.WriteString(n.spanText(span))
		}
	}
	printed := fold.Asterisk(lstripSpace(text.String()))
	return strings.HasPrefix(printed, fold.Asterisk(*expected))
}

func (n *Notes) spanText(span *Span) string {
	if span.Type != "math" {
		return span.Text
	}
	if n.formulaText == nil {
		n.formulaText = map[int64]string{}
		for _, m := range n.data.Maths {
			n.formulaText[m.Formula] = RemoveSpace(MathMLText(m.MathML))
		}
	}
	return n.formulaText[span.Formula]
}

func (n *Notes) validateBody(v *view) error {
	isUnmarked := unmarked(v)
	expected := markReading(v.body.Printed, v.number)
	labelled := len(v.labels) == 1 && evidence.SameMark(stripSpace(v.labels[0].Text), expected)
	if !isUnmarked && !labelled && !n.printedMark(v, expected) {
		code := "footnote_body_number_mismatch"
		if len(v.labels) > 1 {
			code = "footnote_body_repeated_label"
		}
		n.diagnostics = append(n.diagnostics, Diagnostic{Code: code, Note: v.id, HasNote: true})
	}
	if len(v.callsites) == 0 && !isUnmarked {
		body, err := n.body(v.id)
		if err != nil {
			return err
		}
		code := "footnote_body_without_call"
		if body.Title {
			code = "footnote_title_note"
		}
		n.diagnostics = append(n.diagnostics, Diagnostic{Code: code, Note: v.id, HasNote: true})
	}
	if len(v.blocks) == 0 {
		// An empty note (its body's insert never reached the page) still owns the printed call: its structure is the
		// note's own root, with no content.
		v.structure = structure.Result{Status: "verified", Nodes: []structure.Node{{ID: v.entity, Role: "footnote", Content: []structure.ContentItem{}}},
			DiscardedEntities: []int64{}}
		return nil
	}
	streamIn, err := n.bodyStream(v)
	if err != nil {
		return err
	}
	blocks := make([]structure.BlockInput, len(v.blocks))
	for index, block := range v.blocks {
		blocks[index] = structure.BlockInput{ID: block.ID, Entity: block.Entity, Type: block.Type}
	}
	res, err := structure.BuildReport(streamIn, n.floats, blocks)
	if err != nil {
		return err
	}
	v.structure = res
	return nil
}

func (n *Notes) bodyStream(v *view) (structure.StreamInput, error) {
	kept := map[int64]bool{v.entity: true}
	starts := make([]int64, 0, len(v.blocks)+1)
	for _, block := range v.blocks {
		starts = append(starts, block.Entity)
		kept[block.Entity] = true
	}
	starts = append(starts, v.entity)
	for _, entity := range starts {
		for entity != 0 {
			ctx, ok := n.contexts[entity]
			if !ok {
				return structure.StreamInput{}, fmt.Errorf("key not found: %d", entity)
			}
			entity = ctx.Parent
			kept[entity] = true
		}
	}
	contexts := []structure.ContextRecord{}
	for _, ctx := range n.data.Contexts {
		note, hasNote := n.NoteOfContext(ctx.Entity)
		if !kept[ctx.Entity] && (!hasNote || note != v.id) {
			continue
		}
		contexts = append(contexts, toStructureContext(ctx))
	}
	return structure.StreamInput{
		Protocol:     n.data.Protocol,
		ListsEnabled: n.data.ListsEnabled,
		Contexts:     contexts,
		Diagnostics:  n.data.FloatDiagnostics,
		Frames:       n.data.Frames,
		Parts:        n.data.Parts,
	}, nil
}

func printNumber(v *view) {
	if v.hasNumber {
		v.number = shownNumber(v.body.Printed, v.number)
	}
}

func (n *Notes) treeMembership(tree []printtree.Entity) *Membership {
	boxes := map[int64]int64{}
	for _, ctx := range n.data.Contexts {
		if ctx.HasBox {
			boxes[ctx.Entity] = ctx.BoxEntity
		}
	}
	bindings := []Binding{}
	n.bodies.Each(func(id int64, body BodyRec) {
		bindings = append(bindings, Binding{Note: id, Context: body.Entity})
	})
	membership, untreed := NewMembership(tree, boxes, bindings)
	n.untreed = map[int64]bool{}
	for _, note := range untreed {
		n.untreed[note] = true
		n.diagnostics = append(n.diagnostics, Diagnostic{Code: "footnote_body_untreed", Note: note, HasNote: true})
	}
	return membership
}

func toStructureContext(ctx ContextRec) structure.ContextRecord {
	return structure.ContextRecord{
		Entity: ctx.Entity, Parent: ctx.Parent, Role: ctx.Role,
		BoxEntity: ctx.BoxEntity, HasBox: ctx.HasBox,
		ValidEntity: ctx.ValidEntity, ValidParent: ctx.ValidParent,
	}
}

func toStructureContexts(list []ContextRec) []structure.ContextRecord {
	out := make([]structure.ContextRecord, len(list))
	for index, ctx := range list {
		out[index] = toStructureContext(ctx)
	}
	return out
}

func stripSpace(text string) string  { return strings.Trim(text, rubySpace) }
func lstripSpace(text string) string { return strings.TrimLeft(text, rubySpace) }

type failError string

func (e failError) Error() string { return string(e) }
