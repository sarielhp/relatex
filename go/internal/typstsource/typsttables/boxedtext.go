package typsttables

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// LostBox is the loss of a coloured or framed box no cell of the table holds, or whose text is not one run of its cell's.
const LostBox = "a coloured or framed box in a table is left out: its text could not be told from the rest of the cell"

// keepPaint gives the geometry the boxes of the grid's cells. A box that finds no cell, and all of them in a table without
// a geometry, are lost.
func (geometry *tableGeometry) keepPaint(grid *paperdoc.Grid, cells []*paperdoc.Cell) *tablePaint {
	paint := paintOf(grid.Extra)
	lost := paint.stray > 0
	if geometry != nil {
		geometry.paint = paint
	} else {
		lost = lost || len(paint.boxes) > 0
	}
	if lost && len(cells) > 0 && cells[0] != nil {
		paint.lose(cells[0])
	}
	return paint
}

// lose keeps a cell that a box is left out of, for Write's caller to declare.
func (paint *tablePaint) lose(cell *paperdoc.Cell) {
	paint.lost = append(paint.lost, text.PtrText(cell.ID))
}

// cellColour is the colour a box paints the whole cell in, as tabularray does, "" for none.
func (geometry *tableGeometry) cellColour(cell *paperdoc.Cell) string {
	if geometry == nil {
		return ""
	}
	color := ""
	for _, box := range geometry.paint.boxesOf(cell) {
		if box.fills {
			color = box.color
		}
	}
	return color
}

// holdsBar reports whether boxes stand in the cell beside its colour: it is not empty even without text.
func (geometry *tableGeometry) holdsBar(cell *paperdoc.Cell) bool {
	return slices.ContainsFunc(geometry.paint.boxesOf(cell), func(box paintedBox) bool { return !box.fills })
}

// cellMarkup is a cell's text with the boxes behind parts of it.
func (geometry *tableGeometry) cellMarkup(ctx *core.Ctx, env core.Env, cell *paperdoc.Cell) string {
	if geometry == nil {
		return cellText(ctx, env, cell)
	}
	boxes := slices.DeleteFunc(slices.Clone(geometry.paint.boxesOf(cell)), func(box paintedBox) bool { return box.fills })
	if len(boxes) == 0 {
		return cellText(ctx, env, cell)
	}
	if len(boxes) == 1 && boxes[0].placed && boxes[0].on != "" && boxes[0].before == "" && boxes[0].after == "" {
		env.Ground = cmp.Or(boxes[0].color, env.Ground)
		return geometry.boxMarkup(boxes[0], cellText(ctx, env, cell))
	}
	if framed, ok := geometry.framedGrid(ctx, env, cell, boxes); ok {
		return framed
	}
	written, ok := geometry.boxedRuns(ctx, env, cell, boxes)
	if !ok {
		written, ok = geometry.boxedFormulaText(cellText(ctx, env, cell), cell, boxes)
	}
	if !ok {
		geometry.paint.lose(cell)
		return cellText(ctx, env, cell)
	}
	return written
}

// boxedRuns writes the cell's text run by run, those on a box in it.
func (geometry *tableGeometry) boxedRuns(ctx *core.Ctx, env core.Env, cell *paperdoc.Cell, boxes []paintedBox) (string, bool) {
	if len(cell.Children) > 0 {
		return "", false
	}
	inline := func(env core.Env, spans []*paperdoc.Span) string {
		return ctx.Renderer().Inline(ctx, spans, text.PtrText(cell.ID), 0, env)
	}
	written := strings.Builder{}
	at := textPlace{}
	for _, box := range boxes {
		from, to, ok := box.placeIn(cell.Content)
		if !ok || !box.placed || from.before(at) || to.before(from) {
			return "", false
		}
		written.WriteString(inline(env, spansBetween(cell.Content, at, from)))
		on := env
		on.Ground = cmp.Or(box.color, env.Ground)
		body := ""
		if box.on != "" {
			body = inline(on, spansBetween(cell.Content, from, to))
		}
		written.WriteString(geometry.boxMarkup(box, body))
		at = to
	}
	written.WriteString(inline(env, spansBetween(cell.Content, at, textPlace{span: len(cell.Content)})))
	return text.Strip(written.String()), true
}

