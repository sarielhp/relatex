package typstsource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// proof is a #proof: the head the first paragraph opens with becomes its title, and the end mark the template's. A
// proof a heading interrupted is set in parts (its later parts continue the first): a later
// part has no head ("head: false") and every part but the last no end mark ("qed: false"): a mark such a part prints
// itself (a claim closed by hand before the heading) stays its text.
func (e *exporter) proof(node *paperdoc.Node) string {
	continued := node.Continues != nil
	first := node.ID
	if continued {
		first = *node.Continues
	}
	options := []string{}
	if last := e.lastProofPart(first); last != "" && last != node.ID {
		options = append(options, "qed: false")
	}
	parts := e.nodesOf(node)
	if continued {
		body := withoutEndMark(e.nested(func() string { return e.children(node) }), options)
		return "#proof" + proofOptions(append([]string{"head: false"}, options...)) + "[" + body + "]"
	}
	if len(parts) == 0 {
		return "#proof" + proofOptions(options) + "[" + e.nested(func() string { return e.children(node) }) + "]"
	}
	head, rest := parts[0], parts[1:]
	if head.Content == nil {
		return "#proof" + proofOptions(options) + "[" + e.nested(func() string { return e.children(node) }) + "]"
	}
	text := marked(head)
	match := proofHead.FindStringSubmatchIndex(text)
	skip := 0
	if match != nil {
		skip = runeOffset(text, match[1])
	}
	outputs := e.nestedList(func() []string {
		// A label the head paragraph holds (a \label after the display it follows) is a link target here.
		outputs := []string{joinPresent(" ", e.anchors(head), strip(e.inline(head.Content, head.ID, skip)))}
		for _, child := range rest {
			outputs = append(outputs, e.renderNode(child.ID))
		}
		return outputs
	})
	body := withoutEndMark(joinPresent("\n\n", outputs...), options)
	if match != nil && text[match[2]:match[3]] != "Proof" {
		options = append([]string{"title: [" + escape(text[match[2]:match[3]]) + "]"}, options...)
	}
	return "#proof" + proofOptions(options) + "[" + body + "]"
}

// withoutEndMark drops the printed end mark the template sets again; a part without the template's mark keeps it.
func withoutEndMark(body string, options []string) string {
	if slices.Contains(options, "qed: false") {
		return body
	}
	return proofEnd.ReplaceAllString(body, "")
}

func proofOptions(options []string) string {
	if len(options) == 0 {
		return ""
	}
	return "(" + strings.Join(options, ", ") + ")"
}

// lastProofPart is the id of the last part of the proof whose first part is first (the document's last node that
// continues it, in reading order), "" for a proof in one part.
func (e *exporter) lastProofPart(first string) string {
	if e.proofParts == nil {
		e.proofParts = map[string]string{}
		e.walk(e.document.Root, func(node *paperdoc.Node) {
			if node.Continues != nil {
				e.proofParts[*node.Continues] = node.ID
			}
		})
	}
	return e.proofParts[first]
}
