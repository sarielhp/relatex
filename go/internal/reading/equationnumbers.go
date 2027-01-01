package reading

import (
	"regexp"
	"strings"
)

// equationTag is the printed number of an equation: its counter between parentheses or brackets.
var equationTag = regexp.MustCompile(`\A[(\[][^()\[\]\s]{1,16}[)\]]\z`)

// rulePlaceholder is the text the flow reads for a rule it cannot model (a tabular's \hline):
// bracketed like a tag, but no number (the book 0003: an algorithm's last formula above its rule).
const rulePlaceholder = "[rule]"

// attachEquationNumbers joins an equation's printed number to its formula. The number is set
// beside the formula, in the equation's own entity, but reads as a paragraph of its own; it
// becomes a trailing (or, set at the left, a leading) text span of the display block. isNumber tells the
// number's paragraph: by the collector's tag mark, or by its shape (isEquationNumber).
func attachEquationNumbers(blocks []*Block, isNumber func(*Block) bool) []*Block {
	result := make([]*Block, 0, len(blocks))
	for index := range blocks {
		block := blocks[index]
		if !isNumber(block) {
			result = append(result, block)
			continue
		}
		if last := len(result) - 1; last >= 0 && numbers(result[last], block) {
			join(result[last], block, false)
			continue
		}
		if index+1 < len(blocks) && numbers(blocks[index+1], block) {
			join(blocks[index+1], block, true)
			continue
		}
		result = append(result, block)
	}
	return result
}

// maxTagFormulas bounds the formulas of a tag typeset with math (\tag{$A$}, \tag{NLS$_a$},
// \tag{$R_1$-$R_2$}): a tag is a short number, not a run of formulas.
const maxTagFormulas = 3

// isEquationNumber: a paragraph of the equation's entity that prints only "(number)". A tag typeset
// with math (\tag{$A$}) reads as text and inline formulas, "(" 𝐴 ")"; each formula stands for one
// character of the number, so the shape is the same and no word space may separate its parts.
func isEquationNumber(block *Block) bool {
	if block.Type != "paragraph" || block.Entity == nil {
		return false
	}
	var text strings.Builder
	formulas := 0
	for _, span := range block.Content {
		switch span.Type {
		case "text":
			text.WriteString(span.Text)
		case "math":
			formulas++
			text.WriteString("x")
		default:
			return false
		}
	}
	tag := stripSpace(text.String())
	return tag != rulePlaceholder && formulas <= maxTagFormulas && equationTag.MatchString(tag)
}

// numbers is whether a paragraph next to a display is its number: they stand in one entity, or TeX shipped them in one line and the display
// is read where it was set (boxedformula.go).
func numbers(display, number *Block) bool {
	return display.Type == "display_math" &&
		(equalValues(display.Entity, number.Entity) || number.Owner != nil && equalValues(display.Owner, number.Owner))
}

func join(display, number *Block, before bool) {
	if before {
		display.Content = append(append([]*Span{}, number.Content...), display.Content...)
	} else {
		display.Content = append(display.Content, number.Content...)
	}
	for _, page := range number.Pages {
		display.Pages = union(display.Pages, page)
	}
}
