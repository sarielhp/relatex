package frontmatter

import (
	"slices"
	"testing"
)

// papers2/0481 (revtex4-2): the \email notes print as bibliography entries "∗ carol82xxxxx@example.org" and
// "† dave83xx@example.org", which no note record links: each symbol is one name's.
func TestBibliographyNotesGoToTheNamesCarryingTheirSymbols(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers2-0481")
	got := emailsOf(front)
	if !added || len(unbound) > 0 || !slices.Equal(got["Maurizio Firrotta"], []string{"carol82xxxxx@example.org"}) ||
		!slices.Equal(got["Giancarlo Rossi"], []string{"dave83xx@example.org"}) {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
}

// papers/0207 (article): "Eilon Poem∗, Artem Golenchenko, …" and, after the acknowledgements, the hand-set paragraph
// "∗Corresponding author. For questions and comments please send an e-mail to erin84xxxxxxx@example.org": the star
// opens that paragraph, so its e-mail is the one name's that carries the star, and nobody else's.
func TestASymbolParagraphGivesItsEmailToTheCarrier(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers-0207")
	got := emailsOf(front)
	if !added || len(unbound) > 0 || !slices.Equal(got["Eilon Poem"], []string{"erin84xxxxxxx@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
	// Its prose is no address: it is declared by its printed text.
	if affiliations := front.Authors[0].Affiliations; len(affiliations) != 0 {
		t.Errorf("affiliations %q", affiliations)
	}
	data, fresh := noteEmailFixture(t, "papers-0207")
	want := []string{"Corresponding author. For questions and comments please send an e-mail to"}
	if _, _, declared := NoteEmailsDeclaringTyped(data, &fresh); !slices.Equal(declared, want) {
		t.Errorf("declared %q, want %q", declared, want)
	}
}

// papers2/0448 (revtex4-1): after the acknowledgements one paragraph sets a line per symbol, "∗ W. T. Jin, Z. Zhou, and
// W. Li contributed equally to this work.\\ † E-mail: grace$@$example.org\\ ‡ E-mail: heidi$\_$li$@$example.org\\ § E-mail:
// frank85xxxx@example.org": each symbol's line is its note, and the "@" and "_" set as formulas print in the e-mail.
func TestAParagraphOfSymbolLinesGivesEachLineToItsCarrier(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers2-0448")
	got := emailsOf(front)
	want := map[string][]string{"W. T. Jin": {"grace@example.org"}, "Wei Li": {"heidi_li@example.org"},
		"Zheng Yan": {"frank85xxxx@example.org"}}
	if !added || len(unbound) > 0 || len(got) != len(want) {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
	for name, emails := range want {
		if !slices.Equal(got[name], emails) {
			t.Errorf("%s: e-mails %q, want %q", name, got[name], emails)
		}
	}
}

// papers3/0705 (article): the address block set by hand after the keywords, "¹ Systems Biology Laboratory, …\\ ² …\\
// ³ …\\ ⁴ …\\ ∗ e-mail: ivan88xxxxxxxxxxxx@example.org", opens with a number: its last line is the note of the star
// "Stuart T. Johnston¹,²,∗" carries.
func TestTheStarLineOfAnAddressBlockIsItsNote(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers3-0705")
	got := emailsOf(front)
	if !added || len(unbound) > 0 || !slices.Equal(got["Stuart T. Johnston"], []string{"ivan88xxxxxxxxxxxx@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
	// The block's numbered addresses print beside the typed e-mail and are declared by their printed text.
	data, fresh := noteEmailFixture(t, "papers3-0705")
	_, _, declared := NoteEmailsDeclaringTyped(data, &fresh)
	if len(declared) != 4 || declared[0] != "Systems Biology Laboratory, School of Mathematics and Statistics, and Department of "+
		"Biomedical Engineering, University of Melbourne, Parkville, Victoria, Australia." {
		t.Errorf("declared %q", declared)
	}
}

// A paragraph that opens with a mark no author carries is no block of note lines: "³ see a@x.org" binds nothing.
func TestAParagraphOpenedByAnUncarriedMarkIsNoNote(t *testing.T) {
	data := StreamData{
		Maths: []MathRec{{Formula: 1, MathML: "<math><msup><mrow/><mn>3</mn></msup></math>"}},
		Flows: []FlowCandidate{{
			Group: "paragraph", Role: "paragraph", Owner: 7, Entity: 3,
			Items: []FlowItem{
				{Type: "math", Formula: 1, HasFormula: true},
				{Type: "text", Text: "see", Space: " "},
				{Type: "text", Text: "a@x.org", Space: " "},
			},
		}},
	}
	shadow := RoleFront{Authors: []RoleAuthor{{Name: "Ann Bee", Marks: []string{"1", "∗"}}}}
	if notes := symbolNotes(data.Flows, flowItemsTyped(data.Flows), printingOfTyped(data), shadow); len(notes) != 0 {
		t.Errorf("notes %+v", notes)
	}
	data.Flows[0].Items = []FlowItem{
		{Type: "math", Formula: 1, HasFormula: true},
		{Type: "text", Text: "Lab", Space: " "},
		{Type: "math", Formula: 2, HasFormula: true},
		{Type: "text", Text: "a@x.org", Space: " "},
	}
	data.Maths = append(data.Maths, MathRec{Formula: 2, MathML: "<math><msup><mrow/><mo>∗</mo></msup></math>"})
	shadow.Authors[0].Marks = []string{"3", "∗"}
	notes := symbolNotes(data.Flows, flowItemsTyped(data.Flows), printingOfTyped(data), shadow)
	if len(notes) != 1 || notes[0].label != "∗" || notes[0].text != "a@x.org" || !notes[0].prose {
		t.Errorf("notes %+v", notes)
	}
}

func TestAnEmailInProseIsNoNote(t *testing.T) {
	data := StreamData{
		Flows: []FlowCandidate{{
			Group: "paragraph", Role: "paragraph", Owner: 7, Entity: 3,
			Items: []FlowItem{
				{Type: "text", Text: "Write"},
				{Type: "text", Text: "to", Space: " "},
				{Type: "text", Text: "a@x.org", Space: " "},
				{Type: "text", Text: "for", Space: " "},
				{Type: "text", Text: "the", Space: " "},
				{Type: "text", Text: "data.", Space: " "},
			},
		}},
	}
	if notes := symbolNotes(data.Flows, flowItemsTyped(data.Flows), printingOfTyped(data), RoleFront{Authors: []RoleAuthor{{Name: "Ann Bee"}}}); len(notes) != 0 {
		t.Errorf("notes %+v", notes)
	}
}

// papers4/0875 (scrartcl, one author): the address block after the bibliography ends with the paragraph
// "judy89xxxxxxxxxx@example.org", the only author's.
func TestAnEmailParagraphIsTheOnlyAuthors(t *testing.T) {
	front, added, _ := noteEmailsOf(t, "papers4-0875")
	if got := emailsOf(front); !added || !slices.Equal(got["Benjamin Sambale"], []string{"judy89xxxxxxxxxx@example.org"}) {
		t.Errorf("added %v, e-mails %q", added, got)
	}
}

// papers5/1237 (mnras): "Hemanth Manikantan1★" and the note "★ E-mail: alice90@example.org": the star (★) is a
// note symbol as ⋆ is, never an affiliation label.
func TestTheBlackStarIsANoteSymbol(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers5-1237")
	if got := emailsOf(front); !added || len(unbound) > 0 || !slices.Equal(got["Hemanth Manikantan"], []string{"alice90@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
}

// papers6/1253 (eccv): "Lin Song2\Letter" prints a marvosym envelope (✉) after the mark; it is a note symbol as ⋆ is,
// not a letter of the name the ordinary PDF cannot show (its glyph extracts as U+FFFD).
func TestTheEnvelopeIsANoteSymbol(t *testing.T) {
	if !printedTrailingSymbol.MatchString("Lin Song✉") || !printedNoteLabel.MatchString("✉ Corresponding author") || !isNoteSymbol("✉") {
		t.Error("the envelope is not read as a note symbol")
	}
}

// papers6/1147 (IEEEtran): "Ann Lee, \emph{Univ. A}, Bob Ray, \emph{Univ. B}" sets italic text between roman names: an affiliation
// run in, no names to cut by commas; a roman line with italic only at its end ("Ann Lee, \emph{Member}") is not.
func TestItalicAmongTheNamesIsRunIn(t *testing.T) {
	text := func(word string, style int64) FlowItem { return FlowItem{Type: "text", Text: word, Style: style} }
	fact := func(items ...FlowItem) (RoleFact, map[int64][]FlowItem) {
		return RoleFact{Spans: []RoleSpanRef{{Owner: 1, First: 1, Last: int64(len(items))}}}, map[int64][]FlowItem{1: items}
	}
	p := printing{italic: map[int64]bool{2: true}}
	if f, o := fact(text("Ann", 1), text("U", 2), text("Bob", 1), text("V", 2)); !p.italicRunIn(f, o) {
		t.Error("italic between roman names not seen")
	}
	if f, o := fact(text("Ann", 1), text("Member", 2)); p.italicRunIn(f, o) {
		t.Error("a trailing italic word is no run-in")
	}
}

// papers4/1036 (aastex631): "Corresponding author: Sharon Morsink" names "Sharon M. Morsink".
func TestCorrespondingAuthorNamedWithoutTheInitial(t *testing.T) {
	front, added, _ := noteEmailsOf(t, "papers4-1036")
	if got := emailsOf(front); !added || !slices.Equal(got["Sharon M. Morsink"], []string{"bob91xxxxxxxxx@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, e-mails %q", added, got)
	}
}
