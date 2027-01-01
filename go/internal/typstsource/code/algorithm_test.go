package code

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A label whose place is the rule above an algorithm has no other paragraph to stand at: a link to it was plain text (papers2/0476).
func TestALabelAtTheRuleAboveAnAlgorithm(t *testing.T) {
	width, height, depth := int64(6553600), int64(52429), int64(0)
	rule := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Labels = core.NewLabels(core.LabelState{Names: map[string]string{"alg": "alg:main"}, Placed: map[string]string{},
		ByTarget: map[string][]string{"n-rule": {"alg"}}})
	segments := paragraphSegments(&paperdoc.Node{ID: "n-rule", Type: "paragraph", Content: []*paperdoc.Span{rule}}, width)
	if len(segments) != 1 {
		t.Fatalf("%d segments, want 1", len(segments))
	}
	want := "#metadata(none) <alg:main> #line(length: 100%, stroke: 0.8pt)"
	if got := algorithmSegmentLine(ctx, core.Env{}, segments[0], 0, false, nil); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
