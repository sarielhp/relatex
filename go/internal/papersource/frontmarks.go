package papersource

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// projectFrontmatter types the front matter from TeX's role marks alone (decision 196: the source reader is gone): the
// title, authors, addresses and e-mails from the role facts (frontmatter.RoleFront.Record), the e-mails of the title
// notes (frontmatter.NoteEmails), the abstract bound to the blocks its role marked, the page decorations the collector
// observed, and the e-mails' links bound to the text that prints them. What the marks cannot give is declared
// (frontmatter.unsupported), never read from the source.
func (s *Source) projectFrontmatter(stream *StreamInspection, document *paperdoc.Document) error {
	if err := s.typeFrontmatter(stream, document); err != nil {
		return err
	}
	joinBrokenNames(document)
	return s.attachNoticeMedia(stream.records, document)
}

// typeFrontmatter types the front matter from the role marks, else declares why it stays body text.
func (s *Source) typeFrontmatter(
	stream *StreamInspection, document *paperdoc.Document) error {
	roles := frontmatter.DecodeStreamData(stream.records)
	shadow, ok := frontmatter.RoleShadowTyped(roles)
	if !ok {
		reason := "the stream carries no role marks (roles-0.1)"
		if frontmatter.RoleNoProfileTyped(roles) {
			reason = "no profile of the role table matches this class"
		}
		s.untypedFrontmatter(stream, document, reason)
		return nil
	}
	if err := s.projectMarkedFrontmatter(stream, document, roles, shadow); err != nil {
		if _, contract := errors.AsType[schema.ContractError](err); contract {
			return err
		}
		document.Frontmatter = nil
		deleteDocumentExtra(document, "frontmatter")
		s.untypedFrontmatter(stream, document, err.Error())
	}
	return nil
}

func (s *Source) projectMarkedFrontmatter(stream *StreamInspection, document *paperdoc.Document,
	roles frontmatter.StreamData, shadow frontmatter.RoleFront) (err error) {
	defer stagefail.Recover(&err) // Diagnostics may refuse the degradation in strict mode.
	typed := shadow.Record()
	s.declaredTitle = typed.Title
	front, err := s.markedRecord(stream, document, roles, shadow, typed)
	if err != nil {
		return err
	}
	if front == nil {
		s.untypedFrontmatter(stream, document, strings.Join(typed.Unobserved, "; "))
		return nil
	}
	setDocumentFrontmatter(document, front)
	if err := document.CheckFrontpage(); err != nil {
		return err
	}
	s.declareUnobserved(typed.Unobserved)
	if err := s.typeNoteEmails(roles, document, front); err != nil {
		return err
	}
	untyped := s.declareUntypedEmails(roles, document, front, typed.UnboundEmails)
	if refused := s.lostAlone(untyped, "frontmatter.email_unbound", "not every e-mail of the front matter is a link"); refused != nil {
		return refused
	}
	s.declareAddressBlocks(document, front.summary())
	titled := reading.RoleBlocksTyped(stream.Header.HasRoles, stream.RoleTitle, s.slotBlocks)
	s.declareFrontBlocks(document, front, titled, s.blocksWithoutRole(roles.RoleFacts))
	return nil
}

// blocksWithoutRole are the reading blocks (by id) that \maketitle printed and no role of the class's profile: each of their
// items lies in the maketitle tap and in no role's span (amsldoc.tex sets a framed table of its maintainer in \@thanks).
func (s *Source) blocksWithoutRole(facts []frontmatter.RoleFact) map[string]bool {
	printed, typed := map[[2]int64]bool{}, map[[2]int64]bool{}
	for _, fact := range facts {
		marked := typed
		switch {
		case fact.Tap == "maketitle" && !fact.HasProfile:
			marked = printed
		case !fact.HasProfile:
			continue
		}
		for _, span := range fact.Spans {
			for slot := span.First; slot <= span.Last; slot++ {
				marked[[2]int64{span.Owner, slot}] = true
			}
		}
	}
	blocks, others := map[string]bool{}, map[string]bool{}
	for key, id := range s.slotBlocks {
		if item := [2]int64{key.Owner, key.Slot}; printed[item] && !typed[item] {
			blocks[id] = true
		} else {
			others[id] = true
		}
	}
	maps.DeleteFunc(blocks, func(id string, _ bool) bool { return others[id] })
	return blocks
}

