package panels

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

const (
	// boxSepPt is the space \fbox leaves between its frame and what it frames (\fboxsep), which is not recorded.
	boxSepPt = 3.0
	// ruleShape is how many times longer than thick a rule of a frame is.
	ruleShape = 10
)

// framePiece is a part of a float: some spans of a paragraph, or a whole node when spans is nil.
type framePiece struct {
	node  *paperdoc.Node
	spans []*paperdoc.Span
}

// boxFrame is one \fbox of a float: its top rule and the pieces it stands around; loose pieces have no rule, and a
// loose picture is set in the row of the frames beside it.
type boxFrame struct {
	top, picture *paperdoc.Span
	pieces       []framePiece
}

func (f boxFrame) widthPt() float64 {
	if f.top != nil {
		return geometry.SPToBP(float64(*f.top.WidthSP))
	}
	return geometry.SPToBP(float64(*f.picture.WidthSP))
}

// cell is the frame's grid cell of a width, with the pieces' markup as its body.
func (f boxFrame) cell(body string) string {
	if f.top == nil {
		return "[" + body + "]"
	}
	return "block(width: 100%, breakable: false, stroke: " + f.stroke() + ", inset: " + strtext.FormatPoints(boxSepPt) + ", align(left)[" + body + "])"
}

// stroke is the line of the frame.
func (f boxFrame) stroke() string {
	stroke := strtext.FormatPoints(geometry.SPToBP(float64(*f.top.HeightSP + *f.top.DepthSP)))
	if ink := markup.SpanInk(strtext.PtrText(f.top.Color)); ink != "" {
		stroke += " + rgb(" + strtext.TypstString(ink) + ")"
	}
	return stroke
}

// frameReader reads the frames of a float's parts, which the model records as four rules in the text: top, left,
// right and bottom, with what they frame between the two sides or, a box of text, before all four.
type frameReader struct {
	parts  []*paperdoc.Node
	skipID string
	frames []boxFrame
}

// FramedParts writes the parts from index on that carry a frame around text (a \fbox of a minipage): each frame is a
// box around what it frames, frames beside one another in a row while they fit. The rules drawn in the line instead
// stood after the text as loose bars (papers6/0316 Fig. 2, papers5/1239 Fig. 3).
func FramedParts(ctx *core.Ctx, env core.Env, facts *Facts, parts []*paperdoc.Node, index int, skipID string) ([]string, int, bool) {
	reader := &frameReader{parts: parts, skipID: skipID}
	consumed, ok := reader.read(index)
	if !ok {
		return nil, 0, false
	}
	first := parts[index]
	container := panelContainerWidth(ctx, facts, first)
	ref := recordedRefWidth(ctx, facts, container, first)
	outputs := []string{}
	if anchors := ctx.AnchorPlacer().Anchors(first.ID); anchors != "" {
		outputs = append(outputs, anchors)
	}
	row := []boxFrame{}
	flush := func() {
		if len(row) > 0 {
			outputs = append(outputs, frameRows(ctx, env, row, container, ref)...)
		}
		row = row[:0]
	}
	for _, frame := range reader.frames {
		if frame.top != nil || frame.picture != nil {
			row = append(row, frame)
			continue
		}
		if text := piecesText(ctx, env, frame.pieces); text != "" {
			flush()
			outputs = append(outputs, text)
		}
	}
	flush()
	return outputs, consumed, true
}

// frameRows is a run of frames as grids of boxes, as many in a row as the recorded width holds.
func frameRows(ctx *core.Ctx, env core.Env, frames []boxFrame, container, ref float64) []string {
	widths := make([]float64, len(frames))
	for index, frame := range frames {
		widths[index] = frame.widthPt()
	}
	grids := []string{}
	for _, chunk := range panelRowChunks(widths, ref) {
		fitted := make([]float64, len(chunk))
		for index, at := range chunk {
			fitted[index] = widths[at]
		}
		columns, cells := []string{}, []string{}
		for index, width := range fitWidths(fitted, container) {
			frame := frames[chunk[index]]
			if frame.picture != nil && width < frame.widthPt() {
				frame.pieces[0].spans = scaledSpans(frame.pieces[0].spans, frame.picture, width)
			}
			columns = append(columns, strtext.FormatPoints(width))
			cells = append(cells, frame.cell(piecesText(ctx, env, frame.pieces)))
		}
		grids = append(grids, "#grid(columns: ("+strings.Join(columns, ", ")+",), column-gutter: "+
			strtext.FormatPoints(panelGutterPt)+", "+strings.Join(cells, ", ")+")")
	}
	return grids
}

// piecesText is the pieces' markup, one paragraph or node after another.
func piecesText(ctx *core.Ctx, env core.Env, pieces []framePiece) string {
	texts := []string{}
	for _, piece := range pieces {
		var text string
		if piece.spans == nil {
			text = ctx.Render(piece.node.ID, env)
		} else {
			text = ctx.Renderer().Inline(ctx, piece.spans, piece.node.ID, 0, env)
		}
		texts = append(texts, strtext.ProtectStart(strtext.Strip(text)))
	}
	return markup.JoinPresent("\n", texts...)
}

