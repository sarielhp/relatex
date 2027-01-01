// Package inks is the colours of text and formulas as the Typst writer shows them.
package inks

import (
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// The losses of a colour: it cannot be read where this writer sets the text, or it is that of a part of a formula.
const (
	unreadInk = "the colour of text is left out: it cannot be read on white paper, and the page behind it is not painted"
	partInks  = "the colours of parts of a formula are left out"
	Cells     = "the colours behind the cells of a matrix are left out"
)

// wholeFormula is the path of a formula's own element.
const wholeFormula = "/math"

// Usual is the ink of more than half of a document's letters as this writer shows it: a theme of slides sets all text in a dark grey.
// "" where that is black, or a colour that does not read on paper.
func Usual(document *paperdoc.Document) string {
	letters, all := map[string]int{}, 0
	for _, node := range document.Nodes {
		for _, span := range node.Content {
			if span.Type == "text" {
				count := utf8.RuneCountInString(strtext.PtrText(span.Text))
				letters[strtext.PtrText(span.Color)] += count
				all += count
			}
		}
	}
	for ink, count := range letters {
		if 2*count > all {
			if shown, reads := inkOnPaper(document, ink); reads {
				return shown
			}
		}
	}
	return ""
}

// inkOnPaper is an ink as the light page shows it, and whether it reads on paper.
func inkOnPaper(document *paperdoc.Document, ink string) (shown string, reads bool) {
	shown = markup.SpanInk(ink)
	if shown == "" {
		return "", true
	}
	if adjusted, ok := contrast.RecordedOf(document)[contrast.Context(ink, "")]; ok {
		return markup.SpanInk(adjusted), true
	}
	return shown, readsOnPaper(shown)
}

// Ink is the colour that something is written in, "" for the text's own, and what of the author's colours that leaves out, "" for nothing: the
// caller declares it.
type Ink struct{ Color, Loss string }

// Shown is the ink this writer prints a span in: the ink the light page shows on what is behind the text (decision 099: white on black reads,
// black on black does not), the author's own in code and captions between rules. A link outside a table has the look of this writer's links.
func Shown(ctx *core.Ctx, env core.Env, span *paperdoc.Span) Ink {
	ink := strtext.PtrText(span.Color)
	if env.Ground == "" && env.TableDepth == 0 {
		switch {
		case env.ColorText:
			return unusual(ctx, markup.SpanInk(ink))
		case span.ExternalLink != nil:
			return Ink{}
		}
	}
	return inkOn(ctx, env, ink)
}

// inkOn is an ink as it shows on the cell's colour or the paper: the recorded adjustment, else the ink itself. One that
// reads on neither was set on a page colour this writer does not paint (white on a dark slide): the text keeps its own.
func inkOn(ctx *core.Ctx, env core.Env, ink string) Ink {
	if env.Ground != "" {
		if markup.SpanInk(ink) == "" {
			return Ink{}
		}
		if adjusted, ok := contrast.RecordedOf(ctx.Doc.Document)[contrast.Context(ink, env.Ground)]; ok {
			ink = adjusted
		}
		if ink == ctx.Page.Ink {
			return Ink{}
		}
		return Ink{Color: markup.SpanInk(ink)}
	}
	shown, reads := inkOnPaper(ctx.Doc.Document, ink)
	if !reads {
		return Ink{Loss: unreadInk}
	}
	return unusual(ctx, shown)
}

// unusual is an ink unless it is the document's usual one, which is the text's own.
func unusual(ctx *core.Ctx, ink string) Ink {
	if ink == ctx.Page.Ink {
		return Ink{}
	}
	return Ink{Color: ink}
}

func readsOnPaper(ink string) bool {
	color, ok := contrast.Parse(ink)
	paper, _ := contrast.Parse(contrast.Paper)
	return ok && contrast.Ratio(color, paper) >= contrast.TextRatio
}

// Display is the colour of a displayed formula. A numbered one keeps the text's: its number has it in print.
func Display(ctx *core.Ctx, env core.Env, span *paperdoc.Span, numbered bool) Ink {
	ink := Formula(ctx, env, span)
	if ink.Color != "" && numbered {
		return Ink{Loss: partInks}
	}
	return ink
}

// Formula is Shown for a formula, whose colours the document records on its parts. One with more than one colour is left in the
// text's own.
func Formula(ctx *core.Ctx, env core.Env, span *paperdoc.Span) Ink {
	ink := Shown(ctx, env, span)
	if ink.Color != "" {
		return ink
	}
	node := ctx.Node(markup.ReqStr(span.Node, "node"))
	switch {
	case len(node.MathColors) == 0:
		return ink
	case len(node.MathColors) > 1 || node.MathColors[0].Path != wholeFormula:
		return Ink{Loss: partInks}
	}
	return inkOn(ctx, env, node.MathColors[0].Color)
}