// untypedFrontmatter: no front matter is typed, so the title, authors and abstract stay body text; the export says
// why, and the page decorations are kept on their own. An empty reason (role marks that typed no title or no author
// and named nothing unobserved, or a failure without a message) still declares the loss, with a reason of its own. A title set by hand in large
// letters is recorded, as inferred.
func (s *Source) untypedFrontmatter(stream *StreamInspection, document *paperdoc.Document, reason string) {
	// Standalone decorations are optional when their binding fails.
	_ = keepPageDecorations(stream.records, document)
	untyped := "title, authors and abstract stay"
	if s.inferTitle(stream, document) {
		untyped = "authors and abstract stay"
	}
	if s.diagnostics == nil {
		return
	}
	if reason == "" {
		reason = "the role marks typed no title or no author"
	}
	s.diagnostics.Add("frontmatter.unsupported", untyped+" untyped body text ("+reason+")", nil)
	s.declareEmailParagraphs(document)
}

// declareUnobserved declares each field the role marks left untyped or typed in part.
func (s *Source) declareUnobserved(reasons []string) {
	for _, reason := range reasons {
		s.diagnostics.Add("frontmatter.unsupported", "front matter from the role marks: "+reason, nil)
	}
}

// recordable reports whether the role reading types a record: a title, and authors, none by the paper's own word
// (\author{}) or the declared loss of every author.
func recordable(title string, typed frontmatter.RoleRecord) bool {
	return title != "" && (len(typed.Authors) > 0 || typed.NoAuthors || authorsDeclared(typed.Unobserved))
}

// markedRecord is the record of the role reading: nil without a title, or without authors
// unless the paper names none or every author is declared lost (the title is then typed alone).
func (s *Source) markedRecord(stream *StreamInspection, document *paperdoc.Document,
	roles frontmatter.StreamData, shadow frontmatter.RoleFront, typed frontmatter.RoleRecord) (*frontRecord, error) {
	title := typed.Title
	if typed.TitleFormula {
		title = s.titleFromBlocks(stream, document)
		if typed.TitleMark {
			title = frontmatter.TrimTitleMark(title)
		}
		if title == "" {
			typed.Unobserved = append(typed.Unobserved, "title: it holds a formula and no block TeX set in the title role prints it")
		}
	}
	if !recordable(title, typed) {
		return nil, nil
	}
	front, unowned, err := s.frontRecordOf(stream.records, document.Identity.InputSHA256, title, typed.Authors)
	if err != nil {
		return nil, err
	}
	if unowned > 0 {
		s.diagnostics.Add("frontmatter.decoration_unowned",
			fmt.Sprintf("%d header or footer glyphs have no reading owner and are not kept", unowned), nil)
	}
	front.TitleBlocks = s.titleBlocks(stream, document)
	if lines := titleOfLines(document, front.TitleBlocks, frontmatter.RoleTextsTyped(roles, "title")); front.Title != "" && strings.Contains(lines, front.Title) {
		front.Title = lines
	}
	fields := typed.Fields
	summary, blocks, err := s.observedAbstract(stream, document, roles)
	if refused := s.lostAlone(err, "frontmatter.abstract_missing", "the abstract is not typed"); refused != nil {
		return nil, refused
	}
	if summary != "" {
		front.Abstract, front.HasAbstract = summary, true
		front.AbstractBlocks, front.HasAbstractBlocks = blocks, true
		fields = without(fields, "abstract")
	} else if typed.Abstract != "" {
		front.Abstract, front.HasAbstract = typed.Abstract, true
		fields = append(fields, "abstract")
	} else if typed.AbstractPrinted {
		s.diagnostics.Add("frontmatter.abstract_missing", "the abstract role printed a formula and no block binds it; title and authors are typed alone"+
			frontmatter.AbstractBegins(shadow.Abstract.Text), nil)
		s.diagnostics.Add("frontmatter.unsupported", fmt.Sprintf("front matter from the role marks: abstract: %q holds a formula and no block "+
			"binds it, so it is not typed", frontmatter.Clip(shadow.Abstract.Text, 80)), nil)
	} else if printed := handSetAbstract(document); printed != "" {
		s.diagnostics.Add("frontmatter.abstract_missing", "the abstract is set by hand in no role (a paragraph the label "+
			"\"Abstract\" opens, or the paragraphs after the label alone); title and authors are typed alone"+printed, nil)
		for _, line := range handSetFrontLines(document) {
			s.diagnostics.Add("frontmatter.unsupported", "a front-matter line a label opens follows the hand-set abstract, "+
				"and the record has no field for it"+line, nil)
		}
	}
	if err := s.linkEmails(front, document); err != nil {
		return nil, err
	}
	if len(fields) > 0 {
		front.RoleFields = &frontpage.RoleFields{Profile: shadow.Profile, Fields: fields}
	}
	return front, nil
}

