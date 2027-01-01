package mathintent

import (
	"strconv"
	"strings"
	"unicode"
)

// missing stands for an argument whose text is empty.
const missing = "(missing)"

// Describe says in plain words what a formula part means under the concept name: the concept's
// wording with the texts of its arguments in place. Arguments the wording does not name follow it. An
// unknown concept is its own name.
func Describe(name Concept, part string, args []string) string {
	spec, ok := Lookup(name)
	if !ok {
		return string(name)
	}
	texts := make([]string, len(args))
	for index, arg := range args {
		if texts[index] = arg; strings.TrimSpace(arg) == "" {
			texts[index] = missing
		}
	}
	switch {
	case name == NamedSymbol:
		return part + " is " + spec.Fallback
	case name == NamedSpace:
		return describeSpace(part)
	case name == SobolevSpace && len(texts) > 0:
		return "the Sobolev space " + strings.TrimSuffix(part, "("+args[0]+")") + " on " + texts[0]
	case name == Expectation && len(texts) == 2:
		return fill(spec.Fallback, texts[:1]) + " under " + texts[1]
	}
	return fill(spec.Fallback, texts)
}

// Say is the wording of Describe as a reading: without the explanation after its comma or
// parenthesis. It is "" for a name outside the vocabulary; complete is false when the wording and the
// arguments do not fit one to one.
func Say(name Concept, args []string) (text string, complete bool) {
	spec, ok := Lookup(name)
	if !ok {
		return "", false
	}
	wording, _, _ := strings.Cut(spec.Fallback, ", ")
	wording, _, _ = strings.Cut(wording, " (")
	if name == Expectation && len(args) == 2 {
		wording += " under $2"
	}
	return fill(wording, args), strings.Count(wording, "$") == len(args)
}

// describeSpace names a space by its whole notation; an index is no power there.
func describeSpace(part string) string {
	text := "a space denoted " + part
	if _, index, found := strings.Cut(part, "^"); found && !strings.ContainsAny(index, "^_({ ") {
		text += "; " + index + " is an index, not a power"
	}
	return text
}

// fill puts texts in the places of a wording. A place without a text ends the wording before it.
func fill(wording string, texts []string) string {
	var out strings.Builder
	rest := []string{}
	for index, text := range texts {
		before, after, found := strings.Cut(wording, "$"+strconv.Itoa(index+1))
		if !found {
			rest = append(rest, text)
			continue
		}
		out.WriteString(before + text)
		wording = after
	}
	if before, _, unfilled := strings.Cut(wording, "$"); unfilled {
		wording = openEnds.Replace(before + "$")
	}
	out.WriteString(wording)
	if len(rest) > 0 {
		out.WriteString(", with " + strings.Join(rest, ", "))
	}
	return out.String()
}

// openEnds takes away the words that lead to an argument the part does not have.
var openEnds = strings.NewReplacer(" applied to $", "", " with respect to $", "", " of $", "", " and $", "", "$", missing)

// Reads tells whether text can be an operand: it has a letter, a digit or a number-like symbol, so a
// lone comma or star is none.
func Reads(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '∞' || r == '∅' })
}
