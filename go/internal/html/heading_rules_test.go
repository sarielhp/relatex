package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestHideHeadingRulesMarksOnlyRuleSpans(t *testing.T) {
	got := hideHeadingRules(`<span data-kind="rule" style="x"></span><span data-kind="text">2</span><span aria-hidden="true" data-kind="rule"></span>`)
	want := `<span aria-hidden="true" data-kind="rule" style="x"></span><span data-kind="text">2</span><span aria-hidden="true" data-kind="rule"></span>`
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// A heading that is only a rule is hidden whole, so it is not left as a heading with no name.
func TestRuleOnlyHeadingStaysHidden(t *testing.T) {
	node := &paperdoc.Node{Content: []*paperdoc.Span{{Type: "rule"}}}
	content := hideHeadingRules(`<span data-kind="rule"></span>`)
	if name := headingName(node, content); !strings.Contains(name, `aria-hidden="true"`) {
		t.Errorf("rule-only heading is named %q", name)
	}
}
