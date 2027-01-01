package html

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Landmarks and named groups (plan accessibility §7.2.3, decision 095): the page's banner holds
// the status notice and the contents link, the bibliography's section is a doc-bibliography
// landmark named by its heading, and each theorem-like structure or proof is a group named by
// its title and number.

// pageHeader is the page's banner: the status notice and the link to the contents. Only an accessibility
// conversion's page carries the notice (decision 196, item 12, amendment of 2026-12-12); a standard page's
// banner is the contents link and the notices of the first printed page, and a page with none of them has no banner.
func (p *Paper) pageHeader() string {
	inner := p.contentsLink() + p.firstPageNotices()
	if p.accessible {
		inner = statusNotice + inner
	}
	if inner == "" {
		return ""
	}
	if p.english() {
		return "<header>" + inner + "</header>"
	}
	return `<header lang="en">` + inner + "</header>"
}

// skipLink returns the skip link, marked as English in non-English documents.
func (p *Paper) skipLink() string {
	if p.english() {
		return SkipLink
	}
	return strings.Replace(SkipLink, ">", ` lang="en">`, 1)
}

// noteNumber is a note number a name can show: a few letters, digits or note marks (a number
// recorded as TeX source, such as \TextOrMath{…}, is not).
var noteNumber = regexp.MustCompile(`^[0-9A-Za-z∗*⋆†‡§¶]{1,4}$`)

// captionLabel returns a float caption's label, preferring typed Semantics.CaptionParts.Head and
// falling back to htmlkit.CaptionLabelNode for legacy document.json files.
func captionLabel(caption *paperdoc.Node, nodes map[string]*paperdoc.Node) string {
	if caption != nil && caption.Semantics != nil && caption.Semantics.CaptionParts != nil {
		label := strings.TrimRight(strings.Join(strings.Fields(caption.Semantics.CaptionParts.Head), " "), ".:")
		if label == "" {
			return ""
		}
		if first, _ := utf8.DecodeRuneInString(label); !unicode.IsLetter(first) {
			return ""
		}
		return label
	}
	return htmlkit.CaptionLabelNode(caption, nodes)
}

// noteRoleFor makes a note's aside a DPUB-ARIA footnote, not a complementary landmark: a page of
// notes would otherwise hold many landmarks of one name (Ace's landmark-unique). Its name is
// "Footnote N" when the number is plain, else "Footnote". A margin note (\marginpar, typed
// NoteKindMarginpar or legacy number "marginpar", decision 195) is a plain note named "Margin note".
func noteRoleFor(note *paperdoc.Node) string {
	if note.IsMarginpar() {
		return " role=\"note\" aria-label=\"Margin note\""
	}
	number := ""
	if note != nil && note.Number != nil {
		number = *note.Number
	}
	name := htmlkit.NoteName(note)
	if noteNumber.MatchString(number) {
		name += " " + number
	}
	if note.ResolvedNoteKind() == paperdoc.NoteKindEndnote {
		return ` data-note-kind="endnote" role="note" aria-label="` + htmlkit.Escape(name) + `"`
	}
	return " role=\"doc-footnote\" aria-label=\"" + htmlkit.Escape(name) + "\""
}

// noteReturnName distinguishes return destinations when several references
// share a note. As for the note itself, never read a raw TeX macro as a number.
func noteReturnName(note *paperdoc.Node, index int) string {
	name := strings.ToLower(htmlkit.NoteName(note))
	if !note.IsMarginpar() && note.Number != nil && noteNumber.MatchString(*note.Number) {
		name += " " + *note.Number
	}
	if count := len(note.Callsites); count > 1 {
		return "Back to reference " + itoa(index+1) + " of " + itoa(count) + " for " + name
	}
	return "Back to the reference for " + name
}

// groupNumber is a structure's printed number as its first paragraph shows it after the title:
// digits or one capital letter, then dotted or dashed parts ("3", "2.4", "A.1").
var groupNumber = regexp.MustCompile(`^(?:[0-9]+|[A-Z])(?:[.\-][0-9A-Za-z]+)*$`)

