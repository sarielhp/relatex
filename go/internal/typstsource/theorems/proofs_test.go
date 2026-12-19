package theorems

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func styledSpan(text, shape, series string) *paperdoc.Span {
	return &paperdoc.Span{
		Type: "text",
		Text: new(text),
		Style: &paperdoc.Style{
			Shape:  new(shape),
			Series: new(series),
		},
	}
}

func renderProofForTest(t *testing.T, spans []*paperdoc.Span) string {
	t.Helper()
	lead := &paperdoc.Node{ID: "p", Type: "paragraph", Content: spans}
	emptyHead := ""
	node := &paperdoc.Node{
		ID:       "pr",
		Type:     "proof",
		Children: []string{"p"},
		Semantics: &paperdoc.Semantics{
			Kind:        new("proof"),
			PrintedHead: &emptyHead,
		},
	}
	nodes := map[string]*paperdoc.Node{"pr": node, "p": lead}
	ctx := core.New(core.DocFacts{
		Nodes:    nodes,
		Document: &paperdoc.Document{Root: "pr", Nodes: nodes},
	}, theoremInlineRenderer{})
	Install(ctx)
	theoremsOf(ctx).BeginPass(ctx)
	return Proof(ctx, core.Env{}, node)
}

// B6 (papers6/1525 IEEEtran "Proof 1:", slides/0005 Beamer "Proof (continued)."):
// a styled proof head of its own suppresses the template's "Proof." so it is not doubled.
func TestOwnProofHeadSuppressesTemplateHead(t *testing.T) {
	accepted := []struct {
		name  string
		spans []*paperdoc.Span
		want  string
	}{
		{"plain colon italic", []*paperdoc.Span{styledSpan("Proof:", "it", "m"), theoremSpan(" Body.", "n")}, "#proof(head: false)[#emph[Proof:] Body.]"},
		{"plain colon bold", []*paperdoc.Span{styledSpan("Proof:", "n", "b"), theoremSpan(" Body.", "n")}, "#proof(head: false)[#strong[Proof:] Body.]"},
		{"numbered colon italic", []*paperdoc.Span{styledSpan(" Proof 1:", "it", "m"), theoremSpan(" To compute the ratio.", "n")}, "#proof(head: false)[#emph[Proof 1:] To compute the ratio.]"},
		{"numbered colon bold", []*paperdoc.Span{styledSpan("Proof 2:", "n", "bx"), theoremSpan(" Next.", "n")}, "#proof(head: false)[#strong[Proof 2:] Next.]"},
		{"parenthesised continued bold sole", []*paperdoc.Span{styledSpan("Proof (continued).", "n", "b")}, "#proof(head: false)[#strong[Proof (continued).]]"},
		{"parenthesised continued italic colon", []*paperdoc.Span{styledSpan("Proof (continued):", "it", "m"), theoremSpan(" More.", "n")}, "#proof(head: false)[#emph[Proof (continued):] More.]"},
	}
	for _, entry := range accepted {
		t.Run(entry.name, func(t *testing.T) {
			if got := renderProofForTest(t, entry.spans); got != entry.want {
				t.Errorf("got %q, want %q", got, entry.want)
			}
		})
	}
}

func TestOwnProofHeadRefusesNonHeads(t *testing.T) {
	rejected := []struct {
		name  string
		spans []*paperdoc.Span
	}{
		{"unstyled numbered colon", []*paperdoc.Span{styledSpan("Proof 1:", "n", "m"), theoremSpan(" Body.", "n")}},
		{"unstyled parenthesised continued", []*paperdoc.Span{styledSpan("Proof (continued).", "n", "m")}},
		{"italic prose sentence", []*paperdoc.Span{styledSpan("Proof is trivial.", "it", "m")}},
		{"italic numbered stop", []*paperdoc.Span{styledSpan("Proof 1.", "it", "m"), theoremSpan(" Body.", "n")}},
		{"overlong parenthesised phrase", []*paperdoc.Span{styledSpan("Proof ("+strings.Repeat("a", 45)+").", "n", "b")}},
		{"no style", []*paperdoc.Span{{Type: "text", Text: new("Proof 1:")}}},
	}
	for _, entry := range rejected {
		t.Run(entry.name, func(t *testing.T) {
			lead := &paperdoc.Node{ID: "p", Type: "paragraph", Content: entry.spans}
			if ownProofHead(lead) {
				t.Errorf("ownProofHead(%s) = true, want false", entry.name)
			}
		})
	}
}
