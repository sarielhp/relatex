package typstmath

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// besideWord is a token of the ordinary kind, which gets no space from its class: a letter, a number, a letter in
// upright type or with scripts, a Greek letter, a bracket, a slash.
var besideWord = regexp.MustCompile(`\A(?:(?:upright\()?[\p{L}\p{N}]\)?(?:[_^].*)?|\p{N}+|[()\[\]]|\\/|` +
	`(?:alpha|beta|gamma|delta|epsilon|zeta|eta|theta|iota|kappa|lambda|mu|nu|xi|pi|rho|sigma|tau|upsilon|phi|chi|psi|omega|` +
	`Gamma|Delta|Theta|Lambda|Xi|Pi|Sigma|Phi|Psi|Omega)(?:\.alt)?(?:[_^].*)?)\z`)

// bracketGroup is a token that opens with a bracket: what \mleft( … \mright) prints, against the word before it. The space \left prints there
// is a token of its own.
var bracketGroup = regexp.MustCompile(`\A(?:attach\()?(?:lr\((?:size: [^,()]*, )?)?[(\[{]`)

// joinTokens writes the tokens of a sequence with a blank between them, but none between a word and an ordinary token:
// Typst prints a blank beside a word, and LaTeX has none there (GV/m, 100 μm, papers2/0271). The space LaTeX printed is
// a token of its own, or stands in the word (" if ", which had it twice). Two words side by side keep the blank, for the
// space at the edge of a box is not recorded (joinWords); so does every word in a sequence with a box of text (boxed). A bar has
// no blank beside it (besideBar).
func joinTokens(tokens []string, boxed bool) string {
	var joined strings.Builder
	for index, token := range tokens {
		if index > 0 {
			joined.WriteString(between(tokens[index-1], token, boxed))
		}
		joined.WriteString(token)
	}
	return joined.String()
}

func between(first, second string, boxed bool) string {
	words := wordsToken.MatchString(first) || wordsToken.MatchString(second)
	if text, ok := besideBar(first, second); ok && !(boxed && words) {
		return text
	}
	if !boxed && tight(first, second) {
		return ""
	}
	return " "
}

// tight: one of the two tokens is a word, the other an ordinary token, and side by side they stay two: x italic("a") and
// bold("a") (x) need their blank.
func tight(first, second string) bool {
	switch {
	case wordsToken.MatchString(first) && strings.HasSuffix(first, `"`) && bracketGroup.MatchString(second):
		return true
	case wordsToken.MatchString(first) && besideWord.MatchString(second):
		return strings.HasSuffix(first, `"`) || second != "("
	case wordsToken.MatchString(second) && besideWord.MatchString(first):
		return strings.HasPrefix(second, `"`)
	}
	return false
}

// boxedWords: the node is a box of text (\text{if } k). The blank at the edge of a box is not recorded, so the one
// Typst prints beside the word may be it.
func boxedWords(node *xmltree.Node) bool {
	if positionedChunk(node) || node.Attrs[printedSpace] != "" {
		return true
	}
	switch node.Name {
	case "mpadded", "mrow", "mstyle":
		return slices.ContainsFunc(node.Elements(), boxedWords)
	}
	return false
}

// spacedBracket: the node ends in a closing bracket that LaTeX printed a space behind, as before an operator:
// p(x) \Tr[V]. An operator that Typst knows gets that space by itself, one written as a word does not.
func spacedBracket(node *xmltree.Node) bool {
	for node.Name == "mrow" {
		inside := node.Elements()
		if len(inside) == 0 {
			return false
		}
		node = inside[len(inside)-1]
	}
	return node.Name == "mo" && strings.ContainsAny(node.Content(), ")]}") && Length(node.Attrs["rspace"]) > 0
}

var (
	// scriptedLetter: an upright letter with its script, and the word such a letter ends.
	scriptedLetter = regexp.MustCompile(`(?s)\Aupright\((\p{L})\)([\^_].*)\z`)
	openWord       = regexp.MustCompile(`\A"([^"\\]*\p{L})"\z`)
)

// scriptedWord: the word before with the letter it ends in and that letter's script; an operator's name is no such word.
func scriptedWord(before []string, token string) (string, bool) {
	letter := scriptedLetter.FindStringSubmatch(token)
	if letter == nil || len(before) == 0 {
		return "", false
	}
	word := openWord.FindStringSubmatch(before[len(before)-1])
	if word == nil || slices.Contains(operators, word[1]) {
		return "", false
	}
	return `"` + word[1] + letter[1] + `"` + letter[2], true
}
