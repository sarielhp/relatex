package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// framedWordsCSS draws an \fbox in a line of text as the border of its words. The rules of TeX's record stay among the spans and do not show.
// The blank that TeX's record has before the last rule has no room of its own (the last child is that rule). The spaces at the edges are the box's own room, and the box is not broken, as TeX's is not, but in a narrow window.
const framedWordsCSS = `span[data-join="framed"] { position: relative; border: .4pt solid; padding: 2pt 0; white-space: pre; box-decoration-break: clone; -webkit-box-decoration-break: clone; }
span[data-join="framed"][data-tight-start] { padding-left: 3pt; }
span[data-join="framed"][data-tight-end] { padding-right: 3pt; }
span[data-join="framed"] > [data-kind="rule"] { position: absolute !important; top: 0; left: 0; max-width: 100%; visibility: hidden; }
span[data-join="framed"] > [data-kind="text"]:nth-last-child(2) { display: none; }
`

// framedWords is the frame around words that the paragraph's writer is in.
type framedWords struct {
	open bool
	end  int
}

// edge closes the frame before the span behind it and opens the one that begins at a span.
func (f *framedWords) edge(content []*paperdoc.Span, index int, joins *joinRun) string {
	html := ""
	if f.open && index >= f.end {
		html, f.open = joins.end()+"</span>", false
	}
	if f.open || index >= len(content) || content[index].Extra["frame_hidden"] == true || contrast.FillOfSpan(content[index]) != "" {
		return html
	}
	frame, ok := paperdoc.WordFrameAt(content, index)
	if !ok {
		return html
	}
	f.open, f.end = true, frame.Bottom+1
	tight := ""
	if !blankSpan(content[frame.Left+1]) && !strings.HasPrefix(spanText(content[frame.Left+1]), " ") {
		tight = " data-tight-start"
	}
	if last := content[frame.Right-1]; !blankSpan(last) && !strings.HasSuffix(spanText(last), " ") {
		tight += " data-tight-end"
	}
	if color := content[index].Color; color != nil {
		tight += ` style="border-color:` + htmlkit.Escape(*color) + `"`
	}
	return html + joins.end() + `<span data-join="framed"` + tight + ">"
}
