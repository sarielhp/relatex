package contrast

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Field is the document's record of the light theme's adjusted inks.
const Field = "ink_adjustments"

// Version is the record's schema version.
const Version = "ink-adjustments-1"

// Theme is one palette's backgrounds behind text: the page, theorem-like structures and proofs
// (the custom properties --bg, --theorem-bg and --proof-bg of the HTML stylesheet).
type Theme struct {
	Name        string
	Lighten     bool
	Backgrounds map[string]string
}

// Light is the light palette, the PDF's paint, which the browser checks measure.
var Light = Theme{Name: "light", Backgrounds: map[string]string{"page": "#faf9f6", "theorem": "#eef3fb", "proof": "#eef7ea"}}

// Dark is the reading page's default palette.
var Dark = Theme{Name: "dark", Lighten: true, Backgrounds: map[string]string{"page": "#1b1d22", "theorem": "#202836", "proof": "#1f2a21"}}

// InksOf are the document's text colours (#rrggbb, black excluded), each with the backgrounds it
// is shown on: "fill:#rrggbb" on an author's fill (FillOfSpan, BehindSpans), else "theorem" or "proof"
// inside such a structure (the innermost one), "page" otherwise.
func InksOf(doc *paperdoc.Document) map[string][]string {
	inks := map[string][]string{}
	if doc == nil {
		return inks
	}
	parents := map[string]string{}
	for id, node := range doc.Nodes {
		if node == nil {
			continue
		}
		for _, child := range node.Children {
			parents[child] = id
		}
	}
	canvas, backdrops, panels := CanvasOf(doc), DocumentBackdropsOf(doc), PanelGrounds(doc)
	for id, node := range doc.Nodes {
		if node == nil || len(node.Content) == 0 {
			continue
		}
		structure := backgroundOf(id, doc.Nodes, parents)
		if canvas != "" {
			structure = FillKind(canvas)
		}
		// a fill rule of the list (099) is innermost, then the PDF's backdrop (113), a cell's own
		// fill, then the ground of the box the block is in, then the canvas (107)
		eachSpanList(node.Content, func(list []*paperdoc.Span, base string) { addInks(inks, doc, list, base, structure, backdrops) }, 0, panels[id])
	}
	return inks
}

// addInks adds the text colours of one content list set on base (a table cell's fill, "" for none),
// each on its fill or else on structure.
func addInks(inks map[string][]string, doc *paperdoc.Document, list []*paperdoc.Span, base, structure string, backdrops Backdrops) {
	fills := BehindSpansOn(list, base, backdrops)
	for index, span := range list {
		kind := structure
		if fills[index] != "" {
			kind = FillKind(fills[index])
		}
		for _, color := range spanInks(doc, span) {
			if _, valid := Parse(color); valid && color != "#000000" && !slices.Contains(inks[color], kind) {
				inks[color] = append(inks[color], kind)
			}
		}
	}
}

// spanInks are the colours a span's ink has: its own and, for a formula, those of its parts.
func spanInks(doc *paperdoc.Document, span *paperdoc.Span) []string {
	if span == nil || span.Type == "rule" {
		return nil
	}
	colors := []string{}
	if span.Color != nil {
		colors = append(colors, *span.Color)
	}
	if span.Type != "math" || span.Node == nil || doc.Nodes[*span.Node] == nil {
		return colors
	}
	for _, part := range doc.Nodes[*span.Node].MathColors {
		colors = append(colors, part.Color)
	}
	return colors
}

// backgroundOf is the background behind a node's text: its innermost theorem or proof, else the page.
func backgroundOf(id string, nodes map[string]*paperdoc.Node, parents map[string]string) string {
	for current, seen := id, 0; current != "" && seen <= len(nodes); current, seen = parents[current], seen+1 {
		node := nodes[current]
		if node == nil {
			continue
		}
		switch node.Type {
		case "theorem":
			return "theorem"
		case "proof":
			return "proof"
		}
	}
	return "page"
}

// backgrounds are the palette's backgrounds of kinds, the page when there are none.
func (t Theme) backgrounds(kinds []string) []RGB {
	if len(kinds) == 0 {
		kinds = []string{"page"}
	}
	result := []RGB{}
	for _, kind := range kinds {
		hex, isFill := fillOfKind(kind)
		if !isFill {
			hex = t.Backgrounds[kind]
		}
		background, _ := Parse(hex)
		result = append(result, background)
	}
	return result
}

// Background is the one of kinds' backgrounds on which a colour reads worst.
func (t Theme) Background(color RGB, kinds []string) RGB {
	var worst RGB
	ratio := math.Inf(1)
	for _, background := range t.backgrounds(kinds) {
		if value := Ratio(color, background); value < ratio {
			worst, ratio = background, value
		}
	}
	return worst
}

// Shown is ink as this palette shows it on kinds' backgrounds: adjusted to TextRatio on every one
// of them when it reads too faintly, otherwise itself.
func (t Theme) Shown(color string, kinds []string) string {
	ink, ok := Parse(color)
	if !ok {
		return color
	}
	adjusted := Adjust(ink, t.backgrounds(kinds), TextRatio, t.Lighten)
	if adjusted == ink {
		return color
	}
	return adjusted.Hex()
}

