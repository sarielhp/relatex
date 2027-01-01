package epub

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/pagetree"
)

// The invariant of the package's colours, checked on every visible leaf of a whole page: a leaf
// the document puts on a fill has a ground, an ink of ours stands on a ground, a ground carries an
// ink, the pair reads at 4.5:1, and on the reader's page no black, white or grey is stated.

// inherited is what a leaf takes from the elements around it; expected is the fill the document
// puts it on, read from the reading page before any colouring.
type inherited struct{ ink, ground, expected string }

// documentFill is the fill the reading page's own records put an element on, "" for none.
func documentFill(n *pagetree.Node, canvas string) string {
	if kind, _ := n.Attr("data-kind"); kind == "rule" {
		return ""
	}
	fill, _ := n.Attr("data-fill-box")
	if text, ok := n.Attr("data-fill"); ok && fill == "" {
		fill = text
	}
	style, _ := n.Attr("style")
	if match := inkOnFill.FindStringSubmatch(style); match != nil {
		fill = match[1]
	}
	if fill == canvas {
		return ""
	}
	return fill
}

var inkOnFill = regexp.MustCompile(`var\(--ink-[0-9a-f]{6}-on-([0-9a-f]{6})\)`)

// expectGrounds writes on each element of the reading page the fill its records give it; a link or
// note mark between two elements on one fill is on it too.
func expectGrounds(root *pagetree.Node, canvas string) {
	root.Walk(func(n *pagetree.Node) {
		for index, child := range n.Children {
			fill := documentFill(child, canvas)
			if fill == "" && child.Name == "a" && index > 0 && index+1 < len(n.Children) {
				if before := documentFill(n.Children[index-1], canvas); before == documentFill(n.Children[index+1], canvas) {
					fill = before
				}
			}
			if fill != "" {
				child.SetAttr("data-expect-ground", fill)
			}
		}
	})
}

type pairCheck struct {
	canvas   string
	grounded int
	failures []string
}

func (c *pairCheck) walk(n *pagetree.Node, around inherited) {
	if n.Name == "svg" || n.Name == "style" {
		return
	}
	style, _ := n.Attr("style")
	for declaration := range strings.SplitSeq(style, ";") {
		name, value, _ := strings.Cut(declaration, ":")
		switch strings.TrimSpace(name) {
		case "color":
			around.ink = strings.TrimSpace(value)
		case "background-color":
			around.ground = strings.TrimPrefix(strings.TrimSpace(value), "#")
		}
	}
	kind, _ := n.Attr("data-kind")
	if fill, ok := n.Attr("data-fill-box"); ok && kind != "rule" && fill != c.canvas {
		around.ground = fill
	}
	if expected, ok := n.Attr("data-expect-ground"); ok {
		around.expected = expected
	}
	if n.Name == "math" || hasOwnText(n) {
		c.leaf(n, around)
	}
	c.areas(n)
	if n.Name != "math" {
		for _, child := range n.Children {
			c.walk(child, around)
		}
	}
}

func (c *pairCheck) leaf(n *pagetree.Node, around inherited) {
	ink, literal := contrast.Parse(around.ink)
	text := strings.TrimSpace(visibleText(n))
	switch {
	case text == "":
	case around.ground == "" && around.expected != "":
		c.failures = append(c.failures, "the document puts on #"+around.expected+" but the page does not: "+text)
	case around.ground == "":
		if literal && slices.Max(ink[:])-slices.Min(ink[:]) <= greyRange {
			c.failures = append(c.failures, "ink "+around.ink+" without ground: "+text)
		}
	default:
		c.grounded++
		ground, _ := contrast.Parse("#" + around.ground)
		if !literal || contrast.Ratio(ink, ground) < contrast.TextRatio {
			c.failures = append(c.failures, "ink "+around.ink+" on #"+around.ground+": "+text)
		}
	}
}

// areas fails an area fill painted in a cell that holds text.
func (c *pairCheck) areas(n *pagetree.Node) {
	if n.Name != "td" && n.Name != "th" || strings.TrimSpace(visibleText(n)) == "" {
		return
	}
	n.Walk(func(area *pagetree.Node) {
		_, filled := area.Attr("data-area-fill")
		if _, outlined := area.Attr("data-area-outline"); filled && !outlined {
			c.failures = append(c.failures, "area fill behind a cell: "+visibleText(n))
		}
	})
}

// checkPackagePage returns the check of the package page made from a reading page.
func checkPackagePage(source string) *pairCheck {
	page := pagetree.Parse(source)
	check := &pairCheck{canvas: authorColours(page.TextContent()).canvas}
	expectGrounds(page, check.canvas)
	sheet := preparePage(pagetree.HTML(page))
	check.walk(sheet.body, inherited{})
	return check
}

func TestEveryLeafOfAColouredPagePairsInkAndGround(t *testing.T) {
	for _, name := range []string{"testdata/grounds_article.html", "testdata/grounds_beamer.html"} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		check := checkPackagePage(string(source))
		if check.grounded == 0 {
			t.Errorf("%s: no leaf on a ground", name)
		}
		for _, failure := range check.failures {
			t.Errorf("%s: %s", name, failure)
		}
	}
}
