// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestRaisedFormula(t *testing.T) {
	word := wordGlyph{page: 1, base: 100, size: 10}
	below := wordGlyph{page: 1, base: 112, size: 10}
	digit := func(y, size float64) []mathml.PrintedGlyph {
		return []mathml.PrintedGlyph{{Text: "1", Page: 1, Y: y, Size: size, SizeSP: int64(size * 65536)}}
	}
	at := func(left float64) []mathml.PrintedGlyph {
		return []mathml.PrintedGlyph{{Text: "1", Page: 1, Y: 96, Size: 7, SizeSP: 7 * 65536, Left: left, Right: left + 4}}
	}
	wide := wordGlyph{page: 1, base: 100, size: 10, left: 50, right: 55}
	for name, test := range map[string]struct {
		formula raisedFormula
		mathml  string
		want    string
	}{
		"small and above the word before":   {raisedFormula{digit(96, 7), word, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, "msup"},
		"at the start of a line":            {raisedFormula{digit(108, 7), word, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, "msup"},
		"right behind its word":             {raisedFormula{at(55), wide, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, "msup"},
		"at the other end of the line":      {raisedFormula{at(300), wide, wide}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, ""},
		"small on the line":                 {raisedFormula{digit(100, 7), word, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, ""},
		"raised in the size of the words":   {raisedFormula{digit(96, 10), word, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, ""},
		"a script already":                  {raisedFormula{digit(96, 7), word, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mn>1</mn></msup></math>`, ""},
		"on the line of a word far above":   {raisedFormula{digit(80, 7), word, below}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, ""},
		"beside words of another page":      {raisedFormula{digit(96, 7), wordGlyph{page: 2, base: 100, size: 10}, wordGlyph{}}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, ""},
		"a lowered one, as a subscript is":  {raisedFormula{digit(102, 7), word, word}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, "msub"},
		"small and a little below the line": {raisedFormula{digit(100.4, 7), word, word}, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`, ""},
	} {
		if got := test.formula.script(mathml.ParsePaper(test.mathml)); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestWriteAsScript(t *testing.T) {
	for given, want := range map[string]string{
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>1</mn></math>`:                     `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mn>1</mn></msup></math>`,
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>3</mn><mo>,</mo><mn>1</mn></math>`: `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mrow/><mrow><mn>3</mn><mo>,</mo><mn>1</mn></mrow></msup></math>`,
		`<math xmlns="http://www.w3.org/1998/Math/MathML" display="inline"><mo>&lt;</mo></math>`: `<math xmlns="http://www.w3.org/1998/Math/MathML" display="inline"><msup><mrow/><mo>&lt;</mo></msup></math>`,
	} {
		node := &paperdoc.Node{MathML: &given}
		writeAsScript(node, "msup")
		if *node.MathML != want || node.MathMLFormer != given {
			t.Errorf("%s: %s", given, *node.MathML)
		}
	}
}

// The black diamond of {\tiny\rotatebox[origin=c]{45}{$\blacksquare$}} hangs below the line by its turn.
func TestATurnedSignIsNoScript(t *testing.T) {
	page := glyphMapPage{Matrices: map[string]any{
		"1": []any{0.707, 0.707, -0.707, 0.707}, "2": []any{-1.0, 0.0, 0.0, -1.0}, "3": []any{1.0, 0.0, 0.0, 1.0}, "4": []any{0.8, 0.0, 0.0, 0.8}}}
	for at, want := range []bool{true, true, false, false, false} {
		if got := page.turned(at); got != want {
			t.Errorf("glyph %d: %v", at, got)
		}
	}
}
