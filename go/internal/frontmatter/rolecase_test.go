package frontmatter

import (
	"slices"
	"testing"
)

func TestTypedTextWritesTheScripts(t *testing.T) {
	fact := RoleFact{Typed: TypedProbe{Text: "An AMS Title on Lp a subtitle", Scripts: "-----------------^-----------"}}
	if got := typedText(fact); got != "An AMS Title on L^p a subtitle" {
		t.Errorf("typed %q", got)
	}
	if got := typedText(RoleFact{}); got != "" {
		t.Errorf("no typed text: %q", got)
	}
}

func TestTypedTitleMatchesThePrintedCapitals(t *testing.T) {
	if got := typedTitle("A NOTE ON THE WEYL FORMULA FOR BALLS IN "+formulaMark, "A note on the Weyl formula for balls in R^d"); got == "" {
		t.Error("the typed title was refused")
	}
	if got := typedTitle("OMITTING COHESIVE SETS", "Some other title"); got != "" {
		t.Errorf("another text was taken: %q", got)
	}
}

func TestTypedNamesFindEachName(t *testing.T) {
	got := typedNames([]string{"MARCUS SELLERS", "IAN ROSS", "MARTIN KELLY"}, "Marcus Sellers, Ian Ross, and Martin Kelly")
	if !slices.Equal(got, []string{"Marcus Sellers", "Ian Ross", "Martin Kelly"}) {
		t.Errorf("names %q", got)
	}
	if got := typedNames([]string{"ANN AUTHOR"}, "Bob Writer"); got[0] != "" {
		t.Errorf("a missing name was found: %q", got)
	}
}
