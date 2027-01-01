package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A white index on the paper is room; on a ground, in a cell's colour or with another colour in it, it may be read.
func TestWhitePartsOfFormulasAreRoom(t *testing.T) {
	const (
		formula = `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>H</mi><mi>D</mi></msub><mi>x</mi></math>`
		room    = `<mrow><mi>H</mi><mphantom><msub><mrow/><mi>D</mi></msub></mphantom></mrow><mi>x</mi>`
		index   = "/math/msub[1]/mi[2]"
	)
	backdrop := []any{map[string]any{"ink": "#ffffff", "fill": "#0000ff", "text": "D"}}
	for name, test := range map[string]struct {
		colors    []mathml.Ink
		backdrops []any
		hidden    bool
		left      int
		unread    map[string]bool
	}{
		"white":                {[]mathml.Ink{{Path: index, Color: "#ffffff"}}, nil, true, 0, nil},
		"white beside red":     {[]mathml.Ink{{Path: index, Color: "#ffffff"}, {Path: "/math/mi[1]", Color: "#ff0000"}}, nil, true, 1, nil},
		"red":                  {[]mathml.Ink{{Path: index, Color: "#ff0000"}}, nil, false, 1, nil},
		"white on a ground":    {[]mathml.Ink{{Path: index, Color: "#ffffff"}}, backdrop, false, 1, nil},
		"white on a picture":   {[]mathml.Ink{{Path: index, Color: "#ffffff"}}, nil, false, 1, map[string]bool{"#ffffff": true}},
		"the whole formula":    {[]mathml.Ink{{Path: "/math", Color: "#ffffff"}}, nil, false, 1, nil},
		"black in a white sum": {[]mathml.Ink{{Path: "/math/msub[1]", Color: "#ffffff"}, {Path: index, Color: "#000000"}}, nil, false, 2, nil},
	} {
		node := &paperdoc.Node{Type: "math", MathML: new(formula), MathColors: test.colors}
		id := "f"
		paint := map[string]any{"inks": []any{"#ffffff"}}
		if test.backdrops != nil {
			paint["backdrops"] = test.backdrops
		}
		document := &paperdoc.Document{Extra: map[string]any{"text_paint": paint}, Nodes: map[string]*paperdoc.Node{"f": node,
			"p": {Type: "paragraph", Content: []*paperdoc.Span{{Type: "math", Node: &id}}}}}
		hideWhiteParts(document, test.unread)
		if strings.Contains(*node.MathML, room) != test.hidden || len(node.MathColors) != test.left {
			t.Errorf("%s: %s %v", name, *node.MathML, node.MathColors)
		}
	}
}

// What is recorded for other elements of the formula follows them when a part before them is wrapped.
func TestRecordedPlacesFollowAHiddenPart(t *testing.T) {
	node := &paperdoc.Node{Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>H</mi><mi>D</mi></msub>` +
		`<mrow><mi>x</mi><mtable><mtr><mtd><mi>y</mi></mtd></mtr></mtable></mrow></math>`),
		FormulaTeX: map[string]any{"text": "H_Dx"},
		MathColors: []mathml.Ink{{Path: "/math/msub[1]/mi[2]", Color: "#ffffff"}, {Path: "/math/mrow[1]/mi[1]", Color: "#ff0000"}},
		ArrayRows:  []mathml.ArrayRow{{Path: "/math/mrow[1]/mtable[1]/mtr[1]"}}}
	if !hideParts(node, map[string]bool{"#ffffff": true}) {
		t.Fatal("nothing hidden")
	}
	if !slices.Equal(node.MathColors, []mathml.Ink{{Path: "/math/mrow[2]/mi[1]", Color: "#ff0000"}}) || node.ArrayRows[0].Path != "/math/mrow[2]/mtable[1]/mtr[1]" {
		t.Errorf("%v %v", node.MathColors, node.ArrayRows)
	}
	if text := node.FormulaTeX["text"].(string); !strings.Contains(text, `\phantom{`) {
		t.Error(text)
	}
}

// An arrow over letters is a table of two rows: hidden among other signs it goes whole, or a reader says its lines.
func TestAHiddenArrowOverLettersIsOneSign(t *testing.T) {
	const arrow = `<mtable><mtr><mtd><mo>→</mo></mtd></mtr><mtr><mtd><mi>A</mi></mtd></mtr></mtable>`
	id := "f"
	node := &paperdoc.Node{Type: "math", MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + arrow + `<mo>+</mo></math>`),
		MathColors: []mathml.Ink{{Path: "/math/mtable[1]", Color: "#ffffff"}}}
	hideWhiteParts(&paperdoc.Document{Extra: map[string]any{"text_paint": map[string]any{"inks": []any{"#ffffff"}}}, Nodes: map[string]*paperdoc.Node{"f": node,
		"p": {Type: "paragraph", Content: []*paperdoc.Span{{Type: "math", Node: &id}}}}}, nil)
	if !strings.Contains(*node.MathML, "<mphantom>"+arrow+"</mphantom><mo>+</mo>") {
		t.Error(*node.MathML)
	}
}
