package mathexport

import (
	"regexp"
	"strings"
	"testing"
)

// broken is a formula with a bar for every place where a line may end, and its margins.
func broken(source string) (shown string, margins []string) {
	root := ParsePaper(source)
	breakLines(root)
	var text strings.Builder
	for _, node := range root.Descendants() {
		if node.Name == "mi" || node.Name == "mo" || node.Name == "mn" {
			text.WriteString(tokenString(node))
			if node.Get("class") == breakClass {
				text.WriteString("¦")
			}
		}
		if style := node.Get("style"); style != "" {
			margins = append(margins, style)
		}
	}
	return text.String(), margins
}

func TestAFormulaInASentenceIsBrokenAfterItsSigns(t *testing.T) {
	binary := func(sign string) string { return "<mo lspace='0.222em' rspace='0.222em'>" + sign + "</mo>" }
	plain := func(sign string) string { return "<mo lspace='0' rspace='0' stretchy='false'>" + sign + "</mo>" }
	equal := "<mo lspace='0.278em' rspace='0.278em'>=</mo>"
	letters := func(count int) string { return strings.Repeat("<mi>x</mi>", count) }
	row := func(content string) string {
		return "<math xmlns='http://www.w3.org/1998/Math/MathML'><mrow>" + content + "</mrow></math>"
	}
	set := "<mrow>" + plain("{") + letters(24) + binary("+") + letters(24) + plain("}") + "</mrow>"
	for name, test := range map[string]struct{ source, want string }{
		"a relation and an operator": {row(letters(8) + equal + letters(8) + binary("+") + letters(2)), "xxxxxxxx=¦xxxxxxxx+¦xx"},
		"in display style":           {row("<mstyle displaystyle='true' scriptlevel='0'>" + letters(16) + equal + letters(3) + "</mstyle>"), strings.Repeat("x", 16) + "=¦xxx"},
		"a short formula":            {row(letters(3) + equal + letters(3)), "xxx=xxx"},
		"a display":                  {"<math display='block' xmlns='http://www.w3.org/1998/Math/MathML'><mrow>" + letters(16) + equal + letters(3) + "</mrow></math>", strings.Repeat("x", 16) + "=xxx"},
		"a sign before a number":     {row(letters(16) + plain("(") + plain("−") + "<mn>1</mn>" + plain(")")), strings.Repeat("x", 16) + "(−1)"},
		"no sign at the end":         {row(letters(16) + equal), strings.Repeat("x", 16) + "="},
		"brackets that grow":         {row(letters(16) + equal + "<mo stretchy='true'>(</mo>" + letters(2)), strings.Repeat("x", 16) + "=(xx"},
		"a sign of unknown space":    {row(letters(16) + equal + "<mo>≅</mo>" + letters(2)), strings.Repeat("x", 16) + "=≅xx"},
		"a long group":               {row(letters(2) + equal + set), "xx=¦{" + strings.Repeat("x", 24) + "+¦" + strings.Repeat("x", 24) + "}"},
		"a short group":              {row(letters(2) + equal + letters(9) + "<mrow>" + letters(3) + binary("+") + letters(3) + "</mrow>"), "xx=¦xxxxxxxxxxxx+xxx"},
		"a long list": {row(letters(2) + equal + letters(30) + plain(",") + letters(30)),
			"xx=¦" + strings.Repeat("x", 30) + ",¦" + strings.Repeat("x", 30)},
		"a relation of two signs":  {row(letters(8) + "<mo lspace='0.278em' rspace='0'>:</mo><mo lspace='0' rspace='0.278em'>=</mo>" + letters(8)), "xxxxxxxx:=¦xxxxxxxx"},
		"its space in the bracket": {row(letters(8) + "<mo lspace='0.278em' rspace='0'>:</mo><mo lspace='0' rspace='0'>=</mo><mo lspace='0.278em' rspace='0' stretchy='false'>(</mo>" + letters(8) + binary("+") + letters(9)), "xxxxxxxx:=(xxxxxxxx+¦xxxxxxxxx"},
		"the sign of a number":     {row(letters(16) + "<mo lspace='0.278em' rspace='0'>≤</mo><mo lspace='0.278em' rspace='0'>−</mo><mn>1</mn>"), strings.Repeat("x", 16) + "≤¦−1"},
		"a run of signs":           {row(letters(16) + strings.Repeat("<mo lspace='0.222em' rspace='0'>•</mo>", 4) + letters(1)), strings.Repeat("x", 16) + "•¦•••x"},
		"a short list":             {row(letters(8) + equal + letters(8) + plain(",") + letters(8)), "xxxxxxxx=¦xxxxxxxx,xxxxxxxx"},
	} {
		got, margins := broken(test.source)
		if got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
		if strings.Contains(got, "¦") != (len(margins) > 0) {
			t.Errorf("%s: margins %v of %s", name, margins, got)
		}
	}
}

// A matrix in a sentence lost its rows, (a b c d), where it is a piece of a broken formula itself (papers5/1307).
func TestATableAmongThePiecesHasARow(t *testing.T) {
	const table = "<mtable><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd></mtr></mtable>"
	root := ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'><mrow><mi>G</mi><mo lspace='0.278em' rspace='0.278em'>=</mo>" + table +
		strings.Repeat("<mi>x</mi>", 16) + "</mrow></math>")
	breakLines(root)
	if got := root.String(); !strings.Contains(got, "<mrow class='whole'>"+table+"</mrow>") {
		t.Errorf("the table is a piece itself: %s", got)
	}
}

func TestTheSpaceOfASignIsItsMargin(t *testing.T) {
	letters := strings.Repeat("<mi>x</mi>", 16)
	root := ParsePaper("<math xmlns='http://www.w3.org/1998/Math/MathML'><mrow>" + letters + "<mover><mo lspace='0.278em' rspace='0.278em' stretchy='false'>=</mo><mi>d</mi></mover>" +
		"<mi>y</mi><mo lspace='0.222em' rspace='0'>+</mo><mi>z</mi></mrow></math>")
	breakLines(root)
	got := regexp.MustCompile(`--before:[0-9.em]*;--after:[0-9.em]*`).FindAllString(root.String(), -1)
	if strings.Join(got, " ") != "--before:0.278em;--after:0.278em --before:0.222em;--after:0em" {
		t.Errorf("margins %v in %s", got, root)
	}
}
