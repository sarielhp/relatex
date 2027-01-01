package contrast

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Grounds says which spans on a fill rule carry the fill themselves. The rule is drawn once, in TeX's size and place;
// text the browser wraps to another line, or sets wider than TeX did, leaves it. An ink that reads on the page too stays
// readable there; one that does not (white on black) needs the fill behind it wherever it goes. On the rule the span's
// own ground has the rule's colour and does not show.
type Grounds struct {
	doc      *paperdoc.Document
	recorded map[string]string
	page     []RGB
}

// GroundsOf reads the document's recorded inks and what is behind its text: the PDF's canvas (CanvasOf), or else the
// light theme's page, theorems and proofs. The dark theme's inks on a fill read on its page too (OnDarkFill).
func GroundsOf(doc *paperdoc.Document) Grounds {
	kinds := []string{"page", "theorem", "proof"}
	if canvas := CanvasOf(doc); canvas != "" {
		kinds = []string{FillKind(canvas)}
	}
	return Grounds{doc: doc, recorded: RecordedOf(doc), page: Light.backgrounds(kinds)}
}

// Carries reports whether span, set on a rule's fill (BehindSpans, "" for none), has an ink that does not read off it.
func (g Grounds) Carries(span *paperdoc.Span, fill string) bool {
	return fill != "" && slices.ContainsFunc(spanInks(g.doc, span), func(ink string) bool {
		shown := ink
		if adjusted, ok := g.recorded[Context(ink, fill)]; ok {
			shown = adjusted
		}
		color, valid := Parse(shown)
		return valid && ink != "#000000" && Worst(color, g.page) < TextRatio
	})
}
