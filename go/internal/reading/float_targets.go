package reading

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
)

// subfloatNumber reads a subfigure number (1b, 1(b), 1B, IIIc, and with its section's or appendix's part 1.1b, A.1b, S1b) for
// its own part, the letter of its printed mark.
var subfloatNumber = regexp.MustCompile(`\A(?:(?:[A-Z]+\.?)?[0-9]+(?:\.[0-9]+)*\(?([A-Za-z])\)?|[IVXLCDM]+\(?([a-z])\)?)\z`)

// subfloatOpening is the mark a subfigure's number is printed with under its picture, "(b)" for 1.1b; "" for another number.
func subfloatOpening(number string) string {
	letters := subfloatNumber.FindStringSubmatch(number)
	if letters == nil {
		return ""
	}
	return "(" + letters[1] + letters[2] + ")"
}

// printedFloatBlocks: a label whose recorded caption does not print its number names another
// numbered part of its own float:
//   - a longtable's caption row, which carries the label's own anchor (its recorded caption is
//     the previous float's: first cohort 161);
//   - a line of an algorithm (algorithm2e's AlgoLine, algorithmicx's numbered \State), which
//     opens with the number ("2 compute ...", "3: for ...") while the recorded caption prints
//     "Algorithm 1" (first cohort 177, second 446, third 602);
//   - a subfigure whose \label precedes its own subcaption (subfig sets it after the picture),
//     which records the previous subcaption: the float block opening with its mark (fifth cohort 1303);
//   - the float's own caption, when the label follows the float's subcaptions and their last
//     one ("(c) Unigrams") is recorded (second cohort 446, third 781).
//
// The blocks it returns print the number; none is returned when the recorded blocks print it.
func (e *Evidence) printedFloatBlocks(label *LabelRecord, blocks []*Block) []*Block {
	number := evidence.LiteralNumber(label.Number)
	if number == nil || *number == "" || printsNumber(blocks, *number) {
		return nil
	}
	if rich := e.richCaptionBlocks(label); len(rich) == 1 {
		return rich
	}
	float := e.floatBlocks(label.Entity)
	if opening := subfloatOpening(*number); opening != "" {
		marked := blocksWhere(float, func(block *Block) bool {
			return strings.HasPrefix(strings.TrimLeft(leadingText(block), " \t\n\v\f\r"), opening)
		})
		return one(e.followingMarked(label, marked))
	}
	if lines := one(blocksWhere(float, func(block *Block) bool { return printedNumber(leadingText(block), *number) })); len(lines) == 1 {
		return lines
	}
	opening := captionOpening(*number)
	return one(blocksWhere(float, func(block *Block) bool { return opening.MatchString(leadingText(block)) }))
}

// followingMarked: a float that holds several subfigure rows (two minipages of subfloats, each with its own "(a)" and
// "(b)") has several blocks opening with the same mark. The label sits in its subfigure's body, before the subcaption
// that prints its mark: it names the next caption of its float, whose block is then the one among them.
func (e *Evidence) followingMarked(label *LabelRecord, marked []*Block) []*Block {
	if len(marked) < 2 {
		return marked
	}
	next := e.followingCaptionBlocks(label)
	if len(next) == 0 {
		return marked
	}
	entity := next[0].Entity
	return blocksWhere(marked, func(block *Block) bool { return equalValues(block.Entity, entity) })
}

// printsNumber: some block opens with the number, alone or after a caption name (Figure 3).
func printsNumber(blocks []*Block, number string) bool {
	opening := captionOpening(number)
	for _, block := range blocks {
		text := leadingText(block)
		if printedNumber(text, number) || opening.MatchString(text) {
			return true
		}
	}
	return false
}

// captionOpening matches a caption's name and number: "Table III:", "Figure 3.", "Algorithm 2 ".
func captionOpening(number string) *regexp.Regexp {
	return regexp.MustCompile(`\A` + rubySpace + `*\p{L}+\.?` + rubySpace + `+` + regexp.QuoteMeta(number) + `([^0-9A-Za-z.]|\.[^0-9]|\.?\z)`)
}

// floatBlocks are the blocks of a float context and of the captions set in it.
func (e *Evidence) floatBlocks(float any) []*Block {
	if !positive(float) {
		return nil
	}
	entities := []any{float}
	observed := false
	for _, row := range e.input.Diagnostics {
		observed = observed || (row.Code == "float_context" && equalValues(row.Entity, float))
		if row.Code == "caption_context" && equalValues(row.Float, float) {
			entities = append(entities, row.Entity)
		}
	}
	if !observed {
		return nil
	}
	return e.blocksWhere(func(block *Block) bool {
		entity := block.Entity
		for _, owner := range entities {
			if equalValues(entity, owner) {
				return true
			}
		}
		return false
	})
}

func blocksWhere(blocks []*Block, test func(*Block) bool) []*Block {
	result := []*Block{}
	for _, block := range blocks {
		if test(block) {
			result = append(result, block)
		}
	}
	return result
}
