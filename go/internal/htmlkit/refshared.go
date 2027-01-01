package htmlkit

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// sharedNumber is whether links that show this number lead to different things of the document, Figure 1 and Table 1: out of
// its sentence such a link has to say which one it means.
func (n *ReferenceNames) sharedNumber(text string) bool {
	if n.targets == nil {
		n.targets = map[string]map[string]bool{}
		for _, node := range n.doc.Nodes {
			if node != nil {
				n.collectTargets(node.Content)
			}
		}
	}
	return len(n.targets[bareNumber(text)]) > 1
}

func (n *ReferenceNames) collectTargets(content []*paperdoc.Span) {
	for _, span := range content {
		if span == nil {
			continue
		}
		if span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				if cell != nil {
					n.collectTargets(cell.Content)
				}
			}
		}
		if span.Type != "reference" || span.Text == nil || span.Target == nil || span.Extra["page"] != nil {
			continue
		}
		number := bareNumber(strings.TrimSpace(*span.Text))
		if n.targets[number] == nil {
			n.targets[number] = map[string]bool{}
		}
		n.targets[number][*span.Target] = true
	}
}
