package papersource

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The e-mails the front matter prints that the record types for no author are declared (frontmatter.email_unbound,
// one message naming each e-mail, which the observed check reads) instead of being lost in silence:
//   - the e-mails the role marks read but bound to nobody (RoleRecord.UnboundEmails: an e-mail two authors got, a
//     list one author got whole while another got none; mnras's \thanks notes are set after \maketitle);
//   - the e-mails \maketitle printed (frontmatter.TitleEmails: an "E-mail:" line no mark binds, jheppub's papers/0164);
//   - those printed only as a mailto: link behind a symbol (LIPIcs's mail icon after each name, papers4/1021) or inside
//     a formula ("$\left\{grace, heidi, ivan\right\}@example.org$", papers3/0593, vldb), which no role mark reads.
// A brace list is declared one e-mail at a time; an e-mail is declared once, compared without case.

var (
	mathTags = regexp.MustCompile(`<[^>]*>`)
	// emailListSeparator separates the local parts of a brace list.
	emailListSeparator = regexp.MustCompile(`[,;\s]+`)
	// emailParagraph is a paragraph that is only an address, with its label ("E-mail: alice@x.org"), an author's address
	// block printed apart from the front matter.
	emailParagraph = regexp.MustCompile(`^(?i:e-?mails?(?: address(?:es)?)?|contact)?\s*:?\s*([\p{L}\p{N}._%+\-]+@[\p{L}\p{N}\-]+(?:\.[\p{L}\p{N}\-]+)+)$`)
	// mathEmail is an address or a brace list of local parts ("{a,b}@host") in a formula's text.
	mathEmail = regexp.MustCompile(`(?:\{([\p{L}\p{N}._%+\-,;\s]+)\}|([\p{L}\p{N}._%+\-]+))@([\p{L}\p{N}\-]+(?:\.[\p{L}\p{N}\-]+)+)`)
)

// declareUntypedEmails declares each e-mail the front matter prints that no author types (see above); unbound are the
// e-mails the role marks read and bound to no author.
func (s *Source) declareUntypedEmails(roles frontmatter.StreamData, document *paperdoc.Document, front FrontSummary, unbound []string) error {
	typed := map[string]bool{}
	for _, author := range front.Authors {
		for _, address := range author.Emails {
			typed[strings.ToLower(address)] = true
		}
	}
	declared := map[string]bool{}
	declare := func(addresses []string, how string) {
		for _, address := range addresses {
			key := strings.ToLower(address)
			if typed[key] || declared[key] {
				continue
			}
			declared[key] = true
			s.diagnostics.Add("frontmatter.email_unbound", fmt.Sprintf("the e-mail %s printed in the front matter %sis typed for no author: "+
				"no mark, name or order the page prints binds it", address, how), nil)
		}
	}
	declare(unbound, "")
	for _, printed := range frontmatter.TitleEmailsTyped(roles) {
		if strings.HasPrefix(printed, "{") {
			declare(formulaEmails(printed), "")
			continue
		}
		declare([]string{printed}, "")
	}
	declare(emailParagraphs(document), "as a paragraph of its own ")
	frontIDs := frontNodes(document)
	mailtos, err := frontMailtos(document, frontIDs)
	if err != nil {
		return err
	}
	declare(mailtos, "only as a mailto: link ")
	for _, id := range slices.Sorted(maps.Keys(frontIDs)) {
		node := document.Nodes[id]
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		declare(formulaEmails(mathTags.ReplaceAllString(*node.MathML, "")), "inside a formula ")
	}
	return nil
}

// declareEmailParagraphs declares the addresses printed as paragraphs of their own where no front matter is typed (an
// unprofiled class types none, so no author owns an address printed at the paper's end).
func (s *Source) declareEmailParagraphs(document *paperdoc.Document) {
	declared := map[string]bool{}
	for _, address := range emailParagraphs(document) {
		if key := strings.ToLower(address); !declared[key] {
			declared[key] = true
			s.diagnostics.Add("frontmatter.email_unbound", fmt.Sprintf("the e-mail %s printed in the front matter as a paragraph of its own "+
				"is typed for no author: no mark, name or order the page prints binds it", address), nil)
		}
	}
}

// emailParagraphs are the addresses of the paragraphs that print only an address, in document order (an article's
// authors' addresses at the paper's end: "E-mail: erin94x@example.org", papers5/1389).
func emailParagraphs(document *paperdoc.Document) []string {
	var found []string
	for _, id := range document.BlockOrder {
		node := document.Nodes[id]
		if node == nil || node.Type != "paragraph" {
			continue
		}
		if match := emailParagraph.FindStringSubmatch(paragraphAddressText(document, node)); match != nil {
			found = append(found, match[1])
		}
	}
	return found
}

func paragraphAddressText(document *paperdoc.Document, node *paperdoc.Node) string {
	var text strings.Builder
	for _, span := range node.Content {
		if span == nil {
			continue
		}
		switch span.Type {
		case "text":
			if span.Text != nil {
				text.WriteString(*span.Text)
			}
		case "math":
			// A formula that is a lone underscore is the address's own (revtex4: judy99xxxx$_$sample@example.org).
			if span.Node == nil {
				continue
			}
			held := document.Nodes[*span.Node]
			if held != nil && held.MathML != nil && strings.TrimSpace(mathTags.ReplaceAllString(*held.MathML, "")) == "_" {
				text.WriteString("_")
			}
		}
	}
	return strings.TrimSpace(text.String())
}

// frontNodes are the blocks before the first heading and the nodes inside them.
func frontNodes(document *paperdoc.Document) map[string]bool {
	front := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		if front[id] {
			return
		}
		front[id] = true
		node := document.Nodes[id]
		if node == nil {
			return
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	for _, id := range document.BlockOrder {
		if node := document.Nodes[id]; node != nil && node.Type == "heading" {
			break
		}
		walk(id)
	}
	return front
}

// frontMailtos are the addresses of the executed mailto: links the front nodes set (a text span naming the link by
// its external_link field), in link order.
func frontMailtos(document *paperdoc.Document, front map[string]bool) ([]string, error) {
	links, err := externalLinkHrefs(document)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for id := range front {
		if node := document.Nodes[id]; node != nil {
			linkedSpans(node.Content, used)
		}
	}
	var found []string
	for _, id := range slices.Sorted(maps.Keys(links)) {
		href := links[id]
		if !used[id] || !strings.HasPrefix(href, "mailto:") {
			continue
		}
		address := strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(href, "mailto:"), "%20"), " ")
		// A math-mode underscore (revtex4: judy99xxxx$_$sample) prints as the plain character.
		address = strings.ReplaceAll(address, "$_$", "_")
		if strings.Contains(address, "@") {
			found = append(found, address)
		}
	}
	return found, nil
}

