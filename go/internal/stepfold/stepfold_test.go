package stepfold

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// math writes a formula from words: one letter or more is a name (a is a long one), "text:…" words, a number a number, "gap" a quad, "thin" a small space,
// "mi:…" a sign set as a name, "up:S:T" and "over:S:T" a sign with T as exponent or above it, "group:A,B" and "brace:A,B" a group, all else an operator.
func math(source string) string {
	var out strings.Builder
	for word := range strings.FieldsSeq(source) {
		name, text := "mo", word
		parts := strings.Split(word, ":")
		switch {
		case word == "gap":
			out.WriteString(`<mspace width="11.955600pt"></mspace>`)
			continue
		case word == "a":
			name, text = "mi", strings.Repeat("a", leastHiddenInOneRow)
		case word == "thin":
			out.WriteString(`<mspace width="2.989200pt"></mspace>`)
			continue
		case parts[0] == "group":
			out.WriteString("<mrow>" + math(strings.ReplaceAll(parts[1], ",", " ")) + "</mrow>")
			continue
		case parts[0] == "brace":
			out.WriteString("<munder><mrow>" + math(strings.ReplaceAll(parts[1], ",", " ")) + "</mrow><mo>⏟</mo></munder>")
			continue
		case len(parts) == 3 && (parts[0] == "up" || parts[0] == "over"):
			name = map[string]string{"up": "msup", "over": "mover"}[parts[0]]
			fmt.Fprintf(&out, "<%s><mo>%s</mo><mtext>%s</mtext></%s>", name, strings.ReplaceAll(parts[1], ">", "&gt;"), parts[2], name)
			continue
		case strings.HasPrefix(word, "mi:"):
			name, text = "mi", word[len("mi:"):]
		case strings.HasPrefix(word, "text:"):
			name, text = "mtext", strings.ReplaceAll(word[len("text:"):], "_", " ")
		case word[0] >= '0' && word[0] <= '9':
			name = "mn"
		case word[0] >= 'A' && word[0] <= 'Z' || word[0] >= 'a' && word[0] <= 'z':
			name = "mi"
		}
		out.WriteString(pagetree.HTML(&pagetree.Node{Name: name, Children: []*pagetree.Node{{Text: text}}}))
	}
	return out.String()
}

// pageOf is a page with an alignment of those rows; with one row, a display of its own.
func pageOf(rows ...string) string {
	var out strings.Builder
	out.WriteString("<!DOCTYPE html>\n<html><head><title>x</title></head><body><main><p>So &amp; so</p>")
	for i, r := range rows {
		mark, number, body := "", "", r
		if len(rows) > 1 {
			mark = ` data-aligned-row style="--left:1em"`
		}
		if before, after, found := strings.Cut(r, "#"); found {
			body, number = before, `<span data-kind="text">`+after+`</span>`
		}
		fmt.Fprintf(&out, `<div id="n-%d" class="display_math"%s><span data-kind="math"><math id="m-%d"><semantics><mrow>%s</mrow><annotation encoding="application/x-tex">a \le b</annotation></semantics></math></span>%s</div>`,
			i, mark, i, math(body), number)
	}
	return out.String() + "<p>end</p></main></body></html>\n"
}

// gistOf is the short form the page shows, its words without tags; "" when nothing is folded.
func gistOf(t *testing.T, page string) string {
	t.Helper()
	folded, count, err := Fold(page)
	if err != nil {
		t.Fatal(err)
	}
	if Unfold(folded) != page {
		t.Errorf("unfolded, the page is\n%s", Unfold(folded))
	}
	var gists []string
	pagetree.Parse(folded).Walk(func(n *pagetree.Node) {
		if _, ok := n.Attr("data-steps-gist"); ok {
			var words []string
			n.Walk(func(token *pagetree.Node) {
				if token.Name != "mspace" && token.Name != "mrow" && token.Name != "math" && token.Name != "div" {
					words = append(words, token.TextContent())
				}
			})
			gists = append(gists, strings.Join(words, " "))
		}
	})
	if len(gists) != count {
		t.Errorf("%d derivations counted, %d on the page", count, len(gists))
	}
	return strings.Join(gists, " | ")
}

func TestStrongestRelation(t *testing.T) {
	for signs, want := range map[string]string{
		"≤ = = = < ≤ =": "<", // the author's example
		"= = =":         "=",
		"= ≤ = ≤":       "≤",
		"≥ > =":         ">",
		"≤ < ≪":         "≪",
		"= ⊆ ⊊ =":       "⊊",
		"⇒ ⇔ ⇒":         "⇒",
		"⇔ ⇔ ⇔":         "⇔",
		"⇔ ⇔ ⇒":         "⇒",
		"= ≈ =":         "≈",
		"≤ = ≥":         "",
		"≈ ≈ =":         "",
		"≈ ≤ =":         "",
		"< ≺ =":         "",
		"⇒ = ⇒":         "",
		"∈ = =":         "",
	} {
		if got := combine(strings.Fields(signs)); got != want {
			t.Errorf("%s gives %q, want %q", signs, got, want)
		}
	}
}