// groupAttributes are a theorem-like structure's or a proof's role and name: role="group" and
// aria-label "<title> <number>" ("Theorem 3.2", "Proof"). A theorem without a title is named by
// its first paragraph when that opens with a word and a number ("Theorem 3.1 (…)", set by hand in
// bold, decision 167 amendment 4); with neither it has no name to give and stays a plain container. A theorem whose
// head the collector saw print (its semantics' printed_head, the head switch of collector step 7) is named from that
// head, past its ornament ("▶ Lemma 2.1." names "Lemma 2.1"), not from the paragraph.
//
// A later part of a proof or theorem a heading interrupted (its continues, the first part's node) has no head of its
// own: it is named after the first part, "<name>, continued", and data-continues names the first part's id.
func (p *Paper) groupAttributes(node *paperdoc.Node, kind string) string {
	attrs := ""
	if node.Continues != nil {
		attrs = " data-continues=\"" + htmlkit.Escape(*node.Continues) + "\""
	}
	name := p.renderedGroupName(node, kind)
	if name == "" {
		return attrs
	}
	if kind == "proof" && p.enclosingGroupNamed(node.ID, name) {
		attrs += ` data-relatex-repeat="nested-proof"`
	}
	return attrs + ` role="group" aria-label="` + htmlkit.Escape(name) + `"`
}

func (p *Paper) renderedGroupName(node *paperdoc.Node, kind string) string {
	if node.Continues == nil {
		return p.groupName(node, kind)
	}
	name := p.groupName(p.node(*node.Continues), kind)
	if name == "" {
		return ""
	}
	return name + ", continued"
}

func (p *Paper) enclosingGroupNamed(id, name string) bool {
	parents := p.parentMap()
	for range len(parents) {
		id = parents[id]
		if id == "" {
			break
		}
		group := p.node(id)
		if group.Type != "proof" && group.Type != "theorem" || BlockFamilyNode(group) != "" {
			continue
		}
		if p.renderedGroupName(group, group.Type) == name {
			return true
		}
	}
	return false
}

// groupName is the name groupAttributes gives a structure, "" for none.
func (p *Paper) groupName(node *paperdoc.Node, kind string) string {
	title, text, printed := "Proof", p.firstParagraphText(node), false
	if kind == "theorem" {
		title = ""
		if node.Semantics != nil && node.Semantics.Title != nil {
			title = strings.TrimSpace(*node.Semantics.Title)
		}
		if node.Semantics != nil && node.Semantics.PrintedHead != nil {
			head := *node.Semantics.PrintedHead
			text, printed = head[paperdoc.HeadOrnamentEnd(head):], true
		}
	}
	if title == "" {
		title = typedTitle(text)
	}
	if title == "" && printed {
		return headName(text)
	}
	if title == "" {
		return ""
	}
	if printed {
		return printedName(title, text)
	}
	return GroupName(title, text)
}

// headName is the name of an untitled theorem whose head the collector saw print, when no kind word and number
// name it: the printed head itself, its space collapsed and its closing punctuation off ("2.1." names "2.1", a
// note-only head "Lemma." names "Lemma"; \newtheorem{point}{} with an empty name), "" when it holds no letter
// or digit.
func headName(head string) string {
	name := strings.TrimRight(strings.Join(strings.Fields(head), " "), ".:,; ")
	if !strings.ContainsFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return ""
	}
	return name
}

// typedTitle is the name a hand-typed theorem opens with: a theorem-like kind word (typedKind)
// and a number with a digit ("Theorem 1.", "Lemma 3.2 (Zorn)"), else "".
func typedTitle(text string) string {
	words := strings.FieldsFunc(text, unicode.IsSpace)
	if len(words) < 2 || !typedKind.MatchString(words[0]) {
		return ""
	}
	number := strings.TrimRight(words[1], ".:,")
	if !groupNumber.MatchString(number) || !strings.ContainsAny(number, "0123456789") {
		return ""
	}
	return words[0] + " " + number
}

