// Package frontmatter reads the front matter from the role marks TeX wrote while it set the title block (decision 196,
// docs/reviews/collector-2026-11.md "The record from the role marks alone"): the printed text of what the class's own
// typesetting code marked as the title, the authors, their addresses, the abstract (RoleShadow), and the record typed
// from it alone (RoleFront.Record). The frozen source reader that read the same values from the LaTeX source is gone.
// The record itself (its shape, the page decorations, links, language and validation) is package frontpage.
package frontmatter

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/frontpage"
	"golang.org/x/text/unicode/norm"
)

// FlowItem is one typed flow item inside a FlowCandidate.
type FlowItem struct {
	Type, Text, Space string
	Style             int64
	Formula           int64
	HasFormula        bool
	NoteMark          int64
	HasNoteMark       bool
	ExternalLink      int64
}

// FlowCandidate is one typed flow_candidate record from the collector stream.
type FlowCandidate struct {
	Owner, Entity int64
	Role, Group   string
	Items         []FlowItem
}

// RoleSpanRef is one typed span inside a RoleFact.
type RoleSpanRef struct {
	Owner, First, Last, Inst, Call int64
	Joins                          bool
}

// TypedProbe holds the typed-case observation attached to a RoleFact.
type TypedProbe struct {
	Text, Scripts string
}

// RoleFact is one typed role_fact diagnostic from the collector stream.
type RoleFact struct {
	Profile, Role, Tap, Case, Lines, Label, Unobserved string
	HasProfile, HasUnobserved                          bool
	Spans                                              []RoleSpanRef
	Beside                                             []int64 // the author groups whose addresses stand side by side
	Behind                                             []int64 // the author groups begun by what stands behind an e-mail
	Typed                                              TypedProbe
}

// FontRec is one typed declared font record.
type FontRec struct {
	Font, SizeSP int64
	Shape        string
}

// MathRec is one typed math record.
type MathRec struct {
	Formula int64
	MathML  string
}

// NoteBodyRec is one typed note_body diagnostic record.
type NoteBodyRec struct {
	Entity, Parent int64
	Marks          []int64
	Title          bool
	PrintedText    string
}

// StreamData holds all typed stream records consumed by frontmatter.
type StreamData struct {
	Flows        []FlowCandidate
	RoleFacts    []RoleFact
	Fonts        []FontRec
	Maths        []MathRec
	NoteBodies   []NoteBodyRec
	HasNoProfile bool
}

// FrontAuthor is one typed author entry of a frontmatter record.
type FrontAuthor = frontpage.Author

// FrontInput is the typed frontmatter view passed to NoteEmailsTyped and BlockLeftoversTyped.
type FrontInput struct {
	Title      string
	Authors    []FrontAuthor
	RoleFields []string
}

// RoleFront is the front matter read from the collector's role marks (collector step 5,
// docs/reviews/collector-2026-11.md "Step 5 as built"): the printed text of what the class's own typesetting code
// marked as the title, the authors, their addresses, the abstract and the keywords, split by the author numbers the
// marks carry. The export's front matter record is typed from it alone (Record). A class that prints in another case
// keeps the printed text and the style (Style), never a guessed original.
type RoleFront struct { //nolint:recvcheck // Mutating methods use *RoleFront; read-only methods use RoleFront.
	Profile  string
	Title    RoleText
	Abstract RoleText
	Keywords RoleText
	// PACS is the PACS codes a class prints in the title block (epl2), which the record has no field for.
	PACS RoleText
	// DateLines are the lines the date role printed (the kernel's \date): the record has no field for them.
	DateLines []string
	// WebLines are the lines a profile's urladdr role printed (amsart's "URL: http://…", its label with the address),
	// which the record has no field for.
	WebLines []string
	Authors  []RoleAuthor
	// NamesStyle is the case the author names are printed in ("uppercase"), "" as typed.
	NamesStyle string
	// TitleTyped and NamesTyped are the title and the names as the author typed them, where the class prints them in a
	// case of its own and the profile records them (the role fact's typed text, scripts as "^"/"_"); "" otherwise.
	TitleTyped, NamesTyped string
	// TitleMark: the title's typed text ends with raised note symbols (amsart's \thanks mark, a formula): no title text.
	TitleMark bool
	// TitleSign: the title ends with a note symbol printed at the size of its words ("Pathfinding with A*"): title text.
	TitleSign bool
	// AddressStyle is the case of the addresses ("smallcaps" prints every letter as a capital).
	AddressStyle string
	// NamesUnproven: the profile prints one name per author entry (lines "one": beamer steps the entry at each \and),
	// and an entry read as several names; the names are not typed (Authors is empty).
	NamesUnproven bool
	// NamesHandset: the author block is rows set by hand (lines "handset": a conference style prints \author in a table), where
	// neither the space between two names nor a row tells what is a name; the names are not typed (Authors is empty).
	NamesHandset bool
	// NamesRunIn is the printed names text when italic text is set among the names (an affiliation run in: papers6/1147); the
	// names are not typed (Authors is empty).
	NamesRunIn string
	// unnamed are the entries read where no name is typed (NamesUnproven, NamesHandset, NamesRunIn): their address lines and e-mails are
	// declared with the loss.
	unnamed []RoleAuthor
	// authorLines are the lines of the authors role as the reading has them, marks delimited (declareAuthorLines).
	authorLines []string
	// roles holds, by role, whether the profile taps it and what the tap observed.
	roles map[string]roleState
	// printed holds, by role, the text of each span TeX marked (raw items, folded as rolemerge.go compares): what a typed
	// value must be made of.
	printed map[string][]string
	// listed are the addresses the brace lists of the e-mail role mean.
	listed map[string]bool
	// upper holds the roles whose printed text is compared in capitals (the class prints them in capitals or small capitals).
	upper map[string]bool
}

