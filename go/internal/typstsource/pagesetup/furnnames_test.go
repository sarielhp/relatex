package pagesetup

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// namedBook is the case 20261217-twoside-page-setup in small: two chapters that open on pages 3 and 7, each with two
// sections, the second at the chapter's third page. Even pages print "4 CHAPTER 1. RIVERS", odd ones "1.2. FORDS 5".
func namedBook() ([]furnHeading, furnRecord, map[int64]string) {
	headings := []furnHeading{
		{id: "c1", level: 1, number: "1", title: "Rivers", page: 3, plain: true, cut: true},
		{id: "s1", level: 2, number: "1.1", title: "Banks", page: 3, plain: true},
		{id: "s2", level: 2, number: "1.2", title: "Fords", page: 5, plain: true},
		{id: "c2", level: 1, number: "2", title: "Lanterns", page: 7, plain: true, cut: true},
		{id: "s3", level: 2, number: "2.1", title: "Wicks", page: 7, plain: true},
		{id: "s4", level: 2, number: "2.2", title: "Oils", page: 9, plain: true},
	}
	record := furnRecord{
		1: {}, 2: {}, 3: {"3"}, 4: {"4 CHAPTER 1. RIVERS"}, 5: {"1.2. FORDS 5"}, 6: {"6 CHAPTER 1. RIVERS"},
		7: {"7"}, 8: {"8 CHAPTER 2. LANTERNS"}, 9: {"2.2. OILS 9"}, 10: {"10 CHAPTER 2. LANTERNS"},
	}
	numbers := map[int64]string{}
	for page := 1; page <= 10; page++ {
		numbers[int64(page)] = itoa(page)
	}
	return headings, record, numbers
}

// namesOfMarks is the names each heading's mark holds, "left: ..." and "right: ...", "opens" for a chapter's page.
func namesOfMarks(naming *furnNaming) map[string][]string {
	found := map[string][]string{}
	for id, mark := range naming.marksOfHeadings(func(string) bool { return true }) {
		if mark.Opens {
			found[id] = append(found[id], "opens")
		}
		for _, side := range mark.Sides {
			name := "none"
			if side.Name != nil {
				name = side.Name.Text()
			}
			found[id] = append(found[id], side.Side+": "+name)
		}
	}
	return found
}

func TestHeadsNameChapterAndSection(t *testing.T) {
	naming := furnNamingOf(namedBook())
	if naming == nil {
		t.Fatal("the heads name chapters and sections, want a naming")
	}
	if even, odd := naming.classes["even"], naming.classes["odd"]; !slices.Equal(even, []headMark{{1, false}}) || !slices.Equal(odd, []headMark{{2, true}}) {
		t.Errorf("marks = even %v odd %v, want the last chapter and the first section", even, odd)
	}
	names := namesOfMarks(naming)
	for id, want := range map[string]string{
		"c1": "opens, left: CHAPTER 1. RIVERS, right: none", "s1": "right: 1.1. BANKS", "s4": "right: 2.2. OILS",
		"c2": "opens, left: CHAPTER 2. LANTERNS, right: none",
	} {
		// The first chapter clears nothing, as no section was named before it.
		want = strings.TrimSuffix(want, map[string]string{"c1": ", right: none"}[id])
		if got := strings.Join(names[id], ", "); got != want {
			t.Errorf("mark of %s = %q, want %q", id, got, want)
		}
	}
}

// One page whose head is another text than the marks would print: no name is printed at all, never a wrong one.
func TestHeadsThatDoNotFitPrintNoName(t *testing.T) {
	headings, record, numbers := namedBook()
	record[8] = []string{"8 CHAPTER 1. RIVERS"}
	if naming := furnNamingOf(headings, record, numbers); naming != nil && len(naming.classes["even"]) > 0 {
		t.Errorf("even pages name %v, want nothing: page 8 names the chapter before", naming.classes["even"])
	}
	headings, record, numbers = namedBook()
	for page := range record {
		record[page] = []string{"SAME HEAD " + itoa(page)}
	}
	if naming := furnNamingOf(headings, record, numbers); naming != nil {
		t.Errorf("one head on all pages gives %v, want no naming", naming.classes)
	}
}

