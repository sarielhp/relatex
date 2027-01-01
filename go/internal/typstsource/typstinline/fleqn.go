package typstinline

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// printedNumber is an equation's number as text.
var printedNumber = regexp.MustCompile(`\A\([^()\s]{1,14}\)\z`)

const equationLine = "#block(width: 100%, spacing: ltd-room)[#set par(leading: 0pt, first-line-indent: 0pt); "

// lineOfEquation is an equation LaTeX set as a line of text, the formula at the left and its number at the right edge:
// the standard classes do so with the fleqn option (papers2/0487). It is a block of that line, its room its own: a
// formula in running text takes room from the lines beside it, and two of these with limits stood on one another.
// "" for any other paragraph.
func lineOfEquation(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	if formula := loneDisplay(ctx, node); formula != nil {
		return equationLine + strtext.Strip(Inline(ctx, env, []*paperdoc.Span{formula}, node.ID, 0)) + "]"
	}
	if node.Semantics == nil || !node.Semantics.KindIs("equation") {
		return ""
	}
	formula, number := -1, -1
	for index, span := range node.Content {
		switch {
		case blankTextSpan(span):
		case span.Type == "math" && formula < 0:
			formula = index
		case span.Type == "text" && formula >= 0 && number < 0 && printedNumber.MatchString(strtext.Strip(strtext.PtrText(span.Text))):
			number = index
		default:
			return ""
		}
	}
	if number < 0 {
		return ""
	}
	left := strtext.Strip(Inline(ctx, env, node.Content[:number], node.ID, 0))
	right := strings.TrimSpace(Inline(ctx, env, node.Content[number:], node.ID, 0))
	return equationLine + left + " #h(1fr) " + right + "]"
}

// loneDisplay is the formula in display style that is all of a paragraph, nil for any other paragraph. ntheorem's own \[ \] sets such
// lines in a theorem: as a paragraph it had the indent of one beside its own, and so had the words that go on behind it.
func loneDisplay(ctx *core.Ctx, node *paperdoc.Node) *paperdoc.Span {
	var formula *paperdoc.Span
	for _, span := range node.Content {
		if blankTextSpan(span) {
			continue
		}
		if formula != nil || span.Type != "math" || span.Node == nil {
			return nil
		}
		formula = span
	}
	if formula == nil {
		return nil
	}
	if math := ctx.Node(*formula.Node); math.MathML == nil || !displayStyle.MatchString(*math.MathML) {
		return nil
	}
	return formula
}

var displayStyle = regexp.MustCompile(`\A<math[^>]*><mstyle displaystyle="true"`)
