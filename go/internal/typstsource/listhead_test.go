package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
)

func headTestExporter(nodes map[string]*paperdoc.Node) *testWriter {
	e := hosted(core.DocFacts{Document: &paperdoc.Document{Root: "root", Nodes: nodes}, Nodes: nodes},
		seeded(&testWriter{}, core.LabelState{ByTarget: map[string][]string{}, Placed: map[string]string{}, Claimed: map[string]bool{}, Numbers: map[string]string{}}))
	theorems.Install(e.ctx)
	e.ctx.Theorems.BeginPass(e.ctx)
	return e
}

func headTestText(id, value string) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Children: []string{}, Content: []*paperdoc.Span{{Type: "text", Text: new(value)}}}
}

// A head TeX prints with the first label of a list that opens the theorem is the theorem's head: the theorem is a
// theorem element, its body the list without the head.
func TestAHeadInTheFirstItemOfAListIsTheTheoremsHead(t *testing.T) {
	semantics := &paperdoc.Semantics{Title: new("Assumption"), Environment: new("ass"), Counter: new("ass"), PrintedHead: new("Assumption 1.")}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"t"}},
		"t":    {ID: "t", Type: "theorem", Children: []string{"l"}, Semantics: semantics},
		"l":    {ID: "l", Type: "unordered_list", Children: []string{"i"}},
		"i":    {ID: "i", Type: "list_item", Children: []string{"p"}},
		"p":    headTestText("p", "Assumption 1. The first condition holds."),
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "t")
	if !strings.Contains(got, "The first condition holds.") || strings.Contains(got, "Assumption 1.") ||
		!strings.Contains(got, "#ass[") || !strings.Contains(got, "#list(") {
		t.Errorf("theorem = %q, want a theorem call whose list body lost the head", got)
	}
}

// A head that prints its number first keeps the printed order.
func TestAHeadPrintingItsNumberFirstKeepsThePrintedOrder(t *testing.T) {
	semantics := &paperdoc.Semantics{Title: new("Theorem"), Environment: new("theorem"), Counter: new("theorem"), PrintedHead: new("3.2. Theorem.")}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"t"}},
		"t":    {ID: "t", Type: "theorem", Children: []string{"p"}, Semantics: semantics},
		"p":    headTestText("p", "3.2. Theorem. Every bounded sequence converges."),
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "t")
	if !strings.Contains(got, `lead: "3.2."`) || !strings.Contains(got, "[Every bounded sequence converges.]") {
		t.Errorf("theorem = %q, want lead: \"3.2.\" and the body", got)
	}
}

// A theorem recorded under a longer name than its printed word (an environment's own name after "Theorem") still reads
// its printed head.
func TestARecordedNameLongerThanThePrintedWordStillReadsTheHead(t *testing.T) {
	semantics := &paperdoc.Semantics{Title: new("Theorem NoComposition"), Environment: new("thm"), Counter: new("thm"), PrintedHead: new("Theorem 3.2 (Key).")}
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"t"}},
		"t":    {ID: "t", Type: "theorem", Children: []string{"p"}, Semantics: semantics},
		"p":    headTestText("p", "Theorem 3.2 (Key). Every bounded sequence converges."),
	}
	got := renderNodeOnly(headTestExporter(nodes).ctx, core.Env{}, "t")
	if !strings.Contains(got, "title: [Key]") || !strings.Contains(got, "[Every bounded sequence converges.]") {
		t.Errorf("theorem = %q, want the head's note as the title and the body", got)
	}
}