// Of two sections on a page \rightmark is the first and \leftmark the last; a section* that no head names leaves the
// mark, and one that the heads name sets it.
func TestHeadsFirstLastAndUnnumbered(t *testing.T) {
	headings := []furnHeading{
		{id: "a", level: 1, number: "1", title: "Alpha", page: 1, plain: true},
		{id: "b", level: 1, number: "2", title: "Beta", page: 2, plain: true},
		{id: "c", level: 1, number: "3", title: "Gamma", page: 2, plain: true},
		{id: "thanks", level: 1, title: "Thanks", page: 4, plain: true},
		{id: "refs", level: 1, title: "References", page: 5, plain: true},
	}
	numbers := map[int64]string{1: "1", 2: "2", 3: "3", 4: "4", 5: "5"}
	for _, first := range []bool{false, true} {
		second := map[bool]string{false: "3 Gamma", true: "2 Beta"}[first]
		record := furnRecord{1: {"1"}, 2: {second + " 2"}, 3: {"3 Gamma 3"}, 4: {"3 Gamma 4"}, 5: {"References 5"}}
		naming := furnNamingOf(headings, record, numbers)
		if naming == nil {
			t.Fatalf("first %v: no naming", first)
		}
		if got := naming.classes["even"]; !slices.Equal(got, []headMark{{1, first}}) {
			t.Errorf("first %v: marks = %v", first, got)
		}
		names := namesOfMarks(naming)
		if got := strings.Join(names["refs"], ", "); got != "left: References" {
			t.Errorf("first %v: mark of References = %q", first, got)
		}
		if got, ok := names["thanks"]; ok {
			t.Errorf("first %v: mark of the section* = %q, want none", first, got)
		}
	}
}

// books/0007: an unnumbered section is named with its chapter's number, and a title holds a formula that the
// recorded title leaves out.
func TestHeadsWithOwnNamesAndFormulas(t *testing.T) {
	headings, record, numbers := namedBook()
	headings[5] = furnHeading{id: "notes", level: 2, title: "Notes", page: 9, plain: true}
	record[9] = []string{"Chapter 2 Notes 9"}
	headings[2] = furnHeading{id: "s2", level: 2, number: "1.2", title: "Size of -types", page: 5, pieces: "sizeof" + string(furnFormula) + "types"}
	record[5] = []string{"1.2. Size of n-types 5"}
	headings = append(headings, furnHeading{id: "s5", level: 2, number: "2.3", title: "Ends", page: 11, plain: true})
	record[11], numbers[11] = []string{"2.3. Ends 11"}, "11"
	naming := furnNamingOf(headings, record, numbers)
	if naming == nil {
		t.Fatal("no naming")
	}
	names := namesOfMarks(naming)
	if got := strings.Join(names["notes"], ", "); got != "right: Chapter 2 Notes" {
		t.Errorf("mark of Notes = %q", got)
	}
	if got := strings.Join(names["s2"], ", "); got != "right: 1.2. Size of -types" {
		t.Errorf("mark of the title with a formula = %q", got)
	}
	// Where the formula ends the title nobody can tell which words are the name's: such a page is no example of its class.
	if naming.legible(5) || !naming.legible(9) || !naming.legible(4) || naming.legible(3) {
		t.Errorf("legible pages: 3 %v, 4 %v, 5 %v, 9 %v, want 4 and 9", naming.legible(3), naming.legible(4), naming.legible(5), naming.legible(9))
	}
}