// linkedSpans adds the links the spans of a node's content name (their ExternalLink field), cells and nested
// content included.
func linkedSpans(spans []*paperdoc.Span, used map[string]bool) {
	for _, span := range spans {
		if span == nil {
			continue
		}
		if span.ExternalLink != nil && *span.ExternalLink != "" {
			used[*span.ExternalLink] = true
		}
		if span.Image != nil {
			linkedSpans([]*paperdoc.Span{span.Image}, used)
		}
		if span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				if cell != nil {
					linkedSpans(cell.Content, used)
				}
			}
		}
	}
}

// formulaEmails are the addresses a formula's text prints, a brace list giving one per local part.
func formulaEmails(text string) []string {
	var found []string
	for _, match := range mathEmail.FindAllStringSubmatch(text, -1) {
		host := match[3]
		if match[2] != "" {
			found = append(found, match[2]+"@"+host)
			continue
		}
		for _, local := range emailListSeparator.Split(match[1], -1) {
			if local != "" {
				found = append(found, local+"@"+host)
			}
		}
	}
	return found
}

// typeNoteEmails types the e-mails printed in the authors' title notes for the authors the page binds them to
// (frontmatter.NoteEmailsDeclaring), with their links; an e-mail no printed evidence binds is declared
// (frontmatter.email_unbound), never guessed. A front matter that does not validate with them keeps none.
func (s *Source) typeNoteEmails(roles frontmatter.StreamData, document *paperdoc.Document, front *frontRecord) error {
	if front == nil {
		return nil
	}
	snapshot := front.clone()
	typed, err := s.bindNoteEmails(roles, document, front, snapshot.Authors)
	if err == nil {
		return nil
	}
	*front = snapshot
	setDocumentFrontmatter(document, front)
	if _, contract := errors.AsType[schema.ContractError](err); contract {
		return err
	}
	message := err.Error()
	s.diagnostics.Add("frontmatter.email_unbound", "the e-mails printed in the front matter outside the author block are not typed ("+message+")", nil)
	// Each by name, so the check accepts exactly these (e.g. an e-mail whose "@" is a formula).
	for _, email := range typed {
		s.diagnostics.Add("frontmatter.email_unbound",
			fmt.Sprintf("the e-mail %s printed in the front matter is typed for no author: the record cannot keep it (%s)", email, message), nil)
	}
	return nil
}

func (s *Source) bindNoteEmails(roles frontmatter.StreamData, document *paperdoc.Document, front *frontRecord,
	before []frontpage.Author) (_ []string, err error) {
	defer stagefail.Recover(&err) // Diagnostics may refuse a loss in strict mode.
	added, unbound, declared := front.applyNoteEmails(roles)
	var linkErr error
	if added {
		linkErr = front.relink(s.Root, document)
		if _, contract := errors.AsType[schema.ContractError](linkErr); contract {
			return nil, linkErr
		}
	}
	for _, email := range unbound {
		s.diagnostics.Add("frontmatter.email_unbound",
			fmt.Sprintf("the e-mail %s printed in the front matter is typed for no author: no mark, name or order the page prints binds it", email), nil)
	}
	// The text a hand-set note or address block prints beside the e-mails it gives (papers/0207, papers3/0705).
	for _, text := range declared {
		s.diagnostics.Add("frontmatter.unsupported",
			"a note or block of an author prints text beside its e-mail that the record has no field for"+frontmatter.PrintedText(text), nil)
	}
	if !added {
		return nil, nil
	}
	typed := addedEmails(before, front.Authors)
	if linkErr != nil {
		return typed, linkErr
	}
	setDocumentFrontmatter(document, front)
	return typed, document.CheckFrontpage()
}

