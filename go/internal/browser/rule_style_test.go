package browser

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A rule paints in its style: a solid one the text colour and no image, a dashed or dotted one a
// repeating gradient over no fill, a double one a gradient of its two lines.
func TestRuleImageFollowsTheStyle(t *testing.T) {
	cases := []struct {
		name, style, image, wantFailure string
	}{
		{"solid", "", "none", ""},
		{"solid with an image", "", "repeating-linear-gradient(90deg, red)", "Browser painted a solid rich table rule with an image (repeating-linear-gradient(90deg, red))"},
		{"dashed", "dashed", "repeating-linear-gradient(90deg, rgb(0, 0, 0) 0px)", ""},
		{"dotted", "dotted", "repeating-linear-gradient(90deg, rgb(0, 0, 0) 0px)", ""},
		{"dashed without an image", "dashed", "none", "Browser changed rich table rule style (dashed paints none)"},
		{"double", "double", "linear-gradient(180deg, rgb(0, 0, 0) 0px)", ""},
		{"double that dashes", "double", "repeating-linear-gradient(180deg, rgb(0, 0, 0) 0px)", "Browser changed rich table rule style (double paints repeating-linear-gradient(180deg, rgb(0, 0, 0) 0px))"},
		{"unknown", "wavy", "none", "Rich table rule has the unknown style wavy"},
	}
	for _, test := range cases {
		message := failure(func() { verifyRuleImage(test.image, test.style) })
		if message != test.wantFailure {
			t.Errorf("%s: %q, want %q", test.name, message, test.wantFailure)
		}
	}
}

// A styled rule paints no fill of its own; a solid one the text colour.
func TestRuleFillFollowsTheStyle(t *testing.T) {
	check := &richCheck{color: "rgb(0, 0, 0)"}
	if got := check.ruleFill(tablemodel.RuleLook{}); got != "rgb(0, 0, 0)" {
		t.Errorf("solid fill %q", got)
	}
	if got := check.ruleFill(tablemodel.RuleLook{Style: "double"}); got != "rgba(0, 0, 0, 0)" {
		t.Errorf("double fill %q", got)
	}
}
