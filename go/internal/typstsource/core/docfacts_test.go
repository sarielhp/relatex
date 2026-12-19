package core

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestNodeOfAMissingIDIsALookupFailure(t *testing.T) {
	ctx := New(facts(), depthRenderer{})
	defer func() {
		failure, ok := recover().(stagefail.Failure)
		if !ok || !failure.Lookup || failure.Message != `key not found: "zz"` {
			t.Fatalf("recovered %#v, want a lookup failure for zz", failure)
		}
	}()
	ctx.Node("zz")
}

func TestWalkAndSortedIDsFollowTheDocument(t *testing.T) {
	ctx := New(facts(), depthRenderer{})
	visited := []string{}
	ctx.Walk("a", func(node *paperdoc.Node) { visited = append(visited, node.ID) })
	if got := strings.Join(visited, ","); got != "a,b,c" {
		t.Fatalf("walk = %s, want a,b,c", got)
	}
	if got := strings.Join(ctx.SortedIDs(), ","); got != "a,b,c" {
		t.Fatalf("sorted ids = %s, want a,b,c", got)
	}
}

func TestLabelNumberReadsThePrintedNumber(t *testing.T) {
	doc := &paperdoc.Document{Labels: map[string]*paperdoc.Label{"eq:a": {Number: new("15a")}, "": {Number: new("3")}}}
	ctx := New(DocFacts{Document: doc}, depthRenderer{})
	if got := ctx.LabelNumber("eq:a"); got != "15a" {
		t.Fatalf("LabelNumber(eq:a) = %q, want 15a", got)
	}
	if got := ctx.LabelNumber(UnnamedLabel); got != "3" {
		t.Fatalf("LabelNumber(unnamed) = %q, want 3", got)
	}
	if got := ctx.LabelNumber("none"); got != "" {
		t.Fatalf("LabelNumber(none) = %q, want empty", got)
	}
	if got := New(DocFacts{}, depthRenderer{}).LabelNumber("x"); got != "" {
		t.Fatalf("LabelNumber without a document = %q, want empty", got)
	}
}

func TestChildNodesAreTheChildrenInOrder(t *testing.T) {
	ctx := New(facts(), depthRenderer{})
	ids := []string{}
	for _, child := range ctx.ChildNodes(ctx.Node("a")) {
		ids = append(ids, child.ID)
	}
	if got := strings.Join(ids, ","); got != "b,c" {
		t.Fatalf("children = %s, want b,c", got)
	}
}
