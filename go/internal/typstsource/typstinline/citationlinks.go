package typstinline

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// The links that print has in a citation: (Adams, 2020; Baker, 2021) leads to two entries.

// citedMarkup is a piece of a citation in Typst.
func citedMarkup(ctx *core.Ctx, span *paperdoc.Span) string {
	if span.Type == "math" {
		// A formula in the label (ABC$^+$24a) prints as math: as emphasized text it is
		// no equation, and the model formula then pairs with nothing.
		return "$" + mathBody(ctx, ctx.Node(markup.ReqStr(span.Node, "node"))) + "$"
	}
	return strtext.Escape(strtext.PtrText(span.Text))
}

// linkedCitation writes an author-year citation with each of its printed links as one; "" when it records none to an entry of the
// document.
func linkedCitation(ctx *core.Ctx, group []*paperdoc.Span) string {
	var out strings.Builder
	found := false
	for start := 0; start < len(group); {
		end := start
		var words strings.Builder
		for ; end < len(group) && samePrintedLink(group[start], group[end]); end++ {
			words.WriteString(citedMarkup(ctx, group[end]))
		}
		body := words.String()
		label := entryLabel(ctx, ctx.Citations.LinkedKey(group[start].CitationLink))
		start = end
		if label == "" || strtext.Strip(body) == "" {
			out.WriteString(body)
			continue
		}
		found = true
		out.WriteString(strtext.Lead(body) + "#citeas(<" + label + ">)[" + strtext.Strip(body) + "]")
		if start < len(group) {
			out.WriteString(";") // the end of the code: print may go on with a semicolon or a bracket
		}
		out.WriteString(strtext.Trail(body))
	}
	if !found {
		return ""
	}
	return out.String()
}

func samePrintedLink(one, other *paperdoc.Span) bool {
	if one.CitationLink == nil || other.CitationLink == nil {
		return one.CitationLink == other.CitationLink
	}
	return *one.CitationLink == *other.CitationLink
}

// entryLabel is the label of the entry a key names, "" when it has none in the document.
func entryLabel(ctx *core.Ctx, key string) string {
	label, ok := ctx.LabelReader().Lookup(core.CitationLabel(key))
	if key == "" || !ok || ctx.LabelReader().Before(core.CitationLabel(key)) == "" {
		return ""
	}
	return label
}

// linkedRunes is the key that each rune of a citation is a link to.
func linkedRunes(ctx *core.Ctx, group []*paperdoc.Span) []string {
	keys := []string{}
	for _, span := range group {
		text := strtext.PtrText(span.Text)
		if span.Type == "math" {
			text = ctx.MathText(span)
		}
		keys = append(keys, slices.Repeat([]string{ctx.Citations.LinkedKey(span.CitationLink)}, strtext.Size(text))...)
	}
	return keys
}

// linkedFirst are the places of a label, those that are links to its entry first. The number of a page is no label ("[1-3, p. 2]").
func linkedFirst(runes []rune, places []int, linked []string, key string) []int {
	places = slices.DeleteFunc(places, func(place int) bool {
		return linkRank(linked, place, key) > 0 && locatorBefore.MatchString(string(runes[max(0, place-locatorReach):place]))
	})
	slices.SortStableFunc(places, func(a, b int) int { return linkRank(linked, a, key) - linkRank(linked, b, key) })
	return places
}

// locatorBefore is the word that makes the number behind it one of a place in the work cited.
var locatorBefore = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:pp?|pages?|ch(?:ap(?:ter)?)?|sec(?:t|tions?)?|theorems?|thms?|th|lemmas?|lem|prop(?:ositions?)?|` +
	`cor(?:ollary)?|def(?:inition)?|eqs?|equations?|figs?|figures?|tables?|no|nr|vol|volume|part|remark|example|ex|appendix|app|line|step)\.?[\s~]*$|[§#]\s*$`)

// locatorReach is how many characters before a number are read for such a word.
const locatorReach = 16

func linkRank(linked []string, place int, key string) int {
	if place < len(linked) && linked[place] == key {
		return 0
	}
	return 1
}
