package langtag

import "testing"

func TestNamed(t *testing.T) {
	cases := []struct {
		name, want string
		ok         bool
	}{
		{"english", "en", true},
		{"English", "en", true},
		{"american", "en-US", true},
		{"german", "de", true},
		{"frenchb", "fr", true},
		{"ukraineb", "uk", true},
		{"brazil", "pt-BR", true},
		{"ancientgreek", "grc", true},
		{"klingon", "", false},
		{"", "", false},
		{"en", "", false},
		{"de-AT", "", false},
	}
	for _, tc := range cases {
		got, ok := Named(tc.name)
		if got != tc.want || ok != tc.ok {
			t.Errorf("Named(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTag(t *testing.T) {
	cases := []struct {
		name, want string
		ok         bool
	}{
		{"ngerman", "de", true},
		{"American", "en-US", true},
		{"brazil", "pt-BR", true},
		{"de-AT", "de-AT", true},
		{"zh-Hant", "zh-Hant", true},
		{"de-CH-1901", "de-CH-1901", true},
		{"latex", "", false},
		{"nil", "", false},
		{"", "", false},
		{"english-US", "", false},
		{"DE-AT", "", false},
	}
	for _, tc := range cases {
		got, ok := Tag(tc.name)
		if got != tc.want || ok != tc.ok {
			t.Errorf("Tag(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	if !Valid(Default) {
		t.Errorf("Valid(Default) = false, want true")
	}
}

func TestValid(t *testing.T) {
	valid := []string{"en", "de-AT", "zh-Hant", "de-CH-1901", "sr-Latn-RS", "abc", "en-US-posix"}
	for _, tag := range valid {
		if !Valid(tag) {
			t.Errorf("Valid(%q) = false, want true", tag)
		}
	}
	invalid := []string{"", "e", "english", "EN", "en_US", "en-", "-en", "en--US", "en-123456789", "en-US-x", "en\n"}
	for _, tag := range invalid {
		if Valid(tag) {
			t.Errorf("Valid(%q) = true, want false", tag)
		}
	}
}
