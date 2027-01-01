package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// logoStream is an author entry in a table cell as TeX hands it over: the boxes of the logo's A and E first, the row
// without them, the paragraph around the row with all.
func logoStream(address string) StreamData {
	const body, small = 1, 2
	text := func(line string) []FlowItem {
		var items []FlowItem
		space := ""
		for _, r := range line {
			if r == ' ' {
				space = " "
				continue
			}
			item := FlowItem{Type: "text", Text: string(r), Space: space, Style: body}
			if r == 'ᴀ' {
				item.Text, item.Style = "A", small
			}
			items, space = append(items, item), ""
		}
		return items
	}
	flows := []FlowCandidate{
		{Owner: 1, Group: "hbox", Items: text("T")}, {Owner: 2, Group: "adjusted_hbox", Items: text("ᴀ")}, {Owner: 3, Group: "hbox", Items: text("E")},
		{Owner: 4, Group: "align_set", Items: text("Ann Author")}, {Owner: 5, Group: "align_set", Items: text("The LTX Project" + address)},
		{Owner: 6, Group: "paragraph", Items: text("Ann Author The LᴀTEX Project" + address)},
	}
	fact := RoleFact{Profile: "kernel-titlepage", HasProfile: true, Role: "authors"}
	names := int64(len(text("Ann Author")))
	for _, flow := range flows {
		last := int64(len(flow.Items))
		if flow.Owner == 6 {
			fact.Spans = append(fact.Spans, RoleSpanRef{Owner: 6, First: 1, Last: names, Inst: 1}, RoleSpanRef{Owner: 6, First: names + 1, Last: last, Inst: 1})
			continue
		}
		fact.Spans = append(fact.Spans, RoleSpanRef{Owner: flow.Owner, First: 1, Last: last, Inst: 1})
	}
	return StreamData{Flows: flows, RoleFacts: []RoleFact{fact}, Fonts: []FontRec{{Font: body, SizeSP: 12 << 16}, {Font: small, SizeSP: 8 << 16}}}
}

// books/0001: the affiliation was "LTX Project", and the A of the whole line a mark.
func TestALogoInAnAuthorsRowKeepsItsLetters(t *testing.T) {
	front, ok := RoleShadowTyped(logoStream(", Houston"))
	if !ok {
		t.Fatal("no role record")
	}
	record := front.Record()
	if len(record.Authors) != 1 || record.Authors[0].Name != "Ann Author" ||
		!slices.Equal(record.Authors[0].Affiliations, []string{"The LATEX Project, Houston"}) {
		t.Errorf("authors %+v, declared %q", record.Authors, record.Unobserved)
	}
}

func TestTheEpsilonOfTheLogoIsALetter(t *testing.T) {
	const lowered = `<math xmlns="x"><msub><mrow/><mstyle displaystyle="false" scriptlevel="0"><mi>𝜀</mi></mstyle></msub></math>`
	const raised = `<math xmlns="x"><msup><mrow/><mi>𝜀</mi></msup></math>`
	for _, row := range []struct{ word, mathml, want string }{{"LATEX2", lowered, "LATEX2ε, Rome"}, {"LATEX2", raised, "LATEX2, Rome"}, {"SMITH2", lowered, "SMITH2, Rome"}} {
		var items []FlowItem
		for _, r := range row.word + "$, Rome" {
			item := FlowItem{Type: "text", Text: string(r)}
			switch r {
			case '$':
				item = FlowItem{Type: "math", Formula: 1, HasFormula: true}
			case ' ':
				continue
			case 'R':
				item.Space = " "
			}
			items = append(items, item)
		}
		sizes, last := printingOfTyped(StreamData{Maths: []MathRec{{Formula: 1, MathML: row.mathml}}}), int64(len(items))
		if got := withoutMarkText(spanText(items, 1, last, sizes, true)); got != row.want {
			t.Errorf("%s: %q, want %q", row.word, got, row.want)
		}
		if got, want := sizes.withEpsilon("with "+row.word+formulaMark), "with "+strings.TrimSuffix(row.want, ", Rome"); row.mathml == lowered && row.word == "LATEX2" && got != want {
			t.Errorf("%s: date %q", row.word, got)
		}
		if got := sizes.logoText(items, 1, last); got != compact(row.want) {
			t.Errorf("%s: text %q", row.word, got)
		}
	}
}

func TestFill(t *testing.T) {
	for _, row := range []struct {
		whole, line string
		boxes       []string
		want        bool
	}{
		{"LATEXProject", "LTXProject", []string{"T", "A", "E"}, true},
		{"TelAvivUniversity", "University", []string{"TelAviv"}, true},
		{"aabb", "ab", []string{"ab"}, true}, // the box begins with the letter that follows it
		{"LATEXProject", "LTXProject", []string{"A"}, false},
		{"LATEXProject", "LATEXProject", []string{"A"}, false},
		{"Smith,Jones", "Smith", []string{"Jones"}, false},
		{"A", "", []string{"A"}, false},
		{"LATEX2Street", "Street", []string{"LTX2", "A", "E"}, true}, // holes in the box
		{"LATEX2Street", "Street", []string{"LTX2", "A"}, false},
	} {
		texts, _ := boxTexts(row.whole, row.boxes)
		got := subsequence(row.line, row.whole) && fill(row.whole, row.line, texts, true) > 0
		if got != row.want {
			t.Errorf("%q of %q: %v", row.line, row.whole, got)
		}
	}
}

func TestABoxMayHaveHoles(t *testing.T) {
	texts, filled := boxTexts("TheLATEX2,Rome", []string{"A", "E", "LTX2", "LX", "Milan"})
	if !slices.Equal(texts, []string{"A", "E", "LATEX2"}) || !slices.Equal(filled, []string{"LTX2"}) {
		t.Errorf("texts %q, filled %q", texts, filled)
	}
}

func TestLogoLetter(t *testing.T) {
	for word, want := range map[string]bool{"LATEX": true, "LATE": false, "SATEX": false, "LBTEX": false, "ATEX": false} {
		parts := make([]printedPart, 0, len(word))
		for _, r := range word {
			parts = append(parts, printedPart{text: string(r)})
		}
		if got := logoLetter(parts, 1, 2); got != want {
			t.Errorf("%s: %v", word, got)
		}
	}
}
