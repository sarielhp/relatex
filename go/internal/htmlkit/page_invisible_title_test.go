package htmlkit

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"testing"
)

func TestTitleVisibility(t *testing.T) {
	for _, tc := range []struct {
		title                         string
		placeholder, realWhenRecorded bool
	}{
		{"", true, false}, {"\t ", true, false}, {"\u200b\u200c\u200d\ufeff", true, false},
		{"\u0301\u0308", true, false}, {"\u2800", true, false},
		{"Reading copy", true, true}, {"  Reading\tcopy ", true, true}, {"Untitled document", true, true},
		{"2026", false, true}, {"+", false, true}, {"می\u200cخواهم", false, true},
	} {
		if got := IsPlaceholderTitle(tc.title); got != tc.placeholder {
			t.Errorf("IsPlaceholderTitle(%q) = %v", tc.title, got)
		}
		if got := HasRealTitle(nil, tc.title); got == tc.placeholder {
			t.Errorf("HasRealTitle(nil, %q) = %v", tc.title, got)
		}
		doc := paperdoc.FromMap(map[string]any{"frontmatter": map[string]any{"title": tc.title}})
		if got := HasRealTitle(doc, tc.title); got != tc.realWhenRecorded {
			t.Errorf("HasRealTitle(matching source, %q) = %v", tc.title, got)
		}
	}
}
