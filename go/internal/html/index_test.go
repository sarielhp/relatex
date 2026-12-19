package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestIndexPlanBoundsChecksSpanIndex(t *testing.T) {
	docMap := map[string]any{
		"nodes": map[string]any{
			"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "alpha"}}},
		},
		"index": map[string]any{
			"entries": []any{
				map[string]any{"id": "e1", "block": "p1", "span": int64(99), "page": "1"},
				map[string]any{"id": "e2", "block": "p1", "span": int64(-1), "page": "1"},
			},
		},
	}
	plan := newIndexPlan(testDoc(docMap), docMap)
	if plan == nil {
		t.Fatal("expected non-nil plan")
	}
}

func TestIndexLinkSpanBoundsChecksOffsets(t *testing.T) {
	span := testSpan(map[string]any{"type": "text", "text": "12, 34"})
	paper := testPaper(nil, nil)
	paper.indexes = &indexPlan{
		anchors: map[*paperdoc.Span][]map[string]any{},
		links: map[*paperdoc.Span][]map[string]any{
			span: {
				{"start": int64(0), "text": "12", "anchor": "a1"},
				{"start": int64(1), "text": "2", "anchor": "overlap"},
				{"start": int64(50), "text": "99", "anchor": "past-end"},
				{"start": int64(4), "text": "345678", "anchor": "overflow"},
			},
		},
	}
	got, ok := paper.indexLinkSpan(span)
	if !ok {
		t.Fatal("expected linked span")
	}
	if !strings.Contains(got, `href="#a1">12</a>`) {
		t.Errorf("valid link missing: %s", got)
	}
	for _, bad := range []string{"overlap", "past-end", "overflow"} {
		if strings.Contains(got, bad) {
			t.Errorf("malformed link %s should be skipped: %s", bad, got)
		}
	}
}