// RoleText is one printed value; Style is the case the class printed it in ("uppercase"), "" for as typed.
type RoleText struct{ Text, Style string }

// RoleAuthor is one author with the addresses and e-mails the marks bound to them.
type RoleAuthor struct {
	Name string
	// Marks are the labels of the raised marks printed after the name ("1", "2"), which link it to affiliations.
	Marks        []string
	Affiliations []string
	Emails       []string
	// Unclaimed are the address lines of the author's entry that no name of it claims (llncs's \institute{A \and B} under
	// authors with no \inst): printed, bound to nobody. Set on the entry's first author.
	Unclaimed []string
	// Unowned are e-mails printed with the author's entry that are not the author's (disownMisplaced) or nobody's (deal).
	Unowned []string
}

// roleState is a role's tap: whether the profile has one, and whether it observed (an observed absence, a tap that
// never ran because the paper declares no such value, is as much a fact as a value).
type roleState struct {
	observed bool
	why      string // why the tap observed nothing ("untapped: …": the class prints the role where no mark reaches it)
}

// formulaMark stands for the items of a formula (or any non-text item) in role text; a comparison lets it match anything.
const formulaMark = "￼"

// roleSpan is the printed text of one span of marked flow items.
type roleSpan struct {
	owner, first, last int64
	inst               int64
	// call is the call of a between entry the span lies in (one acmart \affiliation), 0 for none: its lines are one value.
	call int64
	// size is the font size of the span's first glyph (sp), 0 when it has none; footnote: the span is a footnote's text.
	size     int64
	footnote bool
	text     string
	// joins: the span takes up the line of the author's previous span after another entry's glyphs.
	joins bool
}

func flowItemsTyped(flows []FlowCandidate) map[int64][]FlowItem {
	owners := map[int64][]FlowItem{}
	for _, flow := range flows {
		owners[flow.Owner] = flow.Items
	}
	return owners
}

func factSpans(fact RoleFact, owners map[int64][]FlowItem, sizes printing, marked bool) []roleSpan {
	var spans []roleSpan
	formulas := spanFormulas(fact, owners)
	drawn := drawnLinks(fact, owners)
	for _, span := range fact.Spans {
		if inDrawing(owners[span.Owner], span.First, span.Last, drawn) {
			continue
		}
		text := spanText(owners[span.Owner], span.First, span.Last, sizes, marked)
		if text != "" && !sizes.inFormula(span.Owner, text, formulas) {
			spans = append(spans, roleSpan{
				owner: span.Owner, first: span.First, last: span.Last,
				inst: max(span.Inst, 1), call: span.Call, text: text, joins: span.Joins,
				size:     sizes.firstSize(owners[span.Owner], span.First, span.Last),
				footnote: sizes.footnotes[span.Owner],
			})
		}
	}
	slices.SortStableFunc(spans, func(a, b roleSpan) int {
		return cmp.Or(cmp.Compare(a.owner, b.owner), cmp.Compare(a.first, b.first))
	})
	spans = slices.DeleteFunc(spans, func(span roleSpan) bool { return accentBase(span, spans, sizes) })
	return joinLines(sizes.withoutHoledCopies(spans))
}

