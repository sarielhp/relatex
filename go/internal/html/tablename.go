package html

import (
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// nameTables marks the table a table_float holds as named by its caption, so table navigation
// announces that caption instead of only the table's size (a11y-804). htmlkit.TableNameNode has the
// rule the browser checks read too.
func (p *Paper) nameTables(float *paperdoc.Node) {
	table, caption, named := htmlkit.TableNameNode(p.root, float, p.doc.Nodes)
	if !named {
		return
	}
	if p.tableNames == nil {
		p.tableNames = map[string]string{}
	}
	p.tableNames[table] = caption
}

// tableName is the aria-labelledby attribute of a table_grid the float's caption names, else "".
func (p *Paper) tableName(span *paperdoc.Span) string {
	caption, named := p.tableNames[mustString(span.ID, "id")]
	if !named {
		return ""
	}
	return " aria-labelledby=\"" + htmlkit.Escape(caption) + "\""
}
