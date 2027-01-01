package extlinks

import "testing"

func TestBlankText(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"ordinary spaces", "   ", true},
		{"zero-width space", "\u200b", true},
		{"zero-width joiners", "\u200c\u200d", true},
		{"word joiner", "\u2060", true},
		{"byte order mark", "\ufeff", true},
		{"combining mark only", "\u0301", true},
		{"Braille blank", "\u2800", true},
		{"emoji", "😀", false},
		{"punctuation", "!?", false},
		{"Persian word with ZWNJ", "می\u200cروم", false},
		{"Persian plural with ZWNJ", "کتاب\u200cها", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BlankText(tt.text); got != tt.want {
				t.Errorf("BlankText(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}
