// suite: unit
package browser

import "testing"

func noticeDocument() map[string]any {
	document := blankLinkDocument()
	document["frontmatter"] = map[string]any{"status": "source_bound", "title": "T", "authors": []any{}, "language": map[string]any{},
		"source": map[string]any{}, "links": []any{}, "decorations": []any{map[string]any{
			"page": int64(1), "source": "acmart-copyright", "text": "This work is licensed.", "links": []any{
				map[string]any{"start": int64(0), "end": int64(22), "href": "https://creativecommons.org/licenses/by/4.0"}}}}}
	return document
}

func TestANoticeLinksOnlyWhatTheDocumentRecords(t *testing.T) {
	paper := readPaper("../../..", noticeDocument())
	recorded := func(change map[string]any) []any {
		link := map[string]any{"href": "https://creativecommons.org/licenses/by/4.0", "text": "This work is licensed.",
			"rel": "noopener noreferrer", "visible": true, "foot": true, "picture": false}
		return []any{mergeMaps(link, change)}
	}
	fails := func(links, pictures []any) (failed bool) {
		defer func() { failed = recover() != nil }()
		verifyNotices(links, pictures, paper)
		return false
	}
	if fails(recorded(nil), nil) {
		t.Error("the recorded link failed")
	}
	for _, change := range []map[string]any{{"href": "https://other.org/"}, {"text": "Other words."}, {"foot": false},
		{"picture": true, "text": ""}, {"rel": nil}} {
		if !fails(recorded(change), nil) {
			t.Errorf("a link with %v passed", change)
		}
	}
	if !fails(append(recorded(nil), recorded(nil)...), nil) {
		t.Error("a second link of one record passed")
	}
	picture := map[string]any{"href": "", "alt": "x", "src": "figs/x.svg", "width": "1", "height": "1", "foot": true,
		"visible": true, "complete": true}
	if !fails(nil, []any{picture}) {
		t.Error("an unrecorded picture passed")
	}
}