func TestShortForms(t *testing.T) {
	for _, c := range []struct {
		about, want string
		rows        []string
	}{
		{"the author's example", "A < B .", []string{"A ≤ a", "= d", "= e", "= f < g", "≤ h = B ."}},
		{"one line", "x ≤ w", []string{"x = a ≤ z = w"}},
		{"two steps are short enough", "", []string{"x = a", "≤ z"}},
		{"a line that was too long", "x = d + e", []string{"x = a", "= b", "= d", "+ e"}},
		{"a line that ends with a plus", "x = d + e f", []string{"x = a", "= b", "= d +", "e f"}},
		{"a side that goes on without an operator", "", []string{"x = a", "= b", "= d", "e f"}},
		{"two derivations under one another", "x = c | y < r", []string{"x = a", "= b", "= c", "y = a", "= q", "< r"}},
		{"reasons stay with their steps", "x < c", []string{"x ≤ a text:(by_Lemma_3)", "= b text:since_a_=_b", "< c text:because_c_is_positive"}},
		{"a reason in brackets of its own", "x ≤ c", []string{"x = a", "= b", "≤ c [ text:since N ⊆ T ]"}},
		{"a condition stays", "x = c text:for_all_ i", []string{"x = a", "= b", "= c text:for_all_ i"}},
		{"another formula behind a comma", "", []string{"x = a = b , y = c"}},
		{"another formula behind a word", "", []string{"x = a text:and y = c = d"}},
		{"and, set as a name", "", []string{"x = a and y = c = d"}},
		{"a word before the first relation", "", []string{"3 ∤ x text:and y = a", "= b", "= c"}},
		{"a comma behind the end", "x = c ,", []string{"x = a", "= b", "= c ,"}},
		{"a relation in a bracket", "P ( v ≤ r ) < c", []string{"P ( v ≤ r ) ≤ a", "= b", "< c"}},
		{"a bracket over two lines", "", []string{"x = f ( a", "= b )", "= c", "= d"}},
		{"a quantifier", "", []string{"∀ c > a ∀ d ≥ 0 = e"}},
		{"what is bounded stands in the middle", "", []string{"0 < x ≤ a", "≤ b"}},
		{"dots for a side", "", []string{"x < a < ⋯ < c"}},
		{"both directions", "", []string{"x ≤ a", "= b", "≥ c"}},
		{"back to the start", "", []string{"x = a", "= b", "= x ."}},
		{"no start", "", []string{"= a", "= b", "= c"}},
		{"the number of its row", "x = c", []string{"x = a", "= b", "= c#(7)"}},
		{"two formulas a wide space apart", "", []string{"x = a gap y = b gap z = c"}},
		{"two formulas in the cells of a row", "", []string{"x = a", "= b gap y = b", "= c"}},
		{"a condition a wide space apart", "", []string{"x ≤ a", "≤ b", "≤ c gap 1 ≤ k ≤ d"}},
		{"a wide space before the relation and behind it", "x ≤ c", []string{"x gap = gap a", "= b", "≤ gap c"}},
		{"angle brackets set with < and >", "", []string{"x ≤ a < v up:>:b w", "≤ b", "≤ c"}},
		{"an open bar", "", []string{"x = a", "= | b", "= c"}},
		{"closed bars", "‖ x ‖ = c", []string{"‖ x ‖ = a", "= ‖ b ‖", "= c"}},
		{"a relation that is not known", "", []string{"x = a ≠ b", "= c = d"}},
		{"membership", "", []string{"x = y ∈ a", "= b = c"}},
		{"membership at the end", "", []string{"x = a", "= b", "= y ∈ S"}},
		{"logic", "", []string{"x = a ∧ y = c = d"}},
		{"a colon", "", []string{"x = b : y = a = 0"}},
		{"a relation with an index", "", []string{"x = a", "up:≤:P b", "= c = d"}},
		{"equal in distribution", "", []string{"x = a", "over:=:d b", "= c = d"}},
		{"a label over the relation", "x ≤ d", []string{"x = a", "over:≤:(13) b", "= c = d"}},
		{"a congruence", "x ≡ d", []string{"x ≡ a", "= c", "≡ d"}},
		{"a congruence and sizes", "", []string{"x ≡ a", "≤ c", "= d"}},
		{"a side goes on behind a reason", "", []string{"x = a", "= b", "≤ c + d text:(by_Lemma_3)", "+ e"}},
		{"a side goes on and has its own relation", "x ≤ f", []string{"x = a", "= b", "= c + d", "+ e ≤ f"}},
		{"a minus may begin a formula", "", []string{"x = a", "= b", "= c", "− y = a = e"}},
		{"a start over two lines", "", []string{"x", "+ y = a", "= d", "= e"}},
		{"a relation set as a name", "x ≤ d", []string{"x = a mi:≤ b", "= c = d"}},
		{"brackets in words", "", []string{"x ≤ a", "≤ b", "≤ n text:),"}},
		{"a short list", "", []string{"p > q > r > y"}},
		{"a quad of small spaces", "", []string{"x = b thin thin thin thin c = a", "= d"}},
		{"small spaces", "x = d", []string{"x = b thin c", "= a", "= d"}},
		{"a relation between two brackets of a group", "x ≥ d", []string{"x = a", "= group:(,b,),≥,D,(,c,)", "= d"}},
		{"a relation between bars of a group", "x ≥ d", []string{"x = a", "= group:|,b,|,≥,|,c,|", "= d"}},
		{"a relation in a group of its own", "x = D ( v ≥ c )", []string{"x = a", "= b", "= D group:(,v,≥,c,)"}},
		{"a relation over a brace", "", []string{"x = a", "= brace:b,≥,c", "= d"}},
		{"both ends are bounds", "", []string{"1 − y ≤ a", "≤ b", "≤ 1"}},
		{"a bound at the end", "x ≤ 1", []string{"x ≤ a", "≤ b", "≤ 1"}},
		{"a bracket behind a reason", "", []string{"x = a", "= b", "≤ c text:by_Lemma_3", "( d + e )"}},
		{"a bracket with a relation below", "", []string{"x = a", "= b", "= c", "( d + e ) ≤ f"}},
		{"a condition in a reason between", "", []string{"x = a", "= b text:by_taking_n_large", "≤ c"}},
		{"a list of names", "", []string{"x = a = b = a = 0"}},
		{"infinity at the start", "", []string{"− ∞ < a", "< b", "< ∞"}},
		{"a condition in the reason", "x ≤ c text:by Lemma 3, for large n", []string{"x ≤ a", "≤ b", "≤ c text:by_Lemma_3,_for_large_n"}},
		{"as long as", "x ≤ c text:as long as n is large", []string{"x ≤ a", "≤ b", "≤ c text:as_long_as_n_is_large"}},
		{"a condition on a step between", "", []string{"x ≤ a", "≤ b text:if_n_is_large", "≤ c"}},
		{"i.e.", "", []string{"x = a = c text:_i.e._ y = e"}},
		{"=:", "x ≤ c", []string{"x = : a", "= b", "≤ c"}},
		{"≤:", "", []string{"x = a", "= b", "≤ : c"}},
		{"a half", "x = 0 . 5", []string{"x = a", "= b", "= 0 . 5"}},
		{"two numbers", "", []string{"x = a#(6)", "= b", "= c#(7)"}},
	} {
		if got := gistOf(t, pageOf(c.rows...)); strings.Join(strings.Fields(got), " ") != strings.NewReplacer("text:for_all_", "for all", "text:", "").Replace(c.want) {
			t.Errorf("%s: got %q, want %q", c.about, got, c.want)
		}
	}
}

