package browser

import "testing"

func TestUnlikeNamesWhatDoesNotShow(t *testing.T) {
	for _, test := range []struct {
		invisible, hidden []string
		want              string
	}{
		{nil, nil, ""},
		{[]string{"a"}, []string{"a"}, ""},
		{[]string{"a", "b"}, []string{"a"}, ": b"},
		{[]string{"a"}, []string{"a", "c"}, ": c (shown, but hidden in the document)"},
		{[]string{"1", "2", "3", "4", "5", "6"}, nil, ": 1, 2, 3, 4, 5"},
	} {
		if got := unlike(test.invisible, test.hidden); got != test.want {
			t.Errorf("unlike(%v, %v) = %q, want %q", test.invisible, test.hidden, got, test.want)
		}
	}
}
