package frontmatter

import (
	"regexp"
	"strings"
)

// A note that gives an e-mail may print more than the e-mail: a date line ("Manuscript received Month Day, Year; …"), an
// address the typed affiliations spell otherwise (a street the author block leaves out, papers/0088). Those printed
// words belong to no typed value; they are declared by their exact printed text (frontmatter.unsupported), never
// guessed into a field. The pieces are cut at what the record types (a declared text that holds a typed value is no
// declaration), at the funding sentences and the contact labels (the observed check reads a note without them).

// leftoverLabels are the words around typed values that are no role of their own.
var leftoverLabels = func() map[string]bool {
	words := strings.Fields(`and abstract keywords keyword indexterms received accepted revised published submitted email emails
		correspondence corresponding author authors preprint draft arxiv date version contact address addresses member senior
		fellow ieee cs student life graduate distinguished contributor contributing mail mails dated electronic articleinfo
		january february march april may june july august september october november december jan feb mar apr jun jul aug sep
		sept oct nov dec`)
	set := map[string]bool{}
	for _, word := range words {
		set[word] = true
	}
	return set
}()

var (
	leftoverWord    = regexp.MustCompile(`\pL+`)
	leftoverFunding = regexp.MustCompile(`(?i)(?:supported|funded|sponsored)(?:\s+in\s+part)?\s+by|\bgrant`)
	leftoverSplit   = regexp.MustCompile(`(?:\.\s*)(?:\p{Lu}\p{Ll})`)
)

// noteLeftovers are the printed pieces of a note's text that no typed value of the front matter holds and that print
// words, each exactly as printed (white space squeezed): what the record has no field for. A name the note prints in another form
// than the typed one ("M. Borges-Quintana" for the typed "Mijail Borges-Quintana", papers3/0790) is left over though its words are typed.
func noteLeftovers(text string, front FrontInput) []string {
	return contactLeftovers(text, front)
}

func contactLeftovers(text string, front FrontInput) []string {
	return leftoversOf(text, front, func(part string, _ map[string]bool) bool { return hasNewWords(part, nil) })
}

// BlockLeftoversTyped returns the pieces of a front-matter block's text not held by any typed value.
func BlockLeftoversTyped(text string, front FrontInput) []string {
	return contactLeftovers(text, front)
}

func leftoversOf(text string, front FrontInput, wanted func(string, map[string]bool) bool) []string {
	typed := frontValues(front)
	known := typedWords(typed)
	var pieces []string
	for _, piece := range printedEmail.Split(text, -1) {
		pieces = append(pieces, cutAtTyped(piece, typed)...)
	}
	var left []string
	for _, piece := range pieces {
		for _, part := range withoutFunding(piece) {
			part = strings.Trim(squeeze(printedNoteContact.ReplaceAllString(part, " ")), " ,;.:([{<)]}>")
			if wanted(part, known) {
				left = addNew(left, []string{part})
			}
		}
	}
	return left
}

func frontValues(front FrontInput) []string {
	values := []string{front.Title}
	for _, author := range front.Authors {
		values = append(values, author.Name)
		values = append(values, author.Affiliations...)
		values = append(values, author.Emails...)
	}
	var kept []string
	for _, value := range values {
		if len([]rune(compact(value))) >= 3 {
			kept = append(kept, value)
		}
	}
	return kept
}

// typedWords are the letter runs (lower case) of the typed values.
func typedWords(values []string) map[string]bool {
	words := map[string]bool{}
	for _, value := range values {
		for _, word := range leftoverWord.FindAllString(value, -1) {
			words[word] = true
		}
	}
	return words
}

// cutAtTyped cuts a text at each occurrence of a typed value (as printed: the same letters, white space free).
func cutAtTyped(text string, typed []string) []string {
	pieces := []string{text}
	for _, value := range typed {
		var pattern strings.Builder
		for _, r := range compact(value) {
			pattern.WriteString(regexp.QuoteMeta(string(r)) + `\s*`)
		}
		cut := regexp.MustCompile(pattern.String())
		var next []string
		for _, piece := range pieces {
			next = append(next, cut.Split(piece, -1)...)
		}
		pieces = next
	}
	return pieces
}

// withoutFunding is the sentences of a text that name no grant.
func withoutFunding(text string) []string {
	var kept []string
	start := 0
	for _, end := range append(leftoverSplit.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		cut := min(end[0]+1, len(text))
		if sentence := text[start:cut]; !leftoverFunding.MatchString(sentence) {
			kept = append(kept, sentence)
		}
		start = cut
	}
	return kept
}

// hasNewWords is whether the text prints a word of three letters that is no label, month or word of a typed value.
func hasNewWords(text string, known map[string]bool) bool {
	for _, word := range leftoverWord.FindAllString(text, -1) {
		if len([]rune(word)) >= 3 && !leftoverLabels[strings.ToLower(word)] && !known[word] {
			return true
		}
	}
	return false
}
