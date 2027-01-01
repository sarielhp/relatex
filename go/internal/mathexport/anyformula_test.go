package mathexport

import (
	"fmt"
	"math/rand/v2"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// The signs, letters and shapes of the formulas of anyFormula.
var (
	anySigns   = strings.Fields("( ) [ ] { } ⟨ ⟩ | ∣ ∥ ‖ , ; : . ! / + − ± = ≤ ∈ ⊂ → ↦ ∼ ≈ ⋅ · ∗ ′ ⊤ ⊥ ⫫ ∘ × ⊗ ∑ ∫ ∏ ⋃ ∇ ∂ ∀ ⋯ … ˆ ¯ ˜ ⏟ \u2061 \u2062 ≔ ⊨ ⌊ ⌋ ¬ \u0338")
	anyLetters = strings.Fields("𝑎 𝑏 𝑑 𝑛 𝑥 𝑝 𝑃 𝑄 𝑁 𝑇 𝔼 ℝ 𝒩 Var log d sup Γ 𝛼 𝜎 ∞ ∅ † ∗ ℓ")
	anyShapes  = strings.Fields("msub msup msubsup munder mover munderover mfrac msqrt mroot mrow mstyle mpadded mtable")
)

// anyFormula is a row of parts drawn at random: no author typed it, but each short stretch of it, a bar with nothing behind it, a script on
// nothing, an empty cell, is one that some paper has.
func anyFormula(random *rand.Rand, depth int) string {
	var row strings.Builder
	for range random.IntN(6) {
		row.WriteString(anyPart(random, depth))
	}
	return row.String()
}

func anyPart(random *rand.Rand, depth int) string {
	pick := func(from []string) string { return from[random.IntN(len(from))] }
	switch kind := random.IntN(10); {
	case kind < 4:
		return "<mo>" + pick(anySigns) + "</mo>"
	case kind < 7:
		return "<mi>" + pick(anyLetters) + "</mi>"
	case kind < 8 || depth == 0:
		return fmt.Sprintf("<mn>%d</mn>", random.IntN(120))
	}
	shape := pick(anyShapes)
	group := func() string { return "<mrow>" + anyFormula(random, depth-1) + "</mrow>" }
	switch shape {
	case "mtable":
		return "<mtable><mtr><mtd>" + group() + "</mtd><mtd>" + group() + "</mtd></mtr><mtr><mtd>" + group() + "</mtd></mtr></mtable>"
	case "msubsup", "munderover":
		return "<" + shape + ">" + group() + group() + group() + "</" + shape + ">"
	case "msqrt", "mrow", "mstyle", "mpadded":
		return "<" + shape + ">" + anyFormula(random, depth-1) + "</" + shape + ">"
	}
	return "<" + shape + ">" + group() + group() + "</" + shape + ">"
}

// No formula stops a conversion: ⟨0, 0| did, whose bar has nothing behind it (papers2/0412).
func TestNoFormulaStopsTheConversion(t *testing.T) {
	for seed := range uint64(4) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewPCG(4, seed))
			for range 5000 {
				formula := `<math xmlns="http://www.w3.org/1998/Math/MathML">` + anyFormula(random, 1+int(seed%3)) + `</math>`
				if reason := stops(formula); reason != "" {
					t.Fatalf("%s\n%s", formula, reason)
				}
			}
		})
	}
}

// stops is why a formula ends the conversion, "" where it does not.
func stops(formula string) (reason string) {
	defer func() {
		if value := recover(); value != nil {
			reason = fmt.Sprintf("%v\n%s", value, debug.Stack())
		}
	}()
	ProjectPageMeanings(ParsePaper(formula), map[string]any{}, mathintent.Macros{}, "", nil, nil)
	AltText(ParsePaper(formula))
	EnglishAltText(ParsePaper(formula))
	NameRaisedMark(formula, "Name")
	return ""
}
