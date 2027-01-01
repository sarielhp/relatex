package html

import "testing"

func TestLinkedPrefix(t *testing.T) {
	tests := []struct {
		name  string
		span  map[string]any
		links []map[string]any
		want  string
	}{
		{
			name:  "tree, 4",
			span:  map[string]any{"type": "text", "text": "tree, 4"},
			links: []map[string]any{{"start": int64(6)}},
			want:  "tree, ",
		},
		{
			name:  "edge",
			span:  map[string]any{"type": "text", "text": "edge"},
			links: []map[string]any{{"start": int64(0)}},
			want:  "",
		},
		{
			name:  "abc start past end",
			span:  map[string]any{"type": "text", "text": "abc"},
			links: []map[string]any{{"start": int64(99)}},
			want:  "abc",
		},
		{
			name:  "abc negative start",
			span:  map[string]any{"type": "text", "text": "abc"},
			links: []map[string]any{{"start": int64(-2)}},
			want:  "",
		},
		{
			name:  "graph, 3, 7 earliest wins",
			span:  map[string]any{"type": "text", "text": "graph, 3, 7"},
			links: []map[string]any{{"start": int64(9)}, {"start": int64(7)}},
			want:  "graph, ",
		},
		{
			name:  "math span",
			span:  map[string]any{"type": "math"},
			links: []map[string]any{{"start": int64(0)}},
			want:  "",
		},
		{
			name:  "text span without text",
			span:  map[string]any{"type": "text"},
			links: []map[string]any{{"start": int64(0)}},
			want:  "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := linkedPrefix(testSpan(test.span), test.links); got != test.want {
				t.Fatalf("linkedPrefix(%v, %v) = %q, want %q", test.span, test.links, got, test.want)
			}
		})
	}
}

func TestIndexSpanText(t *testing.T) {
	doc := testDoc(map[string]any{"nodes": map[string]any{}})
	paper := &Paper{root: "../../..", doc: doc}
	tests := []struct {
		name string
		span map[string]any
		want string
	}{
		{
			name: "text",
			span: map[string]any{"type": "text", "text": "x, "},
			want: "x, ",
		},
		{
			name: "text without text",
			span: map[string]any{"type": "text"},
			want: "",
		},
		{
			name: "math without node",
			span: map[string]any{"type": "math"},
			want: "",
		},
		{
			name: "math with unknown node",
			span: map[string]any{"type": "math", "node": "missing"},
			want: "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := paper.indexSpanText(testSpan(test.span)); got != test.want {
				t.Fatalf("indexSpanText(%v) = %q, want %q", test.span, got, test.want)
			}
		})
	}
}
