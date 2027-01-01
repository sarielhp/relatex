package mathexport

import (
	"strings"
	"testing"
)

// TestMoveNameLimits: a name whose limits TeX moves is a movable operator on the page, and nothing else is.
func TestMoveNameLimits(t *testing.T) {
	letters := func(word, attributes string) string {
		row := "<mrow" + attributes + ">"
		for _, letter := range word {
			if letter == ' ' {
				row += `<mspace width="0.167em"/>`
			} else {
				row += `<mi mathvariant="normal">` + string(letter) + `</mi>`
			}
		}
		return row + "</mrow>"
	}
	moves := func(name string) string { return "<mo lspace='0' movablelimits='true' rspace='0'>" + name + "</mo>" }
	says := func(intent, name string) string {
		return strings.Replace(moves(name), "<mo ", "<mo intent='"+intent+"' ", 1)
	}
	limit := func(base string) string { return "<munder>" + base + "<mi>𝑎</mi></munder>" }
	cases := []struct{ name, body, want string }{
		{"a limit set under a sign", limit(`<mo lspace="0" rspace="0">∏</mo>`), limit("<mo lspace='0' movablelimits='false' rspace='0'>∏</mo>")},
		{"a sign whose limit moves", limit(`<mo lspace="0" movablelimits="true" rspace="0">∏</mo>`), limit("<mo lspace='0' movablelimits='true' rspace='0'>∏</mo>")},
		{"a limit set under a relation", limit(`<mo lspace="0" rspace="0">∼</mo>`), limit("<mo lspace='0' rspace='0'>∼</mo>")},
		{"a name", limit(letters("min", "")), limit(moves("min"))},
		{"a letter as an operator", limit(`<mi movablelimits="true">𝔼</mi>`), limit(moves("𝔼"))},
		{"a letter as a base", limit(`<mi>𝔼</mi>`), limit("<mi>𝔼</mi>")},
		{"a name of two words", limit(letters("lim sup", "")), limit(moves("lim\u2009sup"))},
		{"a name of two names", limit("<mrow>" + letters("arg", "") + `<mspace width="0.167em"/>` + letters("max", "") + "</mrow>"), limit(moves("arg\u2009max"))},
		{"two names with two spaces between them", limit("<mrow>" + letters("arg", "") + strings.Repeat(`<mspace width="0.167em"/>`, 2) + letters("max", "") + "</mrow>"), limit(moves("arg\u2009\u2009max"))},
		{"two names with \\limits", limit(`<mrow movablelimits="false">` + letters("arg", "") + letters("max", "") + "</mrow>"), "<munder><mrow><mrow><mi>arg"},
		{"limits both ways", "<munderover>" + letters("max", "") + "<mi>𝑎</mi><mi>𝑏</mi></munderover>",
			"<munderover>" + moves("max") + "<mi>𝑎</mi><mi>𝑏</mi></munderover>"},
		{"a name with \\limits", limit(letters("min", ` movablelimits="false"`)), limit("<mrow><mi>min</mi></mrow>")},
		{"a name without limits", letters("min", ""), "<mrow><mi>min</mi></mrow>"},
		{"a line over letters", "<mover>" + letters("AB", "") + "<mo>‾</mo></mover>", "<mover accent='true'><mrow><mi>AB</mi></mrow>"},
		{"a name recorded as one word", limit(`<mi mathvariant="normal">max</mi>`), limit(moves("max"))},
		{"one word with \\limits", limit(`<mi mathvariant="normal" movablelimits="false">max</mi>`), limit("<mi>max</mi>")},
		{"a line over one word", `<mover><mi mathvariant="normal">AB</mi><mo>‾</mo></mover>`, "<mover accent='true'><mi>AB</mi>"},
		{"a minus at a name", "<mover>" + letters("lim", "") + "<mo>−</mo></mover>", "<mover>" + moves("lim") + "<mrow><mo>−</mo></mrow></mover>"},
		{"a minus over a name", "<mover>" + letters("lim", ` movablelimits="false"`) + "<mo>−</mo></mover>", "<mover accent='true'><mrow><mi>lim</mi></mrow>"},
		{"a minus over a letter", "<mover><mi>𝑥</mi><mo>−</mo></mover>", "<mover accent='true'><mi>𝑥</mi>"},
		{"a bold name", limit("<mrow><mi>𝐏</mi><mi>𝐫</mi></mrow>"), limit(says("Pr", "𝐏𝐫"))},
		{"a bold name of two words", limit(`<mrow><mi>𝐚𝐫𝐠</mi><mspace width="0.167em"/><mi>𝐦𝐢𝐧</mi></mrow>`), limit(says("arg-min", "𝐚𝐫𝐠\u2009𝐦𝐢𝐧"))},
		{"a bold name with \\limits", limit(`<mrow movablelimits="false"><mi>𝐏</mi><mi>𝐫</mi></mrow>`), "<munder><mrow><mi>𝐏</mi>"},
		{"a line over bold letters", "<mover><mrow><mi>𝐀</mi><mi>𝐁</mi></mrow><mo>‾</mo></mover>", "<mover accent='true'><mrow><mi>𝐀</mi>"},
		{"letters of the formula", limit("<mrow><mi>𝑎</mi><mi>𝑏</mi></mrow>"), "<munder><mrow><mi>𝑎</mi>"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			source := `<math xmlns="http://www.w3.org/1998/Math/MathML">` + testCase.body + `</math>`
			got := ProjectFormula(ParsePaper(source), nil, nil)
			if !strings.Contains(got, testCase.want) {
				t.Errorf("\n got %s\nwant %s", got, testCase.want)
			}
		})
	}
}
