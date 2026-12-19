package typstsource

import (
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// An unordered item opening with a display prints one bullet (papers2/0441): the
// model holds the item's marker as a paragraph of its own ("•" then the display),
// and that paragraph is the list's marker, not text beside it.
func TestBulletAloneParagraphBeforeADisplayPrintsOneBullet(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"l"}},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i1", "i2"}},
		"i1":   {ID: "i1", Type: "list_item", Children: []string{"p1", "d1"}},
		"i2":   {ID: "i2", Type: "list_item", Children: []string{"p2"}},
		"p1":   headTestText("p1", "•"),
		"d1": {ID: "d1", Type: "display_math", Content: []*paperdoc.Span{
			{Type: "math", Node: new("m1")},
		}},
		"m1": {ID: "m1", Type: "math", MathML: new(blockX)},
		"p2": headTestText("p2", "• A plain item follows."),
	}
	e := headTestExporter(nodes)
	e.ctx.Math = &typstmath.MathWriter{}
	got := renderNodeOnly(e.ctx, core.Env{}, "l")
	want := "#list([$ x $ <ltd-nonumber>], [A plain item follows.])"
	if got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
	if strings.Count(got, "•") != 0 {
		t.Errorf("list prints a literal bullet beside the list's own: %q", got)
	}
}
