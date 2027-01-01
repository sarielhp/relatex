package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// floatName names a figure or table by the printed label of its caption ("Figure 2"), or by the labels of its captions. Without it a browser
// takes the whole caption for the name, and leaves its formulas out: Orca said "The path of for . We take ." and then the caption itself
// (372 captions of 160 papers; decision 183, amendment 2). A caption without a label leaves the figure to the browser.
func (p *Paper) floatName(float *paperdoc.Node) string {
	var labels []string
	for _, child := range float.Children {
		if caption := p.node(child); caption.Type == "float_caption" {
			if label := captionLabel(caption, p.doc.Nodes); label != "" && !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
	}
	if len(labels) == 0 {
		return ""
	}
	return ` aria-label="` + htmlkit.Escape(strings.Join(labels, ", ")) + `"`
}

// pictureContent is a drawing's content, hidden from screen readers when the drawing is one picture with a name (role="img"): Orca passes over
// a picture that shows it words (papers6/0004). The content of a drawing with links stays open to them.
func pictureContent(picture htmlkit.Picture) string {
	if picture.Role() != "img" {
		return picture.Content
	}
	return `<g aria-hidden="true">` + picture.Content + "</g>"
}
