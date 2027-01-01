package markup

import (
	"regexp"
	"strings"
)

// ScriptFormula is a mark formula as a superscript of an empty base. Typst's super raises and
// shrinks text only: an equation inside it keeps the text size on the baseline (a full-size ∗
// beside a raised a, papers3/0570), so the formula takes its own script size and raise, as
// LaTeX's ${}^{*}$ prints. A formula already a script of an empty base is left as it is, and so
// is one that is only quoted text, which super raises and shrinks as text (wrapped, it would
// rise twice: probed in Typst 0.15.1). A formula wrapped in a #link(...) or #text(...) block
// (a hyperref-linked or coloured mark) keeps its wrapper and transforms the formula inside.
func ScriptFormula(rendered string) string {
	if open, inner, ok := formulaWrapper(rendered); ok {
		return open + ScriptFormula(inner) + "]"
	}
	body, ok := strings.CutPrefix(rendered, "$")
	body, closed := strings.CutSuffix(body, "$")
	body = strings.TrimSpace(body)
	if !ok || !closed || strings.HasPrefix(body, `""^`) || quotedText.MatchString(body) {
		return rendered
	}
	return `$""^(` + body + `)$`
}

// Raised is marks printed as one superscript, commas between them where they bring none of their own; open is the
// superscript's opening ("#super["). A formula that is a script itself stands beside the superscript, not in it: super
// raises and shrinks its quoted text again, to a third of its size (papers2/0297), and holds any other in a line of the
// height of a raised one, which pushes the lines of affiliations apart (papers6/1460).
func Raised(open string, marks []string) string {
	var out, run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			out.WriteString(open + run.String() + "]")
			run.Reset()
		}
	}
	for index, mark := range marks {
		if index > 0 && !strings.HasSuffix(markText(marks[index-1]), ",") && !strings.HasPrefix(markText(mark), ",") {
			run.WriteString(",")
		}
		if scripted(mark) {
			flush()
			out.WriteString(mark)
		} else {
			run.WriteString(mark)
		}
	}
	flush()
	return out.String()
}

// markText: a rendered mark without the signs of its formula.
func markText(rendered string) string { return strings.Trim(rendered, `$"^() `) }

// scripted: a formula that is a script of an empty base.
func scripted(rendered string) bool {
	if _, inner, ok := formulaWrapper(rendered); ok {
		return scripted(inner)
	}
	return strings.HasPrefix(rendered, `$""^`)
}

// formulaWrapper: a formula wrapped by the writer in a #link(...) or #text(...) content
// block: the opening through its bracket, and the content the closing bracket holds.
func formulaWrapper(rendered string) (open, inner string, ok bool) {
	if !strings.HasPrefix(rendered, "#link(") && !strings.HasPrefix(rendered, "#text(") {
		return "", "", false
	}
	closeIndex, found := wrapperArgsEnd(rendered)
	if !found || closeIndex+2 >= len(rendered) || rendered[closeIndex+1] != '[' || rendered[len(rendered)-1] != ']' {
		return "", "", false
	}
	return rendered[:closeIndex+2], rendered[closeIndex+2 : len(rendered)-1], true
}

// wrapperArgsEnd: the index of the parenthesis closing a wrapper's argument list.
func wrapperArgsEnd(rendered string) (int, bool) {
	depth := 0
	quoted, escaped := false, false
	for index := 0; index < len(rendered); index++ {
		char := rendered[index]
		if quoted {
			switch {
			case escaped:
				escaped = false
			case char == '\\':
				escaped = true
			case char == '"':
				quoted = false
			}
			continue
		}
		switch char {
		case '"':
			quoted = true
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return 0, false
			}
			if depth == 0 {
				return index, true
			}
		}
	}
	return 0, false
}

// quotedText: a formula body that is one quoted string ("1,2", "∗").
var quotedText = regexp.MustCompile(`\A"[^"]*"\z`)
