package core

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// depthRenderer renders a node as its id and float depth, and inline spans as their text.
type depthRenderer struct {
	Renderer // the methods no test calls
}

func (depthRenderer) Render(_ *Ctx, id string, env Env) string {
	return id + "@" + string(rune('0'+env.FloatDepth))
}

func (depthRenderer) Inline(_ *Ctx, spans []*paperdoc.Span, ownerID string, skip int, env Env) string {
	parts := []string{}
	for _, span := range spans {
		parts = append(parts, *span.Text)
	}
	return ownerID + ":" + strings.Join(parts, "")[skip:] + "@" + string(rune('0'+env.NoteDepth))
}

func facts() DocFacts {
	nodes := map[string]*paperdoc.Node{
		"a": {ID: "a", Children: []string{"b", "c"}},
		"b": {ID: "b"},
		"c": {ID: "c"},
	}
	return DocFacts{Nodes: nodes}
}

func TestRenderGoesThroughTheRenderer(t *testing.T) {
	ctx := New(facts(), depthRenderer{})
	if got := ctx.Render("a", Env{FloatDepth: 1}); got != "a@1" {
		t.Errorf("Render = %q, want the host's a@1 (the env it is given)", got)
	}
}

func TestConsumedNodesAreRememberedUntilReset(t *testing.T) {
	ctx := New(facts(), nil)
	if ctx.Consumed("b") {
		t.Fatal("b consumed before anything printed it")
	}
	ctx.Consume("b")
	if !ctx.Consumed("b") || ctx.Consumed("c") {
		t.Errorf("after Consume(b): b %v, c %v", ctx.Consumed("b"), ctx.Consumed("c"))
	}
	ctx.ResetConsumed()
	if ctx.Consumed("b") {
		t.Error("b still consumed after ResetConsumed")
	}
}

func TestInlineRendersThroughTheRenderer(t *testing.T) {
	ctx := New(facts(), depthRenderer{})
	if got := ctx.Inline([]*paperdoc.Span{{Text: new("ab")}, {Text: new("cd")}}, "p", 1, Env{NoteDepth: 2}); got != "p:bcd@2" {
		t.Fatalf("Inline = %q, want p:bcd@2 (the env it is given)", got)
	}
}