// addedEmails are the e-mails the typed front matter has that the one before it had not.
func addedEmails(before, after []frontpage.Author) []string {
	had := map[string]bool{}
	for _, author := range before {
		for _, email := range author.Emails {
			had[email] = true
		}
	}
	var added []string
	for _, author := range after {
		for _, email := range author.Emails {
			if !had[email] {
				added = append(added, email)
			}
		}
	}
	return added
}

// addressBlockMax is the most runes of a paragraph read as an author's hand-set address (frontmatter_missing_roles.rb ADDRESS_CHARS).
const addressBlockMax = 400

// declareAddressBlocks declares the address an author sets by hand in a paragraph of its own right before the paragraph
// that gives the author's typed e-mail ("LACIM, Université du Québec à Montréal, …, Canada" then "Email address: x@y", an
// article's end of paper, papers5/1345; a centred address then a centred e-mail under \maketitle, papers6/0076): no role
// mark types it, so it is declared by its exact printed text. A paragraph that is a typed affiliation, holds a formula or
// an e-mail, or names no exact text is not.
func (s *Source) declareAddressBlocks(document *paperdoc.Document, front FrontSummary) {
	typed := map[string]bool{}
	var affiliations []string
	for _, author := range front.Authors {
		for _, address := range author.Emails {
			typed[strings.ToLower(address)] = true
		}
		for _, value := range author.Affiliations {
			affiliations = append(affiliations, strings.Join(strings.Fields(value), ""))
		}
	}
	declared := map[string]bool{}
	for at := 1; at < len(document.BlockOrder); at++ {
		own := document.Nodes[document.BlockOrder[at]]
		before := document.Nodes[document.BlockOrder[at-1]]
		if emailBlock(own, typed) == "" || before == nil || before.Type != "paragraph" {
			continue
		}
		text := blockText(before)
		size := len([]rune(text))
		compacted := strings.Join(strings.Fields(text), "")
		if size < 4 || size > addressBlockMax || strings.Contains(text, "@") || declared[compacted] ||
			slices.ContainsFunc(affiliations, func(value string) bool { return strings.Contains(value, compacted) }) {
			continue
		}
		if line := frontmatter.PrintedText(text); line != "" {
			declared[compacted] = true
			s.diagnostics.Add("frontmatter.unsupported", "an author's hand-set address is printed before the paragraph of the author's "+
				"e-mail and the record has no field for it"+line, nil)
		}
	}
}

// declareFrontBlocks declares the printed text of the paragraphs between the title and the abstract (or the first heading)
// that no typed value holds: a collaboration line (jcappub's \collaboration, papers4/0971) or a hand-set address or
// department line after \maketitle (papers3/0768). No role types them, so each piece is declared by its exact printed text
// (frontmatter.unsupported); a paragraph with a formula, an e-mail or no exact text is not.
func (s *Source) declareFrontBlocks(document *paperdoc.Document, front *frontRecord) {
	if front == nil {
		return
	}
	summary := front.summary()
	title := strings.Join(strings.Fields(summary.Title), "")
	abstract := map[string]bool{}
	for _, id := range summary.AbstractBlocks {
		abstract[id] = true
	}
	inside, declared := false, map[string]bool{}
	for _, id := range document.BlockOrder {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		if node.Type == "heading" || abstract[id] {
			break
		}
		text := blockText(node)
		if !inside {
			inside = title != "" && strings.Contains(strings.Join(strings.Fields(text), ""), title)
			continue
		}
		if node.Type != "paragraph" || strings.Contains(text, "@") || strings.Contains(text, frontmatter.FormulaMark) {
			continue
		}
		for _, piece := range frontmatter.BlockLeftoversTyped(text, front.input()) {
			if line := frontmatter.PrintedText(piece); line != "" && !declared[line] {
				declared[line] = true
				s.diagnostics.Add("frontmatter.unsupported", "a front-matter paragraph between the title and the abstract is "+
					"typed by no role and the record has no field for it"+line, nil)
			}
		}
	}
}

// emailBlock is the typed e-mail a paragraph gives alone with its label ("Email address: x@y"), "" for another paragraph.
func emailBlock(node *paperdoc.Node, typed map[string]bool) string {
	if node == nil || node.Type != "paragraph" {
		return ""
	}
	if match := emailParagraph.FindStringSubmatch(strings.TrimSpace(blockText(node))); match != nil && typed[strings.ToLower(match[1])] {
		return match[1]
	}
	return ""
}
