package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// Collector step 6, the IEEEtran profile: fixtures of stored IEEEtran papers (testdata/role-store-*.json). The class
// typesets its title page three times (\IEEEquantizevspace), so every line comes in several copies.

// papers/0044: "1st Jia Qian, Sayantan Sengupta, Lars Kai Hansen" in one name block: the author's place ("1" and a raised
// "st", whose box is also captured alone) is no name; the block's further rows are the shared affiliation.
func TestRoleIEEEDropsTheAuthorsPlace(t *testing.T) {
	shadow := storeShadow(t, "papers-0044")
	if want := []string{"Jia Qian", "Sayantan Sengupta", "Lars Kai Hansen"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if !slices.Equal(shadow.Authors[2].Affiliations, []string{"Department of Applied Mathematics and Computer Science",
		"Technical University of Denmark", "Lyngby, Denmark"}) {
		t.Errorf("affiliations %q", shadow.Authors[2].Affiliations)
	}
}

// papers2/0240: names over two rows of the conference \halign, the first ending on a comma, and the affiliation in a
// minipage of a later row: its box is captured before the paragraph around the rows, but prints after the names.
func TestRoleIEEEReadsNamesOverTwoRows(t *testing.T) {
	shadow := storeShadow(t, "papers2-0240")
	wantNames(t, shadow, "Md Eimran Hossain Eimon", "Alena Krause", "Ashan Perera", "Juan Merlos", "Hari Kalva", "Velibor Adzic", "Borko Furht")
	if len(shadow.Authors) != 7 || shadow.Authors[6].Name != "Borko Furht" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if !slices.Equal(shadow.Authors[0].Affiliations, []string{"Florida Atlantic University"}) {
		t.Errorf("affiliations %q", shadow.Authors[0].Affiliations)
	}
}

// papers5/1207: \IEEEauthorrefmark prints a formula ("∗", "†"): its MathML gives the label that links the names to the
// affiliation and e-mail rows.
func TestRoleIEEELinksByFormulaMarks(t *testing.T) {
	shadow := storeShadow(t, "papers5-1207")
	if want := []string{"Zuoning Zhang", "Dhruv Parikh", "Youning Zhang", "Viktor Prasanna"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	third := shadow.Authors[2]
	if !slices.Equal(third.Marks, []string{"†"}) || len(third.Affiliations) != 0 ||
		!slices.Equal(third.Emails, []string{"{bob21xxxxxxxx}@example.org"}) {
		t.Errorf("third author %+v", third)
	}
	if !slices.Equal(shadow.Authors[0].Affiliations, []string{"University of Southern California"}) {
		t.Errorf("first author %+v", shadow.Authors[0])
	}
}

// papers5/1379 (journal): "Iacovos I. Ioannou, \IEEEmembership{Senior Member, IEEE,} ..., Minella Bezha,\\ Yasuo Tan, ...":
// the membership is an entry of its own inside the names (the names' spans after it join their line), and the line
// that ends on a comma goes on in the next.
func TestRoleIEEEJoinsNamesAroundMemberships(t *testing.T) {
	shadow := storeShadow(t, "papers5-1379")
	wantNames(t, shadow, "Iacovos I. Ioannou", "Saher Javaid", "Minella Bezha", "Yasuo Tan", "Naoto Nagaoka", "Vasos Vassiliou")
	want := []string{"Iacovos I. Ioannou", "Saher Javaid", "Minella Bezha", "Yasuo Tan", "Naoto Nagaoka", "Vasos Vassiliou"}
	if !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
}

func TestSplitNamesDropsGradesPlacesAndSymbols(t *testing.T) {
	line := "1" + markOpen + "st" + markClose + " Rohit Singh, Member IEEE, Aryan Kaushik, Senior Member, IEEE, Yu Zhang*, and Ann Ode, IEEE Fellow"
	var got []string
	var marks [][]string
	for _, name := range splitNames(line) {
		got, marks = append(got, name.name), append(marks, name.marks)
	}
	if want := []string{"Rohit Singh", "Aryan Kaushik", "Yu Zhang", "Ann Ode"}; !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
	if !slices.Equal(marks[2], []string{"*"}) {
		t.Errorf("marks %q", marks)
	}
}

func TestExtractEmailsLeavesNoEmptyBraces(t *testing.T) {
	rest, emails := extractEmails("Delhi Technological University, India Emails: {ann@x.org, bob@y.org}")
	if rest != "Delhi Technological University, India" || len(emails) != 2 {
		t.Errorf("rest %q emails %q", rest, emails)
	}
}

func TestTrimAbstractLabelTakesTheIEEEDash(t *testing.T) {
	if got := trimAbstractLabel("Abstract—Indexed modulation"); got != "Indexed modulation" {
		t.Errorf("abstract %q", got)
	}
}

// A box captured inside a formula (\text{TTFT} in math: papers3/0843's abstract) is no text of the role.
func TestPrintingKnowsBoxesInsideFormulas(t *testing.T) {
	data := StreamData{
		Maths: []MathRec{
			{Formula: 1, MathML: "<math><mi>Δ</mi><mtext>TTFT</mtext><mo>≈</mo><mn>0</mn></math>"},
			{Formula: 2, MathML: "<math><mo>∗</mo></math>"},
		},
		Flows: []FlowCandidate{{Group: "hbox", Owner: 7}},
	}
	printed := printingOfTyped(data)
	if !printed.inFormula(7, "TTFT", []int64{1}) || printed.inFormula(8, "TTFT", []int64{1}) || printed.inFormula(7, "Body", []int64{1}) ||
		printed.inFormula(7, "TTFT", []int64{2}) {
		t.Errorf("inFormula %+v", printed)
	}
	if got := printed.markText(FlowItem{Type: "math", Formula: 2, HasFormula: true}); got != "∗" {
		t.Errorf("mark %q", got)
	}
	if got := printed.markText(FlowItem{Type: "math", Formula: 1, HasFormula: true}); got != "?" {
		t.Errorf("long formula mark %q", got)
	}
}

// papers5/1445: "Fatih Kilinc∗, Ibrahim Yildirim∗,•, and Ertugrul Basar∗" over "∗CoreLab, … Koç University, …" and
// "•Faculty of Electrical and Electronics Engineering, Istanbul Technical University, …": the bullet labels the second
// address, Yildirim's alone.
func TestRoleRecordIEEEReadsABulletMark(t *testing.T) {
	record := storeRecord(t, "papers5-1445")
	typed := typedFront(record)
	for index, want := range []int{1, 2, 1} {
		name, affiliations, _ := typedAuthor(t, typed, index)
		if len(affiliations) != want || !strings.HasPrefix(affiliations[0], "CoreLab") {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// Spans that take up their line after a nested entry's glyphs are one line.
func TestJoinLinesPutsAJoiningSpanOnItsLine(t *testing.T) {
	spans := []roleSpan{{owner: 3, first: 1, inst: 1, text: "Ann Author,"}, {owner: 3, first: 9, inst: 1, text: "Bob Writer", joins: true},
		{owner: 3, first: 20, inst: 1, text: "Somewhere"}}
	got := joinLines(spans)
	if len(got) != 2 || got[0].text != "Ann Author, Bob Writer" || got[1].text != "Somewhere" {
		t.Errorf("lines %+v", got)
	}
}

// papers6/0702 (revtex4 superscriptaddress): the formula $^{1,2}$ prints "1, 2" (a space after the comma in its MathML text): a
// list of labels is a mark, as "1,2" is; a formula with words in it, or a long list, is not.
func TestAMarkFormulaMayBeSpacedAfterItsCommas(t *testing.T) {
	data := StreamData{Maths: []MathRec{
		{Formula: 1, MathML: "<math><mn>1</mn><mo>,</mo><mtext> </mtext><mn>2</mn></math>"},
		{Formula: 2, MathML: "<math><mi>a</mi><mtext> </mtext><mi>b</mi></math>"},
		{Formula: 3, MathML: "<math><mn>1</mn><mo>,</mo><mn>2</mn><mo>,</mo><mn>3</mn><mo>,</mo><mn>4</mn><mo>,</mo><mn>5</mn></math>"},
	}}
	printed := printingOfTyped(data)
	for formula, want := range map[int64]string{1: "1,2", 2: "?", 3: "1,2,3,4,5"} {
		if got := printed.markText(FlowItem{Type: "math", Formula: formula, HasFormula: true}); got != want {
			t.Errorf("formula %d: %q, want %q", formula, got, want)
		}
	}
}
