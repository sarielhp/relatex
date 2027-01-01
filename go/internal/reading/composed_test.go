package reading

import "testing"

func TestWithMark(t *testing.T) {
	for _, test := range [][3]string{{"ha", "\u0326", "ha\u0326"}, {"has", "\u0326", "haș"}, {"Vi", "e", "Vie"}, {"", "\u0326", "\u0326"}, {"has", " a", "has a"}} {
		if got := withMark(test[0], test[1]); got != test[2] {
			t.Errorf("%+q and %+q are %+q, want %+q", test[0], test[1], got, test[2])
		}
	}
}

func TestComposedLetter(t *testing.T) {
	for text, want := range map[string]string{
		"e\u0301": "é", "C\u030c": "Č", "o\u030b": "ő", "s\u0326": "ș", "\u0131\u0308": "\u0131\u0308",
		"t\u0323": "t\u0323", "e\u0303": "e\u0303", // the voice spells the code of ṭ and ẽ
		"é": "é", "e": "e", "": "", "\u0301": "\u0301", "e\u0301a": "e\u0301a", "x\u0301": "x\u0301",
	} {
		if got := composedLetter(text); got != want {
			t.Errorf("%+q is %+q, want %+q", text, got, want)
		}
	}
}
