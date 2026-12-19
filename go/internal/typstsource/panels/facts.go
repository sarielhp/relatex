package panels

import "github.com/sarielhp/relatex/internal/typstsource/core"

// FactsOf is the panels unit's view of the document, read through the Ctx: the document's structure (bibliography
// items, theorem heads, headings, parents) and the page geometry. Every func reads the live state when called.
func FactsOf(ctx *core.Ctx) *Facts {
	return &Facts{
		Bibliography: func(id string) bool { return len(ctx.Citations.InBlock(id)) > 0 },
		HeadSkip:     ctx.Theorems.HeadSkip,
		Heading:      func(id string) bool { _, ok := ctx.Headings.Level(id); return ok },
		Page:         ctx.Page,
		ParentID:     ctx.Parents.ID,
	}
}
