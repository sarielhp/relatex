package browser

import (
	"errors"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestSafetyOfAPage(t *testing.T) {
	page := func(changed string) string {
		text := `{"elements":[],"scripts":["preview.js"],"handlers":[],"links":["https://example.org/a","mailto:a@example.org"],"sources":[],"resources":["https://relatex.local/figs/a.png"]}`
		if key, _, found := strings.Cut(changed, ":"); found {
			from := strings.Index(text, key+":")
			to := from + strings.Index(text[from:], "]") + 1
			text = text[:from] + changed + text[to:]
		}
		return text
	}
	for changed, want := range map[string]string{
		"":                                    "",
		`"elements":["iframe"]`:               "element iframe",
		`"scripts":["preview.js","evil.js"]`:  "script evil.js",
		`"scripts":["in the page"]`:           "script in the page",
		`"handlers":["p onclick"]`:            "event handler p onclick",
		`"links":["javascript:alert(1)"]`:     "link javascript:alert(1)",
		`"sources":["img http://x.org/a"]`:    "source img http://x.org/a",
		`"resources":["https://x.org/a.png"]`: "resource https://x.org/a.png",
	} {
		if got := unsafeFinding(decoded(t, page(changed))); got != want {
			t.Errorf("%s: got %q, want %q", changed, got, want)
		}
	}
	if got := unsafeFinding(decoded(t, `{}`)); got == "" {
		t.Error("a page without lists is taken for safe")
	}
}

// A safe page's difference leaves the export; an unsafe page and a failure before the safety is known do not.
func TestOnlyASafePageMayDiffer(t *testing.T) {
	judge := func(safe bool, value any) (err error) {
		defer judged(&err, &safe)
		panic(value)
	}
	finding := stagefail.Failure{Message: "Browser changed table cells"}
	var fatal *Fatal
	var differs *Differs
	if err := judge(true, finding); !errors.As(err, &differs) || err.Error() != finding.Message {
		t.Errorf("safe: %v", err)
	}
	if err := judge(false, finding); !errors.As(err, &fatal) {
		t.Errorf("safety not known: %v", err)
	}
	if err := judge(true, unsafePage{finding}); !errors.As(err, &fatal) {
		t.Errorf("unsafe: %v", err)
	}
}
