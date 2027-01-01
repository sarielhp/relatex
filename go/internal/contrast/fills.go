package contrast

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// fillPrefix starts the background kind of text on an author's fill: "fill:#rrggbb".
const fillPrefix = "fill:"

// fillMinimumSP is the least height plus depth of a fill (4 pt): a thinner coloured rule is a
// line beside the text, not a box behind it.
const fillMinimumSP = 262144

// FillOfSpan is the colour a span paints behind the spans after it (decision 099): a rule in its own
// #rrggbb colour (\colorbox, a listings or tcolorbox background, a beamer box) whose right margin
// takes back exactly its width, so the text after it is set on it, at least 4 pt high. "" for
// any other span.
func FillOfSpan(span *paperdoc.Span) string {
	if span == nil || span.Type != "rule" || span.Color == nil {
		return ""
	}
	color := *span.Color
	if _, valid := Parse(color); !valid {
		return ""
	}
	width := spOf(span.WidthSP, span.Extra, "width_sp")
	if width <= 0 || spOf(span.MarginRightSP, span.Extra, "margin_right_sp") != -width || spOf(span.MarginLeftSP, span.Extra, "margin_left_sp") != 0 {
		return ""
	}
	if spOf(span.HeightSP, span.Extra, "height_sp")+spOf(span.DepthSP, span.Extra, "depth_sp") < fillMinimumSP {
		return ""
	}
	return color
}

// spOf reads a scaled-point dimension from a typed pointer, falling back to extra when non-integer.
func spOf(value *int64, extra map[string]any, key string) float64 {
	if value != nil {
		return float64(*value)
	}
	return floatValue(extra[key])
}

func floatValue(value any) float64 {
	switch typed := value.(type) {
	case int64:
		return float64(typed)
	case canonjson.Float:
		return float64(typed)
	case float64:
		return typed
	}
	return 0
}

// BehindSpans is, for each span of one content list, the fill painted behind it: that of the last
// fill rule before it in the list, when the span's middle lies within the fill's width; "" when
// there is none. The spans after a fill advance by their TeX widths (rules and images) or by an
// estimate of half an em per character (text), so text set past a small box (a section number's
// box, paper 1021) or after a frame's rules (paper 344) is not on it. A table's cells are lists
// of their own.
func BehindSpans(content []*paperdoc.Span) []string { return BehindSpansOn(content, "", nil) }

// BehindSpansOn is BehindSpans for a list set on base, a table cell's own fill (CellFillOf; "" for none), with
// the PDF's backdrops (decision 113): a span no fill rule of the list covers is on the cell's fill, and
// outside a filled cell on the fill the PDF paints behind its text (Backdrops.OfSpan). A backdrop is
// matched by ink and words, not by position, so it never overrides a cell's own fill.
func BehindSpansOn(content []*paperdoc.Span, base string, backdrops Backdrops) []string {
	result := make([]string, len(content))
	fill, width, pen := "", 0.0, 0.0
	for index, span := range content {
		advance := advanceOfSpan(span)
		result[index] = base
		if base == "" {
			result[index] = backdrops.OfSpan(span)
		}
		if fill != "" && pen+float64(advance/2) <= width {
			result[index] = fill
		}
		if color := FillOfSpan(span); color != "" {
			fill, width, pen = color, spOf(span.WidthSP, span.Extra, "width_sp"), 0
			continue
		}
		pen += advance
	}
	return result
}

// emSP is the size of text without a recorded one (10 pt).
const emSP = 655360

// advanceOfSpan is how far a span moves along its line, in scaled points: a rule's width and margins,
// an image's width, half an em for each character of a text, 0 for anything else.
func advanceOfSpan(span *paperdoc.Span) float64 {
	if span == nil {
		return 0
	}
	switch span.Type {
	case "rule":
		return spOf(span.WidthSP, span.Extra, "width_sp") + spOf(span.MarginLeftSP, span.Extra, "margin_left_sp") + spOf(span.MarginRightSP, span.Extra, "margin_right_sp")
	case "image":
		return spOf(span.WidthSP, span.Extra, "width_sp")
	}
	if span.Text == nil {
		return 0
	}
	size := float64(emSP)
	if span.Style != nil {
		if value := spOf(span.Style.SizeSP, span.Style.Extra, "size_sp"); value > 0 {
			size = value
		}
	}
	return float64(utf8.RuneCountInString(*span.Text)) * size / 2
}

// CellFillOf is the colour colortbl paints behind a rich table cell (\cellcolor, \rowcolor,
// \columncolor, \rowcolors: the grid cell's fill), "" for none.
func CellFillOf(cell *paperdoc.Cell) string {
	if cell == nil {
		return ""
	}
	fill, _ := cell.Extra["fill"].(string)
	if _, valid := Parse(fill); !valid {
		return ""
	}
	return fill
}

// eachSpanList calls visit with a content list and with the content of every cell of its rich
// tables, nested tables too, as inline.Deep reads them, each with the cell fill it is set on
// (base): the box its whole content is on (CellBoxesOf; the cell's own fill is then visited with an empty list), else the
// cell's own, else that of the cell around its table ("" on the page).
func eachSpanList(content []*paperdoc.Span, visit func(list []*paperdoc.Span, base string), depth int, base string) {
	if depth > 64 {
		return
	}
	visit(content, base)
	for _, span := range content {
		if span == nil || span.Type != "table_grid" || !span.Grid.Rich() {
			continue
		}
		boxes := CellBoxesOf(span.Grid)
		for _, cell := range span.Grid.Cells {
			fill := CellFillOf(cell)
			if fill == "" {
				fill = base
			}
			if cell != nil && cell.ID != nil && boxes[*cell.ID] != "" {
				visit(nil, fill)
				fill = boxes[*cell.ID]
			}
			eachSpanList(cell.Content, visit, depth+1, fill)
		}
	}
}