// books/0007: "Chapter 5 Notes" stands on no recorded page, so its form is not known: the head has no name there, and
// the export says after which headings.
func TestHeadingsWhoseNameNoPageShows(t *testing.T) {
	headings, record, numbers := namedBook()
	headings[5] = furnHeading{id: "notes2", level: 2, title: "Notes", page: 9, plain: true}
	record[9] = []string{"Chapter 2 Notes 9"}
	headings = slices.Insert(headings, 3, furnHeading{id: "notes1", level: 2, title: "Notes", page: 6, plain: true})
	naming := furnNamingOf(headings, record, numbers)
	if naming == nil {
		t.Fatal("no naming")
	}
	line := furnLine{segments: []furnSegment{{words: []string{furnStand("right")}, folio: -1, class: "left",
		calls: []string{furnStand("right"), furnNameCall("right", true, "")}}}}
	pattern := furnPattern{byClass: map[string]map[string][]furnLine{"odd": {"head": {line}}}}
	if got := naming.unnamedHeadings(pattern); !slices.Equal(got, []string{`"Notes" (page 6)`}) {
		t.Errorf("headings without a name = %q, want the first Notes", got)
	}
	if got := naming.unnamedHeadings(furnPattern{}); len(got) > 0 {
		t.Errorf("headings without a name = %q, want none: no head prints the section", got)
	}
	left := &HeadsLeftOut{Unnamed: []string{`"Notes" (page 6)`}}
	if want := `Typst's heads have no name after "Notes" (page 6): LaTeX's heads never show one for them`; left.String() != want {
		t.Errorf("text = %q, want %q", left.String(), want)
	}
}

// A head of two names, the section's and the subsection's: a page that prints one of them is no example of the head.
func TestHeadsOfTwoNames(t *testing.T) {
	headings := []furnHeading{
		{id: "a", level: 1, number: "1", title: "Rivers", page: 1, plain: true},
		{id: "a1", level: 2, number: "1.1", title: "Banks", page: 1, plain: true},
		{id: "b", level: 1, number: "2", title: "Lanterns", page: 3, plain: true},
		{id: "b1", level: 2, number: "2.1", title: "Wicks", page: 5, plain: true},
	}
	record := furnRecord{1: {"1"}, 2: {"1 Rivers 1.1 Banks", "2"}, 3: {"2 Lanterns", "3"}, 4: {"2 Lanterns", "4"},
		5: {"2 Lanterns 2.1 Wicks", "5"}, 6: {"2 Lanterns 2.1 Wicks", "6"}}
	naming := furnNamingOf(headings, record, map[int64]string{1: "1", 2: "2", 3: "3", 4: "4", 5: "5", 6: "6"})
	if naming == nil {
		t.Fatal("no naming")
	}
	pair := []headMark{{1, false}, {2, true}}
	if !slices.Equal(naming.classes["odd"], pair) || !slices.Equal(naming.classes["even"], pair) {
		t.Errorf("marks = %v, want the section and the subsection", naming.classes)
	}
	for page, want := range map[int]bool{2: true, 3: false, 4: false, 5: true, 6: true} {
		if got := naming.legible(page); got != want {
			t.Errorf("legible(%d) = %v, want %v", page, got, want)
		}
	}
}

func headingNode(level int64, number, title string, spans ...*paperdoc.Span) *paperdoc.Node {
	return &paperdoc.Node{ID: "h", Type: "heading", Content: spans, Semantics: &paperdoc.Semantics{
		Kind: new("heading"), Level: new(level), HeadingParts: &paperdoc.HeadingParts{Number: number, Title: title}}}
}

func TestHeadingAsTheMarksSeeIt(t *testing.T) {
	word := func(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &text} }
	chapter := furnHeadingOf(headingNode(1, "3", "—3— Displayed equations", word("—3—"), word(" Displayed equations")))
	if chapter.title != "Displayed equations" || !chapter.cut || !chapter.plain {
		t.Errorf("chapter = %+v, want its label cut off", chapter)
	}
	formula := furnHeadingOf(headingNode(2, "1.4", "Size of and more", word("1.4 Size of "), &paperdoc.Span{Type: "math"}, word(" and more")))
	if want := "sizeof" + string(furnFormula) + "andmore"; formula.plain || formula.pieces != want {
		t.Errorf("title with a formula = %+v, want the pieces %q", formula, want)
	}
}

