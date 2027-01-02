package paperdoc

import "testing"

func TestHeadingOrnament(t *testing.T) {
	for number, want := range map[string]string{`1 \\`: "1", `6.7 \`: "6.7", "1.2.3 ·": "1.2.3", "2 \\ \\": "2", "Chapter 1": "Chapter 1", "A.": "A.", `\\`: `\\`, "3 |": "3"} {
		if got := NumberAlone(number); got != want {
			t.Errorf("number %q: %q, want %q", number, got, want)
		}
	}
	for heading, want := range map[string]string{
		`1 \ \ Holomorphic functions`: "1 Holomorphic functions",
		`1.2 \ Power series`:          "1.2 Power series",
		"1.2.3 · Power series":        "1.2.3 Power series",
		"2 · 3 is six":                "2 · 3 is six",
		"The set A \\ B":              "The set A \\ B",
		"A · B testing":               "A · B testing",
		"P | Q and R":                 "P | Q and R",
		`A \ \ Basic notation`:        "A Basic notation",
		"A.1 · Notation":              "A.1 Notation",
		"B. | Proofs":                 "B. Proofs",
		"1 Introduction":              "1 Introduction",
	} {
		if got := HeadingAloud(heading); got != want {
			t.Errorf("heading %q: %q, want %q", heading, got, want)
		}
	}
}

func TestIsOrnament(t *testing.T) {
	for _, row := range []struct {
		before, formula string
		want            bool
	}{
		{"1 ", `\ \`, true}, {"1.1i ", `\`, true}, {"1.1.1𝑖 ", "⋅", true}, {"B ", "|", false}, {"B ", `\ \`, true}, {"B. ", "|", true}, {"B.2 ", "⋅", true}, {"The set ", `\`, false}, {"1 ", "2⋅3", false}, {"", `\`, false},
	} {
		if got := IsOrnament(row.before, row.formula); got != row.want {
			t.Errorf("%q before %q: %v", row.before, row.formula, got)
		}
	}
}