// AdjustmentsOf is the record of the light palette's adjusted inks (§7.4 decision 1): each ink
// that fails TextRatio on one of its page backgrounds, with the colour shown instead, the
// background on which that colour reads worst, and the worst ratios of both; then, for each fill
// the ink is set on and fails on (decision 099), one item naming that fill, adjusted toward black
// or white (LightensOn). A hidden ink (HiddenOf) has no page item. Nil when no ink needs one.
func AdjustmentsOf(doc *paperdoc.Document) map[string]any {
	return ReadAdjustments(doc).Map()
}

// AdjustmentSet holds the exact light-theme ink changes in document order.
type AdjustmentSet []Adjustment

// Adjustment is one source ink and its replacement on a page or fill.
type Adjustment struct {
	Ink, Adjusted, Background, Fill string
	Ratio, AdjustedRatio            float64
}

// ReadAdjustments computes the light-theme adjustments for the document.
func ReadAdjustments(doc *paperdoc.Document) AdjustmentSet {
	inks := InksOf(doc)
	colors := make([]string, 0, len(inks))
	for color := range inks {
		colors = append(colors, color)
	}
	sort.Strings(colors)
	taken := takenColors(doc, colors)
	hidden := HiddenOf(doc)
	var items AdjustmentSet
	for _, color := range colors {
		page := PageKinds(inks[color])
		if len(page) > 0 && !hidden[color] { // a hidden ink stays invisible on the page
			items = appendAdjustment(items, color, page, "", taken)
		}
		for _, fill := range FillsOf(inks[color]) {
			items = appendAdjustment(items, color, []string{FillKind(fill)}, fill, taken)
		}
	}
	return items
}

// Map encodes the adjustments for document.json, omitting an empty record.
func (a AdjustmentSet) Map() map[string]any {
	if len(a) == 0 {
		return nil
	}
	items := make([]any, len(a))
	for i, adjustment := range a {
		item := map[string]any{
			"ink": adjustment.Ink, "adjusted": adjustment.Adjusted, "background": adjustment.Background,
			"minimum_ratio": TextRatio, "ratio": adjustment.Ratio, "adjusted_ratio": adjustment.AdjustedRatio,
		}
		if adjustment.Fill != "" {
			item["fill"] = adjustment.Fill
		}
		items[i] = item
	}
	return map[string]any{"schema_version": Version, "theme": Light.Name, "method": "oklch-lightness-bisection", "items": items}
}

// appendAdjustment appends the item of color on kinds when it fails there; fill names the fill
// of a fill's item, "" for the page's.
func appendAdjustment(items AdjustmentSet, color string, kinds []string, fill string, taken map[string]bool) AdjustmentSet {
	ink, _ := Parse(color)
	backgrounds := Light.backgrounds(kinds)
	lighten := false
	if fill != "" {
		lighten = LightensOn(backgrounds[0])
	}
	adjusted := Adjust(ink, backgrounds, TextRatio, lighten)
	if adjusted == ink {
		return items
	}
	adjusted = Distinct(adjusted, ink, lighten, func(hex string) bool { return taken[hex] })
	taken[adjusted.Hex()] = true
	return append(items, Adjustment{
		Ink: color, Adjusted: adjusted.Hex(), Background: Light.Background(adjusted, kinds).Hex(), Fill: fill,
		Ratio: round2(Worst(ink, backgrounds)), AdjustedRatio: round2(Worst(adjusted, backgrounds)),
	})
}

// takenColors are the colours an adjustment may not become: the document's text colours and the
// text paint's inks, which the page shows as themselves.
func takenColors(doc *paperdoc.Document, colors []string) map[string]bool {
	taken := map[string]bool{}
	for _, color := range colors {
		taken[color] = true
	}
	if doc == nil {
		return taken
	}
	paint, _ := doc.Extra["text_paint"].(map[string]any)
	list, _ := paint["inks"].([]any)
	for _, value := range list {
		if text, ok := value.(string); ok {
			taken[text] = true
		} else if value != nil {
			taken[fmt.Sprint(value)] = true
		}
	}
	return taken
}

// RecordedOf maps each recorded ink of the document, by its Context, to the colour the light
// palette shows instead.
func RecordedOf(doc *paperdoc.Document) map[string]string {
	if doc == nil {
		return nil
	}
	record, ok := doc.Extra[Field].(map[string]any)
	if !ok {
		return nil
	}
	items, _ := record["items"].([]any)
	result := map[string]string{}
	for _, value := range items {
		item, _ := value.(map[string]any)
		fill, _ := item["fill"].(string)
		ink, _ := item["ink"].(string)
		adjusted, _ := item["adjusted"].(string)
		result[Context(ink, fill)] = adjusted
	}
	return result
}

// Context names an ink on a fill ("#rrggbb on #rrggbb"), or on the page (the ink itself) when
// fill is "".
func Context(ink, fill string) string {
	if fill == "" {
		return ink
	}
	return ink + " on " + fill
}