// The whole way: the header of each page class prints the page's name by its mark in the recorded shape, and the
// folio beside it; once a mark was not written with its heading no head prints a name.
func TestHeadsPrintTheNamesOfTheirPages(t *testing.T) {
	headings, record, numbers := namedBook()
	naming := furnNamingOf(headings, record, numbers)
	pages, rows := []LayoutPage{}, []frontpage.Decoration{}
	for page := 1; page <= 10; page++ {
		lines := furnBodyLines(100, 40)
		for _, text := range record[page] {
			words := strings.Fields(text)
			row := frontpage.Decoration{Page: int64(page), Source: furnOutputPageSource, Text: text}
			row.Runs = []frontpage.DecorationRun{{Text: strings.Trim(text, " 0123456789"), Style: &stylemodel.Style{Shape: "it", SizeSP: 8 * 65536}}}
			rows = append(rows, row)
			switch {
			case len(words) == 1:
				lines = append(lines, []furnSpecWord{{text: words[0], x0: 300, x1: 312, y: 720}})
			case page%2 == 0:
				lines = append(lines, append(furnWords(60, 54, words[0]), furnWords(60, 558-36*float64(len(words)-1)+6, words[1:]...)...))
			default:
				last := len(words) - 1
				lines = append(lines, append(furnWords(60, 54, words[:last]...), furnSpecWord{text: words[last], x0: 546, x1: 558, y: 60}))
			}
		}
		pages = append(pages, furnPageOf(lines))
		pages[page-1].Number = page
	}
	pattern := furnitureFromPagesWithNumbers(pages, furnSetup(), nil, 0, numbers, func(sampled []LayoutPage, perPage []map[string][]furnLine) {
		naming.markLines(sampled, perPage, rows)
	})
	heads := naming.heads(pattern)
	if heads == nil {
		t.Fatalf("no names in the header %q", pattern.bandExpr("head"))
	}
	for _, want := range []string{"if ltd-opens() { none }", `#emph[#ltd-head("right", first: true)] #h(1fr) #context counter(page).display()`,
		`#context counter(page).display() #h(1fr) #emph[#ltd-head("left")]`} {
		if !strings.Contains(heads.header, want) {
			t.Errorf("header = %q, want it to contain %q", heads.header, want)
		}
	}
	for _, class := range []string{"odd", "even"} {
		if lines := pattern.byClass[class]["head"]; len(lines) != 1 || absFloat(lines[0].size-7.97) > 0.01 {
			t.Errorf("%s head = %+v, want one line of the recorded 8pt", class, lines)
		}
	}
	if left := pattern.leftOut(record, numbers, naming); left != nil {
		t.Errorf("left out = %v, want nothing: every head is the page's name", left)
	}
	record[8] = []string{"8 CHAPTER 1. RIVERS"}
	if left := pattern.leftOut(record, numbers, naming); left == nil || !slices.Equal(left.Pages, []int{8}) {
		t.Errorf("left out = %v, want page 8, which names another chapter", left)
	}
	logo := furnPattern{byClass: map[string]map[string][]furnLine{"even": {"foot": {{segments: []furnSegment{{words: []string{"The", string(furnLatexMark), "book"}}}}}}}}
	if left := logo.leftOut(furnRecord{2: {"The L", "A", "TEX book"}, 4: {"The LATEX paper"}}, numbers, nil); left == nil || !slices.Equal(left.Pages, []int{4}) {
		t.Errorf("left out = %v, want page 4: page 2 has the printed line with its logo", left)
	}
	setup := furnSetup()
	setup.headsLeft = furnPattern{}.leftOut(record, numbers, nil)
	if left := setup.LeftOut(); left == nil || !strings.Contains(left.String(), `on the PDF's pages 4-6, 8-10 (on page 4 "4 CHAPTER 1. RIVERS")`) {
		t.Errorf("left out = %v, want every page with a name", left)
	}
	setup.Heads = heads
	for _, heading := range headings[:5] {
		if _, ok := heads.Take(heading.id); !ok {
			t.Errorf("heading %s sets no mark", heading.id)
		}
	}
	if heads.Live() {
		t.Error("the heads print names though one heading's mark was not written")
	}
	if left := setup.LeftOut(); left == nil || len(left.Pages) != 6 {
		t.Errorf("left out = %v, want every page with a name once the names are dropped", left)
	}
	if lines := strings.Join(setup.PageLines(), "\n"); !strings.Contains(lines, MarkDefinition) || strings.Contains(lines, "ltd-head") {
		t.Errorf("page lines = %q, want the marks that were written defined and no head by them", lines)
	}
	if _, ok := heads.Take("s4"); ok {
		t.Error("a mark is given out after the names were dropped")
	}
}
