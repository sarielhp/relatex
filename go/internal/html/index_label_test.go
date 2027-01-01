package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestIndexLinkSpanTermLabels(t *testing.T) {
	tests := []struct {
		name     string
		document map[string]any
		content  []any
		linkSpan int
		links    []map[string]any
		want     []string
		absent   []string
	}{
		{
			name: "term in prior span",
			content: []any{
				map[string]any{"type": "text", "text": "graph, "},
				map[string]any{"type": "text", "text": " 12"},
			},
			linkSpan: 1,
			links: []map[string]any{
				{"block": "p1", "span": int64(1), "start": int64(1), "text": "12", "anchor": "a1"},
			},
			want: []string{`href="#a1" aria-label="graph, page 12">12</a>`},
		},
		{
			name: "all locators share term",
			content: []any{
				map[string]any{"type": "text", "text": "edge"},
				map[string]any{"type": "text", "text": " cover, "},
				map[string]any{"type": "text", "text": "3, 7"},
			},
			linkSpan: 2,
			links: []map[string]any{
				{"block": "p1", "span": int64(2), "start": int64(0), "text": "3", "anchor": "a1"},
				{"block": "p1", "span": int64(2), "start": int64(3), "text": "7", "anchor": "a2"},
			},
			want: []string{
				`aria-label="edge cover, page 3">3</a>`,
				`aria-label="edge cover, page 7">7</a>`,
			},
		},
		{
			name: "single span cuts before first link",
			content: []any{
				map[string]any{"type": "text", "text": "tree, 4"},
			},
			linkSpan: 0,
			links: []map[string]any{
				{"block": "p1", "span": int64(0), "start": int64(6), "text": "4", "anchor": "a1"},
			},
			want: []string{`aria-label="tree, page 4">4</a>`},
		},
		{
			name: "empty term has no aria label",
			content: []any{
				map[string]any{"type": "text", "text": "  "},
				map[string]any{"type": "text", "text": "12"},
			},
			linkSpan: 1,
			links: []map[string]any{
				{"block": "p1", "span": int64(1), "start": int64(0), "text": "12", "anchor": "a1"},
			},
			want:   []string{`href="#a1">12</a>`},
			absent: []string{"aria-label"},
		},
		{
			name:     "german omits page",
			document: map[string]any{"language": map[string]any{"tag": "de"}},
			content: []any{
				map[string]any{"type": "text", "text": "Graph, "},
				map[string]any{"type": "text", "text": "5"},
			},
			linkSpan: 1,
			links: []map[string]any{
				{"block": "p1", "span": int64(1), "start": int64(0), "text": "5", "anchor": "a1"},
			},
			want:   []string{`aria-label="Graph, 5">5</a>`},
			absent: []string{`aria-label="Graph, page`},
		},
		{
			name: "missing block has no aria label",
			content: []any{
				map[string]any{"type": "text", "text": "graph, "},
				map[string]any{"type": "text", "text": "12"},
			},
			linkSpan: 1,
			links: []map[string]any{
				{"span": int64(1), "start": int64(0), "text": "12", "anchor": "a1"},
			},
			want:   []string{`href="#a1">12</a>`},
			absent: []string{"aria-label"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nodes := map[string]any{
				"p1": map[string]any{
					"id":      "p1",
					"type":    "paragraph",
					"content": tc.content,
				},
			}
			paper := testPaper(tc.document, nodes)
			node := paper.node("p1")
			if node == nil {
				t.Fatal("expected p1 node")
			}
			paper.indexes = &indexPlan{
				anchors: map[*paperdoc.Span][]map[string]any{},
				links: map[*paperdoc.Span][]map[string]any{
					node.Content[tc.linkSpan]: tc.links,
				},
			}
			got, ok := paper.indexLinkSpan(node.Content[tc.linkSpan])
			if !ok {
				t.Fatal("expected linked span")
			}
			for _, fragment := range tc.want {
				if !strings.Contains(got, fragment) {
					t.Errorf("missing %q in %s", fragment, got)
				}
			}
			for _, fragment := range tc.absent {
				if strings.Contains(got, fragment) {
					t.Errorf("unexpected %q in %s", fragment, got)
				}
			}
		})
	}
}

func TestIndexPlanRecordsBlockForLabel(t *testing.T) {
	docMap := map[string]any{
		"nodes": map[string]any{
			"p1": map[string]any{
				"id":   "p1",
				"type": "paragraph",
				"content": []any{
					map[string]any{"type": "text", "text": "x, "},
					map[string]any{"type": "text", "text": "1"},
				},
			},
		},
		"index": map[string]any{
			"indexes": []any{
				map[string]any{
					"entries": []any{
						map[string]any{
							"block": "p1",
							"level": int64(1),
							"term":  "x",
							"locators": []any{
								map[string]any{
									"kind":    "page",
									"text":    "1",
									"block":   "p1",
									"span":    int64(1),
									"start":   int64(0),
									"anchors": []any{"a1"},
								},
							},
						},
					},
				},
			},
		},
	}
	doc := testDoc(docMap)
	doc.Index = &bookindex.Graph{}
	plan := newIndexPlan(doc, docMap)
	span := doc.Nodes["p1"].Content[1]
	items := plan.links[span]
	if len(items) != 1 {
		t.Fatalf("expected one link item, got %d", len(items))
	}
	if got := items[0]["block"]; got != "p1" {
		t.Fatalf("expected block p1, got %v", got)
	}
	paper := &Paper{root: "../../..", doc: doc, raw: docMap, indexes: plan}
	got, ok := paper.indexLinkSpan(span)
	if !ok {
		t.Fatal("expected linked span")
	}
	if !strings.Contains(got, `aria-label="x, page 1"`) {
		t.Errorf("missing aria-label in %s", got)
	}
}