// boxedFormulaText puts the box behind the text of a cell that is one formula (\hl in an \mbox after a brace), where the formula
// has these letters once, as a text of their own. The box is as wide as its text: the formula may be wider than its cell, whose width
// would cut the box.
func (geometry *tableGeometry) boxedFormulaText(written string, cell *paperdoc.Cell, boxes []paintedBox) (string, bool) {
	box := boxes[0]
	other := func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }
	quoted := strconv.Quote(box.on)
	if len(boxes) != 1 || len(cell.Children) > 0 || len(cell.Content) != 1 || cell.Content[0].Type != "math" || !box.placed ||
		box.on == "" || strings.ContainsFunc(box.on, other) || strings.Count(written, quoted) != 1 {
		return "", false
	}
	pad := insetLength(float64(spPoints(box.padLeft+box.padRight) * geometry.scale))
	markup := strings.Replace(geometry.boxMarkup(box, "#on"), "#box(", "box(width: measure(on).width + "+pad+", ", 1)
	return strings.Replace(written, quoted, "#context { let on = $"+quoted+"$; "+markup+" };", 1), true
}

// boxPaint is the ground and the frame of a box as arguments of Typst's box.
func (geometry *tableGeometry) boxPaint(box paintedBox) []string {
	points := func(sp float64) float64 { return float64(spPoints(sp) * geometry.scale) }
	args := []string{}
	if box.color != "" {
		args = append(args, "fill: rgb("+strconv.Quote(box.color)+")")
	}
	if box.line > 0 {
		ink := cmp.Or(box.lineColor, blackPaint)
		args = append(args, "stroke: "+text.FormatPoints(points(box.line))+" + rgb("+strconv.Quote(ink)+"), outset: -"+insetLength(points(box.line)/2))
	}
	return args
}

// boxMarkup is the box at its recorded size around the text on it, whose baseline it keeps; a bar has no text, and is as
// wide as recorded.
func (geometry *tableGeometry) boxMarkup(box paintedBox, body string) string {
	points := func(sp float64) float64 { return float64(spPoints(sp) * geometry.scale) }
	height, depth := points(box.baseline-box.top), points(box.bottom-box.baseline)
	args := geometry.boxPaint(box)
	if box.on == "" {
		space := ""
		if box.padLeft > 0 {
			space = "#h(" + insetLength(points(box.padLeft)) + ");"
		}
		return space + "#box(" + strings.Join(args, ", ") + ", baseline: " + insetLength(depth) + ", width: " + insetLength(points(box.right-box.left)) + ", height: " + insetLength(height+depth) + ");"
	}
	return "#box(" + strings.Join(args, ", ") + ", inset: (left: " + insetLength(points(box.padLeft)) + ", right: " + insetLength(points(box.padRight)) + "))[" +
		cellTextRules(height, depth) + text.ProtectStart(body) + "];"
}

// textPlace is a place in a list of spans: before the rune of a text span, or before a whole span (rune 0).
type textPlace struct{ span, char int }

func (place textPlace) before(other textPlace) bool {
	return place.span < other.span || place.span == other.span && place.char < other.char
}

// placeIn finds the text on the box in the cell's spans by the characters printed before and after it. Only text is
// compared: a formula's characters are not those it prints, so a place behind one is found from the other end.
func (box *paintedBox) placeIn(content []*paperdoc.Span) (from, to textPlace, ok bool) {
	from, ok = placeAfter(content, box.before)
	if !ok {
		from, ok = placeBefore(content, box.on+box.after)
	}
	if !ok {
		return from, to, false
	}
	if box.on == "" {
		return from, from, true
	}
	from = skipBlanks(content, from)
	to, ok = placeAfter(content, box.before+box.on)
	if !ok {
		to, ok = placeBefore(content, box.after)
		to = beforeBlanks(content, to)
	}
	return from, to, ok
}

