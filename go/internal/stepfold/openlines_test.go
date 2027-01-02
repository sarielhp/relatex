package stepfold

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// formula makes a formula of words: a single letter or a number is a name, anything else an operator.
func formula(text string) string {
	var page strings.Builder
	page.WriteString(`<span data-kind="math"><math id="m-1">`)
	for _, sign := range strings.Fields(text) {
		tag := "mo"
		if nameLike.MatchString(sign) {
			tag = "mi"
		}
		if sign == "QUAD" {
			page.WriteString(`<mspace width="1em"></mspace>`)
			continue
		}
		page.WriteString("<" + tag + ">" + sign + "</" + tag + ">")
	}
	return page.String() + `</math></span>`
}

// shape is the lines of a formula: its start, then each step behind a bar; what is set apart behind a double one.
func shape(l lines) string {
	var all []string
	for _, part := range l.parts {
		lines := []string{words(part.start)}
		for _, step := range part.steps {
			lines = append(lines, words(step))
		}
		all = append(all, strings.Join(lines, " / "))
	}
	return strings.Join(all, " // ")
}

func TestLines(t *testing.T) {
	for _, test := range []struct {
		name, text string
		most       int
		want       string
	}{
		{"each relation begins a line", "a = b ≤ c", 26, "a / = b / ≤ c"},
		{"none inside brackets", "f ( x = y ) ≤ c", 26, "f ( x = y ) / ≤ c"},
		{"a long step breaks at a plus", "a = bbbbbbbb + cccccccc", 7, "a / = bbbbbbbb / + cccccccc"},
		{"a short rest does not", "a = bbbbbbbb + 2", 7, "a / = bbbbbbbb + 2"},
		{"not at a plus in brackets", "a = bbbbbbbb ( cccccccc + dddddddd )", 7, "a / = bbbbbbbb ( cccccccc + dddddddd )"},
		{"no relation", "aaaaaaaa + bbbbbbbb", 7, " / aaaaaaaa / + bbbbbbbb"},
		{"an arrow", "f : X → Y", 26, "f : X / → Y"},
		{"not in bars", "aaaaaaaa + | bbbbbbbb − u | ≤ c", 7, "aaaaaaaa + | bbbbbbbb − u | / ≤ c"},
		{"between two values in bars", "| a | = | b | ≤ c", 26, "| a | / = | b | / ≤ c"},
		{"a bar with an index closes nothing", "f | = g", 26, "f | / = g"},
		{"a colon goes with its sign", "a : = b", 26, "a / : = b"},
		{"a condition stays in one", "a = b where b = c = d", 26, "a / = b //  / where b = c = d"},
		{"a name is no word", "opt = red", 26, "opt / = red"},
		{"a second formula", "a = b , QUAD c = d", 26, "a / = b ,  // c / = d"},
		{"behind a semicolon", "a = b ; c = d", 26, "a / = b ; // c / = d"},
		{"a relation behind a space", "a QUAD = b", 26, "a  / = b"},
	} {
		math := pagetree.Parse(formula(test.text)).Children[0].Children[0]
		if got := shape(split(math, test.most)); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

const long = "aaaaaaaaaa = bbbbbbbbbbbbbbbb ≤ cccccccccccccc"

func TestOpen(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       int
		has        string
	}{
		{"a long formula in the text", "<p>so " + formula(long) + ", and</p>", 1, `aria-label="show formula on its own line"`},
		{"one with nothing to break", "<p>" + formula("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") + "</p>", 1, `data-lines="text"`},
		{"a short one", "<p>" + formula("a = b") + "</p>", 0, ""},
		{"in a link", `<p><a href="#x">` + formula(long) + "</a></p>", 0, ""},
		{"in a heading", "<h2>" + formula(long) + "</h2>", 0, ""},
		{"a display", `<div id="n-1" class="display_math">` + formula(long) + "</div>", 1, `data-lines="display"`},
		{"a display with nothing to break", `<div id="n-1" class="display_math">` + formula("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") + "</div>", 0, ""},
		{"a link in the formula", `<p><math id="m-2"><mrow href="#x"><mi>` + strings.Repeat("a", 40) + `</mi></mrow></math></p>`, 0, ""},
	} {
		page := "<html><head></head><body>" + test.body + "</body></html>"
		got, count, err := Open(page)
		if err != nil || count != test.want || !strings.Contains(got, test.has) || Close(got) != page {
			t.Errorf("%s: %d formulas, error %v:\n%s", test.name, count, err, got)
		}
		if script := strings.Contains(got, OpenScript); script != (test.want > 0) {
			t.Errorf("%s: loads the script: %v", test.name, script)
		}
	}
}

// TestOpenKeepsTheNumber: the equation number inside an alignment's row stands beside the lines, not in them.
func TestOpenKeepsTheNumber(t *testing.T) {
	page := `<html><head></head><body><div id="n-1" class="display_math"><math id="m-1"><mtable><mtr><mtd><mi>aaaaaaaaaaaaaaaa</mi></mtd><mtd><mo>=</mo><mi>bbbbbbbbbbbbbbb</mi><mo>≤</mo><mi>c</mi></mtd>` +
		`<mtd intent=":equation-label"><mtext>(3.2)</mtext></mtd></mtr></mtable></math></div></body></html>`
	got, count, err := Open(page)
	if err != nil || count != 1 || !strings.Contains(got, `<span data-lines-number>(3.2)</span>`) || strings.Count(got, "(3.2)") != 2 {
		t.Errorf("%d formulas, error %v:\n%s", count, err, got)
	}
}

// TestOpenAndFold: both change one page, and it comes back.
func TestOpenAndFold(t *testing.T) {
	page := `<html><head></head><body><div id="n-1" class="display_math">` + formula("A ≤ "+strings.Repeat("c", 30)+" = d < B") + "</div></body></html>"
	folded, folds, _ := Fold(page)
	both, opened, err := Open(folded)
	if err != nil || folds != 1 || opened != 1 || Unfold(Close(both)) != page {
		t.Errorf("%d folds, %d formulas, error %v:\n%s", folds, opened, err, both)
	}
}

// TestLongStart: a left side too long for its line breaks too, and loses nothing.
func TestLongStart(t *testing.T) {
	l := split(pagetree.Parse(formula("aaaaaaaaaaaaaaaaaaaa + bbbbbbbbbbbbbbbbbbbb = c")).Children[0].Children[0], longNarrowLine)
	if lines := l.parts[0].startLines(); len(lines) != 2 || words(lines[1]) != "+ bbbbbbbbbbbbbbbbbbbb" {
		t.Errorf("%d lines", len(lines))
	}
	if html := l.html(wideNarrowStart); strings.Count(html, "<mtr>") != 3 {
		t.Errorf("not three lines: %s", html)
	}
}
