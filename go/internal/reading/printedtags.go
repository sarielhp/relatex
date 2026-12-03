package reading

import (
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/notes"
)

// printedText is what a block of text and math prints, read as plain characters: its text spans
// and its formulas' MathML text in order, compatibility-folded (a script 𝓠 reads Q) and without
// spaces. It is false for a block with no formula or with another kind of span.
func (e *Evidence) printedText(block *Block) (string, bool) {
	return e.printedSpansText(block.Content)
}

func (e *Evidence) printedSpansText(spans []*Span) (string, bool) {
	var text strings.Builder
	math := false
	for _, span := range spans {
		switch span.Type {
		case "text":
			text.WriteString(span.Text)
		case "math":
			math = true
			text.WriteString(notes.MathMLText(e.mathMLOf(span.Formula)))
		default:
			return "", false
		}
	}
	return notes.RemoveSpace(norm.NFKC.String(text.String())), math
}

// printsMathTag: the block prints "(number)" with math in it, as a tag typeset as math does
// ((𝓠₁) for $\bm{\mathcal{Q}}_1$).
func (e *Evidence) printsMathTag(block *Block, number string) bool {
	text, math := e.printedText(block)
	return math && fold.PlainTag(text) == fold.PlainTag("("+number+")")
}

// printsMathDisplayTag: a display whose tag is typeset with math (\tag{$A$}) carries it as text and
// inline formulas before or after its display formula (attachEquationNumbers); those spans print
// "(number)". A tag of text only is taggedDisplays'.
func (e *Evidence) printsMathDisplayTag(block *Block, number string) bool {
	if block.Type != "display_math" || e.formulas == nil {
		return false
	}
	spans := block.Content
	display := slices.IndexFunc(spans, func(span *Span) bool {
		if span.Type != "math" {
			return false
		}
		definition, ok := e.formulas.Get(span.Formula)
		return ok && definition.Display
	})
	if display < 0 {
		return false
	}
	want := "(" + notes.RemoveSpace(number) + ")"
	for _, part := range [][]*Span{spans[:display], spans[display+1:]} {
		text, math := e.printedSpansText(part)
		// Spans the collector marked as the tag's are the tag, math or not; unmarked ones need math
		// (a text-only tag is taggedDisplays').
		if marked, decided := e.markedTag(part); decided {
			math = marked
		}
		if math && fold.PlainTag(text) == fold.PlainTag(want) {
			return true
		}
	}
	return false
}

// printedTagBlocks: a label whose counter no context owns, and whose number is typeset as math
// (prolog.sty's \plabel steps querynum, prints (\thequerynum) as a line of its own and labels it,
// papers3/0593), names the block that prints that tag; of several, the last one whose formula
// comes before the label.
func (e *Evidence) printedTagBlocks(label *LabelRecord) []*Block {
	number := evidence.TagMathNumber(label.Number)
	if number == nil || *number == "" {
		return []*Block{}
	}
	printing := e.blocksWhere(func(block *Block) bool { return e.printsMathTag(block, *number) })
	if len(printing) <= 1 {
		return printing
	}
	if e.formulas == nil {
		return []*Block{}
	}
	seqs := map[any]any{}
	for _, id := range e.formulas.Keys() {
		row, _ := e.formulas.Get(id)
		seqs[row.Formula] = row.Seq
	}
	var nearest *Block
	var nearestSeq any
	for _, block := range printing {
		for _, span := range block.Content {
			seq, ok := seqs[span.Formula]
			if span.Type != "math" || !ok || !less(seq, label.Seq) {
				continue
			}
			if nearest == nil || less(nearestSeq, seq) {
				nearest, nearestSeq = block, seq
			}
		}
	}
	if nearest == nil {
		return []*Block{}
	}
	return []*Block{nearest}
}

// entityPrintsTag: a block of the context prints the label's number as an equation tag, "(‡)"
// as text, math or both (a \tag in a starred display).
func (e *Evidence) entityPrintsTag(entity any, number string) bool {
	tag := evidence.LiteralNumber(number)
	if tag == nil {
		tag = evidence.TagMathNumber(number)
	}
	if tag == nil || *tag == "" {
		return false
	}
	return len(e.blocksWhere(func(block *Block) bool {
		if !equalValues(block.Entity, entity) {
			return false
		}
		text, _ := e.printedText(block)
		return fold.PlainTag(text) == fold.PlainTag("("+notes.RemoveSpace(*tag)+")") || e.printsTag(block, *tag)
	})) > 0
}

// printedLabelNumber is what a label's number prints: the text the collector saw it print when it
// observed it (extension printed-0.1, collector step 3), else the legacy reading of the recorded
// number. It is the one choice for a label record's number; labelPrints makes it for a target.
func printedLabelNumber(label *LabelRecord) string {
	if text, ok := label.Printed.Number(); ok {
		return text
	}
	return legacyLabelNumber(label)
}

// shownTargets are the targets as the report gives them: the number of a target whose label's
// printed number the collector observed is that number (collector step 3); the printed value itself
// (scripts included) stays on the label record, the report's target schema has no field for it. The
// readings above ran on the recorded numbers.
func shownTargets(targets []*Target) []*Target {
	shown := make([]*Target, len(targets))
	for index, target := range targets {
		if text, ok := target.Printed.Number(); ok {
			cp := *target
			cp.Number = text
			cp.Printed = nil
			shown[index] = &cp
			continue
		}
		shown[index] = target
	}
	return shown
}

// legacyLabelNumber is what a label's number prints ({\color{blue}8} prints 8, {$\dagger $} †):
// its literal or math reading, else the number as recorded. The reading of streams without
// printed-0.1, and what the shadow compares the printed number with.
func legacyLabelNumber(label *LabelRecord) string {
	number := label.Number
	if literal := evidence.LiteralNumber(number); literal != nil {
		return *literal
	}
	if math := evidence.TagMathNumber(number); math != nil {
		return *math
	}
	return number
}
