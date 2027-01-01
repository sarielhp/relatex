package frontmatter

import (
	"slices"
	"testing"
)

// TestNotesToAuthorsAreNoLeftOver: what \altaffiliation adds is cut from the class's note before an address or a left-over
// text is looked for in it; the e-mail beside it stays.
func TestNotesToAuthorsAreNoLeftOver(t *testing.T) {
	notes := authorNoteTexts([]roleSpan{{text: "12 Appletree Street, Springfield"}, {text: "12 Appletree Street, Springfield"}, {text: " "}})
	if !slices.Equal(notes, []string{"12 Appletree Street, Springfield"}) {
		t.Fatalf("notes %q", notes)
	}
	text := "Electronic address: a.b@x.org; 12 Appletree Street, Springfield"
	front := leftoverFront("Ann Lee", "retired")
	if got := noteLeftovers(text, front); len(got) != 1 {
		t.Errorf("without the mark %q is declared", got)
	}
	if got := noteLeftovers(withoutAuthorNotes(text, notes), front); len(got) != 0 {
		t.Errorf("a note to the author is declared as left over: %q", got)
	}
	if got := withoutAuthorNotes(text, nil); got != text {
		t.Errorf("a note without such text became %q", got)
	}
}
