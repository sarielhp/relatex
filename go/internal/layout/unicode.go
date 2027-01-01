package layout

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/nativetrace"
)

// tolerance is PDFUnicodeGlyphs::TOLERANCE; maxComponents is MAX_COMPONENTS.
const (
	tolerance     = 0.001
	maxComponents = 32
)

// subsetPrefix is what MuPDF's structured text leaves out of a paint trace's font name, once
// (svgoutline.fontPrefix); a structured-text font name is compared as it is.
var subsetPrefix = regexp.MustCompile(`\A[^+]*\+`)

// PaintGlyph is one glyph record from the PDF paint trace.
type PaintGlyph struct {
	Index           int64
	Glyph           string
	Text            string
	DrawnText       string
	HasDrawnText    bool
	Font            string
	Operation       string
	Matrix          [6]float64
	Baseline        [2]float64
	Advance         [2]float64
	Fill            string
	LineWidth       float64
	DeviceLineWidth float64
	HasLineWidth    bool
}

// unicodeGlyphs is PDFUnicodeGlyphs: ToUnicode can give one painted glyph several Unicode
// characters. Structured text emits extra zero-advance records; only the paint trace proves
// ownership.
type unicodeGlyphs struct {
	painted  []*PaintGlyph
	groups   map[string][]*PaintGlyph
	formulas []formula
}

// paintFont is a paint record's font name as the structured text writes it.
func paintFont(name string) string { return subsetPrefix.ReplaceAllString(name, "") }

func firstCharacter(text string) string {
	_, size := utf8.DecodeRuneInString(text)
	return text[:size]
}

func newUnicodeGlyphs(page *nativetrace.Node) *unicodeGlyphs {
	u := &unicodeGlyphs{groups: map[string][]*PaintGlyph{}}
	recordOf := map[*nativetrace.Node]*PaintGlyph{}
	for _, span := range page.Descendants("span") {
		records, nodes := paintedGlyphs(span)
		u.painted = append(u.painted, records...)
		for index, node := range nodes {
			recordOf[node] = records[index]
		}
	}
	for _, content := range page.Descendants("metatext") {
		if found, ok := wholeFormula(content, recordOf); ok {
			u.formulas = append(u.formulas, found)
		}
	}
	for index, glyph := range u.painted {
		glyph.Index = int64(index)
		if utf8.RuneCountInString(glyph.Text) > 1 {
			key := paintFont(glyph.Font) + "\x00" + firstCharacter(glyph.Text)
			u.groups[key] = append(u.groups[key], glyph)
		}
	}
	return u
}

// required is an attribute the trace must carry.
func required(element *nativetrace.Node, name string) string {
	value, ok := element.Attr(name)
	if !ok {
		fail("PDF trace element lacks %s", name)
	}
	return value
}

func numbers(element *nativetrace.Node, name string, count int) []float64 {
	return geometry.Numbers(geometry.Floats(nativetrace.Floats(required(element, name))), count)
}

func paintedGlyphs(span *nativetrace.Node) ([]*PaintGlyph, []*nativetrace.Node) {
	transform := numbers(span.Parent, "transform", 6)
	matrix := numbers(span, "trm", 4)
	direction := matrix[:2]
	if mode, _ := span.Attr("wmode"); mode == "1" {
		direction = matrix[2:]
	}
	records, nodes := []*PaintGlyph{}, []*nativetrace.Node{}
	for _, glyph := range span.Children {
		if glyph.Name != "g" {
			continue
		}
		text := required(glyph, "unicode")
		actual := actualText(span.Parent)
		id, anchored := glyph.Attr("glyph")
		if !anchored {
			if len(records) == 0 {
				fail("Unanchored PDF Unicode continuation")
			}
			last := records[len(records)-1]
			last.Text += text
			continue
		}
		advance := nativetrace.Float(required(glyph, "adv"))
		font := required(span, "font")
		x, y := nativetrace.Float(required(glyph, "x")), nativetrace.Float(required(glyph, "y"))
		baselineX, baselineY := geometry.Point(transform, x, y)
		advanceX, advanceY := geometry.Point([]float64{transform[0], transform[1], transform[2], transform[3], 0, 0},
			direction[0]*advance, direction[1]*advance)
		placed := geometry.Compose(transform, []float64{matrix[0], matrix[1], matrix[2], matrix[3], x, y})
		var placedArr [6]float64
		copy(placedArr[:], placed)
		record := &PaintGlyph{
			Glyph:     id,
			Text:      text,
			Font:      font,
			Operation: span.Parent.Name,
			Matrix:    placedArr,
			Baseline:  [2]float64{baselineX, baselineY},
			Advance:   [2]float64{advanceX, advanceY},
			Fill:      paintColor(span.Parent),
		}
		if actual != "" && actual != text {
			record.Text = actual
			record.DrawnText = text
			record.HasDrawnText = true
		}
		lineWidths(record, span.Parent, transform)
		records, nodes = append(records, record), append(nodes, glyph)
	}
	return records, nodes
}

