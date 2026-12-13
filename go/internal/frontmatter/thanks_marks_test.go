package frontmatter

import (
	"slices"
	"testing"
)

func TestBindNoteEmailsFoldsAsteriskMarks(t *testing.T) {
	authors := []RoleAuthor{
		{Name: "Alice", Marks: []string{"∗"}},
		{Name: "Bob", Marks: []string{"†"}},
	}
	if !noteEmailsAuthor("*", authors[0].Marks, false) {
		t.Fatal("noteEmailsAuthor did not match ASCII '*' against Unicode '∗'")
	}
	if !noteAddressAuthor(true, "*", authors[0].Marks, false) {
		t.Fatal("noteAddressAuthor did not match ASCII '*' against Unicode '∗'")
	}
	binder := noteBinder{
		authors: []FrontAuthor{{Name: "Alice"}, {Name: "Bob"}},
		shadow:  RoleFront{Authors: authors},
	}
	if got, ok := binder.carriers("*"); !ok || !slices.Equal(got, []int{0}) {
		t.Fatalf("carriers('*') = (%v, %v), want ([0], true)", got, ok)
	}
}

func TestAllInstancesIncludesLaterAuthorThanks(t *testing.T) {
	spans := []roleSpan{
		{inst: 2, call: 2, text: "† bob@example.org"},
		{inst: 1, call: 1, text: "* alice@example.org"},
	}
	got := allInstances(spans)
	want := []string{"* alice@example.org", "† bob@example.org"}
	if !slices.Equal(got, want) {
		t.Fatalf("allInstances = %v, want %v", got, want)
	}
}
