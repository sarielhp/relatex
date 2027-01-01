// suite: unit
package htmlkit

import "testing"

func TestTheTitleOfATheoremIsThePrintedOne(t *testing.T) {
	for _, test := range []struct{ title, head, want, number string }{
		{"Lemma", "Lemma 1.5 (Zorn).", "Lemma", ""},
		{"Remark", "3.4. Remark.", "Remark", "3.4"},
		{"Lemma", "1. Lemma 1.5.", "Lemma", "1"},
		{"Theorem NoComposition", "Theorem 3.2 (No Composition Theorem).", "Theorem", ""},
		{"redClaim", "Claim.", "Claim", ""},
		{"$\\Gamma ^2$-Lemma", "4 Γ2-Lemma (Note).", "Γ2-Lemma", "4"},
		{"Remark", "REMARK.", "Remark", ""},
		{"Theorem", "", "Theorem", ""},
		{"Theorem", "(3)", "Theorem", ""},
	} {
		if got, _, number := PrintedTitle(test.title, test.head); got != test.want || number != test.number {
			t.Errorf("%q printed %q: %q %q, want %q %q", test.title, test.head, got, number, test.want, test.number)
		}
	}
}
