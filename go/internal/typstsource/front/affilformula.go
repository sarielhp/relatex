package front

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Formulas inside an affiliation (affilformula.go): "Center for Astrophysics $|$ Harvard & Smithsonian" (papers3/0669).
// The front matter keeps an affiliation's text only, so the formula printed as text.

// formulaPlace: a formula of the author blocks and the bytes of the affiliation that are its text.
type formulaPlace struct {
	from, to int
	span     *paperdoc.Span
}

// affiliationText is the affiliation's markup, each formula that the author blocks have in it as that formula.
func affiliationText(ctx *core.Ctx, env core.Env, affiliation string) string {
	var line strings.Builder
	at := 0
	for _, place := range affiliationFormulas(ctx, affiliation) {
		if place.from < at {
			continue
		}
		line.WriteString(strtext.Escape(affiliation[at:place.from]))
		line.WriteString(strtext.Strip(ctx.Inline([]*paperdoc.Span{place.span}, "", 0, env)))
		at = place.to
	}
	line.WriteString(strtext.Escape(affiliation[at:]))
	return line.String()
}

// affiliationFormulas are the places of the author blocks' formulas in the affiliation, in its order: a formula is in it
// when its text stands there between the words printed on its two sides.
func affiliationFormulas(ctx *core.Ctx, affiliation string) []formulaPlace {
	places := []formulaPlace{}
	for _, id := range fm(ctx).authorBlocks {
		spans := rowSpans(ctx.Node(id).Content)
		for index := 1; index+1 < len(spans); index++ {
			if spans[index].Type != "math" {
				continue
			}
			before, after := lastWord(textUpTo(spans, index)), firstWord(remainingText(textAfter(spans, index)))
			formula := ctx.MathText(spans[index])
			if before == "" || after == "" || formula == "" {
				continue
			}
			pattern := regexp.MustCompile(regexp.QuoteMeta(before) + `\s*(` + regexp.QuoteMeta(formula) + `)\s*` + regexp.QuoteMeta(after))
			if found := pattern.FindStringSubmatchIndex(affiliation); found != nil {
				places = append(places, formulaPlace{from: found[2], to: found[3], span: spans[index]})
			}
		}
	}
	slices.SortStableFunc(places, func(a, b formulaPlace) int { return cmp.Compare(a.from, b.from) })
	return places
}

// wordJoiners: the signs that stand between two words of an affiliation and are no author's mark (a plus is one).
const wordJoiners = "|&/"

// joinsWords reports whether the formula is only such a sign.
func joinsWords(formula string) bool {
	return formula != "" && strings.Trim(formula, wordJoiners) == ""
}

// textUpTo is the text on the line that ends before the span at index, back to a span of another kind.
func textUpTo(spans []*paperdoc.Span, index int) string {
	from := index
	for from > 0 && spans[from-1].Type == "text" && !spans[from-1].LineBreak {
		from--
	}
	return remainingText(spans[from:index])
}

// textAfter are the text spans on the line right after the span at index.
func textAfter(spans []*paperdoc.Span, index int) []*paperdoc.Span {
	to := index + 1
	for to < len(spans) && spans[to].Type == "text" && !spans[to].LineBreak {
		to++
	}
	return spans[index+1 : to]
}

// lastWord is the text's last word if it holds a letter, else "".
func lastWord(text string) string {
	words := strings.Fields(text)
	if len(words) == 0 || !strings.ContainsFunc(words[len(words)-1], unicode.IsLetter) {
		return ""
	}
	return words[len(words)-1]
}

// firstWord is the text's first word if it holds a letter, else "".
func firstWord(text string) string {
	words := strings.Fields(text)
	if len(words) == 0 || !strings.ContainsFunc(words[0], unicode.IsLetter) {
		return ""
	}
	return words[0]
}
