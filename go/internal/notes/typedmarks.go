package notes

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
)

// typedCall is a span of the main text that could be a note's call typed by hand: the whole
// text of the span is the note's mark symbol and its font differs from the span before it.
type typedCall struct {
	block *Block
	span  *Span
	small bool // set smaller than the text before it
}

// smallMarks: where one of the symbols is set smaller than its text, as a raised mark is, the others are signs of the text (a wildcard
// in bold) and no calls.
func smallMarks(calls []typedCall) []typedCall {
	if !slices.ContainsFunc(calls, func(call typedCall) bool { return call.small }) {
		return calls
	}
	return slices.DeleteFunc(slices.Clone(calls), func(call typedCall) bool { return !call.small })
}

// linkTypedMarks links a note whose mark the author typed to that mark when verified.
func (n *Notes) linkTypedMarks(blocks []*Block) error {
	wanted := map[string][]*view{}
	n.views.Each(func(_ int64, v *view) {
		if symbol := n.uncalledSymbol(v); symbol != "" {
			wanted[symbol] = append(wanted[symbol], v)
		}
	})
	if len(wanted) == 0 {
		return nil
	}
	found := n.typedCalls(blocks)
	for symbol, views := range wanted {
		if len(views) != 1 {
			continue
		}
		for _, call := range smallMarks(found[symbol]) {
			if err := n.linkTyped(views[0], call); err != nil {
				return err
			}
		}
	}
	return nil
}

// uncalledSymbol is the symbol a retained note prints as its mark when nothing calls it, or "".
func (n *Notes) uncalledSymbol(v *view) string {
	if len(v.blocks) == 0 || len(v.callsites) > 0 || len(v.labels) != 1 {
		return ""
	}
	label := stripSpace(v.labels[0].Text)
	if expected := evidence.LiteralNumber(stripSpace(v.number)); expected != nil && !evidence.SameMark(label, expected) {
		return ""
	}
	if !symbolOnly(label) {
		return ""
	}
	return markKey(label)
}

func symbolOnly(text string) bool {
	return text != "" && !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

func markKey(text string) string { return fold.Asterisk(stripSpace(text)) }

func (n *Notes) typedCalls(blocks []*Block) map[string][]typedCall {
	found := map[string][]typedCall{}
	for _, block := range blocks {
		if _, inNote := n.blockNote(block); inNote {
			continue
		}
		var previous StyleRef
		for at, span := range block.Content {
			if span.Type == "text" && previous.style != nil {
				small := span.Style.smaller(previous)
				if key := markKey(span.Text); symbolOnly(key) && !previous.equal(span.Style) && (small || !standsAlone(block.Content, at)) {
					found[key] = append(found[key], typedCall{block, span, small})
				}
			}
			previous = span.Style
		}
	}
	return found
}

// standsAlone: a blank is before and behind the sign, as about a wildcard in the type of programs; a mark is close to its word.
func standsAlone(content []*Span, at int) bool {
	text := content[at].Text
	open := strings.HasPrefix(text, " ") || at == 0 || strings.HasSuffix(content[at-1].Text, " ")
	return open && (strings.HasSuffix(text, " ") || at+1 < len(content) && strings.HasPrefix(content[at+1].Text, " "))
}

func (n *Notes) linkTyped(v *view, call typedCall) error {
	owner, err := n.ownerOf(call.block.Owner, call.block.HasOwner)
	if err != nil {
		return err
	}
	body, err := n.body(v.id)
	if err != nil {
		return err
	}
	if owner.Seq >= body.Seq && !(call.small && n.madeIn(body, owner)) {
		return nil
	}
	n.callCount++
	callsite := fmt.Sprintf("fn%d", n.callCount)
	mark := n.syntheticMark()
	call.span.Type = "note_reference"
	call.span.ID = callsite
	call.span.Mark, call.span.HasMark = mark, true
	call.span.Note, call.span.HasNote = v.id, true
	call.span.TargetBlock = v.blocks[0].ID
	call.span.LinkedTyped = true
	v.callsites = append(v.callsites, Callsite{ID: callsite, Mark: mark, Block: call.block.ID})
	return nil
}

// madeIn: the note was made while the paragraph was read (\footnotetext at its end), which is typeset when it is whole: nothing
// but notes was typeset between the two.
func (n *Notes) madeIn(body BodyRec, paragraph OwnerRec) bool {
	for _, other := range n.owners {
		if other.Seq <= body.Seq || other.Seq >= paragraph.Seq {
			continue
		}
		if _, inNote := n.NoteOfOwner(other); !inNote {
			return false
		}
	}
	return true
}

func (n *Notes) syntheticMark() int64 {
	n.typedMarks++
	last := int64(0)
	for _, id := range n.marks.Keys() {
		last = max(last, id)
	}
	return last + n.typedMarks
}

func (n *Notes) printedNotes() map[string]int64 {
	index := map[string]int64{}
	ambiguous := map[string]bool{}
	n.views.Each(func(id int64, v *view) {
		body, err := n.body(id)
		if err != nil || len(v.blocks) == 0 || len(v.labels) != 1 || len(body.Marks) > 0 {
			return
		}
		key := markKey(v.labels[0].Text)
		if _, seen := index[key]; seen || key == "" {
			ambiguous[key] = true
		}
		index[key] = id
	})
	for key := range ambiguous {
		delete(index, key)
	}
	return index
}

func (n *Notes) typedTarget(span *Span) (int64, bool, string) {
	if n.printed == nil {
		n.printed = n.printedNotes()
	}
	key := markKey(span.Text)
	note, found := n.printed[key]
	if !found {
		return 0, false, ""
	}
	return note, true, key
}
