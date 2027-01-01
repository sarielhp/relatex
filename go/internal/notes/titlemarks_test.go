package notes

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/omap"
)

// titleFixture is a title's marks and bodies as the collector pairs them; texts are the marks the bodies print.
func titleFixture(marks []string, bodies []string, pairs map[int64][]int64) *Notes {
	n := &Notes{marks: omap.New[int64, MarkRec](), bodies: omap.New[int64, BodyRec]()}
	for index, text := range marks {
		id := int64(index + 1)
		n.marks.Set(id, MarkRec{Mark: id, Seq: id, Printed: &evidence.Printed{Text: text}})
	}
	for index, text := range bodies {
		id := int64(index + 1)
		n.bodies.Set(id, BodyRec{Note: id, Seq: 100 + id, Title: true, Marks: pairs[id], Printed: &evidence.Printed{Text: text}})
	}
	return n
}

func marksOf(t *testing.T, n *Notes, note int64) []int64 {
	t.Helper()
	body, err := n.body(note)
	if err != nil {
		t.Fatal(err)
	}
	return body.Marks
}

func TestTitleMarkGoesToTheNoteThatPrintsIt(t *testing.T) {
	n := titleFixture([]string{"⋆"}, []string{"", "⋆"}, map[int64][]int64{1: {1}})
	n.returnTitleMarks()
	if len(marksOf(t, n, 1)) != 0 || !slices.Equal(marksOf(t, n, 2), []int64{1}) {
		t.Errorf("the unmarked note keeps the star: %v %v", marksOf(t, n, 1), marksOf(t, n, 2))
	}
}

func TestTitleMarksShiftedByAnUnmarkedNoteAllReturn(t *testing.T) {
	n := titleFixture([]string{"⋆", "⋆⋆"}, []string{"", "⋆", "⋆⋆"}, map[int64][]int64{1: {1}, 2: {2}})
	n.returnTitleMarks()
	if len(marksOf(t, n, 1)) != 0 || !slices.Equal(marksOf(t, n, 2), []int64{1}) || !slices.Equal(marksOf(t, n, 3), []int64{2}) {
		t.Errorf("marks %v %v %v", marksOf(t, n, 1), marksOf(t, n, 2), marksOf(t, n, 3))
	}
}

func TestTitleMarkStaysWithoutOnePrinter(t *testing.T) {
	for name, bodies := range map[string][]string{
		"no body prints it": {"", "†"}, "two bodies print it": {"", "⋆", "⋆"}, "its body prints it": {"⋆", ""},
	} {
		n := titleFixture([]string{"⋆"}, bodies, map[int64][]int64{1: {1}})
		n.returnTitleMarks()
		if !slices.Equal(marksOf(t, n, 1), []int64{1}) {
			t.Errorf("%s: the mark moved", name)
		}
	}
}

func TestMarkOutsideTheTitleStays(t *testing.T) {
	n := titleFixture([]string{"⋆"}, []string{"", "⋆"}, map[int64][]int64{1: {1}})
	body, _ := n.bodies.Get(1)
	body.Title = false
	n.bodies.Set(1, body)
	n.returnTitleMarks()
	if !slices.Equal(marksOf(t, n, 1), []int64{1}) {
		t.Error("a mark of the text's note moved")
	}
}

// A title set twice (ijcai24): the mark of the second pass leads to a body TeX dropped, the text to the body of the first.
func TestACallToADroppedTitleNoteLeadsToItsPrintedTwin(t *testing.T) {
	star := &evidence.Printed{Text: "*"}
	body := func(id int64, marks ...int64) *view {
		return &view{id: id, body: BodyRec{Note: id, Title: true, Printed: star, Marks: marks}}
	}
	n := &Notes{views: omap.New[int64, *view](), printedMarks: map[int64]bool{2: true}}
	dropped, printed := body(1, 2), body(2, 1)
	printed.blocks = []*Block{{ID: "text"}}
	n.views.Set(1, dropped)
	n.views.Set(2, printed)
	mark := MarkRec{Mark: 2, Printed: star}
	if n.titleTwin(dropped, mark) != printed {
		t.Error("the call does not lead to the note that prints its text")
	}
	n.printedMarks[1] = true
	if n.titleTwin(dropped, mark) != nil {
		t.Error("a note with a call of its own takes another")
	}
}

// LaTeX drops the text of a \footnote in a table; the \footnotetext behind the table prints it (papers6/1419).
func TestACallFromATableLeadsToTheTextSetBehindIt(t *testing.T) {
	one := &evidence.Printed{Text: "1"}
	set := func(id, seq int64, marks ...int64) *view {
		return &view{id: id, blocks: []*Block{{ID: "text"}}, body: BodyRec{Note: id, Seq: seq, Printed: one, Marks: marks}}
	}
	n := &Notes{views: omap.New[int64, *view]()}
	dropped, printed, later := set(1, 10, 1), set(2, 20), set(3, 30)
	dropped.blocks = nil
	for _, v := range []*view{dropped, printed, later} {
		n.views.Set(v.id, v)
	}
	mark := MarkRec{Mark: 1, Printed: one}
	if n.bodyTwin(dropped, mark) != printed {
		t.Error("the call does not lead to the text set behind it")
	}
	if n.bodyTwin(dropped, MarkRec{Mark: 1, Printed: &evidence.Printed{Text: "2"}}) != nil {
		t.Error("a note with another mark is taken")
	}
	printed.body.Marks = []int64{4}
	if n.bodyTwin(dropped, mark) != nil {
		t.Error("another note's own text, or one behind it, is taken")
	}
}
