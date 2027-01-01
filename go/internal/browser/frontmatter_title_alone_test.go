package browser

import (
	"reflect"
	"testing"
)

func TestExpectedFrontMetadata(t *testing.T) {
	tests := []struct {
		name  string
		front map[string]any
		want  any
	}{
		{
			name:  "nil front",
			front: nil,
			want:  nil,
		},
		{
			name: "author and abstract",
			front: map[string]any{
				"title":    "T",
				"authors":  []any{map[string]any{"name": " Ann  Lee "}},
				"abstract": "A",
			},
			want: map[string]any{
				"title":    "T",
				"authors":  []any{"Ann Lee"},
				"abstract": "A",
			},
		},
		{
			name: "title without author or description",
			front: map[string]any{
				"title":   "T",
				"authors": []any{},
			},
			want: nil,
		},
		{
			name: "title with empty authors and abstract",
			front: map[string]any{
				"title":    "T",
				"authors":  []any{},
				"abstract": "A",
			},
			want: map[string]any{
				"title":    "T",
				"authors":  []any{},
				"abstract": "A",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := expectedFrontMetadata(tt.front)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("expectedFrontMetadata(%#v) = %#v, want %#v", tt.front, got, tt.want)
			}
		})
	}
}
