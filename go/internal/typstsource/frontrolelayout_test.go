package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/geometry"
)

func ptSP(pt float64) int64 { return int64(pt / geometry.SPToBP(1)) }

// A math node stamped role_mark: true by the collector is accepted as an author mark,
// affiliation label, and trailing affiliation mark even when it is digit-only or longer
// than the 3-character fallback heuristic.
func TestRoleMarkAcceptedWithoutLengthHeuristic(t *testing.T) {
	authors := []any{
		map[string]any{"name": "Ada Lovelace", "affiliations": []any{"Engine Lab"}, "emails": []any{}},
	}
	authorLine := map[string]any{"id": "names", "type": "paragraph", "content": []any{
		text("Ada Lovelace"), mathSpan("m-auth"),
	}}
	affLine := map[string]any{"id": "aff", "type": "paragraph", "content": []any{
		mathSpan("m-aff"), text("Engine Lab"), mathSpan("m-trail"),
	}}
	mAuth := markNode("m-auth", "1,2,3,4")
	mAuth["role_mark"] = true
	mAff := markNode("m-aff", "1,2,3,4")
	mAff["role_mark"] = true
	mTrail := markNode("m-trail", "9")
	mTrail["role_mark"] = true
	document := frontDocument([]map[string]any{paragraphOf("title", "A Study"), authorLine, affLine},
		[]map[string]any{mAuth, mAff, mTrail}, map[string]any{"title": "A Study", "authors": authors})
	output, _ := renderTest(t, document)
	for _, want := range []string{
		`Ada Lovelace#super[$"1,2,3,4"$]`,
		`#super[$"1,2,3,4"$] Engine Lab$""^(9)$`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q in:\n%s", want, output)
		}
	}
}

// Per-author grids read exact shipout role_layout boxes even when FirstWords is empty and
// names differ from word-search assumptions, using baseline_y to group rows.
func TestPerAuthorGridFromRoleLayoutWithoutFirstWords(t *testing.T) {
	authors := []any{
		map[string]any{"name": "A. Lovelace", "affiliations": []any{"Lab One"}, "emails": []any{}},
		map[string]any{"name": "B. Babbage", "affiliations": []any{"Lab Two"}, "emails": []any{}},
		map[string]any{"name": "C. Turing", "affiliations": []any{"Lab Three"}, "emails": []any{}},
	}
	blocks := []map[string]any{
		paragraphOf("title", "A Study"),
		paragraphOf("a1", "A. Lovelace"), paragraphOf("f1", "Lab One"),
		paragraphOf("a2", "B. Babbage"), paragraphOf("f2", "Lab Two"),
		paragraphOf("a3", "C. Turing"), paragraphOf("f3", "Lab Three"),
	}
	document := frontDocument(blocks, nil, map[string]any{"title": "A Study", "authors": authors})
	document["role_layout"] = frontpage.EncodeRoleLayout([]frontpage.RoleLayoutPage{
		{
			Page: 1,
			Boxes: []frontpage.RoleLayoutBox{
				{Role: "authors", Inst: 1, X0: ptSP(100), Y0: ptSP(90), X1: ptSP(160), Y1: ptSP(102), BaselineY: ptSP(100)},
				{Role: "authors", Inst: 2, X0: ptSP(260), Y0: ptSP(91), X1: ptSP(320), Y1: ptSP(103), BaselineY: ptSP(100)},
				{Role: "authors", Inst: 3, X0: ptSP(180), Y0: ptSP(140), X1: ptSP(240), Y1: ptSP(152), BaselineY: ptSP(150)},
				{Role: "address", Inst: 1, X0: ptSP(100), Y0: ptSP(110), X1: ptSP(160), Y1: ptSP(122), BaselineY: ptSP(120)},
			},
		},
	})
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "#align(center)[#grid(columns: 2, ") {
		t.Errorf("want a row of two from role_layout:\n%s", output)
	}
	if !strings.Contains(output, "#align(center)[#grid(columns: 1, ") {
		t.Errorf("want the short second row on its own:\n%s", output)
	}
}

// Line groups detect address boxes standing between author rows via role_layout without
// touching FirstWords.
func TestLineGroupsFromRoleLayoutDetectAddressBetweenRows(t *testing.T) {
	authors := []any{
		map[string]any{"name": "Ann One", "affiliations": []any{"First Inst"}, "emails": []any{}},
		map[string]any{"name": "Bob Two", "affiliations": []any{"First Inst"}, "emails": []any{}},
		map[string]any{"name": "Cal Three", "affiliations": []any{"Second Inst"}, "emails": []any{}},
	}
	blocks := []map[string]any{
		paragraphOf("title", "A Study"),
		paragraphOf("names1", "Ann One, Bob Two"),
		paragraphOf("aff1", "First Inst"),
		paragraphOf("names2", "Cal Three"),
		paragraphOf("aff2", "Second Inst"),
	}
	document := frontDocument(blocks, nil, map[string]any{"title": "A Study", "authors": authors})
	document["role_layout"] = frontpage.EncodeRoleLayout([]frontpage.RoleLayoutPage{
		{
			Page: 1,
			Boxes: []frontpage.RoleLayoutBox{
				{Role: "authors", Inst: 1, X0: ptSP(120), Y0: ptSP(90), X1: ptSP(170), Y1: ptSP(102), BaselineY: ptSP(100)},
				{Role: "authors", Inst: 2, X0: ptSP(176), Y0: ptSP(90), X1: ptSP(226), Y1: ptSP(102), BaselineY: ptSP(100)},
				{Role: "address", Inst: 1, X0: ptSP(140), Y0: ptSP(112), X1: ptSP(210), Y1: ptSP(124), BaselineY: ptSP(122)},
				{Role: "authors", Inst: 3, X0: ptSP(150), Y0: ptSP(134), X1: ptSP(210), Y1: ptSP(146), BaselineY: ptSP(144)},
			},
		},
	})
	output, _ := renderTest(t, document)
	want := `Ann One, Bob Two \ First Inst \ Cal Three \ Second Inst`
	if !strings.Contains(output, want) {
		t.Errorf("want line groups %q in:\n%s", want, output)
	}
}
