package frontmatter

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

type titleNote struct {
	label, text string
	linked      bool
	markless    bool
	line        bool
	alone       bool
	declare     bool
	prose       bool
	others      []string
	recorded    bool
}

var printedNamedEmail = regexp.MustCompile(`([\pL\pN._+-]+@[\pL\pN-]+(?:\.[\pL\pN-]+)+)\s*\(([^()@]{2,80})\)`)

// printedNameFirst is a name before the e-mails in parentheses it owns.
var printedNameFirst = regexp.MustCompile(`([^()@,;:]{2,80}?)\s*\(([^()]*@[^()]*)\)`)

var printedNamedGroup = regexp.MustCompile(`((?:[\pL\pN._+-]+@[\pL\pN-]+(?:\.[\pL\pN-]+)+\s*,\s*)*` +
	`[\pL\pN._+-]+@[\pL\pN-]+(?:\.[\pL\pN-]+)+)\s*\(([^()@]{2,80})\)`)

var noteSymbolLabel = regexp.MustCompile(`\A[∗*⋆★✉†‡§¶‖•+]+\z`)

var noteNumberLabel = regexp.MustCompile(`\A\d{1,2}\z`)

func authorNoteMarks(fact RoleFact, owners map[int64][]FlowItem) map[int64]bool {
	marks := map[int64]bool{}
	for _, span := range fact.Spans {
		items := owners[span.Owner]
		for slot := max(span.First, 1); slot <= span.Last && slot <= int64(len(items)); slot++ {
			item := items[slot-1]
			if item.NoteMark > 0 {
				marks[item.NoteMark] = true
			}
		}
	}
	return marks
}

func footnoteTexts(flows []FlowCandidate) map[int64]string {
	texts := map[int64]string{}
	for _, flow := range flows {
		if flow.Role != "footnote" {
			continue
		}
		var text strings.Builder
		for _, item := range flow.Items {
			if item.Type == "text" {
				text.WriteString(item.Space + item.Text)
			}
		}
		if len(text.String()) > len(texts[flow.Entity]) {
			texts[flow.Entity] = text.String()
		}
	}
	return texts
}

func titleNotes(data StreamData, facts map[string]RoleFact, owners map[int64][]FlowItem, thanks []string) []titleNote {
	marks := authorNoteMarks(facts["authors"], owners)
	bodies := footnoteTexts(data.Flows)
	var notes []titleNote
	for _, body := range data.NoteBodies {
		label := strings.TrimSpace(body.PrintedText)
		markless := label == "" && body.Parent == 0
		authorMark := slices.ContainsFunc(body.Marks, func(id int64) bool { return marks[id] })
		if !body.Title && !markless && !authorMark {
			continue
		}
		text := strings.TrimSpace(bodies[body.Entity])
		text = strings.TrimSpace(strings.TrimPrefix(text, label))
		notes = append(notes, titleNote{label: label, text: text, linked: !markless, markless: markless, recorded: authorMark})
	}
	for _, line := range thanks {
		if match := printedNoteLabel.FindStringSubmatch(line); match != nil && noteSymbolLabel.MatchString(match[1]) {
			notes = append(notes, titleNote{label: match[1], text: match[2], linked: true})
			continue
		}
		notes = append(notes, titleNote{text: line})
	}
	return append(notes, emailLines(data, owners)...)
}

func emailLines(data StreamData, owners map[int64][]FlowItem) []titleNote {
	var lines []titleNote
	seen := map[string]bool{}
	for _, fact := range data.RoleFacts {
		if fact.Tap != "maketitle" {
			continue
		}
		for _, span := range fact.Spans {
			text := squeeze(spacedText(owners[span.Owner], span.First, span.Last))
			rest, emails := extractEmails(text)
			if len(emails) == 0 || strings.Trim(rest, " ,;.:") != "" || seen[compact(text)] {
				continue
			}
			seen[compact(text)] = true
			lines = append(lines, titleNote{text: text, line: true})
		}
	}
	return lines
}

func spacedText(items []FlowItem, first, last int64) string {
	var text strings.Builder
	for at := max(first, 1); at <= last && int(at) <= len(items); at++ {
		if item := items[at-1]; item.Type == "text" {
			text.WriteString(item.Space + item.Text)
		}
	}
	return text.String()
}

func nameKey(name string) string { return compact(fold.PrintedText(name)) }

// NoteEmailsTyped types title-note emails onto front.Authors.
func NoteEmailsTyped(data StreamData, front *FrontInput) (bool, []string) {
	added, unbound, _ := NoteEmailsDeclaringTyped(data, front)
	return added, unbound
}

