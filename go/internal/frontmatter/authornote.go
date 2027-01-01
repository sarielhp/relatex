package frontmatter

import "strings"

// What REVTeX's \altaffiliation adds to a name is a note to the author, whatever it says ("Co-first author",
// papers4/0887; "Hubble Fellow", papers5/1318; "Present address: …", papers/0209; a street, papers4/0882): TeX marks its
// text as author_note, inside the class's note that the author's name calls. The document holds it in that note, word
// for word; no part of it is typed as an address, and none of it is declared as left over.

// authorNoteTexts are the printed texts of the notes to authors, each once.
func authorNoteTexts(spans []roleSpan) []string {
	var texts []string
	for _, span := range dedupe(spans) {
		if text := strings.TrimSpace(withoutMarkText(span.text)); text != "" {
			texts = append(texts, text)
		}
	}
	return texts
}

// withoutAuthorNotes is the text of a title note without the notes to its author.
func withoutAuthorNotes(text string, notes []string) string {
	if len(notes) == 0 {
		return text
	}
	return strings.Join(cutAtTyped(text, notes), " ")
}