var typedKind = regexp.MustCompile(`^(?:Theorem|Lemma|Proposition|Corollary|Claim|Conjecture|Definition|Remark|Example|Fact|` +
	`Observation|Assumption|Property|Axiom|Notation|Problem|Question|Hypothesis|Exercise|Principle|Satz|Lemme)$`)

// GroupName is the name of a structure titled title whose first paragraph reads text: the title,
// and the number when the paragraph starts with the title and a number.
func GroupName(title, text string) string {
	words := strings.FieldsFunc(text, unicode.IsSpace)
	titleWords := strings.FieldsFunc(title, unicode.IsSpace)
	if len(words) <= len(titleWords) || strings.Join(words[:len(titleWords)], " ") != strings.Join(titleWords, " ") {
		return title
	}
	number := strings.TrimRight(words[len(titleWords)], ".:,")
	if !groupNumber.MatchString(number) {
		return title
	}
	return title + " " + number
}

// firstParagraphText is the text of a structure's first child when it is a paragraph, else "".
func (p *Paper) firstParagraphText(node *paperdoc.Node) string {
	if len(node.Children) == 0 {
		return ""
	}
	first := p.node(node.Children[0])
	if first.Type != "paragraph" {
		return ""
	}
	return paragraphText(first)
}

// sectionAttributes are a section's landmark attributes: the bibliography's section is
// role="doc-bibliography", labelled by its heading.
func (p *Paper) sectionAttributes(identifier string, node *paperdoc.Node) string {
	if identifier != p.bibliographySection() {
		return ""
	}
	heading := ""
	if len(node.Children) > 0 {
		heading = node.Children[0]
	}
	return " role=\"doc-bibliography\" aria-labelledby=\"" + htmlkit.Escape(heading) + "\""
}

// bibliographySection is the id of the section that holds the bibliography, or "": the nearest
// section around every entry block of the citations graph, the same for all, opening with a
// heading followed by the entry blocks (in lists or not) and then only end matter (entriesLead).
func (p *Paper) bibliographySection() string {
	if p.bibliography != nil {
		return *p.bibliography
	}
	found := htmlkit.BibliographySectionOf(p.doc)
	p.bibliography = &found
	return found
}

// bibliographyRun is the bibliography's run of entries when no section holds it alone (decision
// 111), found once: the wrapper spans the run's children in their parent. The page is English,
// or says no language, because the wrapper's name is the English word (the long descriptions'
// rule).
type bibliographyRun struct {
	parent string
	first  int
	last   int
	ok     bool
}

func (p *Paper) bibliographyRun() (string, int, int, bool) {
	if p.bibRun == nil {
		run := bibliographyRun{}
		if p.english() {
			run.parent, run.first, run.last, run.ok = htmlkit.BibliographyRunOf(p.doc)
		}
		p.bibRun = &run
	}
	return p.bibRun.parent, p.bibRun.first, p.bibRun.last, p.bibRun.ok
}

// bibliographyWithin are the places of the first and the last entry of the references among a node's children, -1 when they are not there.
func (p *Paper) bibliographyWithin(node *paperdoc.Node) (first, last int) {
	parent, first, last, run := p.bibliographyRun()
	if !run || parent != node.ID {
		return -1, -1
	}
	return first, last
}

// bibliographyOpen is the wrapper around a bibliography run: a doc-bibliography landmark named
// References, its id the page's own (BibliographyIDOf).
func (p *Paper) bibliographyOpen() string {
	if p.bibID == "" {
		p.bibID = htmlkit.BibliographyIDOf(p.doc)
	}
	return "<div id=\"" + htmlkit.Escape(p.bibID) + "\" role=\"doc-bibliography\" aria-label=\"References\">"
}
