package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// The jheppub profile (JHEP, JCAP): \maketitle typesets the token registers \auth@toks and \affil@toks.

// papers6/0244 (jcappub): the names bound by their raised letters to the items of \affil@toks.
func TestRoleJheppubBindsTheAffiliationLetters(t *testing.T) {
	shadow := storeShadow(t, "papers6-0244")
	wantNames(t, shadow, "Chunyu Li", "Xin Ren", "Yuhang Yang", "Emmanuel N. Saridakis", "Yi-Fu Cai")
	if len(shadow.Authors) != 5 || shadow.Authors[3].Name != "Emmanuel N. Saridakis" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if got := shadow.Authors[3].Affiliations; len(got) != 3 || !strings.HasPrefix(got[1], "National Observatory of Athens") {
		t.Errorf("Saridakis %q", got)
	}
	if got := shadow.Authors[0].Affiliations; len(got) != 2 || !strings.HasPrefix(got[0], "Department of Astronomy") {
		t.Errorf("Li %q", got)
	}
}

// papers6/1437 (jheppub): the boxes holding an item's first letters ("PS") are no line of the address before.
func TestRoleJheppubDropsTheItemHeadCopies(t *testing.T) {
	shadow := storeShadow(t, "papers6-1437")
	if len(shadow.Authors) != 4 {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if got := shadow.Authors[0].Affiliations; len(got) != 2 || !strings.HasSuffix(got[1], "Eggenstein-Leopoldshafen, Germany") {
		t.Errorf("Anisha %q", got)
	}
	if got := shadow.Authors[1].Affiliations; !slices.Equal(got, []string{"PSI Center for Neutron and Muon Sciences, 5232 Villigen PSI, Switzerland"}) {
		t.Errorf("Biermann %q", got)
	}
}

func TestHeadCopies(t *testing.T) {
	spans := []roleSpan{{owner: 1, text: "a Institute, Land"}, {owner: 2, text: "PS"}, {owner: 3, text: "PS"},
		{owner: 4, text: "PSI Center, Villigen"}, {owner: 5, text: "Li"}, {owner: 6, text: "Other Lab"}}
	var texts []string
	for _, span := range headCopies(spans) {
		texts = append(texts, span.text)
	}
	if want := []string{"a Institute, Land", "PSI Center, Villigen", "Li", "Other Lab"}; !slices.Equal(texts, want) {
		t.Errorf("kept %q, want %q", texts, want)
	}
}

// papers/0211 (PoS): \printAuthors is the authors setter; the first author's mark prints four labels ("a,b,†,∗"), a
// formula longer than a single mark, read as a list of labels.
func TestRolePosReadsALongListOfLabels(t *testing.T) {
	shadow := storeShadow(t, "papers-0211")
	if len(shadow.Authors) != 3 || shadow.Authors[0].Name != "Philipp Isserstedt" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if got := shadow.Authors[0].Affiliations; len(got) != 2 || !strings.HasPrefix(got[1], "Helmholtz Forschungsakademie") {
		t.Errorf("Isserstedt %q", got)
	}
	if got := shadow.Authors[2].Affiliations; len(got) != 1 {
		t.Errorf("Steinert %q", got)
	}
}
