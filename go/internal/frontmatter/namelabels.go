package frontmatter

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

// An address line may open with the name of the author it belongs to: amsart's \address of one \author that names
// several authors ("Y. Komori: Department of Mathematics, Rikkyo University, …", papers5/1444), the label printed with
// the address. The label binds the line to the one name it names: its last word is the name's last word, and each word
// before it is a word of the name or that word's initial, in order. A label that names no name, or several, binds
// nothing.

// printedNameLabel is the label an address line opens with: up to four capitalized words or initials and a colon.
var printedNameLabel = regexp.MustCompile(`\A((?:\p{Lu}[\p{L}'’-]*\.?\s*){1,4}?)\s*:`)

// labelWord is one word or initial of a name label ("Y." and "Komori" in "Y.Komori").
var labelWord = regexp.MustCompile(`\p{L}[\p{L}'’-]*\.?`)

// labelledName is the index of the one name a line's label names, -1 for none or several.
func labelledName(text string, names []nameMark) int {
	match := printedNameLabel.FindStringSubmatch(text)
	if match == nil {
		return -1
	}
	label := labelWord.FindAllString(match[1], -1)
	found := -1
	for index, name := range names {
		if !namesLabel(strings.Fields(fold.PrintedText(name.name)), label) {
			continue
		}
		if found >= 0 {
			return -1
		}
		found = index
	}
	return found
}

// namesLabel is whether the label's words name the name's words: the last words agree, and each label word before
// the last is a later word of the name or its initial.
func namesLabel(name, label []string) bool {
	if len(name) == 0 || len(label) == 0 || !strings.EqualFold(name[len(name)-1], label[len(label)-1]) {
		return false
	}
	at := 0
	for _, word := range label[:len(label)-1] {
		for at < len(name)-1 && !wordOrInitial(name[at], word) {
			at++
		}
		if at >= len(name)-1 {
			return false
		}
		at++
	}
	return true
}

// wordOrInitial is whether a label word is the name word or its initial ("Y." for "Yasushi").
func wordOrInitial(word, label string) bool {
	if strings.EqualFold(word, label) {
		return true
	}
	initial, found := strings.CutSuffix(label, ".")
	return found && len([]rune(initial)) == 1 && strings.EqualFold(string([]rune(word)[:1]), initial)
}

// nameOwners are the names each segment's label binds it to (-1: no label binds it): a labelled line, and the unlabelled
// lines after it (the rest of that author's address: its e-mail line), when the author entry prints several names.
// None when no line opens with a name's label.
func nameOwners(segments []segment, names []nameMark) []int {
	if len(names) < 2 {
		return nil
	}
	owners := make([]int, len(segments))
	labelled, last := false, -1
	led := map[int]bool{}
	for at, seg := range segments {
		owners[at] = -1
		if seg.label != "" {
			last = -1
			continue
		}
		if owner := labelledName(seg.text, names); owner >= 0 {
			last, labelled = owner, true
		} else if owner := nameLed(seg.text, names); owner >= 0 {
			last = owner
			led[owner] = true
		}
		owners[at] = last
	}
	// A line that merely opens with a name binds only when two or more authors' lines do.
	if !labelled && len(led) < 2 {
		return nil
	}
	return owners
}

// nameLed is the index of the one name a line opens with, whole, and then goes on with other words (amsart's
// \address{Klemens Fellner \hfill\break Institute of …}, papers5/1463: no colon, a line break after the name); -1 for none
// or several.
func nameLed(text string, names []nameMark) int {
	words := strings.Fields(fold.PrintedText(text))
	found := -1
	for index, name := range names {
		full := strings.Fields(fold.PrintedText(name.name))
		if len(full) < 2 || len(words) <= len(full) || !slices.EqualFunc(full, words[:len(full)], strings.EqualFold) {
			continue
		}
		if found >= 0 {
			return -1
		}
		found = index
	}
	return found
}
