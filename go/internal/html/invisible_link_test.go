package html

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestLinkNameFallsBackForInvisibleContent(t *testing.T) {
	tests := []struct {
		name    string
		content string
		href    string
		want    string
	}{
		{
			name:    "numeric entity invisibles",
			content: "&#8203;&#x200B;&#769;&#10240;",
			href:    "https://example.com/paper",
			want:    "https://example.com/paper",
		},
		{
			name:    "mailto fallback",
			content: "&#8203;",
			href:    "mailto:doc@example.com",
			want:    "doc@example.com",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := linkName(tt.content, tt.href); got != tt.want {
				t.Fatalf("linkName(%q, %q) = %q, want %q", tt.content, tt.href, got, tt.want)
			}
		})
	}
}

func TestLinkNamePreservesSymbolAndPersianJoiner(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "symbol",
			content: "→",
			want:    "→",
		},
		{
			name:    "Persian joiner",
			content: "می\u200cخواهم",
			want:    "می\u200cخواهم",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			href := "https://example.com/"
			if got := linkName(tt.content, href); got != tt.want {
				t.Fatalf("linkName(%q, %q) = %q, want %q", tt.content, href, got, tt.want)
			}
		})
	}
}

func TestNameless(t *testing.T) {
	text := "\u200b\u0301\u2800"
	if !nameless(&paperdoc.Span{Type: "text", Text: &text}) {
		t.Fatal("nameless(invisible text) = false, want true")
	}
	if !nameless(&paperdoc.Span{Type: "text", Text: nil}) {
		t.Fatal("nameless(nil text) = false, want true")
	}

	text = "→"
	if nameless(&paperdoc.Span{Type: "text", Text: &text}) {
		t.Fatal("nameless(symbol) = true, want false")
	}

	text = "می\u200cخواهم"
	if nameless(&paperdoc.Span{Type: "text", Text: &text}) {
		t.Fatal("nameless(Persian joiner) = true, want false")
	}
}
