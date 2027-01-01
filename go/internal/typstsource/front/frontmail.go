package front

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// printsEmail: whether the generated author block prints the address: the author blocks printed it, and no note of
// the author does already.
func printsEmail(ctx *core.Ctx, author AuthorInfo, email string) bool {
	_, printed := fm(ctx).emailMarks[email]
	return (printed || printedInAuthorBlocks(ctx, email)) && !emailInNotes(ctx, author, email)
}

// emailLine: one address as a mail link, with the mark the model printed before it.
func emailLine(ctx *core.Ctx, env core.Env, email string) string {
	line := "#link(" + strtext.TypstString("mailto:"+email) + ")[" + strtext.Escape(email) + "]"
	if marks := fm(ctx).emailMarks[email]; len(marks) > 0 {
		line = renderMarks(ctx, env, marks) + " " + line
	}
	return line
}

var emailLabel = regexp.MustCompile(`(?i)\be-?mail\s*:`)

// emailLines: the addresses the author blocks printed and no note prints, a line each. Where the blocks print them
// under one label ("Email: a@x, b@y"), they print together under that label, in the printed order, as LaTeX prints
// them.
func emailLines(ctx *core.Ctx) []authorLine {
	list := []authorPiece{}
	for _, author := range fm(ctx).authors {
		for _, email := range author.Emails {
			if printsEmail(ctx, author, email) {
				list = append(list, emailPiece(author, email))
			}
		}
	}
	lines := []authorLine{}
	grouped := map[string]bool{}
	if label, group := emailLabelGroup(ctx, list); label != "" {
		for _, item := range group {
			grouped[item.text] = true
		}
		lines = append(lines, authorLine{lead: strtext.Escape(label) + " ", pieces: group})
	}
	for _, item := range list {
		if !grouped[item.text] {
			lines = append(lines, authorLine{pieces: []authorPiece{item}})
		}
	}
	return lines
}

// emailLabelGroup: the label the author blocks print before a list of the eligible addresses
// ("Email: f@x, g@y" inside the affiliation block), and those addresses in printed order.
func emailLabelGroup(ctx *core.Ctx, list []authorPiece) (string, []authorPiece) {
	for _, id := range fm(ctx).authorBlocks {
		var text strings.Builder
		for _, span := range markup.BlockSpans(ctx.Node(id)) {
			if span.Type == "text" || span.Type == "symbol" {
				text.WriteString(strtext.PtrText(span.Text) + " ")
			}
		}
		joined := text.String()
		loc := emailLabel.FindStringIndex(joined)
		if loc == nil {
			continue
		}
		rest := joined[loc[1]:]
		group := []authorPiece{}
		for _, item := range list {
			if strings.Contains(rest, item.text) {
				group = append(group, item)
			}
		}
		if len(group) == 0 {
			continue
		}
		slices.SortStableFunc(group, func(a, b authorPiece) int {
			return strings.Index(rest, a.text) - strings.Index(rest, b.text)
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
func indexEmailLines(ctx *core.Ctx) {
	fm(ctx).emailLines = map[string]bool{}
	fm(ctx).emailMarks = map[string][]markPart{}
	fm(ctx).emailBlocks = nil
	if len(fm(ctx).authorBlocks) == 0 {
		return
	}
	candidates := slices.Clone(fm(ctx).frontBlocks)
	for _, id := range ctx.Node(ctx.Doc.Document.Root).Children {
		if ctx.Node(id).Type == "section" {
			candidates = append(candidates, ctx.Node(id).Children...)
			break
		}
	}
	for _, id := range candidates {
		node := ctx.Node(id)
		if node.Type != "paragraph" || slices.Contains(fm(ctx).abstractBlocks, id) {
			continue
		}
		if email, marks, ok := emailLineOf(ctx, node); ok {
			fm(ctx).emailLines[id] = true
			if !slices.Contains(fm(ctx).authorBlocks, id) {
				fm(ctx).emailBlocks = append(fm(ctx).emailBlocks, id)
			}
			if len(fm(ctx).emailMarks[email]) == 0 {
				fm(ctx).emailMarks[email] = marks
			}
		}
	}
}

// emailLineOf: the author's address and the marks before it, when the paragraph is only those: the
// spans before the address are marks, the address's own text ends the paragraph.
func emailLineOf(ctx *core.Ctx, node *paperdoc.Node) (email string, marks []markPart, ok bool) {
	for _, author := range fm(ctx).authors {
		for _, address := range author.Emails {
			if marks, ok := marksBefore(ctx, node, address); ok {
				return address, marks, true
			}
		}
	}
	return "", nil, false
}

// holdsGrid: a paragraph with a table in it. Behind the abstract its words are data, though an author be called Green.
func holdsGrid(node *paperdoc.Node) bool {
	return slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" })
}

// printsWords: a span with something to read: behind the address of an author's mail line there is none.
func printsWords(span *paperdoc.Span) bool {
	return span.Type != "text" && span.Type != "symbol" || strtext.Strip(strtext.PtrText(span.Text)) != ""
}

func marksBefore(ctx *core.Ctx, node *paperdoc.Node, address string) ([]markPart, bool) {
	marks := []markPart{}
	for at, span := range node.Content {
		switch span.Type {
		case "math":
			marks = append(marks, markPart{text: strtext.Strip(ctx.MathText(span)), span: span})
		case "text", "symbol":
			before, after, found := strings.Cut(strtext.PtrText(span.Text), address)
			tokens, isMark := markTokens(before, false)
			if !isMark {
				return nil, false
			}
			marks = appendTokens(marks, tokens)
			if found {
				return marks, strtext.Strip(after) == "" && !slices.ContainsFunc(node.Content[at+1:], printsWords)
			}
		default:
			return nil, false
		}
	}
	return nil, false
}

// Whether an author's note already prints the address (moved from front.go).
// noteText: a note's printed text, its children's included.
func noteText(ctx *core.Ctx, note *paperdoc.Node) string {
	var text strings.Builder
	text.WriteString(markup.Plain(note))
	for _, child := range note.Children {
		text.WriteString(" " + noteText(ctx, ctx.Node(child)))
	}
	return text.String()
}

// emailInNotes: an author's note already prints the address (as the footnote LaTeX sets for the
// corresponding author), so the generated line prints it there only.
func emailInNotes(ctx *core.Ctx, author AuthorInfo, email string) bool {
	for _, note := range author.notes {
		if strings.Contains(noteText(ctx, note), email) {
			return true
		}
	}
	return false
}