func drawnLinks(fact RoleFact, owners map[int64][]FlowItem) map[int64]bool {
	links := map[int64]bool{}
	for _, span := range fact.Spans {
		items := owners[span.Owner]
		for slot := max(span.First, 1); slot <= span.Last && slot <= int64(len(items)); slot++ {
			if item := items[slot-1]; item.Type == "graphic" && item.ExternalLink > 0 {
				links[item.ExternalLink] = true
			}
		}
	}
	return links
}

func inDrawing(items []FlowItem, first, last int64, drawn map[int64]bool) bool {
	found := false
	for slot := max(first, 1); slot <= last && slot <= int64(len(items)); slot++ {
		item := items[slot-1]
		if item.Type != "text" || !drawn[item.ExternalLink] {
			return false
		}
		found = true
	}
	return found
}

// accentBase is whether a span is the box of one letter that another span of the role prints under an accent: TeX sets
// a two-glyph accent's base in a box of its own ("F\'{\i}sica" boxes the dotless ı of the í, papers/0139), which the
// collector captures as an owner of its own; it is no line of the role.
func accentBase(span roleSpan, spans []roleSpan, sizes printing) bool {
	letters := []rune(compact(span.text))
	if !sizes.boxes[span.owner] || len(letters) != 1 || !unicode.IsLetter(letters[0]) {
		return false
	}
	base := map[rune]rune{'ı': 'i', 'ȷ': 'j'}[letters[0]]
	if base == 0 {
		base = letters[0]
	}
	return slices.ContainsFunc(spans, func(other roleSpan) bool {
		return other.owner != span.owner && accented(other.text, base)
	})
}

// accented is whether a text prints the letter under an accent (its decomposition is the letter and a combining mark).
func accented(text string, letter rune) bool {
	runes := []rune(norm.NFD.String(text))
	for at := 0; at+1 < len(runes); at++ {
		if runes[at] == letter && unicode.Is(unicode.Mn, runes[at+1]) {
			return true
		}
	}
	return false
}

// joinLines puts a span that takes up its line again after another entry's glyphs (joins: IEEEtran's membership inside
// the names) at the end of the span it continues: one printed line is one text.
func joinLines(spans []roleSpan) []roleSpan {
	var kept []roleSpan
	last := map[[2]int64]int{} // the latest kept span of an owner and author
	for _, span := range spans {
		key := [2]int64{span.owner, span.inst}
		if at, ok := last[key]; ok && span.joins {
			// An e-mail inside an address (jmlr.cls's \Email) leaves the commas on both sides of it.
			if rest, found := strings.CutPrefix(span.text, ","); found && strings.HasSuffix(kept[at].text, ",") {
				span.text = strings.TrimSpace(rest)
			}
			kept[at].text += " " + span.text
			kept[at].last = max(kept[at].last, span.last)
			continue
		}
		last[key] = len(kept)
		kept = append(kept, span)
	}
	return kept
}

// compact is a text without its white space: the form two texts are compared in.
func compact(text string) string { return strings.Join(strings.Fields(text), "") }

// byInstance groups a role's spans by author number (after dedupe), the texts in document order; the lines of one call
// of a between entry (acmart prints an affiliation's institution and its place on two lines) are one text.
func byInstance(spans []roleSpan) map[int64][]string {
	groups := map[int64][]string{}
	for _, group := range instanceGroups(spans) {
		last := int64(0)
		for _, span := range outerCopy(group) {
			texts := groups[span.inst]
			// acmart measures a comma in a box of its own (\@ACM@commabox), which prints nothing.
			if span.call != 0 && isMarkLine(span.text) {
				continue
			}
			if span.call != 0 && span.call == last && len(texts) > 0 {
				texts[len(texts)-1] += " " + span.text
				continue
			}
			groups[span.inst], last = append(texts, span.text), span.call
		}
	}
	return groups
}

