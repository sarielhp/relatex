package papersource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// block is a document block of the given type; a piece "$…" is a formula span, any other a text span.
func block(kind string, pieces ...string) *paperdoc.Node {
	content := make([]*paperdoc.Span, len(pieces))
	for index, piece := range pieces {
		if strings.HasPrefix(piece, "$") {
			n := "m" + piece[1:]
			content[index] = &paperdoc.Span{Type: "math", Node: &n}
		} else {
			p := piece
			content[index] = &paperdoc.Span{Type: "text", Text: &p}
		}
	}
	return &paperdoc.Node{Type: kind, Content: content}
}

// documentOf is a document whose BlockOrder is the given ids, in that order.
func documentOf(nodes map[string]*paperdoc.Node, ids ...string) *paperdoc.Document {
	return &paperdoc.Document{BlockOrder: ids, Nodes: nodes}
}

// The printed abstract of papers/0130 (article): set by hand after \maketitle, `\textbf{Abstract}. Hu et. al …`, in no
// role, the states X, Y and Z formulas; "Key words." and "AMS subject classifications." follow it before the first heading.
var abstract0130 = []string{"Abstract", ". Hu et. al", " [", "4", "]",
	" studied a stochastic optimal control problem for fully coupled forward-backward stochastic control systems with a " +
		"nonempty control domain. By assuming a weakly coupled condition, they established an approach to obtain the " +
		"first-order, second-order variational equations and the adjoint equations for the states", " ", "$X", ",", " ", "$Y",
	" and", " ", "$Z", " and deduced the global maximum principle. But it is well known that there are several different " +
		"conditions such as monotonicity condition, weakly coupled condition and other conditions (see", " [", "6", ",", " 8", "–",
	"10", ",", " 13", ",", " 22", ",", " 24", "]", " and the references therein) which can guarantee the existence and " +
		"uniqueness of the solution to (", "1.2", "). In this note, to overcome the limitations of assuming a specific " +
		"condition, we propose two kinds of assumptions which can guarantee that the approach developed in", " [", "4", "]",
	" is still applicable. Under these two kinds of assumptions, we obtain the global stochastic maximum principle."}

const printed0130 = "Abstract. Hu et. al [4] studied a stochastic optimal control problem for fully coupled forward-backward " +
	"stochastic control systems with a nonempty control domain. By assuming a weakly coupled condition, they established " +
	"an approach to obtain the first-order, second-order variational equations and the adjoint equations for the states " +
	frontmatter.FormulaMark + ", " + frontmatter.FormulaMark + " and " + frontmatter.FormulaMark + " and deduced the global " +
	"maximum principle. But it is well known that there are several different conditions such as monotonicity condition, " +
	"weakly coupled condition and other conditions (see [6, 8–10, 13, 22, 24] and the references therein) which can " +
	"guarantee the existence and uniqueness of the solution to (1.2). In this note, to overcome the limitations of " +
	"assuming a specific condition, we propose two kinds of assumptions which can guarantee that the approach developed in " +
	"[4] is still applicable. Under these two kinds of assumptions, we obtain the global stochastic maximum principle."

// papers/0130: the hand-set abstract is declared by its full printed text, formulas and all, and nothing after it (the
// "Key words." and "AMS subject classifications." paragraphs a label opens); a paragraph after the first heading, or one
// the label does not open, is none.
func TestAHandSetAbstractIsNamedByItsFullText(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"t": block("paragraph", " A note on the global stochastic maximum principle for fully coupled forward-backward stochastic systems"),
		"e": block("paragraph"), "d": block("paragraph", "October 18, 2026"), "a": block("paragraph", abstract0130...),
		"k": block("paragraph", "Key words", ". Backward stochastic differential equations, Nonconvex control domain."),
		"s": block("paragraph", "AMS subject classifications.", " 93E20, 60H10, 35K15"),
		"h": block("heading", "1 Introduction")}
	if got := handSetAbstract(documentOf(nodes, "t", "e", "d", "a", "k", "s", "h")); got != "; printed abstract «"+printed0130+"»" {
		t.Errorf("%q", got)
	}
	// papers/0139 (\documentstyle article): `{\uno Abstract}.We analize …` with no space after the label, the PACS line
	// read into the same paragraph: the paragraph is named whole.
	nodes["p"] = block("paragraph", "Abstract.We analize the different ways for the spontaneous breaking of the gauge symmetry, for the",
		" ", "$1", " family unification model. A new set of vacuum expectation values which solves this problem is proposed.",
		" PACS: 11.15.Ex,12.10.Dm")
	want := "; printed abstract «Abstract.We analize the different ways for the spontaneous breaking of the gauge symmetry, for the " +
		frontmatter.FormulaMark + " family unification model. A new set of vacuum expectation values which solves this problem " +
		"is proposed. PACS: 11.15.Ex,12.10.Dm»"
	if got := handSetAbstract(documentOf(nodes, "t", "e", "d", "p", "h")); got != want {
		t.Errorf("0139: %q", got)
	}
	if got := handSetAbstract(documentOf(nodes, "t", "h", "a")); got != "" {
		t.Errorf("after the first heading: %q", got)
	}
	nodes["n"] = block("paragraph", "Abstract algebra is the study of groups, rings and fields, and of the maps between them.")
	if got := handSetAbstract(documentOf(nodes, "t", "n", "h")); got != "" {
		t.Errorf("no label: %q", got)
	}
}

