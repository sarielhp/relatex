package reading

import (
	"strings"
	"testing"
)

func TestShadowCitationsCountsLinksAndAnchorsApart(t *testing.T) {
	records := noteStream(
		map[string]any{"code": "citation_link", "key": "a", "number": "1", "printed": printedField("1")},
		map[string]any{"code": "citation_link", "key": "b", "number": "2", "printed": printedField("3")},
		map[string]any{"code": "citation_link", "key": "c", "number": "2020", "printed": map[string]any{"unobserved": "author-year link text"}},
		map[string]any{"code": "bibliography_anchor", "key": "a", "number": "1", "printed": printedField("[1]")},
		map[string]any{"code": "bibliography_anchor", "key": "b", "number": "2", "printed": printedField("2.")},
		map[string]any{"code": "bibliography_anchor", "key": "c", "number": "", "printed": printedField("")},
		map[string]any{"code": "bibliography_anchor", "key": "d", "number": `\mymacro`, "printed": printedField("Zed")},
	)
	shadow, ok := citationShadowFromRecords(records)
	if !ok {
		t.Fatal("a stream with printed-0.1 is compared")
	}
	if links := shadow.Links; links.Agree != 1 || links.Disagree != 1 || links.Unobserved != 1 {
		t.Errorf("link counts %+v", links)
	}
	if anchors := shadow.Anchors; anchors.Agree != 3 || anchors.Unread != 1 || anchors.Disagree != 0 {
		t.Errorf("anchor counts %+v", anchors)
	}
	if message := shadow.Message(); !strings.Contains(message, `printed "3"`) {
		t.Errorf("message %q", message)
	}
}

func TestShadowCitationsIgnoresStreamsWithoutTheExtension(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "adapter": "external"},
		{"kind": "diagnostic", "code": "citation_link", "number": "1"}}
	if _, ok := citationShadowFromRecords(records); ok {
		t.Error("a stream without printed-0.1 is not compared")
	}
}
