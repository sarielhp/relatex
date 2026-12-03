package paperdoc

import "testing"

// The number a chapter heading opens with: after a name in any language, alone, or as its first word.
func TestChapterNumber(t *testing.T) {
	for heading, want := range map[string]string{"Chapter 12": "12", "Kapitel 3": "3", "Appendix B": "B", "1 Introduction": "1",
		"Chapter 1 First Steps": "1", "Further Reading": "", "A Survey of Methods": "", "Chapter One": "",
		"1. Introduction": "1", "A. Proofs": "A", "Part I.": "I"} {
		if got := ChapterNumber(heading); got != want {
			t.Errorf("ChapterNumber(%q) = %q, want %q", heading, got, want)
		}
	}
}