// letters are the runes of printed text without its spaces.
func letters(printed string) []rune {
	return slices.DeleteFunc([]rune(printed), unicode.IsSpace)
}

func spanRunes(span *paperdoc.Span) []rune {
	if span == nil || span.Type != "text" {
		return nil
	}
	return []rune(text.PtrText(span.Text))
}

// placeAfter is the place right after the printed characters that begin the content.
func placeAfter(content []*paperdoc.Span, printed string) (textPlace, bool) {
	wanted := letters(printed)
	if len(wanted) == 0 {
		return textPlace{}, true
	}
	for index, span := range content {
		if !readable(span) {
			return textPlace{}, false
		}
		for at, char := range spanRunes(span) {
			if unicode.IsSpace(char) {
				continue
			}
			if char != wanted[0] {
				return textPlace{}, false
			}
			if wanted = wanted[1:]; len(wanted) == 0 {
				return textPlace{index, at + 1}, true
			}
		}
	}
	return textPlace{}, false
}

// placeBefore is the place right before the printed characters that end the content.
func placeBefore(content []*paperdoc.Span, printed string) (textPlace, bool) {
	wanted := letters(printed)
	if len(wanted) == 0 {
		return textPlace{span: len(content)}, true
	}
	for index, span := range slices.Backward(content) {
		if !readable(span) {
			return textPlace{}, false
		}
		for at, char := range slices.Backward(spanRunes(span)) {
			if unicode.IsSpace(char) {
				continue
			}
			if char != wanted[len(wanted)-1] {
				return textPlace{}, false
			}
			if wanted = wanted[:len(wanted)-1]; len(wanted) == 0 {
				return textPlace{index, at}, true
			}
		}
	}
	return textPlace{}, false
}

// readable reports whether the characters a span prints are known: those of text, none of an empty rule.
func readable(span *paperdoc.Span) bool {
	return span == nil || span.Type == "text" || span.Type == "rule"
}

// skipBlanks moves a place over the spaces after it: they are before the box.
func skipBlanks(content []*paperdoc.Span, place textPlace) textPlace {
	for ; place.span < len(content); place = (textPlace{span: place.span + 1}) {
		if content[place.span] != nil && content[place.span].Type != "text" {
			return place
		}
		for at, char := range spanRunes(content[place.span]) {
			if at >= place.char && !unicode.IsSpace(char) {
				return textPlace{place.span, at}
			}
		}
	}
	return place
}

// beforeBlanks moves a place back over the spaces before it: they are after the box.
func beforeBlanks(content []*paperdoc.Span, place textPlace) textPlace {
	for {
		runes := []rune{}
		if place.span < len(content) {
			runes = spanRunes(content[place.span])
		}
		for place.char > 0 && unicode.IsSpace(runes[place.char-1]) {
			place.char--
		}
		if place.char > 0 || place.span == 0 || content[place.span-1] != nil && content[place.span-1].Type != "text" {
			return place
		}
		place = textPlace{place.span - 1, len(spanRunes(content[place.span-1]))}
	}
}

// spansBetween are the spans from one place to another, a text span cut where a place is inside it.
func spansBetween(content []*paperdoc.Span, from, to textPlace) []*paperdoc.Span {
	spans := []*paperdoc.Span{}
	for index := from.span; index < len(content) && index <= to.span; index++ {
		runes, start := spanRunes(content[index]), 0
		if index == from.span {
			start = from.char
		}
		end := len(runes)
		if index == to.span {
			end = to.char
		}
		switch {
		case start == 0 && index < to.span || start == 0 && end > 0 && end == len(runes):
			spans = append(spans, content[index])
		case start < end:
			part := *content[index]
			cut := string(runes[start:end])
			part.Text = &cut
			spans = append(spans, &part)
		}
	}
	return spans
}
