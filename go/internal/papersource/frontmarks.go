package papersource

import (
	"errors"
	"fmt"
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
	if err := s.declareUntypedEmails(roles, document, front.summary(), typed.UnboundEmails); err != nil {
		return err
	}
	s.declareAddressBlocks(document, front.summary())
	s.declareFrontBlocks(document, front)
	return nil
}

// untypedFrontmatter: no front matter is typed, so the title, authors and abstract stay body text; the export says
// why, and the page decorations are kept on their own. An empty reason (role marks that typed no title or no author
// and named nothing unobserved, or a failure without a message) still declares the loss, with a reason of its own.
func (s *Source) untypedFrontmatter(stream *StreamInspection, document *paperdoc.Document, reason string) {
	// Standalone decorations are optional when their binding fails.
	_ = keepPageDecorations(stream.records, document)
	if s.diagnostics == nil {
		return
	}
	if reason == "" {
		reason = "the role marks typed no title or no author"
	}
	s.diagnostics.Add("frontmatter.unsupported", "title, authors and abstract stay untyped body text ("+reason+")", nil)
	s.declareEmailParagraphs(document)
}

// declareUnobserved declares each field the role marks left untyped or typed in part.
func (s *Source) declareUnobserved(reasons []string) {
	for _, reason := range reasons {
		s.diagnostics.Add("frontmatter.unsupported", "front matter from the role marks: "+reason, nil)
	}
}

// markedRecord is the record of the role reading: nil when it has no title or no author (the record needs both).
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
	if title == "" || len(typed.Authors) == 0 {
		return nil, nil
	}
	front, unowned, err := buildMarkedFrontRecord(stream.records, document.Identity.InputSHA256, title, s.main, typed.Authors)
	if err != nil {
		return nil, err
	}
	if unowned > 0 {
		s.diagnostics.Add("frontmatter.decoration_unowned",
			fmt.Sprintf("%d header or footer glyphs have no reading owner and are not kept", unowned), nil)
	}
	fields := typed.Fields
	summary, blocks, err := s.observedAbstract(stream, document, roles)
	if err != nil {
		return nil, err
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

// titleFromBlocks is the text of the blocks TeX set in the title role, their formulas as text ("" when none).
func (s *Source) titleFromBlocks(stream *StreamInspection, document *paperdoc.Document) string {
	marked := reading.RoleBlocksTyped(stream.Header.HasRoles, stream.RoleTitle, s.slotBlocks)
	var blocks []string
	for _, id := range document.BlockOrder {
		if marked[nodeInspectionKey(document.Nodes[id])] {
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
