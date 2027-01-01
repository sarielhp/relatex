package pageverify

import (
	"math"
	"strings"
)

// The findings as they are told: the letters of one word that differ in the same way are one finding. Each
// letter stays a finding of its own in Compare's list, which is what is compared with the prototype.

// wordGap is the most space between two letters of one word, in em.
const wordGap = 0.25

// alphabetRuns gives each letter whose alphabet differs the word it stands in: the letters next to each other
// in print that differ in the same way. states says for each pair how it differs, "" when it does not.
func alphabetRuns(pairs []pair, states []string) []string {
	words := make([]string, len(pairs))
	start := 0
	for index := 1; index <= len(pairs); index++ {
		if index < len(pairs) && states[index] == states[start] && sameWord(pairs[index-1][0], pairs[index][0]) {
			continue
		}
		var word strings.Builder
		for _, own := range pairs[start:index] {
			word.WriteString(own[0].Char)
		}
		for own := start; own < index; own++ {
			words[own] = word.String()
		}
		start = index
	}
	return words
}

func sameWord(one, other *Sign) bool {
	return one.Row == other.Row && math.Abs(one.Line-other.Line) < 0.1 && other.Left-one.Right < wordGap
}

// grouped makes one finding of the letters of a word that differ in the same way.
func grouped(found []Finding) []Finding {
	type key struct {
		formula     int
		word, state string
	}
	seen := map[key]bool{}
	var kept []Finding
	for _, one := range found {
		if len([]rune(one.word)) < 2 {
			kept = append(kept, one)
			continue
		}
		at := key{one.Formula, one.word, one.state}
		if seen[at] {
			continue
		}
		seen[at] = true
		one.Text = "«" + one.word + "» " + one.state
		kept = append(kept, one)
	}
	return kept
}