// NoteEmailsDeclaringTyped types title-note emails and addresses onto front.Authors and returns unbound emails and leftover texts.
func NoteEmailsDeclaringTyped(data StreamData, front *FrontInput) (bool, []string, []string) {
	shadow, ok := RoleShadowTyped(data)
	if !ok || front == nil || len(front.Authors) == 0 {
		return false, nil, nil
	}
	_, facts := roleFactsTyped(data.RoleFacts)
	owners, sizes := flowItemsTyped(data.Flows), printingOfTyped(data)
	spans := map[string][]roleSpan{}
	for role, fact := range facts {
		spans[role] = factSpans(fact, owners, sizes, markedRoles[role] || role == "thanks")
	}
	toAuthor := authorNoteTexts(spans["author_note"])
	var thanks []string
	for _, span := range dedupe(spans["thanks"]) {
		thanks = append(thanks, markText(span.text))
	}
	typing := emailTyping{
		authors:          front.Authors,
		shadow:           shadow,
		roleTyped:        roleTypesField(front.RoleFields, "emails"),
		roleAffiliations: roleTypesField(front.RoleFields, "affiliations"),
		binder:           noteBinder{authors: front.Authors, shadow: shadow, typed: typedEmails(front.Authors)},
	}
	var corresponding []int
	var declared []string
	var typedNotes []titleNote
	notes := append(titleNotes(data, facts, owners, thanks), symbolNotes(data.Flows, owners, sizes, shadow)...)
	for _, note := range notes {
		if who := typing.binder.correspondents(note); who != nil {
			corresponding = who
		}
		bound := typing.binder.bind(note, corresponding)
		typing.add(bound, note.linked || note.line || note.declare)
		note.text = withoutAuthorNotes(note.text, toAuthor)
		if note.linked && !note.prose {
			typing.noteAddress(note, bound)
		}
		switch {
		case note.prose && slices.ContainsFunc(bound, func(email boundEmail) bool {
			return email.author >= 0 && slices.Contains(front.Authors[email.author].Emails, email.email)
		}):
			declared = addNew(declared, proseTexts(note))
		case !note.prose && !note.line && typing.binder.printsTyped(note.text):
			typedNotes = append(typedNotes, note)
		}
	}
	for _, list := range braceLists(shadow, spans) {
		typing.add(typing.binder.bindBraces(list), true)
	}
	for _, note := range typedNotes {
		declared = addNew(declared, noteLeftovers(note.text, *front))
	}
	if contact := roleText(facts["contact"], dedupe(spans["contact"])).Text; contact != "" {
		declared = addNew(declared, contactLeftovers(contact, *front))
	}
	return typing.added, typing.unbound, declared
}

type emailTyping struct {
	authors          []FrontAuthor
	shadow           RoleFront
	roleTyped        bool
	roleAffiliations bool
	binder           noteBinder
	added            bool
	unbound          []string
}

func (t *emailTyping) add(bound []boundEmail, declared bool) {
	for _, email := range bound {
		switch {
		case t.binder.typed[strings.ToLower(email.email)]:
		case email.author < 0 || t.roleTyped && !t.shadow.emailValue(email.email):
			if declared || email.author >= 0 {
				t.unbound = addNew(t.unbound, []string{email.email})
			}
		default:
			t.authors[email.author].Emails = append(t.authors[email.author].Emails, email.email)
			t.binder.typed[strings.ToLower(email.email)] = true
			t.added = true
		}
	}
}

func roleTypesField(fields []string, field string) bool {
	return slices.Contains(fields, field) || slices.Contains(fields, "authors")
}

func typedEmails(authors []FrontAuthor) map[string]bool {
	typed := map[string]bool{}
	for _, author := range authors {
		for _, email := range author.Emails {
			typed[strings.ToLower(email)] = true
		}
	}
	return typed
}

type noteBinder struct {
	authors []FrontAuthor
	shadow  RoleFront
	typed   map[string]bool
}

type boundEmail struct {
	email  string
	author int
}

func (b noteBinder) authorNamed(name string) int {
	key, found := nameKey(name), -1
	for index, author := range b.authors {
		if key != "" && nameKey(author.Name) == key {
			if found >= 0 {
				return -1
			}
			found = index
		}
	}
	return found
}

func (b noteBinder) authorEnds(name string) int {
	ends := func(text string) [2]string {
		words := strings.Fields(fold.PrintedText(text))
		if len(words) < 2 {
			return [2]string{}
		}
		return [2]string{words[0], words[len(words)-1]}
	}
	key, found := ends(name), -1
	for index, author := range b.authors {
		if key != ([2]string{}) && ends(author.Name) == key {
			if found >= 0 {
				return -1
			}
			found = index
		}
	}
	return found
}