// allInstances merges every instance's texts in ascending instance order.
func allInstances(spans []roleSpan) []string {
	groups := byInstance(spans)
	keys := make([]int64, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var all []string
	for _, key := range keys {
		all = append(all, groups[key]...)
	}
	return all
}

func instanceGroups(spans []roleSpan) [][]roleSpan {
	index := map[int64]int{}
	var groups [][]roleSpan
	for _, span := range spans {
		at, ok := index[span.inst]
		if !ok {
			at = len(groups)
			index[span.inst], groups = at, append(groups, nil)
		}
		groups[at] = append(groups[at], span)
	}
	return groups
}

func roleFactsTyped(list []RoleFact) (profile string, facts map[string]RoleFact) {
	facts = map[string]RoleFact{}
	for _, fact := range list {
		if fact.HasProfile {
			profile, facts[fact.Role] = fact.Profile, fact
		}
	}
	return profile, facts
}

// RoleNoProfileTyped reports whether the stream says no profile matched the paper's class.
func RoleNoProfileTyped(data StreamData) bool { return data.HasNoProfile }

// emptyValue is what TeX records of a role whose value was empty when \maketitle ran (\author{}): it prints nothing.
const emptyValue = "empty value"

// RoleShadowTyped reads the role-marked front matter from typed StreamData.
func RoleShadowTyped(data StreamData) (RoleFront, bool) {
	profile, facts := roleFactsTyped(data.RoleFacts)
	if profile == "" {
		return RoleFront{}, false
	}
	owners, sizes := flowItemsTyped(data.Flows), printingOfTyped(data)
	shadow := RoleFront{Profile: profile, roles: map[string]roleState{}, printed: sizes.rolePrinted(facts, owners), upper: upperRoles(facts)}
	spans := map[string][]roleSpan{}
	for role, fact := range facts {
		shadow.roles[role] = roleState{observed: !fact.HasUnobserved || fact.Unobserved == "tap not executed" || fact.Unobserved == emptyValue, why: fact.Unobserved}
		spans[role] = labelled(factSpans(fact, owners, sizes, markedRoles[role]), fact)
	}
	ofNamedAuthors(spans, owners)
	for _, role := range []string{"title", "abstract", "keywords"} {
		if slices.ContainsFunc(spans[role], func(span roleSpan) bool { return !span.footnote }) {
			spans[role] = slices.DeleteFunc(spans[role], func(span roleSpan) bool { return span.footnote })
		}
	}
	spans["abstract"] = withoutHeader(spans["abstract"], spans["header"])
	if fact, ok := facts["thanks"]; ok {
		spans["thanks"] = factSpans(fact, owners, sizes, true)
		spans["thanks"] = append(spans["thanks"], authorFootnotes(spans)...)
		for at := range spans["thanks"] {
			spans["thanks"][at].text = markText(spans["thanks"][at].text)
		}
	}
	if facts["authors"].Lines == "sized" {
		spans["authors"] = sizeGroups(spans["authors"])
	}
	if facedAuthors[profile] {
		spans["authors"], spans["address"] = sizes.byFace(spans["authors"], spans["address"], owners)
	}
	shadow.Title = roleText(facts["title"], spans["title"])
	shadow.Abstract = roleText(facts["abstract"], spans["abstract"])
	shadow.Abstract.Text = trimAbstractLabel(shadow.Abstract.Text)
	shadow.Keywords = roleText(facts["keywords"], spans["keywords"])
	shadow.Keywords.Text = keywordsLabel.ReplaceAllString(shadow.Keywords.Text, "")
	shadow.PACS = roleText(facts["pacs"], spans["pacs"])
	for _, span := range dedupe(spans["date"]) {
		shadow.DateLines = append(shadow.DateLines, sizes.withEpsilon(span.text))
	}
	for _, span := range dedupe(spans["urladdr"]) {
		label := spanItemsText(owners[span.owner], 1, span.first-1)
		shadow.WebLines = append(shadow.WebLines, strings.TrimSpace(label+" "+span.text))
	}
	shadow.Authors, shadow.listed = roleAuthors(spans, facts["authors"].Lines == "names", facts["address"]), listedEmails(spans["email"])
	for _, span := range spans["authors"] {
		shadow.authorLines = append(shadow.authorLines, span.text)
	}
	if facts["authors"].Lines == "one" && len(shadow.Authors) > len(byInstance(spans["authors"])) {
		shadow.Authors, shadow.unnamed, shadow.NamesUnproven = nil, shadow.Authors, true
	}
	if facts["authors"].Lines == "handset" && len(shadow.Authors) > 0 {
		shadow.Authors, shadow.unnamed, shadow.NamesHandset = nil, shadow.Authors, true
	}
	if profile == "IEEEtran" && sizes.italicRunIn(facts["authors"], owners) && len(shadow.Authors) > 0 {
		shadow.NamesRunIn = roleText(facts["authors"], spans["authors"]).Text
		shadow.Authors, shadow.unnamed = nil, shadow.Authors
	}
	bindNoteEmails(shadow.Authors, allInstances(spans["thanks"]), noteAddresses[profile])
	shadow.dropStrayWebAddresses()
	shadow.disownMisplaced()
	shadow.NamesStyle = roleText(facts["authors"], spans["authors"]).Style
	shadow.TitleTyped, shadow.NamesTyped = typedText(facts["title"]), typedText(facts["authors"])
	shadow.TitleMark = raisedNoteMark(facts["title"])
	shadow.TitleSign = !shadow.TitleMark && endsInSign(factSpans(facts["title"], owners, sizes, true))
	shadow.AddressStyle = roleText(facts["address"], nil).Style
	shadow.bindContactEmails(roleText(facts["contact"], spans["contact"]).Text)
	return shadow, true
}

func labelled(spans []roleSpan, fact RoleFact) []roleSpan {
	if fact.Label == "" {
		return spans
	}
	for at := range spans {
		spans[at].text = markOpen + fact.Label + markClose + spans[at].text
	}
	return spans
}

func authorFootnotes(spans map[string][]roleSpan) []roleSpan {
	authors := spans["authors"]
	if !slices.ContainsFunc(authors, func(span roleSpan) bool { return !span.footnote }) {
		return nil
	}
	var notes []roleSpan
	for _, span := range authors {
		if span.footnote {
			notes = append(notes, span)
		}
	}
	spans["authors"] = slices.DeleteFunc(authors, func(span roleSpan) bool { return span.footnote })
	return notes
}

// RoleTextsTyped returns the compact texts of a role's spans from typed StreamData.
func RoleTextsTyped(data StreamData, role string) []string {
	_, facts := roleFactsTyped(data.RoleFacts)
	fact, ok := facts[role]
	if !ok {
		return nil
	}
	var texts []string
	for _, span := range factSpans(fact, flowItemsTyped(data.Flows), printingOfTyped(data), false) {
		if key := compact(span.text); key != "" {
			texts = append(texts, key)
		}
	}
	return texts
}

// withoutHeader drops the abstract's lines that are the page's running header: emulateapj sets the header ("Draft version
// November 21, 2026") while its abstract box is built (papers/0220), and the abstract role holds the line.
func withoutHeader(abstract, header []roleSpan) []roleSpan {
	if len(header) == 0 {
		return abstract
	}
	return slices.DeleteFunc(abstract, func(span roleSpan) bool {
		key := compact(span.text)
		return key != "" && slices.ContainsFunc(header, func(line roleSpan) bool { return compact(line.text) == key })
	})
}

// namesFirst puts an author entry's first line that opens with no mark before the lines that open with one: a line
// that opens with a label is an address (emulateapj sets its \altaffiltext notes, "¹ Key Laboratory ...; ² Yunnan
// Observatory ...", in the authors role before the names' line ends, papers/0220), never the names.
func namesFirst(lines []string) []string {
	opens := func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), markOpen) }
	first := slices.IndexFunc(lines, func(line string) bool { return !isMarkLine(line) }) // a box of marks alone is no line
	if first < 0 || !opens(lines[first]) {
		return lines
	}
	at := slices.IndexFunc(lines, func(line string) bool { return !isMarkLine(line) && !opens(line) })
	if at < 0 {
		return lines
	}
	return slices.Concat([]string{lines[at]}, lines[:at], lines[at+1:])
}

