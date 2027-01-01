package pdftag

import "testing"

func TestTheTextBeforeAMark(t *testing.T) {
	word, math := contentItem{Type: "text", Text: "Li"}, contentItem{Type: "math"}
	for name, row := range map[string]struct {
		items []contentItem
		text  string
		ok    bool
	}{
		"a word":         {[]contentItem{{Type: "text", Text: "Ming "}, word, math}, "Ming Li", true},
		"nothing":        {[]contentItem{math}, "", true},
		"a formula":      {[]contentItem{word, math, math}, " ", false},
		"a break before": {[]contentItem{{Type: "line_break"}, math}, " ", true},
	} {
		if text, ok := textBefore(row.items, len(row.items)-1); text != row.text || ok != row.ok {
			t.Errorf("%s: %q %v", name, text, ok)
		}
	}
}
