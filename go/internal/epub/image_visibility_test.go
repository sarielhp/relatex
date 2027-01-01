package epub

import (
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

func TestDescribedUsesVisibleTextAndPlaceholderPrecedence(t *testing.T) {
	tests := []struct {
		name string
		node *pagetree.Node
		alt  string
		want bool
	}{
		{
			name: "empty plain",
			node: &pagetree.Node{Name: "img"},
			alt:  "",
			want: false,
		},
		{
			name: "visible text with joiner",
			node: &pagetree.Node{Name: "img"},
			alt:  "a\u200db",
			want: true,
		},
		{
			name: "visible symbol",
			node: &pagetree.Node{Name: "svg"},
			alt:  "\u2605",
			want: true,
		},
		{
			name: "invisible label",
			node: &pagetree.Node{Name: "img"},
			alt:  "\u200b\u0301\u2800",
			want: false,
		},
		{
			name: "decorative presentation with empty alt",
			node: &pagetree.Node{Name: "img", Attrs: []pagetree.Attribute{{Name: "role", Value: "presentation"}}},
			alt:  "",
			want: true,
		},
		{
			name: "decorative none with empty alt",
			node: &pagetree.Node{Name: "svg", Attrs: []pagetree.Attribute{{Name: "role", Value: "none"}}},
			alt:  "",
			want: true,
		},
		{
			name: "placeholder on presentation role",
			node: &pagetree.Node{
				Name: "img",
				Attrs: []pagetree.Attribute{
					{Name: "role", Value: "presentation"},
					{Name: "data-undescribed", Value: "true"},
				},
			},
			alt:  "",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := described(tt.node, tt.alt); got != tt.want {
				t.Fatalf("described(%s, %q) = %v, want %v", tt.node.Name, tt.alt, got, tt.want)
			}
		})
	}
}
