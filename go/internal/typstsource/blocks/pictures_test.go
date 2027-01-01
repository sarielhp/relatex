package blocks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// pictureBox is the box a formula keeps for a drawing of this size in points.
func pictureBox(width, height float64) string {
	return fmt.Sprintf(`<mpadded depth="%fpt" height="0.0pt" voffset="-1pt" width="%fpt"><mspace depth="0.000000pt" height="%fpt" width="%fpt"/></mpadded>`, height, width, height, width)
}

// pictureContext holds blocks b0, b1, ... of one section: "I30x20 I10x10" a paragraph of images, "M30x20 = 10x10" a
// display formula with boxes of these sizes, "+I30x20" an image the display has beside its formula.
func pictureContext(specs ...string) *core.Ctx {
	root := &paperdoc.Node{ID: "root", Type: "section"}
	nodes := map[string]*paperdoc.Node{"root": root}
	image := func(size string) *paperdoc.Span {
		var width, height int64
		if _, err := fmt.Sscanf(size, "I%dx%d", &width, &height); err != nil {
			panic(err)
		}
		// The canvas is a point larger than the box.
		width, height, depth := (width+1)*65536, (height+1)*65536, int64(65536/2)
		return &paperdoc.Span{Type: "image", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
	}
	for index, spec := range specs {
		id := fmt.Sprintf("b%d", index)
		root.Children = append(root.Children, id)
		node := &paperdoc.Node{ID: id, Type: "paragraph"}
		nodes[id] = node
		formula := strings.Builder{}
		for word := range strings.FieldsSeq(strings.TrimPrefix(spec, "M")) {
			var width, height float64
			switch {
			case strings.HasPrefix(word, "I"):
				node.Content = append(node.Content, image(word))
			case strings.HasPrefix(word, "+"):
				node.Content = append(node.Content, image(word[1:]))
			default:
				if _, err := fmt.Sscanf(word, "%fx%f", &width, &height); err != nil {
					formula.WriteString("<mo>" + word + "</mo>")
				} else {
					formula.WriteString(pictureBox(width, height))
				}
			}
		}
		if strings.HasPrefix(spec, "M") {
			mathID, mathml := "m"+id, `<math display="block">`+formula.String()+`</math>`
			nodes[mathID] = &paperdoc.Node{ID: mathID, Type: "math", MathML: &mathml}
			node.Type = "display_math"
			node.Content = append([]*paperdoc.Span{{Type: "math", Node: &mathID}}, node.Content...)
		}
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, &blockTestHost{})
	ctx.Math.Pictures.Markup = func(span *paperdoc.Span) string {
		return fmt.Sprintf("#pic(%d, %d, %.1f)", *span.WidthSP/65536-1, *span.HeightSP/65536-1, float64(*span.DepthSP)/65536)
	}
	return ctx
}

// Every drawing of a display is printed in the box its formula keeps for it, also one the model holds in a paragraph
// of its own beside the display (papers/0191, papers6/0938); that paragraph is then printed by the display.
func TestDrawingsStandInTheirFormula(t *testing.T) {
	cases := []struct {
		name, consumed string
		blocks         []string
		want           []string // the displays' formulas, in order
	}{
		{"own", "", []string{"M: 11x29 , 77x29 +I11x29 +I77x29"}, []string{": #pic(11, 29, 29.5) , #pic(77, 29, 29.5)"}},
		{"the first before, the last after", "b0 b2", []string{"I57x57", "M57x57 = 58x68 = 66x58 +I58x68", "I66x58"},
			[]string{"#pic(57, 57, 57.5) = #pic(58, 68, 68.5) = #pic(66, 58, 58.5)"}},
		{"between two displays", "b1", []string{"M= 44x44 +I44x44", "I44x44", "M44x44 = 44x44 +I44x44"},
			[]string{"= #pic(44, 44, 44.5)", "#pic(44, 44, 44.5) = #pic(44, 44, 44.5)"}},
		{"another drawing before", "", []string{"I90x90", "M= 44x44 +I44x44"}, []string{"= #pic(44, 44, 44.5)"}},
		{"a paragraph with one drawing more", "", []string{"I90x90 I20x20", "M20x20 ="}, []string{"$ = $"}},
		{"a drawing no box is kept for", "", []string{"M= 44x44 +I90x90 +I44x44"}, []string{"= #pic(44, 44, 44.5)", "#align(center)[#pic(90, 90, 0.5)]"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := pictureContext(c.blocks...)
			IndexPictures(ctx)
			output, consumed := "", []string{}
			for _, id := range ctx.Node("root").Children {
				if ctx.Consumed(id) {
					consumed = append(consumed, id)
				} else if ctx.Node(id).Type == "display_math" {
					output += Display(ctx, core.Env{}, ctx.Node(id)) + "\n"
				}
			}
			for _, want := range c.want {
				if !strings.Contains(output, want) {
					t.Errorf("output %q lacks %q", output, want)
				}
			}
			if got := strings.Join(consumed, " "); got != c.consumed {
				t.Errorf("paragraphs printed by a display: %q, want %q", got, c.consumed)
			}
		})
	}
}