func (b noteBinder) carriers(label string) ([]int, bool) {
	var found []int
	for _, author := range b.shadow.Authors {
		if !hasMark(author.Marks, label) {
			continue
		}
		index := b.authorNamed(author.Name)
		if index < 0 {
			return nil, false
		}
		found = append(found, index)
	}
	return found, len(found) > 0
}

var printedCorresponding = regexp.MustCompile(`(?i)\A(?:corresponding\s+authors?|contact\s+authors?)\s*[:.]?\s*(.+)\z`)

func (b noteBinder) correspondents(note titleNote) []int {
	match := printedCorresponding.FindStringSubmatch(note.text)
	if !note.markless || match == nil {
		return nil
	}
	names, _ := extractEmails(match[1])
	var found []int
	for _, name := range printedSeparator.Split(strings.TrimRight(names, " ."), -1) {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		index := b.authorNamed(name)
		if index < 0 {
			index = b.authorEnds(name)
		}
		if index < 0 {
			return nil
		}
		found = append(found, index)
	}
	return found
}

// nameFirst binds the e-mails of each "Name (e-mail)" group whose name is an author's: a note that names every
// address's owner ("Corresponding authors: Ada Lee (ada@x.org), Bo Kim (bo@y.org)") is not read by author order.
func (b noteBinder) nameFirst(text string) map[string]int {
	named := map[string]int{}
	for _, match := range printedNameFirst.FindAllStringSubmatch(text, -1) {
		if author := b.authorNamed(strings.TrimSpace(match[1])); author >= 0 {
			_, group := extractEmails(match[2])
			for _, email := range group {
				named[email] = author
			}
		}
	}
	return named
}

func (b noteBinder) bind(note titleNote, corresponding []int) []boundEmail {
	named := b.nameFirst(note.text)
	for _, match := range printedNamedGroup.FindAllStringSubmatch(note.text, -1) {
		if author := b.authorNamed(strings.TrimSpace(match[2])); author >= 0 {
			_, group := extractEmails(match[1])
			for _, email := range group {
				named[email] = author
			}
		}
	}
	_, emails := extractEmails(note.text)
	emails = slices.DeleteFunc(emails, func(email string) bool { return strings.HasPrefix(email, "{") })
	carriers := b.noteCarriers(note, corresponding, len(emails)-len(named))
	var unnamed []string
	for _, email := range emails {
		if _, ok := named[email]; !ok {
			unnamed = append(unnamed, email)
		}
	}
	if len(carriers) > 1 && len(carriers) != len(unnamed) {
		carriers = nil
	}
	owners := b.ownersAmong(unnamed, carriers)
	bound := make([]boundEmail, 0, len(emails))
	for _, email := range emails {
		author, ok := named[email]
		if !ok {
			author, owners = owners[0], owners[1:]
		}
		bound = append(bound, boundEmail{email: email, author: author})
	}
	return bound
}

// ownersAmong are the authors, of those a note or a list belongs to, that each of its addresses belongs to: the only one
// where the address spells no other author's name, one of several by the list (listOwners), -1 for none.
func (b noteBinder) ownersAmong(emails []string, authors []int) []int {
	names := make([]string, len(b.authors))
	for at, author := range b.authors {
		names[at] = author.Name
	}
	owners := slices.Repeat([]int{-1}, len(emails))
	switch len(authors) {
	case 0:
	case 1:
		for at, email := range emails {
			if !spellsAnother(email, names, authors[0]) {
				owners[at] = authors[0]
			}
		}
	default:
		among := make([]string, len(authors))
		for at, author := range authors {
			among[at] = names[author]
		}
		for at, place := range listOwners(emails, among) {
			if place >= 0 {
				owners[at] = authors[place]
			}
		}
	}
	return owners
}

func (b noteBinder) noteCarriers(note titleNote, corresponding []int, unnamedCount int) []int {
	var carriers []int
	if note.linked && (noteSymbolLabel.MatchString(note.label) || note.recorded && noteNumberLabel.MatchString(note.label)) {
		carriers, _ = b.carriers(note.label)
	}
	if note.markless {
		carriers = corresponding
	}
	if note.alone {
		carriers = nil
		if len(b.authors) == 1 {
			carriers = []int{0}
		}
	}
	if note.line {
		carriers = nil
		if count := len(b.authors); count == 1 || count == unnamedCount {
			for index := range count {
				carriers = append(carriers, index)
			}
		}
	}
	return carriers
}

func (b noteBinder) printsTyped(text string) bool {
	_, emails := extractEmails(text)
	return slices.ContainsFunc(emails, func(email string) bool { return b.typed[strings.ToLower(email)] })
}
