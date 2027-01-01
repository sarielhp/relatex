package panels

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// The boxes that TeX printed around blocks (paperdoc.Panel): a tcolorbox, framed's shaded, a \colorbox around a minipage.

const (
	// boxInset is the room between the line of a box, or the edge of its ground, and its words.
	boxInset = "6pt"
	// boxSettings are those of the text in a box, which TeX sets in a minipage: its paragraphs take no indent.
	boxSettings = "\n#set par(first-line-indent: 0pt)\n"
)

// notInABox is markup that Typst takes only outside a block.
var notInABox = []string{"#pagebreak(", "#colbreak(", "#set page(", `scope: "parent"`, "#place.flush("}

// BoxPart is the markup of a block, and the box it is printed in.
type BoxPart struct {
	Panel  *paperdoc.Panel
	Markup string
}

// inABox is whether Typst takes the markup in a block.
func (p BoxPart) inABox() bool {
	return !slices.ContainsFunc(notInABox, func(outside string) bool { return strings.Contains(p.Markup, outside) })
}

// OnGround is what surrounds the text of a block that is printed on a ground of its own: an ink is one that reads on it.
func OnGround(env core.Env, node *paperdoc.Node) core.Env {
	if node.Panel != nil && node.Panel.Fill != "" {
		env.Ground = node.Panel.Fill
	}
	return env
}

// Boxed is the markup of blocks that follow each other, those of a printed box in a block with its ground and its frame. A block that Typst
// takes in no box stands between two parts of it.
func Boxed(parts []BoxPart) []string {
	written := []string{}
	for at := 0; at < len(parts); {
		own, end := parts[at].Panel, at+1
		if own == nil || !parts[at].inABox() {
			written, at = append(written, parts[at].Markup), end
			continue
		}
		for end < len(parts) && parts[end].Panel != nil && parts[end].Panel.Number == own.Number && parts[end].inABox() {
			end++
		}
		written, at = append(written, printedBox(parts[at:end])), end
	}
	return written
}

// printedBox is one box: its title on a ground of its own, and its text.
func printedBox(parts []BoxPart) string {
	title, body := []string{}, []string{}
	var head, text *paperdoc.Panel
	for _, part := range parts {
		if part.Panel.Title {
			head, title = part.Panel, append(title, part.Markup)
		} else {
			text, body = part.Panel, append(body, part.Markup)
		}
	}
	if head == nil || text == nil {
		own := parts[0].Panel
		return "#block(width: 100%" + ground(own) + line(own) + ", inset: " + boxInset + ")[" + boxSettings + strings.Join(slices.Concat(title, body), "\n\n") + "\n]"
	}
	return "#block(width: 100%" + line(head) + ")[" + boxSettings +
		"#block(width: 100%" + ground(head) + ", inset: " + boxInset + ", below: 0pt, sticky: true)[\n" + strings.Join(title, "\n\n") + "\n]\n" +
		"#block(width: 100%" + ground(text) + ", inset: " + boxInset + ", above: 0pt)[\n" + strings.Join(body, "\n\n") + "\n]\n]"
}

func ground(panel *paperdoc.Panel) string {
	if panel.Fill == "" {
		return ""
	}
	return ", fill: rgb(" + strtext.TypstString(panel.Fill) + ")"
}

func line(panel *paperdoc.Panel) string {
	if panel.Line == "" {
		return ""
	}
	stroke := strtext.FormatPoints(panel.LinePt) + " + rgb(" + strtext.TypstString(panel.Line) + ")"
	if panel.Sides {
		return ", stroke: (x: " + stroke + ")"
	}
	return ", stroke: " + stroke
}

// WithoutBox is a paragraph in a printed box without what TeX's record has of the box itself at its start and its end: the ground, and the
// rules of the frame.
func WithoutBox(node *paperdoc.Node) *paperdoc.Node {
	if node.Panel == nil {
		return node
	}
	ofBox := func(span *paperdoc.Span) bool {
		if fill := contrast.FillOfSpan(span); fill != "" {
			return fill == node.Panel.Fill
		}
		return node.Panel.Line != "" && markup.DrawnRule(span) || blankSpans([]*paperdoc.Span{span})
	}
	from, end := 0, len(node.Content)
	for from < end && ofBox(node.Content[from]) {
		from++
	}
	for end > from && ofBox(node.Content[end-1]) {
		end--
	}
	if !slices.ContainsFunc(slices.Concat(node.Content[:from], node.Content[end:]), markup.DrawnRule) {
		return node
	}
	return part(node, from, end)
}

// part is a paragraph with some of its spans, at which its run-in title still ends.
func part(node *paperdoc.Node, from, end int) *paperdoc.Node {
	own := *node
	own.Content = node.Content[from:end]
	if node.Semantics != nil && node.Semantics.TitleSpans != nil {
		semantics := *node.Semantics
		title := min(max(*semantics.TitleSpans-int64(from), 0), int64(end-from))
		semantics.TitleSpans, own.Semantics = &title, &semantics
	}
	return &own
}
