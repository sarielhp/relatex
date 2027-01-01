package papersource

import "testing"

func TestAuthorsDeclared(t *testing.T) {
	tests := []struct {
		unobserved []string
		want       bool
	}{
		{nil, false},
		{[]string{"title: it holds a formula"}, false},
		{[]string{"authors: the article profile prints one name per author entry and an entry reads as several; no name is typed"}, true},
		{[]string{"abstract: x", "authors: the article profile's authors role printed no name"}, true},
		{[]string{`authors: "A B C" reads as several names the page sets apart by space alone, or a name with text run in; the names around it are not proven, no name is typed (printed A B C)`}, true},
		{[]string{`authors: "Ann Lee" is printed in small caps and the typed names do not hold it, so its own case is not observed`}, false},
		{[]string{`authors: "X" is no text of the authors role and is not typed`}, false},
		{[]string{"the authors: no name is typed"}, false},
		{[]string{"emails: no name is typed"}, false},
	}
	for _, tt := range tests {
		if got := authorsDeclared(tt.unobserved); got != tt.want {
			t.Errorf("authorsDeclared(%q) = %v, want %v", tt.unobserved, got, tt.want)
		}
	}
}