// papers/0130: the "Key words." and "AMS subject classifications." lines after the hand-set abstract are declared by
// their exact printed text; a paragraph no label opens, a line after the first heading and one holding a formula are not.
func TestTheFrontLinesAfterAHandSetAbstractAreDeclared(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"a": block("paragraph", abstract0130...),
		"k": block("paragraph", "Keywords", ". Backward stochastic differential equations, Nonconvex control domain."),
		"s": block("paragraph", "AMS subject classifications.", " 93E20, 60H10, 35K15"),
		"p": block("paragraph", "We thank the referees."), "f": block("paragraph", "MSC: ", "$1"),
		"h": block("heading", "1 Introduction"), "x": block("paragraph", "Keywords. After the heading.")}
	got := handSetFrontLines(documentOf(nodes, "a", "k", "p", "s", "f", "h", "x"))
	want := []string{"; printed text «Keywords. Backward stochastic differential equations, Nonconvex control domain.»",
		"; printed text «AMS subject classifications. 93E20, 60H10, 35K15»"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%q", got)
	}
	if got := handSetFrontLines(documentOf(nodes, "k", "h")); len(got) != 0 {
		t.Errorf("no abstract: %q", got)
	}
}

// An abstract of two paragraphs is named with both, also around a display formula; the paragraph a label opens and a
// heading each end it.
func TestEveryParagraphOfAHandSetAbstractIsNamed(t *testing.T) {
	first := "Abstract: We study fast algorithms for sorting large arrays on parallel machines."
	second := "We also prove lower bounds that match them up to constant factors."
	nodes := map[string]*paperdoc.Node{"a": block("paragraph", first), "b": block("paragraph", second),
		"k": block("paragraph", "Keywords: sorting, parallel algorithms"), "m": block("display_math", "$1"),
		"h": block("heading", "1 Introduction")}
	both := "; printed abstract «" + first + " " + second + "»"
	for _, order := range [][]string{{"a", "b", "h"}, {"a", "b", "k", "h"}, {"a", "b", "m", "h"}, {"a", "m", "b", "h"}} {
		if got := handSetAbstract(documentOf(nodes, order...)); got != both {
			t.Errorf("%v: %q", order, got)
		}
	}
	if got := handSetAbstract(documentOf(nodes, "a", "k", "b", "h")); got != "; printed abstract «"+first+"»" {
		t.Errorf("a label ends it: %q", got)
	}
}

// papers4/0950 (revtex4-1): `\section*{Abstract}` prints the heading "ABSTRACT", the abstract is the paragraph after it;
// papers2/0487 (\documentstyle article, `\abstract` called as a command): the label "Abstract" is a paragraph of its own,
// the abstract (formulas and all) the paragraph after it. A heading that is not the label ends the search.
func TestAnAbstractLabelAloneIsFollowedByTheAbstract(t *testing.T) {
	text := "The study of connectivity patterns in networks has brought novel insights across diverse fields ranging from " +
		"neurosciences to epidemic spreading or climate. Analyzing plankton abundance data from the Kuroshio region of the " +
		"Pacific Ocean, we find significant spatial correlations between measures of diversity and betweenness, suggesting " +
		"promise for ecological applications."
	nodes := map[string]*paperdoc.Node{
		"d": block("paragraph", "(Dated: November 22, 2026)"), "l": block("heading", "ABSTRACT"), "a": block("paragraph", text),
		"i": block("heading", "INTRODUCTION"), "p": block("paragraph", " Abstract"),
		"f": block("paragraph", " Planar commutative n-complex numbers of the form", " ", "$1",
			" are introduced in an even number n of dimensions, the variables", " ", "$2", " being real numbers.")}
	if got := handSetAbstract(documentOf(nodes, "d", "l", "a", "i")); got != "; printed abstract «"+text+"»" {
		t.Errorf("%q", got)
	}
	want := "; printed abstract «Planar commutative n-complex numbers of the form " + frontmatter.FormulaMark +
		" are introduced in an even number n of dimensions, the variables " + frontmatter.FormulaMark + " being real numbers.»"
	if got := handSetAbstract(documentOf(nodes, "d", "p", "f", "i")); got != want {
		t.Errorf("%q", got)
	}
	if got := handSetAbstract(documentOf(nodes, "d", "i", "a")); got != "" {
		t.Errorf("after another heading: %q", got)
	}
}
