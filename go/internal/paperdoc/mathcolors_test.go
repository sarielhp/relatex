package paperdoc

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/mathml"
)

const plainSum = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi><mo>+</mo><mi>b</mi></math>`

func mathRecord(colored string) []map[string]any {
	return []map[string]any{{"kind": "math", "formula": int64(1), "mathml": plainSum, "colored": colored}}
}

const redTerm = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi><mo>+</mo><mi mathcolor="#ff0000">b</mi></math>`

func TestFormulaColorsAreReadBesideThePlainMathML(t *testing.T) {
	want := []mathml.Ink{{Path: "/math/mi[2]", Color: "#ff0000"}}
	colors, complete := decodeFormulaColors(mathRecord(redTerm), nil).of(plainSum, []int64{1})
	if !complete || !slices.Equal(colors, want) {
		t.Errorf("%v %v", colors, complete)
	}
	unread := func(painted, expected string) []map[string]any {
		return []map[string]any{{"kind": "formula", "type": "color_unread", "formula": int64(1), "painted": painted, "expected": expected}}
	}
	colors, complete = decodeFormulaColors(mathRecord(redTerm), unread("#ff0000", "#000000")).of(plainSum, []int64{1})
	if complete || !slices.Equal(colors, want) {
		t.Errorf("a lost part keeps the others: %v %v", colors, complete)
	}
	colors, complete = decodeFormulaColors(mathRecord(redTerm), unread("#000000", "#ff0000")).of(plainSum, []int64{1})
	if complete || colors != nil {
		t.Errorf("a formula painted otherwise has no colours: %v %v", colors, complete)
	}
}

func TestKeepMathColorsAndValidation(t *testing.T) {
	source := plainSum
	node := &Node{Type: "math", MathML: &source, MathColors: []mathml.Ink{{Path: "/math/mi[1]", Color: "#ff0000"}, {Path: "/math/mo[1]", Color: "#ff0000"}, {Path: "/math/mi[2]", Color: "#0000ff"}}}
	(&validation{}).checkMathColors(node, mathml.ParsePaper(source))
	if !node.KeepMathColors(func(color string) bool { return color == "#0000ff" }) ||
		!slices.Equal(node.MathColors, []mathml.Ink{{Path: "/math/mi[2]", Color: "#0000ff"}}) {
		t.Errorf("%v", node.MathColors)
	}
	if again := NodeFromMap(node.Map()); !slices.Equal(again.MathColors, node.MathColors) || len(again.Extra) != 0 {
		t.Errorf("%v %v", again.MathColors, again.Extra)
	}
	node.MathColors = []mathml.Ink{{Path: "/math/mi[3]", Color: "#0000ff"}}
	defer func() {
		if recover() == nil {
			t.Error("a colour on no element is accepted")
		}
	}()
	(&validation{}).checkMathColors(node, mathml.ParsePaper(source))
}

func TestGroundsOfCellsAreReadBesideThePlainMathML(t *testing.T) {
	const (
		open  = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>A</mi><mtable><mtr><mtd><mn>0</mn></mtd>`
		cells = `<mn>1</mn></mtd></mtr><mtr><mtd/><mtd><mn>2</mn></mtd></mtr></mtable></math>`
		plain = open + `<mtd>` + cells
	)
	records := []map[string]any{{"kind": "math", "formula": int64(1), "mathml": plain, "colored": open + `<mtd mathbackground="#00ffff">` + cells}}
	read := decodeFormulaColors(records, nil)
	grounds, complete := read.groundsOf(plain, []int64{1})
	if want := []mathml.Ink{{Path: "/math/mtable[1]/mtr[1]/mtd[2]", Color: "#00ffff"}}; !complete || !slices.Equal(grounds, want) {
		t.Errorf("%v %v", grounds, complete)
	}
	if colors, _ := read.of(plain, []int64{1}); colors != nil {
		t.Errorf("a ground is no ink: %v", colors)
	}
	if grounds, complete = read.groundsOf(plainSum, []int64{1}); complete || grounds != nil {
		t.Errorf("a formula without the cells: %v %v", grounds, complete)
	}
	source := plain
	node := &Node{Type: "math", MathML: &source}
	for path, valid := range map[string]bool{"/math/mtable[1]/mtr[2]/mtd[1]": true, "/math/mi[1]": false, "/math/mtable[1]/mtr[3]/mtd[1]": false} {
		node.MathGrounds = []mathml.Ink{{Path: path, Color: "#ff0000"}}
		got := true
		func() {
			defer func() { got = recover() == nil }()
			checkMathGrounds(node, mathml.ParsePaper(source))
		}()
		if got != valid {
			t.Errorf("%s: valid %v", path, got)
		}
	}
}
