package typstfloats

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func mathBulletListOutput(t *testing.T, items ...struct{ sym, body string }) string {
	t.Helper()
	nodes := map[string]*paperdoc.Node{}
	itemIDs := make([]string, len(items))
	for i, item := range items {
		iid := "i" + string(rune('1'+i))
		pid := "p" + string(rune('1'+i))
		itemIDs[i] = iid
		nodes[iid] = &paperdoc.Node{ID: iid, Type: "list_item", Children: []string{pid}}
		if item.sym == "" {
			nodes[pid] = listParagraph(pid, listSpanText("t"+pid, item.body))
			continue
		}
		mid := "m" + string(rune('1'+i))
		nodes[mid] = listMathNode(mid, item.sym, `<math><mo>`+item.sym+`</mo></math>`)
		nodes[pid] = listParagraph(pid, listSpanMath(mid), listSpanText("t"+pid, " "+item.body))
	}
	nodes["l"] = &paperdoc.Node{ID: "l", Type: "unordered_list", Children: itemIDs}
	ctx := core.New(core.DocFacts{Nodes: nodes}, listTestRenderer{})
	Install(ctx)
	return List(ctx, core.Env{}, nodes["l"])
}

// M19 (papers5/1480): a list whose items open with a math bullet symbol ($\ast$, $\cdot$, …)
// keeps that symbol as its marker instead of replacing it with $bullet$.
func TestMathBulletListPreservesRecordedSymbol(t *testing.T) {
	item := func(sym, body string) struct{ sym, body string } {
		return struct{ sym, body string }{sym, body}
	}
	tests := []struct {
		name  string
		items []struct{ sym, body string }
		want  string
	}{
		{"all ast", []struct{ sym, body string }{item("∗", "Set 1."), item("∗", "Set 2.")}, "#list(marker: $ast.op$, [Set 1.], [Set 2.])"},
		{"all bullet", []struct{ sym, body string }{item("•", "One."), item("•", "Two.")}, "#list(marker: $bullet$, [One.], [Two.])"},
		{"all star", []struct{ sym, body string }{item("*", "One.")}, `#list(marker: $\*$, [One.])`},
		{"all hyphen", []struct{ sym, body string }{item("-", "One.")}, `#list(marker: $"-"$, [One.])`},
		{"mixed ast and plain", []struct{ sym, body string }{item("∗", "Star."), item("", "Plain.")}, "#list(marker: none, [$ast.op$ Star.], [• Plain.])"},
		{"mixed ast and bullet", []struct{ sym, body string }{item("∗", "Star."), item("•", "Dot.")}, "#list(marker: none, [$ast.op$ Star.], [$bullet$ Dot.])"},
		{"mixed ast and explicit label", []struct{ sym, body string }{item("∗", "Star."), item("", "(C1) Label.")}, "#list(marker: none, [$ast.op$ Star.], [(C1) Label.])"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := mathBulletListOutput(t, tc.items...); got != tc.want {
				t.Errorf("list = %q, want %q", got, tc.want)
			}
		})
	}
	// Every recognized bullet symbol maps to its own Typst math marker.
	markers := map[string]string{
		"•": "$bullet$", "∗": "$ast.op$", "*": `$\*$`, "-": `$"-"$`,
		"·": "$·$", "∙": "$∙$", "◦": "$◦$", "▪": "$▪$", "–": "$–$",
	}
	for sym, want := range markers {
		if got := mathBulletMarker(sym); got != want {
			t.Errorf("mathBulletMarker(%q) = %q, want %q", sym, got, want)
		}
	}
}
