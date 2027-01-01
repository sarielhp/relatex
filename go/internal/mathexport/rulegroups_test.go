package mathexport

import (
	"strings"
	"testing"
)

// A group of inference rules that TeX broke into lines is left alone in its formula, each rule a piece of its own (books/0007); a line
// that fitted, a line of one rule and a line with something else that shows keep their box.
func TestTheRulesOfAGroupStandAlone(t *testing.T) {
	line := func(gap string, rules ...string) string {
		return `<mstyle displaystyle="true" scriptlevel="0">` + strings.Join(rules, `<mspace width="`+gap+`"/>`) + `</mstyle>`
	}
	first, second := sized("200pt", `<mi>x</mi>`), sized("180pt", `<mi>y</mi>`)
	blank := pinned("40pt", "50pt", `<mspace width="1pt" height="0pt" depth="0pt"/>`)
	group := func(width string, pieces ...string) string {
		root := ParsePaper(strings.Replace(mathOpen, "<math", `<math display="block"`, 1) + sized(width, strings.Join(pieces, "")) + `</math>`)
		wrapRules(root)
		return root.String()
	}
	wrapped := group("345pt", pinned("20pt", "50pt", line("23.9pt", first, second)), blank)
	if strings.Count(wrapped, `class='rule'`) != 2 || strings.Count(wrapped, `class='rules'`) != 1 || strings.Contains(wrapped, "345pt") {
		t.Errorf("the rules do not stand alone: %s", wrapped)
	}
	for name, kept := range map[string]string{
		"a line that fitted":   group("450pt", pinned("20pt", "50pt", line("23.9pt", first, second)), blank),
		"one rule":             group("150pt", pinned("20pt", "50pt", line("23.9pt", first)), blank),
		"a narrow space":       group("345pt", pinned("20pt", "50pt", line("4pt", first, second)), blank),
		"a second piece shown": group("345pt", pinned("20pt", "50pt", line("23.9pt", first, second)), pinned("0pt", "0pt", `<mi>z</mi>`)),
	} {
		if strings.Contains(kept, "rules") {
			t.Errorf("%s was taken for a group: %s", name, kept)
		}
	}
	paragraph := func(pieces ...string) string { // mathparpagebreakable
		root := ParsePaper(strings.Replace(mathOpen, ` display="block"`, "", 1) + line("19.9pt", pieces...) + `</math>`)
		wrapRules(root)
		return root.String()
	}
	over := func(sign string) string { return sized("200pt", `<mfrac><mi>`+sign+`</mi><mi>B</mi></mfrac>`) }
	if wrapped := paragraph(over("x"), over("y"), over("z")); strings.Count(wrapped, `class='rule'`) != 3 {
		t.Errorf("the rules of a paragraph do not stand alone: %s", wrapped)
	}
	for _, kept := range []string{paragraph(over("x"), second), paragraph(over("x")), paragraph(over("x"), over("y")+`<mo>,</mo>`)} {
		if strings.Contains(kept, "rules") {
			t.Errorf("a formula was taken for a group: %s", kept)
		}
	}
}
