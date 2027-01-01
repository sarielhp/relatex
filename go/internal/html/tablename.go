package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tableLabelPrefix distinguishes AltText-derived aria-label values from caption-id aria-labelledby
// values inside Paper.tableNames without changing the Paper struct in html.go.
const tableLabelPrefix = "\x00label:"

// nameTables marks the table a table_float holds as named by its caption, so table navigation
// announces that caption instead of only the table's size (a11y-804). A plain text label preserves formula
// and picture alternatives and leaves disclosure controls out of the name; its formulas are in words, as in a heading's name (formulaName).
func (p *Paper) nameTables(float *paperdoc.Node) {
	if table, caption, named := htmlkit.TableNameNode(p.root, float, p.doc.Nodes); named {
		p.setTableName(table, caption)
		return
	}
	table, caption, ok := htmlkit.ExplicitTableCaptionNode(p.root, float, p.doc.Nodes)
	if !ok {
		return
	}
	english := p.headerEnglish(p.captionSpans(p.doc.Nodes[caption]))
	label := apartFromWords(htmlkit.CaptionPlainText(p.doc.Nodes[caption], p.doc.Nodes, func(node *paperdoc.Node) string {
		return p.formulaWords(node, english)
	}))
	if label != "" {
		p.setTableName(table, tableLabelPrefix+label)
	}
}

// captionSpans are the spans of a caption and of the blocks in it.
func (p *Paper) captionSpans(caption *paperdoc.Node) []*paperdoc.Span {
	if caption == nil {
		return nil
	}
	spans := slices.Clone(caption.Content)
	for _, child := range caption.Children {
		spans = append(spans, p.captionSpans(p.doc.Nodes[child])...)
	}
	return spans
}

func (p *Paper) setTableName(table, value string) {
	if p.tableNames == nil {
		p.tableNames = map[string]string{}
	}
	p.tableNames[table] = value
}

func (p *Paper) captionMathName(node *paperdoc.Node) string {
	if node == nil || node.MathML == nil {
		return ""
	}
	name := mathexport.AltText(mathexport.ParsePaper(*node.MathML))
	if name == "" {
		name = visibleText(p.renderMath(node.ID))
	}
	return name
}

// tableName is the aria-labelledby or aria-label attribute of a table_grid the float's caption names, else "".
func (p *Paper) tableName(span *paperdoc.Span) string {
	value, named := p.tableNames[mustString(span.ID, "id")]
	if !named || value == "" {
		return ""
	}
	if label, isLabel := strings.CutPrefix(value, tableLabelPrefix); isLabel {
		return " aria-label=\"" + htmlkit.Escape(label) + "\""
	}
	return " aria-labelledby=\"" + htmlkit.Escape(value) + "\""
}
