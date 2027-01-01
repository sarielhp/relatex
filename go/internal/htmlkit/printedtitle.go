package htmlkit

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

var (
	// numberFirst is a printed head that opens with its number: "3.4. Remark.", "1. Lemma 1.5.".
	numberFirst = regexp.MustCompile(`^((?:[0-9]+|[A-Z])(?:[.\-][0-9A-Za-z]+)*)\.? +(\S.*)$`)
	// wordsAndNumber is one of words and the number behind them: "Theorem 3.2 (Note).".
	wordsAndNumber = regexp.MustCompile(`^([^\d\s(][^(]*?) (?:[0-9]+|[A-Z][.\-][0-9])[0-9A-Za-z.\-]*[.:,]*(?: |$)`)
)

// PrintedTitle is the title of a theorem as its printed head has it, and the head from there on with the number that stands before it. A title
// that the head does not hold is recorded otherwise than it is printed (a restated theorem's key, a color's name): the words of the head
// up to its number or its note are the title then.
func PrintedTitle(title, printed string) (name, head, number string) {
	head = strings.Join(strings.Fields(printed[paperdoc.HeadOrnamentEnd(printed):]), " ")
	if opensWith(head, title) {
		return title, head, ""
	}
	if parts := numberFirst.FindStringSubmatch(head); parts != nil {
		number, head = parts[1], parts[2]
	}
	if opensWith(head, title) {
		return title, head, number
	}
	words, _, _ := strings.Cut(head, "(")
	if parts := wordsAndNumber.FindStringSubmatch(head); parts != nil {
		words = parts[1]
	}
	words = strings.TrimRight(words, ".:,; ")
	if !strings.ContainsFunc(words, unicode.IsLetter) {
		return title, head, number
	}
	return words, head, number
}

// opensWith says whether a head opens with the title, whatever the case of its letters.
func opensWith(head, title string) bool {
	title = strings.Join(strings.Fields(title), " ")
	return len(head) >= len(title) && strings.EqualFold(head[:len(title)], title)
}
