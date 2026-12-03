package pdffonts

import "testing"

// A caller changing the returned encoding must not corrupt the one later calls read.
func TestNamedEncodingReturnsACopy(t *testing.T) {
	first := NamedEncoding("/WinAnsiEncoding")
	if first == nil {
		t.Fatal("no WinAnsiEncoding")
	}
	first['A'] = "corrupted"
	if second := NamedEncoding("/WinAnsiEncoding"); second['A'] != "A" {
		t.Fatalf("cached glyph name of A = %q, want %q", second['A'], "A")
	}
	if NamedEncoding("/NoSuchEncoding") != nil {
		t.Fatal("an unknown encoding is not nil")
	}
}