// paintColor is a filled glyph's color as the page SVG writes it (#rrggbb), from the trace's DeviceRGB or
// DeviceGray color; empty for another operation or color space, which tells no fill apart.
func paintColor(operation *nativetrace.Node) string {
	if operation.Name != "fill_text" {
		return ""
	}
	space, _ := operation.Attr("colorspace")
	color, _ := operation.Attr("color")
	fields := strings.Fields(color)
	if (space != "DeviceRGB" || len(fields) != 3) && (space != "DeviceGray" || len(fields) != 1) {
		return ""
	}
	digits := ""
	var digitsSb164 strings.Builder
	for _, field := range fields {
		value, err := strconv.ParseFloat(field, 64)
		if err != nil || value < 0 || value > 1 {
			return ""
		}
		digitsSb164.WriteString(fmt.Sprintf("%02x", int(math.Round(value*255))))
	}
	digits += digitsSb164.String()
	if len(fields) == 1 {
		digits = strings.Repeat(digits, 3)
	}
	return "#" + digits
}

// lineWidths gives a stroked glyph's paint its line width as the trace writes it, in the user space
// of the text, and through the CTM (transform) in points: MuPDF 1.28.2's page SVG draws the first
// (svgoutline.strokeInk), the PDF the second.
func lineWidths(record *PaintGlyph, operation *nativetrace.Node, transform []float64) {
	text, ok := operation.Attr("linewidth")
	if operation.Name != "stroke_text" || !ok {
		return
	}
	width := nativetrace.Float(text)
	if !(width > 0) || math.IsInf(width, 0) {
		return
	}
	expansion := math.Sqrt(math.Abs(float64(transform[0]*transform[3]) - float64(transform[1]*transform[2])))
	record.LineWidth = width
	record.DeviceLineWidth = width * expansion
	record.HasLineWidth = true
}

// actualText is the replacement text (/ActualText) of the marked content a paint operation lies in
// when that content paints this one glyph alone, or "". MuPDF's structured text writes the
// replacement for the glyph, as one character per paint does: its first character at the glyph's
// origin with its advance, the others at its end (a ligature glyph without Unicode under ActualText
// "fi", papers5/1289). The paint trace and the page SVG keep the glyph's own Unicode (drawn_text).
func actualText(operation *nativetrace.Node) string {
	content := operation.Parent
	if content == nil || content.Name != "metatext" || len(content.Descendants("g")) != 1 {
		return ""
	}
	if kind, _ := content.Attr("type"); kind != "actualtext" {
		return ""
	}
	text, _ := content.Attr("txt")
	return text
}

func withinPair(left, right [2]float64) bool {
	return abs(left[0]-right[0]) <= tolerance && abs(left[1]-right[1]) <= tolerance
}

func withinSlice(left, right []float64) bool {
	for index := range left {
		if !(abs(left[index]-right[index]) <= tolerance) {
			return false
		}
	}
	return true
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

// bind is PDFUnicodeGlyphs#bind: a run of structured-text records that one painted glyph's
// Unicode string spells becomes that glyph.
func (u *unicodeGlyphs) bind(records []*Glyph) []*Glyph {
	result := []*Glyph{}
	for index := 0; index < len(records); {
		first := records[index]
		key := first.Font + "\x00" + firstCharacter(first.Text)
		var match *PaintGlyph
		var parts []*Glyph
		count := 0
		for _, paint := range u.groups[key] {
			if !withinPair(paint.Baseline, first.Baseline) {
				continue
			}
			if components := componentsFor(records, index, paint); components != nil {
				match, parts = paint, components
				count++
			}
		}
		if count != 1 {
			result = append(result, first)
			index++
			continue
		}
		merged := *first
		merged.Text = match.Text
		merged.UnicodeBinding = match
		merged.UnicodeComponents = parts
		result = append(result, &merged)
		index += len(parts)
	}
	return result
}

func componentsFor(records []*Glyph, index int, paint *PaintGlyph) []*Glyph {
	first := records[index]
	target := paint.Text
	components := []*Glyph{}
	var text strings.Builder
	for _, record := range records[index:min(index+maxComponents, len(records))] {
		if record.HasFont != first.HasFont || record.Font != first.Font || record.Line != first.Line || record.Size != first.Size {
			return nil
		}
		if len(components) > 0 && !continuation(record, paint) {
			return nil
		}
		text.WriteString(record.Text)
		if !strings.HasPrefix(target, text.String()) {
			return nil
		}
		components = append(components, record)
		if text.String() == target {
			return components
		}
	}
	return nil
}

func continuation(record *Glyph, paint *PaintGlyph) bool {
	q := record.MetricQuad
	if !withinSlice(q[0:2], q[2:4]) || !withinSlice(q[4:6], q[6:8]) {
		return false
	}
	endpoint := [2]float64{paint.Baseline[0] + paint.Advance[0], paint.Baseline[1] + paint.Advance[1]}
	return withinPair(record.Baseline, endpoint) || withinPair(record.Baseline, paint.Baseline)
}
