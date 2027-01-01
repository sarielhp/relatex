package html

import "testing"

func TestCutEntry(t *testing.T) {
	tests := []struct {
		entry string
		want  string
	}{
		{
			entry: "V. Lifschitz. “Thirteen Definitions of a Stable Model”. In: Fields of Logic and Computation. Springer, 2010, pp. 488–503.",
			want:  "V. Lifschitz. “Thirteen Definitions of a Stable Model”. In: Fields of Logic…",
		},
		{
			entry: "A. Author and B. Author. A study of the many ways a long title can be cut in the middle of the phrase. Journal, 2020.",
			want:  "A. Author and B. Author. A study of the many ways a long title can be cut…",
		},
		{
			entry: "C. Writer. Proceedings of the Twentieth Annual Symposium on Theory of Computing, held in the city of Chicago, 1988.",
			want:  "C. Writer. Proceedings of the Twentieth Annual Symposium on Theory…",
		},
		{
			entry: "D. Name. A title that ends exactly here, with a comma and then more words, about the and of it all.",
			want:  "D. Name. A title that ends exactly here, with a comma and then more words…",
		},
		{
			entry: "Short entry with of the",
			want:  "Short entry with of the",
		},
		{
			entry: "Ab Cd. of the and of the and of the and of the and of the and of the and of the and of the and of the and of the and of the and of the and",
			want:  "Ab Cd. of the and of…",
		},
	}
	for _, tt := range tests {
		if got := cutEntry(tt.entry); got != tt.want {
			t.Errorf("cutEntry(%q) = %q, want %q", tt.entry, got, tt.want)
		}
	}
}
