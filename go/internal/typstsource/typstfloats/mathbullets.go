package typstfloats

import (
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// mathBulletSkip returns the marked offset just past an item's first span when that span is a
// formula printing the list's own marker ($•$, $∗$ …), and the Typst math marker for that
// symbol so the span is not printed again beside it or replaced by a wrong bullet (M19,
// papers5/1480). Where the document names the item's label (named), any lone sign is one ($▶$, slides/0007). Returns
// (0, "", false) for any other first span.
func mathBulletSkip(ctx *core.Ctx, first *paperdoc.Node, base int, named bool) (int, string, bool) {
	offset := base
	for _, span := range markup.DropText(first.Content, base) {
		if span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) == "" {
			offset += strtext.Size(strtext.PtrText(span.Text))
			continue
		}
		if span.Type != "math" {
			return 0, "", false
		}
		text := strtext.Strip(ctx.MathText(span))
		if !isBulletText(text) && !(named && loneSign(text)) {
			return 0, "", false
		}
		return offset + 1, mathBulletMarker(text), true
	}
	return 0, "", false
}

// mathBulletMarker returns a Typst math marker preserving the exact symbol recorded by TeX
// (checked against Typst 0.15.1 pdftotext extraction).
func mathBulletMarker(text string) string {
	switch text {
	case "•":
		return "$bullet$"
	case "∗":
		return "$ast.op$"
	case "*":
		return `$\*$`
	case "-":
		return `$"-"$`
	}
	return "$" + text + "$"
}

// loneSign is whether a text is one sign, no letter, digit or bracket.
func loneSign(text string) bool {
	sign, size := utf8.DecodeRuneInString(text)
	return size > 0 && size == len(text) && unicode.IsSymbol(sign)
}

func isBulletText(text string) bool {
	switch text {
	case "•", "·", "∙", "◦", "▪", "–", "-", "*", "∗":
		return true
	}
	return false
}