// roleText is a role's whole text: its spans without the copies the nested captures made, joined.
func roleText(fact RoleFact, spans []roleSpan) RoleText {
	var parts []string
	for _, span := range dedupe(spans) {
		parts = append(parts, span.text)
	}
	value := RoleText{Text: strings.Join(parts, " ")}
	switch fact.Case {
	case "upper":
		if !strings.ContainsFunc(value.Text, unicode.IsLower) {
			value.Style = "uppercase"
		}
	case "smallcaps":
		value.Style = "smallcaps"
	}
	return value
}

// keywordsLabel is the heading a keywords environment prints before them (IEEEtran's "Index Terms—").
var keywordsLabel = regexp.MustCompile(`\A(?i:index\s+terms|key\s*words(?:\s+and\s+phrases)?)\s*[—–:.]?\s*`)

// trimAbstractLabel drops the abstract's own heading ("Abstract", "Abstract.", IEEEtran's "Abstract—") the environment
// prints.
func trimAbstractLabel(text string) string {
	if len(text) >= len("abstract") && strings.EqualFold(text[:len("abstract")], "abstract") {
		return strings.TrimSpace(strings.TrimLeft(text[len("abstract"):], ".:— "))
	}
	return text
}

// AbstractHeading reports whether a paragraph is the abstract's own heading alone, which the typed abstract leaves out.
func AbstractHeading(text string) bool {
	text = strings.TrimSpace(text)
	return text != "" && trimAbstractLabel(text) == ""
}

