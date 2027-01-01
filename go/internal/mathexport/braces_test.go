package mathexport

import (
	"strings"
	"testing"
)

func TestBracesAreMarksOnTheirPart(t *testing.T) {
	row := func(content string) string { return "<mtr><mtd>" + content + "</mtd></mtr>" }
	under, over := row("<mrow><mo>⏟</mo></mrow>"), row("<mstyle displaystyle='true'><mo>⏞</mo></mstyle>")
	for name, test := range map[string]struct{ source, want string }{
		"one part":           {"<mtable>" + row("<mi>a</mi>") + under + "</mtable>", "<munder accentunder='true'><mi>a</mi><mo stretchy='true'>⏟</mo></munder>"},
		"several":            {"<mtable>" + row("<mi>a</mi><mi>b</mi>") + under + "</mtable>", "<munder accentunder='true'><mrow><mi>a</mi>"},
		"over":               {"<mtable>" + over + row("<mi>a</mi>") + "</mtable>", "<mover accent='true'><mi>a</mi><mo stretchy='true'>⏞</mo></mover>"},
		"a brace on no part": {"<mtable>" + row("") + under + "</mtable>", "<mtable>"},
		"the wrong side":     {"<mtable>" + under + row("<mi>a</mi>") + "</mtable>", "<mtable>"},
		"a row more":         {"<mtable>" + row("<mi>a</mi>") + under + row("<mi>b</mi>") + "</mtable>", "<mtable>"},
		"an alignment":       {"<mtable class='align'>" + row("<mi>a</mi>") + under + "</mtable>", "<mtable class='align'>"},
	} {
		root := ParsePaper("<math xmlns=\"http://www.w3.org/1998/Math/MathML\">" + test.source + "</math>")
		markBraces(root)
		if page := root.String(); !strings.Contains(page, test.want) {
			t.Errorf("%s: no %s in %s", name, test.want, page)
		}
	}
}

// unicode-math writes a brace as a mark already, without saying that it stretches (books/0004).
func TestABareBraceIsStretched(t *testing.T) {
	for _, test := range [][3]string{{"mover", "⏞", "accent"}, {"munder", "⏟", "accentunder"}, {"mover", "⎴", "accent"},
		{"mover", "⏜", "accent"}, {"munder", "⏝", "accentunder"}} {
		source := "<math xmlns='http://www.w3.org/1998/Math/MathML'><" + test[0] + "><mi>a</mi><mo>" + test[1] + "</mo></" + test[0] + "></math>"
		page := Project(ParsePaper(source))
		if !strings.Contains(page, "<"+test[0]+" "+test[2]+"='true'>") || !strings.Contains(page, "<mo stretchy='true'") {
			t.Errorf("%s is not stretched: %s", test[1], page)
		}
	}
}
