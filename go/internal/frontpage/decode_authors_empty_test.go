package frontpage

import (
	"strings"
	"testing"
)

func TestDecodeAuthorsEmptyList(t *testing.T) {
	authors, err := DecodeAuthors([]any{})
	if err != nil {
		t.Fatalf("DecodeAuthors([]any{}) returned error: %v", err)
	}
	if authors == nil {
		t.Fatal("DecodeAuthors([]any{}) returned nil slice")
	}
	if len(authors) != 0 {
		t.Fatalf("DecodeAuthors([]any{}) returned %d authors, want 0", len(authors))
	}
	for _, value := range []any{nil, "x"} {
		_, err := DecodeAuthors(value)
		if err == nil {
			t.Fatalf("DecodeAuthors(%#v) returned nil error", value)
		}
		if !strings.Contains(err.Error(), "Missing structured authors") {
			t.Fatalf("DecodeAuthors(%#v) error = %q, want to contain %q", value, err.Error(), "Missing structured authors")
		}
	}
}