// frontRecordOf is the record of a title and its authors with the heads and feet of the pages, without them when they cannot be bound.
func (s *Source) frontRecordOf(records []map[string]any, sha, title string, authors []frontmatter.FrontAuthor) (*frontRecord, int, error) {
	front, unowned, err := buildMarkedFrontRecord(records, sha, title, s.main, authors)
	if err == nil {
		return front, unowned, nil
	}
	if refused := s.lostAlone(err, "frontmatter.decoration_unowned", "the heads and feet of the pages are not kept"); refused != nil {
		return nil, 0, refused
	}
	return buildMarkedFrontRecord(nil, sha, title, s.main, authors)
}

// lostAlone declares a part of the front matter that failed and is left out: the title and the authors do not go with it. A broken record of the
// collector is no loss of a part, and is given back.
func (s *Source) lostAlone(err error, code, what string) error {
	if err == nil {
		return nil
	}
	if _, contract := errors.AsType[schema.ContractError](err); contract {
		return err
	}
	s.diagnostics.Add(code, what+" ("+err.Error()+")", nil)
	return nil
}

// titleBlocks are the blocks that print the title alone, the page's title heading (decision 213): none when TeX set the title
// among other text or in a table.
func (s *Source) titleBlocks(stream *StreamInspection, document *paperdoc.Document) []string {
	if !stream.Header.HasRoles {
		return nil
	}
	ids, order := map[string]string{}, []string{}
	for _, id := range document.MainBlockOrder {
		if key := nodeInspectionKey(document.Nodes[id]); key != "" {
			ids[key], order = id, append(order, key)
		}
	}
	blocks := reading.TitleBlocks(stream.RoleTitle, s.slotBlocks, order)
	for index, key := range blocks {
		blocks[index] = ids[key]
	}
	if len(blocks) == 0 || document.Nodes[blocks[0]].Type != "paragraph" {
		return nil
	}
	title := titleText(document.Nodes[blocks[0]])
	for index, id := range blocks {
		if slices.ContainsFunc(document.Nodes[id].Content, func(span *paperdoc.Span) bool { return span.Type == "table_grid" }) {
			return nil
		}
		if index > 0 && reading.RepeatsTitle(title, titleText(document.Nodes[id])) {
			return blocks[:index] // the title once more, as on a half title and a title page
		}
	}
	return blocks
}

func titleText(node *paperdoc.Node) string {
	var text strings.Builder
	for _, span := range node.Content {
		if span.Text != nil {
			text.WriteString(*span.Text)
		}
	}
	return text.String()
}

// titleFromBlocks is the text of the blocks TeX set in the title role, their formulas as text ("" when none).
func (s *Source) titleFromBlocks(stream *StreamInspection, document *paperdoc.Document) string {
	marked := reading.RoleBlocksTyped(stream.Header.HasRoles, stream.RoleTitle, s.slotBlocks)
	blocks := s.titleBlocks(stream, document)
	named := len(blocks) > 0
	for _, id := range document.BlockOrder {
		if !named && marked[nodeInspectionKey(document.Nodes[id])] {
			blocks = append(blocks, id)
		}
	}
	if len(blocks) == 0 {
		return ""
	}
	view := toFrontpageView(document)
	title, err := frontpage.BlocksTextTyped(view, blocks)
	if err != nil {
		title = ""
	}
	mark, err := titleNoteMark(stream.TitleNotes, document, blocks[len(blocks)-1])
	if err != nil {
		return title
	}
	if mark != "" {
		title = strings.TrimSpace(strings.TrimSuffix(title, "^"+mark))
	}
	return title
}

