package epub

import (
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

func TestPaintPartsLeavesBlackToTheReader(t *testing.T) {
	element := func(name, style string, children ...*pagetree.Node) *pagetree.Node {
		n := &pagetree.Node{Name: name, Children: children}
		if style != "" {
			n.SetAttr("style", style)
		}
		return n
	}
	text := func(value string) *pagetree.Node { return &pagetree.Node{Text: value} }
	a, b := element("mi", "color:var(--ink)", text("a")), element("mi", "", text("b"))
	c := element("mi", "color:var(--ink-808080)", text("c"))
	red := element("mrow", "", b, element("mo", "", text("+")))
	math := element("math", "color:var(--ink-ff0000)", a, red, c)
	painter := &painter{palette: palette{fillInks: map[string]string{"--ink-ff0000": "#ee0000"}}}
	painter.paint(element("span", "", math), "", pdfBlack)
	style := func(n *pagetree.Node) string { value, _ := n.Attr("style"); return value }
	if style(math) != "" || style(a) != "" || style(c) != "" || style(b) != "" || style(red) != "color:var(--ink-ff0000)" {
		t.Errorf("math %q a %q b %q c %q red %q", style(math), style(a), style(b), style(c), style(red))
	}
	onGround := element("math", "color:var(--ink-ff0000)", element("mi", "", text("x")))
	painter.paintParts(onGround, "ffffff")
	if style(onGround) != "color:#ee0000" {
		t.Errorf("red on white: %q", style(onGround))
	}
	painter.paintParts(onGround, "dd0000")
	if style(onGround) != "" {
		t.Errorf("red on red keeps the text's ink there: %q", style(onGround))
	}
}

// A painted cell of an array keeps its ground on a dark reading page, so its ink is stated, black too, and no element around it has one.
func TestPaintPartsStatesTheInkOfPaintedCells(t *testing.T) {
	cell := func(style, letter string) *pagetree.Node {
		n := &pagetree.Node{Name: "mtd", Children: []*pagetree.Node{{Name: "mn", Children: []*pagetree.Node{{Text: letter}}}}}
		n.SetAttr("style", style)
		return n
	}
	cyan, blue, plain := cell("background-color:#00ffff;color:#000000", "1"), cell("background-color:#000080;color:#000000", "2"), cell("text-align:center", "3")
	math := &pagetree.Node{Name: "math", Children: []*pagetree.Node{{Name: "mtr", Children: []*pagetree.Node{cyan, blue, plain}}}}
	(&painter{}).paintParts(math, "")
	for n, want := range map[*pagetree.Node]string{cyan: "background-color:#00ffff;color:#000000", blue: "background-color:#000080;color:#ffffff",
		plain: "text-align:center", math: ""} {
		if style, _ := n.Attr("style"); style != want {
			t.Errorf("%s: %q, want %q", n.Name, style, want)
		}
	}
}
