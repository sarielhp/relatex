package htmlkit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func kindDocument() *paperdoc.Document {
	paragraph := func(text string) *paperdoc.Node {
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
	}
	semantics := func(counter, title, head, number string) *paperdoc.Semantics {
		made := &paperdoc.Semantics{}
		for field, value := range map[**string]string{&made.Counter: counter, &made.Title: title, &made.PrintedHead: head, &made.PrintedNumber: number} {
			if value != "" {
				*field = &value
			}
		}
		return made
	}
	tag, runIn, heading := "(4)", paragraph("3.1. Loops. We review them."), "heading"
	runIn.Semantics = semantics("subsection", "", "", "3.1")
	runIn.Semantics.Kind = &heading
	return &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"section": {Type: "section", Semantics: semantics("section", "", "", "3"), Children: []string{"figure", "theorem", "tagged", "plain", "rows", "hand", "runin", "cell"}},
		"figure":  {Type: "figure_float", Children: []string{"code", "caption", "inner"}},
		"code":    {Type: "code", Children: []string{"line", "verse"}},
		"line":    paragraph("23   r = READ(root)"), "verse": paragraph("3 return"),
		"caption": {Type: "float_caption", Semantics: semantics("", "", "Figure 3", ""), Children: []string{"captioned"}}, "captioned": paragraph("Figure 3: Lookup"),
		"inner":     {Type: "table_float", Children: []string{"procedure"}},
		"procedure": {Type: "float_caption", Semantics: semantics("", "", "ALGORITHM 1", ""), Children: []string{"steps"}}, "steps": paragraph("ALGORITHM 1 Steps"),
		"theorem": {Type: "theorem", Semantics: semantics("equation", "Lemma.", "Lemma 3.2.", ""), Children: []string{"claim", "item"}},
		"claim":   paragraph("Lemma 3.2. It holds."), "item": {Type: "list_item"},
		"tagged": {Type: "display_math", Content: []*paperdoc.Span{{Type: "math"}, {Type: "text", Text: new("(5)")}}},
		"plain":  {Type: "display_math", Content: []*paperdoc.Span{{Type: "math"}}},
		"rows":   {Type: "math_row", Tag: &tag},
		"hand":   paragraph("Lemma 7 set by hand"), "runin": runIn, "cell": paragraph("cell"),
	}, Labels: map[string]*paperdoc.Label{}}
}

// A reference says the kind of what the label numbers, never of what stands around it (papers4/1081: line 23 of a program in
// Figure 3 was "Figure 23").
func TestAReferenceIsNamedByWhatItsNumberCounts(t *testing.T) {
	for name, row := range map[string]struct{ target, number, counter, kind string }{
		"a program line without a counter":           {"line", "23", "", "Line"},
		"a program line with the figure's number":    {"verse", "3", "", "Line"},
		"a listing's line":                           {"line", "23", "lstnumber", "Line"},
		"a line's label with another number":         {"line", "9", "", ""},
		"the figure":                                 {"captioned", "3", "figure", "Figure"},
		"a subfigure":                                {"figure", "3a", "subfigure", "Figure"},
		"a counter the document defines":             {"figure", "7", "MYitem", ""},
		"a line that leaves the figure's counter":    {"line", "7", "figure", ""},
		"line 1 on the caption of Algorithm 1":       {"steps", "1", "ALG@line", "Line"},
		"an algorithm in a table, in capitals":       {"steps", "1", "algocfline", "Algorithm"},
		"an equation in a section":                   {"cell", "3.4", "equation", "Equation"},
		"an equation in a lemma that shares a count": {"claim", "3.9", "equation", "Equation"},
		"the lemma that shares it":                   {"claim", "3.2", "equation", "Lemma"},
		"an item of the lemma":                       {"item", "ii", "enumii", "Item"},
		"the lemma, its label after an item":         {"item", "3.2", "equation", "Lemma"},
		"a tag, the section's counter in force":      {"tagged", "5", "section", "Equation"},
		"a row's tag":                                {"rows", "4", "subsection", "Equation"},
		"a display without a number":                 {"plain", "3", "section", "Section"},
		"a run-in heading":                           {"runin", "3.1", "subsection", "Section"},
		"a chapter's counter without its chapter":    {"cell", "9", "chapter", ""},
		"a lemma set by hand":                        {"hand", "7", "remark", ""},
	} {
		doc := kindDocument()
		doc.Labels["l"] = &paperdoc.Label{Target: row.target, Number: &row.number, Counter: row.counter}
		if kind, _ := NewReferenceNames(doc).Kind("l", row.target); kind != row.kind {
			t.Errorf("%s: %q, want %q", name, kind, row.kind)
		}
	}
}

// A lemma the model holds as a plain paragraph takes the title its counter's environments share, and none when they have two.
func TestACounterOfOneTitleNamesAPlainParagraph(t *testing.T) {
	doc, number := kindDocument(), "7"
	doc.Labels["l"] = &paperdoc.Label{Target: "hand", Number: &number, Counter: "remark"}
	add := func(id, title string) {
		counter := "remark"
		doc.Nodes[id] = &paperdoc.Node{Type: "theorem", Semantics: &paperdoc.Semantics{Counter: &counter, Title: &title}}
	}
	add("one", "Remark.")
	if kind, fixed := NewReferenceNames(doc).Kind("l", "hand"); kind != "Remark" || fixed {
		t.Errorf("one title: %q, fixed %v", kind, fixed)
	}
	add("two", "Note")
	if kind, _ := NewReferenceNames(doc).Kind("l", "hand"); kind != "" {
		t.Errorf("two titles: %q", kind)
	}
}

// The number of a printed caption head, whatever joins it to its word.
func TestAFloatOwnsItsNumberAndItsParts(t *testing.T) {
	for _, row := range []struct {
		head, number string
		part         bool
	}{
		{"Fig.3", "3", true}, {"Fig. 7.\u2014", "7", true}, {"Figure 3", "3(b)", true}, {"Table A.3", "a.3", true}, {"(d)", "4a", true}, {"Figure 3", "b", true},
		{"TABLE II", "ii", true}, {"Algorithm 1", "27", false}, {"Fig.3", "4", false}, {"Table A.3", "3", false}, {"", "3", true},
	} {
		if got := (labelled{number: row.number}).partOf(row.head); got != row.part {
			t.Errorf("%q of %q: %v", row.number, row.head, got)
		}
	}
}