// TestFoldedPage: the steps stand unchanged in the fold, ids stay single, and a page without derivations is returned as it is.
func TestFoldedPage(t *testing.T) {
	page := pageOf("x = a", "= b", "< c#(7)")
	folded, _, err := Fold(page)
	if err != nil {
		t.Fatal(err)
	}
	from, to := strings.Index(page, `<div id="n-0"`), strings.Index(page, "<p>end")
	if !strings.Contains(folded, page[from:to]+endMark) {
		t.Error("the steps are not as they were")
	}
	for _, once := range []string{` id="n-0"`, ` id="m-0"`, "<details", "<style data-steps>", "<span data-steps-number>(7)</span>", ">3 steps<", "</math></div><span data-steps-number>(7)</span><details data-steps-over=\"\"><summary>"} {
		if strings.Count(folded, once) != 1 {
			t.Errorf("%s stands %d times on the page", once, strings.Count(folded, once))
		}
	}
	if plainPage := pageOf("x = a"); func() string { same, _, _ := Fold(plainPage); return same }() != plainPage {
		t.Error("a page without derivations changed")
	}
}

// TestGoesOnWithAnotherAlignment: a derivation that goes on in the next display, aligned another way, would end too early.
func TestGoesOnWithAnotherAlignment(t *testing.T) {
	page := pageOf("x = a", "= b", "= c", "≤ d")
	if gistOf(t, page) == "" {
		t.Fatal("the derivation does not fold at all")
	}
	at := strings.LastIndex(page, "--left:1em")
	if got := gistOf(t, page[:at]+"--left:2em"+page[at+len("--left:1em"):]); got != "" {
		t.Errorf("folded as %q", got)
	}
	at = strings.LastIndex(page, "<div")
	next := page[:at] + `<hr role="doc-pagebreak">` + page[at:]
	if got := gistOf(t, next); got != "" {
		t.Errorf("before the end of a page, folded as %q", got)
	}
}
