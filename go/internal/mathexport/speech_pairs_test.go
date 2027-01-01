package mathexport

import (
	"strings"
	"testing"
)

// spelled is a formula with one element for each character or word of text, the comma with the spaces the collector
// writes: a number, a letter or an operator, "S_" and "x_" a letter with a subscript.
func spelled(text string) string {
	var formula strings.Builder
	for _, word := range strings.Fields(text) {
		switch {
		case word == ",":
			formula.WriteString(`<mo lspace="0em" rspace="0.17em">,</mo>`)
		case strings.HasSuffix(word, "_"):
			formula.WriteString(`<msub><mi>` + strings.TrimSuffix(word, "_") + `</mi><mn>1</mn></msub>`)
		case strings.ContainsAny(word, "0123456789"):
			formula.WriteString(`<mn>` + word + `</mn>`)
		case strings.ContainsAny(word, "()[]{}=∈⊂∪∩×≤+−∞∑"):
			formula.WriteString(`<mo>` + word + `</mo>`)
		case word == "for":
			formula.WriteString(`<mtext>for </mtext>`)
		default:
			formula.WriteString(`<mi>` + word + `</mi>`)
		}
	}
	return `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + formula.String() + `</mrow></math>`
}

const pairMark = `form='prefix'`

// TestPairsThatAreNoIntervals: each of these MathCAT hears as an open interval without the mark.
func TestPairsThatAreNoIntervals(t *testing.T) {
	for _, text := range []string{
		"G = ( V , E )", "𝒢 = ( 𝒱 , ℰ )", "S_ = ( X , R_ )", "( x , y ) ∈ R", "for ( x , y ) ∈ R", "( 0 , 1 ) ∈ R",
		"( x , y ) = ( 0 , 1 )", "p = ( 0 , 1 )", "p_ = ( 0 , w )", "( a , b ) = 1", "( a , b ) = − 1", "( a , b ) = d", "1 = ( a , b )",
		"∑ ( u , v ) ∈ E", "f = ( 0 , 1 ) ∈ R",
		"U = ( 0 , 1 )", "( x , y ) ≤ 1", "I = ( G , k )", "[ a , b ] = 0", "d = [ a , b ]", "[ a , b ] ∈ R", "[ G , G ] ⊂ H", "x ∈ [ G , G ]", "( 0 , 1 ) = f ( A )", "f ( A ) = ( 0 , 1 )", "p = ( x , [ y , z ] )",
	} {
		if page, embedded := ProjectPageTyped(ParsePaper(spelled(text)), "", "", nil), Embedded(spelled(text)); !strings.Contains(page, pairMark) ||
			!strings.Contains(embedded, pairMark) {
			t.Errorf("%s is not marked:\n%s\n%s", text, page, embedded)
		}
	}
}

// TestPairsThatStay: intervals, pairs that can be one, and what no voice takes for one.
func TestPairsThatStay(t *testing.T) {
	for _, text := range []string{
		"x ∈ ( 0 , 1 )", "( 0 , ∞ )", "( − ∞ , b ) = d", "x = ( 0 , ∞ )", "] a , b [ = d", "[ a , b ) = d", "( a , b ] = d", "[ s , b ] ∪ [ c , d ]",
		"I = ( a , b )", "J_ = ( 0 , t )", "I = [ a , b ]", "S = [ − π , π ]", "[ a , b ]", "( a , b ) ⊂ R", "( a , b ) ∪ ( c , d ) = 1", "( a , b ) × ( c , d ) = 1",
		"L ( 0 , 1 ) = d", "L_ ( 0 , 1 ) = d", "x ∈ ( 0 , 1 ) ∪ ( 1 , 2 )", "( 0 , 1 ) = I",
		"( x , y )", "p = ( x , y , z )", "p = ( x )", "p = ( , y )", "p = ( x , [ a , b ] )", "p = { x , y }",
	} {
		if page, embedded := ProjectPageTyped(ParsePaper(spelled(text)), "", "", nil), Embedded(spelled(text)); strings.Contains(page+embedded, pairMark) {
			t.Errorf("%s is marked:\n%s\n%s", text, page, embedded)
		}
	}
}

// TestPairCommaKeepsItsSpaces: a comma without spaces of its own takes them from its form, so it is left alone.
func TestPairCommaKeepsItsSpaces(t *testing.T) {
	bare := strings.ReplaceAll(spelled("p = ( x , y )"), ` rspace="0.17em"`, "")
	if got := Embedded(bare); got != bare {
		t.Errorf("a comma without its own spaces is marked: %s", got)
	}
	inRow := strings.Replace(spelled("p = ( x , y )"), `<mo>(</mo>`, `<mrow><mspace width="0pt"/><mo>(</mo></mrow><mrow>`, 1)
	inRow = strings.Replace(inRow, `<mo>)</mo>`, `</mrow><mo>)</mo>`, 1)
	if got := Embedded(inRow); !strings.Contains(got, pairMark) {
		t.Errorf("a pair in a row of its own is not marked: %s", got)
	}
}
