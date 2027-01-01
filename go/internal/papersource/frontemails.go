package papersource

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
func (s *Source) declareUntypedEmails(roles frontmatter.StreamData, document *paperdoc.Document, front *frontRecord, unbound []string) error {
	typed := map[string]bool{}
	for _, author := range front.Authors {
		for _, address := range author.Emails {
			typed[strings.ToLower(address)] = true
		}
	}
	declared := map[string]bool{}
	var untyped []string
	declare := func(addresses []string, how string) {
		for _, address := range addresses {
			key := strings.ToLower(address)
			if typed[key] || declared[key] {
				continue
			}
			declared[key], untyped = true, append(untyped, address)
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
	return s.linkUntypedEmails(front, document, untyped)
}

// linkUntypedEmails gives the declared addresses the links those of the authors have. One the document does not hold as it was read, run
// together with the words of the next author (IEEEtran's boxes), stays declared only: it is no reason to leave the front matter untyped.
func (s *Source) linkUntypedEmails(front *frontRecord, document *paperdoc.Document, addresses []string) error {
	front.unboundEmails = slices.DeleteFunc(addresses, func(address string) bool {
		if !frontpage.Email.MatchString(address) {
			return true
		}
		_, err := document.ProjectFrontpageLinks(s.Root, []frontpage.LinkDeclaration{{Href: "mailto:" + address, Text: address}})
		return err != nil
	})
	if len(front.unboundEmails) == 0 {
		return nil
	}
	return front.relink(s.Root, document)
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

// ofBibliography: a paragraph of a bibliography entry (the address of an author at the end of a paper follows the last one, papers2/0441).
func ofBibliography(node *paperdoc.Node) bool {
	return slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.BibliographyEntry != nil })
}

// addressBlockMax is the most runes of a paragraph read as an author's hand-set address (frontmatter_missing_roles.rb ADDRESS_CHARS).
const addressBlockMax = 400

// declareAddressBlocks declares the address an author sets by hand in a paragraph of its own right before the paragraph
// that gives the author's typed e-mail ("LACIM, Université du Québec à Montréal, …, Canada" then "Email address: x@y", an
// article's end of paper, papers5/1345; a centred address then a centred e-mail under \maketitle, papers6/0076): no role
// mark types it, so it is declared by its exact printed text. A paragraph that is a typed affiliation, holds a formula or
// an e-mail, is a bibliography entry, or names no exact text is not.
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
		if emailBlock(own, typed) == "" || before == nil || before.Type != "paragraph" || ofBibliography(before) {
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
// (frontmatter.unsupported). The title ends in the paragraph that holds its text, or with the blocks TeX set in its role (titled) where notes, lines or
// a table keep the text apart. A paragraph with no exact text and the typed abstract's own heading are not,
// nor, where an author is typed, one with a formula or an e-mail (frontPieces), nor the entries of a list of contents. The cells of a table are declared where \maketitle printed
// the block in no role (blocksWithoutRole): the loss of a role that is set in a table is its own to declare.
func (s *Source) declareFrontBlocks(document *paperdoc.Document, front *frontRecord, titled, withoutRole map[string]bool) {
	if front == nil {
		return
	}
	summary := front.summary()
	title := strings.Join(strings.Fields(summary.Title), "")
	abstract := map[string]bool{}
	for _, id := range summary.AbstractBlocks {
		abstract[id] = true
	}
	begun, inside, declared := false, false, map[string]bool{}
	for _, id := range document.BlockOrder {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		if node.Type == "heading" || abstract[id] {
			break
		}
		text := blockText(node)
		marked := titled[nodeInspectionKey(node)]
		if inside && marked {
			continue // the title once more
		}
		if !inside {
			text, begun, inside = pastTitle(text, title, marked, begun)
			if !inside {
				continue
			}
		}
		if node.Type != "paragraph" || len(abstract) > 0 && frontmatter.AbstractHeading(text) || s.inContents(node) {
			continue
		}
		s.declarePieces(append(frontPieces(text, front), cellPieces(document, node, front, withoutRole)...), declared)
	}
}

// pastTitle looks for the end of the title in a paragraph: it returns the text left to declare, whether the title has begun, and whether
// the paragraph is past it.
func pastTitle(text, title string, marked, begun bool) (rest string, nowBegun, past bool) {
	rest, ends := afterTitle(text, title)
	switch {
	case ends:
		return rest, begun, true
	case marked || !begun:
		return "", begun || marked, false
	}
	return text, begun, true
}

// inContents reports whether TeX set a paragraph in a list of contents.
func (s *Source) inContents(node *paperdoc.Node) bool {
	return slices.ContainsFunc(flowOf(node), func(run [3]int64) bool { return len(s.ownerHints.contents[run[0]]) > 0 })
}

// declarePieces declares each printed piece once.
func (s *Source) declarePieces(pieces []string, declared map[string]bool) {
	for _, piece := range pieces {
		if line := frontmatter.PrintedText(piece); line != "" && !declared[line] {
			declared[line] = true
			s.diagnostics.Add("frontmatter.unsupported", "a front-matter paragraph between the title and the abstract is "+
				"typed by no role and the record has no field for it"+line, nil)
		}
	}
}

// afterTitle is what a paragraph prints after the title it holds, "" where only a note mark follows.
func afterTitle(text, title string) (rest string, ends bool) {
	letters := strings.Join(strings.Fields(text), "")
	_, after, found := strings.Cut(letters, title)
	if title == "" || !found || utf8.RuneCountInString(strings.Map(onlyLetter, after)) <= noteMarkLetters {
		return "", title != "" && found
	}
	for len(after) < len(strings.Join(strings.Fields(text), "")) {
		_, size := utf8.DecodeRuneInString(text)
		text = text[size:]
	}
	return strings.TrimSpace(text), true
}

// noteMarkLetters is the most letters of the marks of the title's notes.
const noteMarkLetters = 2

func onlyLetter(r rune) rune {
	if unicode.IsLetter(r) {
		return r
	}
	return -1
}

// cellPieces are the pieces to declare of the cells of the tables of a block without a role, the cells with a formula or
// blocks of their own left out. The paragraphs of a cell (an old ACM class's \alignauthor) hold no text of their own: the cell has it.
func cellPieces(document *paperdoc.Document, node *paperdoc.Node, front *frontRecord, withoutRole map[string]bool) []string {
	if !withoutRole[nodeInspectionKey(node)] {
		return nil
	}
	var pieces []string
	for _, span := range node.Content {
		if span == nil || span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.Cells {
			text := blockText(&paperdoc.Node{Content: cell.Content})
			blocks := slices.ContainsFunc(cell.Children, func(id string) bool {
				own := document.Nodes[id]
				return own == nil || own.Type != "cell_paragraph"
			})
			if text != "" && !blocks {
				pieces = append(pieces, frontPieces(text, front)...)
			}
		}
	}
	return pieces
}

// frontPieces are the pieces of a front-matter paragraph to declare. A record with no author holds nothing of the
// paragraph, so it is declared whole, its e-mails and titles of address ("Dr.") with it, or between its formulas (the raised marks of
// "Ann First$^\star$, Bob Second$^\star$", papers5/1403); else the pieces no typed value holds, and none of a paragraph with a formula or
// with an e-mail (declareUntypedEmails declares those) but the addresses of ORCID iDs.
func frontPieces(text string, front *frontRecord) []string {
	switch {
	case len(front.summary().Authors) == 0:
		return betweenFormulas(text)
	case strings.Contains(text, "@"), strings.Contains(text, frontmatter.FormulaMark):
		return append(orcidAddress.FindAllString(text, -1), behindAddress(text, front)...)
	}
	return frontmatter.BlockLeftoversTyped(text, front.input())
}

// orcidAddress is the web address of an author's ORCID iD, which melba.sty prints behind the name (papers/0161).
var orcidAddress = regexp.MustCompile(`https?://orcid\.org/(?:\d{4}-){3}\d{3}[\dX]`)

// behindAddress is what a paragraph with an author's e-mail or note mark prints behind the last address or e-mail of it that is typed: a line the class
// sets there, "Reviewed on OpenReview: https://…" (papers6/1281, tmlr.sty). One that holds a typed value, an e-mail or a formula is not.
func behindAddress(text string, front *frontRecord) []string {
	end := 0
	for _, author := range front.summary().Authors {
		for _, value := range slices.Concat(author.Affiliations, author.Emails) {
			if at := strings.LastIndex(text, value); at >= 0 {
				end = max(end, at+len(value))
			}
		}
	}
	rest := strings.TrimSpace(text[end:])
	if end == 0 || strings.Contains(rest, "@") || strings.Contains(rest, frontmatter.FormulaMark) ||
		utf8.RuneCountInString(strings.Map(onlyLetter, rest)) < leastLetters || slices.ContainsFunc(front.summary().Authors, func(author frontpage.Author) bool {
		return strings.Contains(rest, author.Name)
	}) {
		return nil
	}
	return []string{rest}
}

// betweenFormulas are the pieces of a text around its formulas, without the comma that parts two names; a piece of a letter or two would
// name others too.
func betweenFormulas(text string) []string {
	pieces := strings.Split(text, frontmatter.FormulaMark)
	if len(pieces) == 1 {
		return pieces
	}
	for at, piece := range pieces {
		pieces[at] = strings.TrimSpace(strings.TrimLeft(piece, ",; "))
	}
	return slices.DeleteFunc(pieces, func(piece string) bool {
		return utf8.RuneCountInString(strings.Map(onlyLetter, piece)) < leastLetters
	})
}

// leastLetters is the fewest letters the check asks a role of (frontmatter_missing_roles.rb MIN_LETTERS).
const leastLetters = 3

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
