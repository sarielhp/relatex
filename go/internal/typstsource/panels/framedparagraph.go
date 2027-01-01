package panels

import (
	"slices"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

const (
	// wideFrame is the least share of the column of a frame that is set as wide as the column.
	wideFrame = 0.9
	// lineFramePt is the greatest height of a frame around one line, whose width is that of its words.
	lineFramePt = 24.0
)

// FramedParagraph is a paragraph of the running text that stands in a frame of its own, an \fbox around a \parbox: the paragraph without the
// four rules, and what opens the box, which a "]" closes. The rules set in the line were two bars over and under the text. columnPt is the
// width of the text's column.
func FramedParagraph(node *paperdoc.Node, columnPt float64) (*paperdoc.Node, string, bool) {
	spans := node.Content
	from := skipBlanks(spans, 0)
	if from >= len(spans) {
		return nil, "", false
	}
	inner, opened := frameOpening(spans, from)
	if !opened {
		return nil, "", false
	}
	reader := &frameReader{parts: []*paperdoc.Node{node}}
	_, end, after, closed := reader.closing(0, inner, spans[from], spans[inner-1])
	if !closed || !blankSpans(spans[after:]) || !slices.ContainsFunc(spans[inner:end], printsWords) {
		return nil, "", false
	}
	own := *node
	own.Content, own.Align = spans[inner+skipBlanks(spans[inner:end], 0):end], nil
	if node.Semantics != nil && node.Semantics.TitleSpans != nil {
		semantics := *node.Semantics
		title := max(*semantics.TitleSpans-int64(len(spans[:end])-len(own.Content)), 0)
		semantics.TitleSpans, own.Semantics = &title, &semantics
	}
	frame := boxFrame{top: spans[from]}
	return &own, "#block(" + frame.width(spans[inner-1], columnPt) + "stroke: " + frame.stroke() + ", inset: " + strtext.FormatPoints(boxSepPt) +
		")[\n#set align(left)\n#set par(first-line-indent: 0pt)\n", true
}

func printsWords(span *paperdoc.Span) bool {
	return span.Type == "text" && !blankSpans([]*paperdoc.Span{span})
}

// width is the width argument of the frame's block, "" for the width of its words.
func (f boxFrame) width(side *paperdoc.Span, columnPt float64) string {
	switch {
	case f.widthPt() >= wideFrame*columnPt:
		return "width: 100%, "
	case geometry.SPToBP(float64(*side.HeightSP+*side.DepthSP)) > lineFramePt:
		return "width: " + strtext.FormatPoints(f.widthPt()) + ", "
	}
	return ""
}
