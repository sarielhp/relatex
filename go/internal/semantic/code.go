package semantic

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// codeText is a listing's text (decision 120): its lines' printed text, one per line, and whether
// every span of them is text a raw block can hold. A line with a formula, an image or a link
// (a listing with escaped math) is not, and the listing is then written as its lines.
func (e *export) codeText(node *paperdoc.Node) (string, bool) {
	lines := []string{}
	for _, child := range node.Children {
		line := e.node(child)
		if line.Type != "paragraph" {
			return "", false
		}
		var text strings.Builder
		for _, span := range line.Content {
			switch span.Type {
			case "text":
				text.WriteString(spokenText(span))
			case "rule":
			default:
				return "", false
			}
		}
		lines = append(lines, strings.TrimRight(text.String(), " "))
	}
	return strings.Join(lines, "\n"), true
}

// fence is a run of backticks longer than any in text (CommonMark: a code fence closes only at
// a run at least as long).
func fence(text string) string {
	longest, run := 0, 0
	for _, char := range text {
		if char != '`' {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return strings.Repeat("`", max(3, longest+1))
}

// code is a listing as a fenced code block after the listing's anchor.
func (m *markdown) code(node *paperdoc.Node, text string) string {
	marks := fence(text)
	return "<a id=\"" + node.ID + "\"></a>\n\n" + marks + "\n" + text + "\n" + marks
}

// code is a listing as a raw block with the listing's label.
func (t *typst) code(node *paperdoc.Node, text string) string {
	return "#raw(block: true, " + quote(text) + ") " + label(node.ID)
}

var codeSpaces = regexp.MustCompile(`  +`)

// codeLines are the lines of a listing written as paragraphs (one holds a formula): Markdown drops the spaces a
// paragraph starts with and joins the others, so the columns of the code are spaces it keeps.
func (m *markdown) codeLines(lines []string) []string {
	for index, line := range lines {
		lines[index] = codeSpaces.ReplaceAllStringFunc(line, func(run string) string {
			return strings.Repeat("\u00a0", len(run))
		})
	}
	return lines
}

// codeLines are the lines of a listing written as paragraphs.
func (t *typst) codeLines(lines []string) []string { return lines }

// addTargets records the id a reference span names, and in Markdown a linked formula's target.
func addTargets(span *paperdoc.Span, named map[string]bool, markdown bool) {
	if span.Type == "reference" && span.Target != nil {
		named[*span.Target] = true
	}
	if markdown && span.LinkTarget != nil {
		named[*span.LinkTarget] = true
	}
}

// namedTargets are the ids references name, including Markdown references in table cells and
// linked formulas, collected once per export.
func (e *export) namedTargets() map[string]bool {
	if e.targets != nil {
		return e.targets
	}
	named := map[string]bool{}
	_, markdown := e.w.(*markdown)
	for _, other := range e.doc.Nodes {
		collectTargets(other.Content, named, markdown)
	}
	e.targets = named
	return named
}

func collectTargets(spans []*paperdoc.Span, named map[string]bool, markdown bool) {
	for _, span := range spans {
		addTargets(span, named, markdown)
		if markdown && span.Grid != nil {
			gridSpans(span.Grid, func(item *paperdoc.Span) { addTargets(item, named, markdown) })
		}
	}
}

// lineAnchors are the anchors of the lines a reference names (a numbered line): a block of raw text holds none.
func (e *export) lineAnchors(node *paperdoc.Node) string {
	named := e.namedTargets()
	anchors := []string{}
	for _, child := range node.Children {
		if named[child] {
			anchors = append(anchors, e.w.rowAnchor(e.node(child)))
		}
	}
	if len(anchors) == 0 {
		return ""
	}
	return strings.Join(anchors, "") + "\n\n"
}
