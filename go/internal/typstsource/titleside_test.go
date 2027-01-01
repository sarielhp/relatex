package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// titleBlock is a paper with a title and one author, their boxes (left and right edge, height, in pt) and an abstract at an edge.
func titleBlock(title, author [3]float64, abstract float64) map[string]any {
	blocks := []map[string]any{paragraphOf("title", "A Study of Sides"), paragraphOf("name", "Ann One"), paragraphOf("a", "We study sides.")}
	authors := []any{map[string]any{"name": "Ann One", "affiliations": []any{}, "emails": []any{}}}
	document := frontDocument(blocks, nil, map[string]any{"title": "A Study of Sides", "authors": authors, "abstract_blocks": []any{"a"}})
	box := func(role string, top float64, at [3]float64) frontpage.RoleLayoutBox {
		return frontpage.RoleLayoutBox{Role: role, X0: ptSP(at[0]), Y0: ptSP(top), X1: ptSP(at[1]), Y1: ptSP(top + at[2]), BaselineY: ptSP(top + 10)}
	}
	document["role_layout"] = frontpage.EncodeRoleLayout([]frontpage.RoleLayoutPage{{Page: 1, Boxes: []frontpage.RoleLayoutBox{
		box("title", 80, title), box("authors", 120, author), box("abstract", 160, [3]float64{abstract, 500, 90}),
	}}})
	document["page_geometry"] = map[string]any{"paper_width_sp": ptSP(600), "paper_height_sp": ptSP(800)}
	return document
}

// The title and the names stand where they do in print: at the left only when they begin at one edge and end at different ones. A
// box that holds a note at the foot of the page too begins at the edge in any case (papers5/1352, papers6/0238).
func TestTitleBlockStandsWhereItIsPrinted(t *testing.T) {
	for name, shape := range map[string]struct {
		title, author [3]float64
		side          string
	}{
		"at the left":                    {[3]float64{70, 460, 30}, [3]float64{70, 180, 12}, "left"},
		"in the middle":                  {[3]float64{70, 530, 30}, [3]float64{260, 340, 12}, "center"},
		"one width, so in the middle":    {[3]float64{70, 530, 30}, [3]float64{70, 528, 12}, "center"},
		"a short name with a note":       {[3]float64{70, 460, 30}, [3]float64{70, 180, 600}, "left"},
		"a note that reaches the middle": {[3]float64{70, 460, 30}, [3]float64{70, 320, 600}, "center"},
	} {
		output, _ := renderTest(t, titleBlock(shape.title, shape.author, 70))
		if !strings.Contains(output, "#align("+shape.side+", text(") && !strings.Contains(output, "#align("+shape.side+")[") {
			t.Errorf("%s: want %s:\n%s", name, shape.side, output)
		}
		if other := map[string]string{"left": "center", "center": "left"}[shape.side]; strings.Contains(output, "#align("+other+")[Ann") {
			t.Errorf("%s: a line stands %s:\n%s", name, other, output)
		}
	}
}

// The abstract under a title block at the left is set in only when it is in print.
func TestAbstractUnderATitleAtTheLeft(t *testing.T) {
	title, author := [3]float64{70, 460, 30}, [3]float64{70, 180, 12}
	for edge, open := range map[float64]string{70: "#block(width: 100%)[\nWe study sides.", 95: "#block(width: 100%, inset: (x: 2em))[\nWe study sides."} {
		if output, _ := renderTest(t, titleBlock(title, author, edge)); !strings.Contains(output, open) {
			t.Errorf("an abstract at %v pt: want %q:\n%s", edge, open, output)
		}
	}
}
