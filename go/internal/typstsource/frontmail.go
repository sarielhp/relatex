package typstsource

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// emailLine: one address as a mail link, with the mark the model printed before it; false when
// the author blocks did not print it or an author's note already prints it.
func (e *exporter) emailLine(author authorInfo, email string) (string, bool) {
	marks, printed := e.emailMarks[email]
	if !(printed || e.printedInAuthorBlocks(email)) || e.emailInNotes(author, email) {
		return "", false
	}
	line := "#link(" + typstString("mailto:"+email) + ")[" + escape(email) + "]"
	if len(marks) > 0 {
		line = "#super[" + e.renderMarks(marks) + "] " + line
	}
	return line, true
}

var emailLabel = regexp.MustCompile(`(?i)\be-?mail\s*:`)

// emailParts: the addresses the author blocks printed and no note prints, each with its mark.
// Where the blocks print them under one label ("Email: a@x, b@y"), they print together under
// that label, in the printed order, as LaTeX prints them.
type emailItem struct {
	author authorInfo
	email  string
}

func (e *exporter) emailParts() []string {
	list := []emailItem{}
	for _, author := range e.authors {
		for _, email := range author.emails {
			if _, ok := e.emailLine(author, email); ok {
				list = append(list, emailItem{author, email})
			}
		}
	}
	parts := []string{}
	grouped := map[string]bool{}
	if label, group := e.emailLabelGroup(list); label != "" {
		rendered := []string{}
		for _, item := range group {
			if line, ok := e.emailLine(item.author, item.email); ok {
				rendered = append(rendered, line)
				grouped[item.email] = true
			}
		}
		if len(rendered) > 0 {
			parts = append(parts, "#align(center)["+escape(label)+" "+strings.Join(rendered, ", ")+"]")
		}
	}
	for _, item := range list {
		if grouped[item.email] {
			continue
		}
		if line, ok := e.emailLine(item.author, item.email); ok {
			parts = append(parts, "#align(center)["+line+"]")
		}
	}
	return parts
}

// emailLabelGroup: the label the author blocks print before a list of the eligible addresses
// ("Email: f@x, g@y" inside the affiliation block), and those addresses in printed order.
func (e *exporter) emailLabelGroup(list []emailItem) (string, []emailItem) {
	for _, id := range e.authorBlocks {
		var text strings.Builder
		for _, span := range blockSpans(e.node(id)) {
			if span.Type == "text" || span.Type == "symbol" {
				text.WriteString(ptrText(span.Text) + " ")
			}
		}
		joined := text.String()
		loc := emailLabel.FindStringIndex(joined)
		if loc == nil {
			continue
		}
		rest := joined[loc[1]:]
		group := []emailItem{}
		for _, item := range list {
			if strings.Contains(rest, item.email) {
				group = append(group, item)
			}
		}
		if len(group) == 0 {
			continue
		}
		slices.SortStableFunc(group, func(a, b emailItem) int {
			switch {
			case strings.Index(rest, a.email) < strings.Index(rest, b.email):
				return -1
			case strings.Index(rest, a.email) > strings.Index(rest, b.email):
				return 1
			}
			return 0
		})
		return joined[loc[0]:loc[1]], group
	}
	return "", nil
}

// E-mail line indexing (moved from front.go): the paragraphs printing only an author's
// address with its mark, whose mark the generated author block carries instead.
// indexEmailLines: the paragraphs that print only an author's e-mail with its mark ("∗ a@b.c"),
// in the front blocks or the head of the first section (revtex sets the corresponding author's
// line there). The author block prints the address, with that mark, so the line does not print
// again as body text. Only a paragraph of nothing but marks and the address qualifies, and only
// when the author block exists to print it.
func (e *exporter) indexEmailLines() {
	e.emailLines = map[string]bool{}
	e.emailMarks = map[string][]markPart{}
	if len(e.authorBlocks) == 0 {
		return
	}
	candidates := slices.Clone(e.frontBlocks)
	for _, id := range e.node(e.document.Root).Children {
		if e.node(id).Type == "section" {
			candidates = append(candidates, e.node(id).Children...)
			break
		}
	}
	for _, id := range candidates {
		node := e.node(id)
		if node.Type != "paragraph" || slices.Contains(e.abstractBlocks, id) {
			continue
		}
		if email, marks, ok := e.emailLineOf(node); ok {
			e.emailLines[id] = true
			if len(e.emailMarks[email]) == 0 {
				e.emailMarks[email] = marks
			}
		}
	}
}

// emailLineOf: the author's address and the marks before it, when the paragraph is only those: the
// spans before the address are marks, the address's own text ends the paragraph.
func (e *exporter) emailLineOf(node *paperdoc.Node) (email string, marks []markPart, ok bool) {
	for _, author := range e.authors {
		for _, address := range author.emails {
			if marks, ok := e.marksBefore(node, address); ok {
				return address, marks, true
			}
		}
	}
	return "", nil, false
}

func (e *exporter) marksBefore(node *paperdoc.Node, address string) ([]markPart, bool) {
	marks := []markPart{}
	for _, span := range node.Content {
		switch span.Type {
		case "math":
			marks = append(marks, markPart{text: strip(e.mathText(span)), span: span})
		case "text", "symbol":
			before, after, found := strings.Cut(ptrText(span.Text), address)
			tokens, isMark := markTokens(before, false)
			if !isMark {
				return nil, false
			}
			marks = appendTokens(marks, tokens)
			if found {
				return marks, strip(after) == ""
			}
		default:
			return nil, false
		}
	}
	return nil, false
}

// Whether an author's note already prints the address (moved from front.go).
// noteText: a note's printed text, its children's included.
func noteText(e *exporter, note *paperdoc.Node) string {
	var text strings.Builder
	text.WriteString(plain(note))
	for _, child := range note.Children {
		text.WriteString(" " + noteText(e, e.node(child)))
	}
	return text.String()
}

// emailInNotes: an author's note already prints the address (as the footnote LaTeX sets for the
// corresponding author), so the generated line prints it there only.
func (e *exporter) emailInNotes(author authorInfo, email string) bool {
	for _, note := range author.notes {
		if strings.Contains(noteText(e, note), email) {
			return true
		}
	}
	return false
}