// titleOfLines is the text of the title's blocks where it is the lines TeX set in the title's role, one after the other, "" for another. The
// role reading takes a line whose words come again in another line ("Search" over "Beyond Search") for a second capture of the same words.
func titleOfLines(document *paperdoc.Document, blocks, lines []string) string {
	text, err := frontpage.BlocksTextTyped(toFrontpageView(document), blocks)
	if err != nil || len(lines) < 2 || strings.Join(strings.Fields(text), "") != strings.Join(lines, "") {
		return ""
	}
	return text
}

// titleNoteMark is the note mark a title's last block ends with, "" when none: a formula that raises a mark over nothing
// (elsarticle's \tnotemark prints $^{\star}$) whose text is the printed mark of a note TeX set as a title note. A
// formula with a base ($L^*$) is title text.
func titleNoteMark(noteMarks []string, document *paperdoc.Document, block string) (string, error) {
	node := document.Nodes[block]
	if node == nil || len(node.Content) == 0 {
		return "", nil
	}
	last := node.Content[len(node.Content)-1]
	if last == nil || last.Type != "math" || last.Node == nil {
		return "", nil
	}
	formula := document.Nodes[*last.Node]
	if formula == nil || formula.MathML == nil {
		return "", nil
	}
	plain, err := frontpage.MathPlainTyped(*formula.MathML)
	if err != nil {
		return "", err
	}
	mark, raised := strings.CutPrefix(plain, "^")
	if !raised || mark == "" {
		return "", nil
	}
	if slices.Contains(noteMarks, mark) {
		return mark, nil
	}
	return "", nil
}

// observedAbstract binds the abstract to the blocks its role marked (abstract_blocks; the abstract is their text and
// formulas), whether it bound one.
func (s *Source) observedAbstract(stream *StreamInspection, document *paperdoc.Document, roles frontmatter.StreamData) (string, []string, error) {
	view := toFrontpageView(document)
	marked := reading.RoleBlocksTyped(stream.Header.HasRoles, stream.RoleAbstract, s.slotBlocks)
	blocks, err := frontpage.ObservedAbstractTyped(view, marked)
	if err != nil {
		return "", nil, err
	}
	// A running header is no part of the abstract (emulateapj papers/0220).
	if headers := frontmatter.RoleTextsTyped(roles, "header"); len(headers) > 0 {
		blocks = slices.DeleteFunc(blocks, func(id string) bool {
			text, textErr := frontpage.BlocksTextTyped(view, []string{id})
			if textErr != nil {
				text = ""
			}
			return slices.Contains(headers, strings.Join(strings.Fields(text), ""))
		})
	}
	if len(blocks) == 0 {
		return "", nil, nil
	}
	summary, err := frontpage.AbstractSummaryTyped(view, blocks)
	if failure, ok := errors.AsType[stagefail.Failure](err); ok {
		// A malformed formula refuses the marked record, as it did at the XML boundary.
		return "", nil, failure
	}
	if err != nil || summary == "" {
		return "", nil, nil
	}
	return summary, blocks, nil
}

// linkEmails binds each typed e-mail to the text that prints it. Executed links belong to the document.
func (s *Source) linkEmails(front *frontRecord, document *paperdoc.Document) error {
	for i, author := range front.Authors {
		kept := []string{}
		for _, address := range author.Emails {
			decl := frontpage.LinkDeclaration{Href: "mailto:" + address, Text: address}
			_, err := document.ProjectFrontpageLinks(s.Root, []frontpage.LinkDeclaration{decl})
			if err == nil {
				kept = append(kept, address)
				continue
			}
			if _, contract := errors.AsType[schema.ContractError](err); contract {
				return err
			}
			s.diagnostics.Add("frontmatter.unsupported", "front matter from the role marks: e-mail "+address+
				" prints in no text of the page whole and is not typed", nil)
		}
		front.Authors[i].Emails = kept
	}
	return front.relink(s.Root, document)
}

// toFrontpageView builds the typed DocumentView expected by frontpage helpers.
// MainBlockOrder excludes note blocks (footnote-in-abstract), falling back to BlockOrder when absent.
func toFrontpageView(document *paperdoc.Document) frontpage.DocumentView {
	order := document.MainBlockOrder
	if len(order) == 0 && len(document.BlockOrder) > 0 {
		order = document.BlockOrder
	}
	return document.FrontpageView(order)
}

func without(values []string, drop string) []string {
	kept := []string{}
	for _, value := range values {
		if value != drop {
			kept = append(kept, value)
		}
	}
	return kept
}
