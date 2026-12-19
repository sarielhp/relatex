package typstfloats

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// floatCaptionHead is a float caption's head in captionHead's match layout (the characters it takes, then the
// supplement, the number and the separator), nil for none. It consumes typed CaptionParts/CaptionHeadText
// from paperdoc (falling back to PrintedHead for legacy document.json files) and delegates head matching
// to paperdoc.MatchPrintedCaptionHead.
func floatCaptionHead(caption, textNode *paperdoc.Node, text string) []int {
	derived := derivedCaptionHead(textNode, text)
	printed, observed := paperdoc.CaptionHeadText(caption)
	if !observed {
		return derived
	}
	if printed == "" {
		return nil
	}
	// The drawn rules the caption opens with (LIPIcs, read past as 113m reads them) are one mark each in text.
	rules := paperdoc.LeadingRuleSpans(textNode.Content) * len(markup.Marker)
	span, found := paperdoc.MatchPrintedCaptionHead(text, printed, []rune(markup.Marker)[0], rules)
	if !found || (derived != nil && derived[5] == span.End) {
		return derived
	}
	return span.MatchInts()
}

// derivedCaptionHead (frozen legacy reading): a head with a separator, else a bare bold head.
func derivedCaptionHead(textNode *paperdoc.Node, text string) []int {
	if match := markup.CaptionHead.FindStringSubmatchIndex(text); match != nil {
		return match
	}
	return bareCaptionHead(textNode, text)
}