// roleAuthors binds, per author number, the names (the first line of the authors role, split where the page prints a
// separator), the further lines of it (an e-mail or an address, as the class's block set them) and the lines of the
// list roles (roleauthors.go). With namesLines (acmart: the addresses are a role of their own) every line of the authors
// role that is not an e-mail prints names.
func roleAuthors(spans map[string][]roleSpan, namesLines bool, address RoleFact) []RoleAuthor {
	switched := address.Tap == switchedTap
	nobodys := joinBehind(spans, &address)
	names := byInstance(spans["authors"])
	count := int64(0)
	for inst := range nobodys {
		count = max(count, inst)
	}
	for inst := range names {
		count = max(count, inst)
	}
	lists := map[string]map[int64][]string{}
	for _, role := range []string{"address", "curraddr", "email"} {
		lists[role] = byInstance(spans[role])
		for inst := range lists[role] {
			count = max(count, inst)
		}
	}
	var authors []RoleAuthor
	var notes []foreignNotes
	for inst := int64(1); inst <= count; inst++ {
		extra := slices.Concat(lists["address"][inst], lists["curraddr"][inst], lists["email"][inst])
		if switched && len(names[inst]) == 0 && len(lists["email"][inst]) == 0 && (len(authors) > 0 || len(extra) == 0) {
			notes = append(notes, foreignNotes{from: len(authors), to: len(authors)}) // bindMarksAcross counts the groups
			authors = leaveUnclaimed(authors, slices.Concat(nobodys[inst], extra))
			continue
		}
		lines := namesFirst(names[inst])
		if namesLines {
			lines = joinNameLines(lines)
		}
		bound, apart := bindAuthors(lines, extra)
		if namesLines {
			emailsInOrder(bound)
		}
		emails := ofInstance(spans["email"], inst)
		dealListed(bound, emails)
		dealAddresses(bound, ofInstance(spans["address"], inst), emails)
		if slices.Contains(address.Beside, inst) {
			disownBeside(bound)
		}
		notes = append(notes, foreignNotes{notes: apart, from: len(authors), to: len(authors) + len(bound)})
		authors = append(authors, bound...)
	}
	if switched {
		bindMarksAcross(authors, notes, lists["address"])
	}
	bindForeignNotes(authors, notes)
	return authors
}

// sizeGroups splits a block of one author entry where the class prints names and addresses in one value at two sizes
// (elsarticle's unlabelled \address, \footnotesize after the names): a line at the names' size after a line of another
// size opens the next author entry. A block of several entries, or of one size, is left as it is.
func sizeGroups(spans []roleSpan) []roleSpan {
	if len(spans) == 0 || slices.ContainsFunc(spans, func(span roleSpan) bool { return span.inst != 1 }) {
		return spans
	}
	grouped := slices.Clone(spans)
	names, inst, after := grouped[0].size, int64(1), false
	for at := range grouped {
		switch size := grouped[at].size; {
		case size == names && after:
			inst, after = inst+1, false
		case size != 0 && size != names:
			after = true
		}
		grouped[at].inst = inst
	}
	return grouped
}

// dropStrayWebAddresses drops the web addresses read among an author's addresses that are no text of a role that holds
// addresses: amsart's \urladdr on the e-mail's line (papers4/1054) would leave every address of the paper untyped. One
// TeX set in such a role stays (revtex's \homepage note, papers4/0877).
func (s *RoleFront) dropStrayWebAddresses() { //nolint:recvcheck // Mutates s.Authors affiliations.
	for at := range s.Authors {
		s.Authors[at].Affiliations = slices.DeleteFunc(s.Authors[at].Affiliations, func(value string) bool {
			return printedWebAddress.MatchString(value) && !s.composed(value, "authors", "address", "curraddr")
		})
	}
}
