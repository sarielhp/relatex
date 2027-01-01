package core

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// The tag index keeps each display's tags and labels in order; a tag is "(…)" text or bare math; parents answer both
// forms; equation labels are remembered.
func TestTagsTagTextParentsAndEquationLabels(t *testing.T) {
	text := func(s string) *string { return &s }
	ctx := New(DocFacts{Nodes: map[string]*paperdoc.Node{"m": {ID: "m", MathML: text(`<math><mo>†</mo></math>`)}}}, nil)
	ctx.Tags.Reset()
	ctx.Tags.Add("d", "(1)", nil, []string{"a"})
	ctx.Tags.Add("d", "(2)", nil, []string{"b", "c"})
	if tags, labels := ctx.Tags.Of("d"), ctx.Tags.LabelsOf("d"); len(tags) != 2 || tags[1] != "(2)" || len(labels) != 3 {
		t.Fatalf("Tags = %v, %v", tags, labels)
	}
	if tag, ok := ctx.TagText([]*paperdoc.Span{{Type: "text", Text: text("(3a)")}}); !ok || tag != "(3a)" {
		t.Fatalf("TagText = %q, %v", tag, ok)
	}
	if _, ok := ctx.TagText([]*paperdoc.Span{{Type: "text", Text: text("words here")}}); ok {
		t.Fatal("prose read as a tag")
	}
	if tag, ok := ctx.TagText([]*paperdoc.Span{{Type: "math", Node: text("m")}}); !ok || tag != "†" {
		t.Fatalf("bare math tag = %q, %v", tag, ok)
	}
	ctx.Parents = NewParents(map[string]string{"c": "p", "p": "root"})
	if parent, ok := ctx.Parents.ID("c"); !ok || parent != "p" || ctx.Parents.Of("p") != "root" || ctx.Parents.Of("x") != "" {
		t.Fatal("parent index wrong")
	}
	children := map[string][]string{"root": {"p", "q"}, "p": {"c", "d", "c", "e"}}
	ctx.Parents = IndexTree([]string{"p", "root"}, func(id string) []string { return children[id] })
	for id, want := range map[string]string{"c": "d", "d": "c", "e": "", "p": "q", "q": "", "root": ""} {
		if got := ctx.Parents.Next(id); got != want {
			t.Errorf("behind %s stands %q, want %q", id, got, want)
		}
	}
	ctx.Labels.MarkEquation("eq")
	if !ctx.Labels.Equation("eq") || ctx.Labels.Equation("other") {
		t.Fatal("equation labels wrong")
	}
}

// Lost turns a formula loss into a placeholder and a recorded loss; other panics go on.
func TestLostRescuesOnlyFormulaLosses(t *testing.T) {
	ctx := New(DocFacts{}, nil)
	ctx.Losses.Reset()
	body := func(fail func()) (out string) {
		defer ctx.Lost("n", &out)
		fail()
		return "ok"
	}
	if got := body(func() {}); got != "ok" {
		t.Fatalf("no panic: %q", got)
	}
	if got := body(func() { panic(stagefail.Failure{Message: "no Typst form"}) }); got != `"[formula]"` {
		t.Fatalf("loss body = %q", got)
	}
	if all := ctx.Losses.All(); len(all) != 1 || all[0].Node != "n" || all[0].Reason != "no Typst form" {
		t.Fatalf("losses = %v", all)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a plain panic was swallowed")
		}
	}()
	body(func() { panic("not a loss") })
}
