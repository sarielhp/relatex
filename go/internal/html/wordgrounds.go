package html

import (
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// withText gives the ground of words in a line (\colorbox) the size of the text it is written in, in place of its size in print. The page sets
// its text larger than print, and the ground ended among the words (papers4/1021's section numbers). The browser check measures the ground by
// the attribute.
func (p *Paper) withText(html string, content []*paperdoc.Span, index int) string {
	ground, ok := contrast.WordGroundAt(p.doc, content, index)
	if !ok || p.inCode {
		return html
	}
	span := content[index]
	em := func(value int64) string {
		return strconv.FormatFloat(float64(value)/float64(ground.TextSP), 'f', 4, 64) + "em"
	}
	css := "display:inline-block;width:" + em(*span.WidthSP) + ";height:" + em(*span.HeightSP+*span.DepthSP) + ";vertical-align:" + em(-*span.DepthSP) +
		";background:" + *span.Color + ";margin:0 " + em(ground.RoomSP-*span.WidthSP) + " 0 " + em(-ground.RoomSP)
	return strings.Replace(html, `style="`+htmlkit.RuleCSSSpan(span)+`"`, `data-on-size-sp="`+strconv.FormatInt(ground.TextSP, 10)+`" style="`+css+`"`, 1)
}
