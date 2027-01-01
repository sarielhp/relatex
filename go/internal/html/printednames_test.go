// suite: unit
package html

import "testing"

func TestTheNameOfATheoremIsItsPrintedTitleAndNumber(t *testing.T) {
	for _, test := range []struct{ title, head, want string }{
		{"Lemma", "Lemma 1.5.", "Lemma 1.5"},
		{"Lemma", "Lemma 1.5 (Zorn).", "Lemma 1.5"},
		{"Theorem", "Theorem A.", "Theorem A"},
		{"Remark", "3.4. Remark.", "Remark 3.4"},
		{"Remark", "3.10 Remark.", "Remark 3.10"},
		{"Lemma", "1. Lemma 1.5.", "Lemma 1.5"},
		{"Theorem NoComposition", "Theorem 3.2 (No Composition Theorem).", "Theorem 3.2"},
		{"Restatement of Lemma recurrence", "Restatement of Lemma 6 (cf. [3, Lemma 6]).", "Restatement of Lemma 6"},
		{"redClaim", "Claim 1.2.", "Claim 1.2"},
		{"redClaim", "Claim.", "Claim"},
		{"$\\Gamma ^2$-Lemma", "Γ2-Lemma 7.", "Γ2-Lemma 7"},
		{"Conjecture", "Conjecture ([8]; see also [3, (C), p. 186]).", "Conjecture"},
		{"Remark", "REMARK.", "Remark"},
		{"Theorem", "", "Theorem"},
		{"Moral", "Moral.", "Moral"},
	} {
		if got := printedName(test.title, test.head); got != test.want {
			t.Errorf("%q printed %q: %q, want %q", test.title, test.head, got, test.want)
		}
	}
}
