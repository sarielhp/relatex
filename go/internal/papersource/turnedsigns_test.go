package papersource

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/confusables"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestASignTurnedAloneInTheText(t *testing.T) {
	twoLeft := []int64{0, -900000, -900000}
	twoRight, below := []int64{0, 900000, 900000}, []int64{0, 0, 900000}
	turn, other := []any{0.70709, 0.70709, -0.70709, 0.70709}, []any{0.0, 1.0, -1.0, 0.0}
	half, below0 := []any{-1.0, 0.0, 0.0, -1.0}, []int64{0, 0, 0}
	for name, one := range map[string]struct {
		matrices map[string]any
		want     string
		dx, dy   []int64
	}{
		"alone":                      {map[string]any{"2": turn}, "◆", nil, nil},
		"beside another turn":        {map[string]any{"2": turn, "3": other}, "◆", nil, nil},
		"with its neighbour":         {map[string]any{"1": turn, "2": turn}, "", nil, nil},
		"side by side":               {map[string]any{"1": turn, "2": turn, "3": turn}, "◆", twoRight, []int64{0, 0, 0}},
		"along the turned line":      {map[string]any{"1": turn, "2": turn}, "", twoRight, []int64{0, -900000, 0}},
		"upside down":                {map[string]any{"2": half, "3": half}, "", twoLeft, []int64{0, 0, 0}},
		"a column":                   {map[string]any{"2": turn, "3": turn}, "", below, []int64{0, 0, 900000}},
		"upside down, down the page": {map[string]any{"2": half, "3": half}, "■", []int64{0, 0, -600000}, []int64{0, 0, 900000}},
		"upside down, a new line":    {map[string]any{"2": half, "3": half}, "", []int64{0, 0, 600000}, []int64{0, 0, -900000}},
		"a quarter, down the page":   {map[string]any{"2": other, "3": other}, "■", below0, below},
		"a quarter, a new line":      {map[string]any{"2": other, "3": other}, "", below, []int64{0, 0, 900000}},
		"mirrored":                   {map[string]any{"2": []any{-1.0, 0.0, 0.0, 1.0}}, "", nil, nil},
		"upright":                    {nil, "", nil, nil},
		"between two signs":          {map[string]any{"2": []any{0.86603, 0.5, -0.5, 0.86603}}, "", nil, nil},
		"larger and not moved":       {map[string]any{"2": []any{1.5, 0.0, 0.0, 1.5}}, "", nil, nil},
	} {
		page, got := glyphMapPage{Matrices: one.matrices}, ""
		page.Glyphs.DX, page.Glyphs.DY = one.dx, one.dy
		if part, ok := page.turnedAlone(1); ok {
			got, _ = confusables.OnTurnedRing("■", part)
		}
		if got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}

func TestOnlyAFormulaOfTheSignItselfIsTurned(t *testing.T) {
	const math = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mi>◼</mi></mrow></math>`
	for source, want := range map[string]string{
		math:                               strings.Replace(math, "◼", "◆", 1),
		strings.Replace(math, "◼", "◆", 1): strings.Replace(math, "◼", "◆", 1),
		strings.Replace(math, "◼", "◼◼", 1):                strings.Replace(math, "◼", "◼◼", 1),
		strings.Replace(math, "<mi>", "<mi>x</mi><mi>", 1): strings.Replace(math, "<mi>", "<mi>x</mi><mi>", 1),
	} {
		node := &paperdoc.Node{MathML: new(source)}
		turnFormula(node, "■", "◆")
		if strings.ReplaceAll(*node.MathML, "math:", "") != want && *node.MathML != want {
			t.Errorf("%s: %s", source, *node.MathML)
		}
	}
}

// The collector turns the signs inside a formula by the same rings.
func TestTheRingsAreTheCollectors(t *testing.T) {
	source, err := os.ReadFile("../../../tex/relatex-external-boxes.lua")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?s)for ring in \('(.*?)'\s*\.\. '(.*?)'\)`).FindSubmatch(source)
	if found == nil || strings.Join(confusables.TurnedRings, " ") != string(found[1])+string(found[2]) {
		t.Errorf("%s", found)
	}
}