// deepSpans is inline.Deep on typed spans: every span, then a symbol's image, then the content of
// each rich cell in row and column order, nested tables' cells too.
func deepSpans(content []*paperdoc.Span) []*paperdoc.Span {
	result := []*paperdoc.Span{}
	for _, span := range content {
		if span == nil {
			continue
		}
		result = append(result, span)
		if span.Image != nil && span.Type == "symbol" {
			result = append(result, span.Image)
		}
		if span.Type != "table_grid" || !span.Grid.Rich() {
			continue
		}
		cells := slices.Clone(span.Grid.Cells)
		slices.SortStableFunc(cells, func(a, b *paperdoc.Cell) int {
			if order := cmp.Compare(intOr(a.Row), intOr(b.Row)); order != 0 {
				return order
			}
			return cmp.Compare(intOr(a.Column), intOr(b.Column))
		})
		for _, cell := range cells {
			result = append(result, deepSpans(cell.Content)...)
		}
	}
	return result
}

func intOr(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// FillKind is the background kind of text on fill.
func FillKind(fill string) string { return fillPrefix + fill }

// fillOfKind is the fill a kind names, if it names one.
func fillOfKind(kind string) (string, bool) {
	return strings.CutPrefix(kind, fillPrefix)
}

// PageKinds are kinds without the fills: the theme's own backgrounds.
func PageKinds(kinds []string) []string {
	result := []string{}
	for _, kind := range kinds {
		if _, isFill := fillOfKind(kind); !isFill {
			result = append(result, kind)
		}
	}
	return result
}

// FillsOf are the fills among kinds, sorted.
func FillsOf(kinds []string) []string {
	result := []string{}
	for _, kind := range kinds {
		if fill, isFill := fillOfKind(kind); isFill {
			result = append(result, fill)
		}
	}
	sort.Strings(result)
	return result
}

// LightensOn reports whether text on fill reads by growing lighter: white contrasts with the fill
// more than black. Otherwise it darkens. One of the two always reaches 4.5:1.
func LightensOn(fill RGB) bool {
	return Ratio(RGB{1, 1, 1}, fill) > Ratio(RGB{}, fill)
}

// The dark theme's counterpart of a light fill has OKLCH lightness darkFillBase plus darkFillSpan
// times the fill's distance from white: a near-white listing background becomes a box just above
// the dark page (#1b1d22, lightness 0.22), a mid-tone box a darker one of its hue.
const (
	darkFillBase = 0.24
	darkFillSpan = 0.6
)

// DarkFill is the fill as the dark theme paints it (decision 099): a fill on which text reads by
// growing lighter is dark already and stays; a light one becomes a dark box of its hue, so the
// dark theme's light inks read on it and on the page around it alike, wherever the browser
// wraps the text.
func DarkFill(fill RGB) RGB {
	if LightensOn(fill) {
		return fill
	}
	lightness, chroma, hue := fill.oklch()
	return fromOKLCH(darkFillBase+float64((1-lightness)*darkFillSpan), chroma, hue).quantized()
}

// OnDarkFill is ink as the dark theme shows it on fill: lightened, by the smallest OKLCH lightness
// change, until it reads on the fill's counterpart (DarkFill) and on the dark page.
func OnDarkFill(ink, fill RGB) RGB {
	page, _ := Parse(Dark.Backgrounds["page"])
	return Adjust(ink, []RGB{DarkFill(fill), page}, TextRatio, true)
}

// CanvasOf is the colour the PDF fills every page with before its text (decision 107: beamer's
// background canvas, \pagecolor), as the text paint proof records it, or "" for white paper. Text
// outside an author's fill is on the canvas, in every structure: the page paints it behind the
// text in both themes, and inks are shown against it.
func CanvasOf(doc *paperdoc.Document) string {
	if doc == nil {
		return ""
	}
	paint, _ := doc.Extra["text_paint"].(map[string]any)
	canvas, _ := paint["canvas"].(string)
	if _, valid := Parse(canvas); !valid {
		return ""
	}
	return canvas
}

// FillsOfDocument are the colours of the document's fills (FillOfSpan), table cell fills (CellFillOf), its
// canvas (CanvasOf), the grounds of the boxes around blocks (Panel) and the PDF's backdrops behind text (decision 113), sorted: the page paints each in both themes and gives the PDF's own text
// (black) on it an ink.
func FillsOfDocument(doc *paperdoc.Document) []string {
	found := []string{}
	if doc == nil {
		return found
	}
	if canvas := CanvasOf(doc); canvas != "" {
		found = append(found, canvas)
	}
	for _, fill := range DocumentBackdropsOf(doc).fills() {
		if !slices.Contains(found, fill) {
			found = append(found, fill)
		}
	}
	for _, node := range doc.Nodes {
		if node == nil {
			continue
		}
		if node.Panel != nil {
			found = withFill(found, node.Panel.Fill)
		}
		eachSpanList(node.Content, func(list []*paperdoc.Span, base string) {
			found = withFill(found, base)
			for _, span := range list {
				found = withFill(found, FillOfSpan(span))
			}
		}, 0, "")
	}
	sort.Strings(found)
	return found
}

// withFill adds a colour to those found, unless it is none ("") or one of them.
func withFill(found []string, fill string) []string {
	if fill == "" || slices.Contains(found, fill) {
		return found
	}
	return append(found, fill)
}