// read collects the frames and loose pieces of the paragraph at index, and of the parts after it a frame reaches into;
// it returns how many parts that took, and whether there was a frame.
func (r *frameReader) read(index int) (int, bool) {
	part, at, start, found := index, 0, 0, false
	for part < len(r.parts) && at < len(r.parts[part].Content) {
		spans := r.parts[part].Content
		inner, opened := frameOpening(spans, at)
		if !opened {
			at++
			continue
		}
		endPart, endAt, after, closed := r.closing(part, inner, spans[at], spans[inner-1])
		if !closed {
			at++
			continue
		}
		framed := r.between(part, inner, endPart, endAt)
		loose := spans[start:at]
		if blankPieces(framed) {
			var own []*paperdoc.Span
			loose, own = splitFramedText(loose)
			framed = []framePiece{{node: r.parts[part], spans: own}}
		}
		if blankPieces(framed) {
			return 0, false // an empty frame of its own
		}
		r.loose(part, loose)
		r.frames = append(r.frames, boxFrame{top: spans[at], pieces: framed})
		found, part, at, start = true, endPart, after, after
	}
	if !found {
		return 0, false
	}
	r.loose(part, r.parts[part].Content[start:])
	return part - index + 1, true
}

func (r *frameReader) loose(part int, spans []*paperdoc.Span) {
	if blankSpans(spans) {
		return
	}
	frame := boxFrame{pieces: []framePiece{{node: r.parts[part], spans: spans}}}
	if at := skipBlanks(spans, 0); spans[at].Type == "image" && spans[at].WidthSP != nil && blankSpans(spans[at+1:]) {
		frame.picture = spans[at]
	}
	r.frames = append(r.frames, frame)
}

// closing finds the right side and the bottom that close the frame of the rules top and left, from span at of a part on:
// the part and index of the right side, and the index after the bottom rule.
func (r *frameReader) closing(part, at int, top, left *paperdoc.Span) (endPart, endAt, after int, ok bool) {
	for ; part < len(r.parts) && r.parts[part].ID != r.skipID; part, at = part+1, 0 {
		spans := r.parts[part].Content
		for ; at < len(spans); at++ {
			if !frameSide(spans[at]) || !sameLength(spans[at].HeightSP, left.HeightSP) {
				continue
			}
			bottom := skipBlanks(spans, at+1)
			if bottom < len(spans) && frameEdge(spans[bottom]) && sameLength(spans[bottom].WidthSP, top.WidthSP) {
				return part, at, bottom + 1, true
			}
		}
	}
	return 0, 0, 0, false
}

// between is what stands from span at of a part to span endAt of endPart.
func (r *frameReader) between(part, at, endPart, endAt int) []framePiece {
	pieces := []framePiece{}
	for ; part <= endPart; part, at = part+1, 0 {
		node := r.parts[part]
		end := len(node.Content)
		if part == endPart {
			end = endAt
		}
		if node.Type != "paragraph" {
			pieces = append(pieces, framePiece{node: node})
		} else if !blankSpans(node.Content[at:end]) {
			pieces = append(pieces, framePiece{node: node, spans: node.Content[at:end]})
		}
	}
	return pieces
}

// splitFramedText splits the text recorded before an empty frame into what stands over the frame and what is in it: the
// text after the last table or picture, or that table or picture itself when no text follows it.
func splitFramedText(spans []*paperdoc.Span) (loose, framed []*paperdoc.Span) {
	last := -1
	for index, span := range spans {
		if span.Grid != nil || span.Type == "image" {
			last = index
		}
	}
	if last >= 0 && !blankSpans(spans[last+1:]) {
		last++
	}
	last = max(last, 0)
	return spans[:last], spans[last:]
}

// frameOpening reports whether a frame's top and left rules stand from spans[at] on, and the index after them.
func frameOpening(spans []*paperdoc.Span, at int) (int, bool) {
	if !frameEdge(spans[at]) {
		return 0, false
	}
	side := skipBlanks(spans, at+1)
	if side >= len(spans) || !frameSide(spans[side]) {
		return 0, false
	}
	return side + 1, true
}

func skipBlanks(spans []*paperdoc.Span, at int) int {
	for at < len(spans) && blankSpans(spans[at:at+1]) {
		at++
	}
	return at
}

func blankSpans(spans []*paperdoc.Span) bool {
	return !slices.ContainsFunc(spans, func(span *paperdoc.Span) bool {
		return span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != ""
	})
}

func blankPieces(pieces []framePiece) bool {
	return !slices.ContainsFunc(pieces, func(piece framePiece) bool { return piece.spans == nil || !blankSpans(piece.spans) })
}

// frameEdge reports a frame's top or bottom rule, frameSide its left or right one: a line, not a filled box.
func frameEdge(span *paperdoc.Span) bool {
	return lineRule(span) && *span.WidthSP > ruleShape*(*span.HeightSP+*span.DepthSP)
}

func frameSide(span *paperdoc.Span) bool {
	return lineRule(span) && *span.HeightSP+*span.DepthSP > ruleShape**span.WidthSP
}

func lineRule(span *paperdoc.Span) bool {
	return markup.DrawnRule(span) && contrast.FillOfSpan(span) == ""
}

// sameLength compares two recorded lengths up to a hundredth of a point.
func sameLength(one, other *int64) bool {
	return max(*one-*other, *other-*one) < 656
}
