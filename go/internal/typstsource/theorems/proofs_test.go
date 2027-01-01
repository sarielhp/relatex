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

// The template sets the mark the proof prints (papers3/0543, papers4/0917), and sets no second one beside it. A part
// that ends before the proof does keeps what it prints.
func TestProofSetsItsOwnEndMark(t *testing.T) {
	for body, want := range map[string]string{
		"Done. □": "#proof[Done.]",
		"Done. ■": "#proof(mark: [■])[Done.]",
		"Done. ◀": "#proof(mark: [◀])[Done.]",
		"Done. #box(width: 7.97pt, height: 7.97pt, baseline: 0pt, fill: black)": "#proof(mark: [#box(width: 7.97pt, height: 7.97pt, baseline: 0pt, fill: black)])[Done.]",
		"Done #box(width: 0.4pt, height: 7.36pt, baseline: 0pt, fill: black)":   "#proof[Done #box(width: 0.4pt, height: 7.36pt, baseline: 0pt, fill: black)]",
		"Done. $□$": "#proof(mark: [$□$])[Done.]",
	} {
		if got := proofBlock(nil, body); got != want {
			t.Errorf("proof of %q = %q, want %q", body, got, want)
		}
	}
	if got := proofBlock([]string{"qed: false"}, "Step one. □"); got != "#proof(qed: false)[Step one. □]" {
		t.Errorf("middle part = %q, want its own mark", got)
	}
}

// The line break before an end mark is the end of the body once the mark is taken away; it escaped the closing bracket (papers6/0764).
func TestNoLineBreakEndsAProof(t *testing.T) {
	if got := proofBlock(nil, `It is clear. \ `); got != "#proof[It is clear.]" {
		t.Error(got)
	}
}

// A figure that a page break set between the head of a proof and what stands before it is the first part of the proof in the document: it
// was left out, and the proof got a second head (books/0003, Figure 18.12).
func TestFloatsBeforeTheHeadOfAProof(t *testing.T) {
	part := func(kind string) *paperdoc.Node { return &paperdoc.Node{Type: kind} }
	parts := []*paperdoc.Node{part("figure_float"), part("table_float"), part("paragraph"), part("figure_float")}
	if at, rest := floatsBeforeHead(parts); at != 2 || len(rest) != 2 || rest[0].Type != "paragraph" {
		t.Errorf("%d floats before %d parts", at, len(rest))
	}
	if at, rest := floatsBeforeHead(parts[:2]); at != 0 || len(rest) != 2 {
		t.Errorf("a proof of floats alone: %d floats before %d parts", at, len(rest))
	}
}

// A figure behind the end mark of a proof stands after the proof; one before the mark stays in it.
func TestMarkedEnd(t *testing.T) {
	text, name := "As the figure shows.", "qed_open_square"
	words := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
	marked := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}, {Type: "symbol", Name: &name}}}
	figure := &paperdoc.Node{Type: "figure_float"}
	for _, tried := range []struct {
		parts []*paperdoc.Node
		end   int
	}{{[]*paperdoc.Node{marked, figure}, 1}, {[]*paperdoc.Node{words, figure}, 2}, {[]*paperdoc.Node{words, figure, marked}, 3}} {
		if end := markedEnd(tried.parts); end != tried.end {
			t.Errorf("%d parts end at %d, not at %d", len(tried.parts), end, tried.end)
		}
	}
}
