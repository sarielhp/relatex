package typstsource

import (
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// The ∗ marker (isBulletText's set) alone before a display is the item's marker too.
func TestStarAloneParagraphBeforeADisplayPrintsOneBullet(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1", "d1"}},
		"p1":   headTestText("p1", "∗"),
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{
			{Type: "math", Node: new("m1")},
		}},
		"m1": {ID: "m1", Type: "math", MathML: new(blockX)},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "l")
	want := "#list([$ x $ <ltd-nonumber>])"
	if got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

// A lone "-" paragraph with no display after it is the item's text, not a marker:
// bulletAlone applies only to an unordered item opening with a display.
func TestLoneDashParagraphWithoutADisplayKeepsItsText(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1", "p2"}},
		"p1":   headTestText("p1", "-"),
		"p2":   headTestText("p2", "A minus sign opens the item."),
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "l")
	if !strings.Contains(got, "\\-") || !strings.Contains(got, "A minus sign opens the item.") {
		t.Errorf("list = %q, want the lone dash kept as the item's text", got)
	}
}

// A description item's lone bullet paragraph is its term, not a list marker: the
// bullet-alone branch is for unordered items only, display or not.
func TestLoneBulletParagraphInADescriptionItemKeepsItsText(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "description_list", Children: []string{"i1"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1", "d1"}},
		"p1":   headTestText("p1", "•"),
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{
			{Type: "math", Node: new("m1")},
		}},
		"m1": {ID: "m1", Type: "math", MathML: new(blockX)},
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "l")
	if !strings.HasPrefix(got, "#list(marker: none, [•") || !strings.Contains(got, "$ x $") {
		t.Errorf("description list = %q, want the lone bullet kept before the display", got)
	}
}
