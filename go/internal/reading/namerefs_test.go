package reading

import (
	"testing"
)

func TestPlainTitle(t *testing.T) {
	cases := map[string]string{
		"Key  Lemma":     "Key Lemma",
		"":               "",
		`Erd{\H o}s`:     "",
		"A~B":            "",
		"On $x$":         "",
		"Pairwise draws": "Pairwise draws",
	}
	for title, want := range cases {
		if got := plainTitle(&LabelRecord{Title: title}); got != want {
			t.Errorf("plainTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestLocatorTitleLeavesFormulasOut(t *testing.T) {
	if got := locatorTitle(&LabelRecord{Title: "Round $4$: Multi-feasibility"}); got != "Round : Multi-feasibility" {
		t.Errorf("locatorTitle = %q", got)
	}
	if got := plainTitle(&LabelRecord{Title: "Round $4$: Multi-feasibility"}); got != "" {
		t.Errorf("a title with a formula is no plain title: %q", got)
	}
}

func TestTitleHead(t *testing.T) {
	cases := []struct {
		name, text, number, title string
		want                      bool
	}{
		{"a heading", "Pairwise random numbers", "", "Pairwise random numbers", true},
		{"a run-in heading", "S1 Appendix In this appendix", "", "S1 Appendix", true},
		{"glued to its paragraph", "SI Video.1Restorations of", "", "SI Video.1", true},
		{"a numbered heading", "3 Methods", "3", "Methods", true},
		{"a chapter", "Chapter 1 Introduction", "1", "Introduction", true},
		{"a caption", "Fig. 1.1: Overview of all", "1.1", "Overview", true},
		{"a caption with another number", "Figure 1.2: Overview", "1.1", "Overview", false},
		{"two words before the number", "See Figure 1.1: Overview", "1.1", "Overview", false},
		{"no number to find", "Chapter Introduction", "", "Introduction", false},
		{"a titled theorem", "Lemma 4 (Key Lemma). For all S", "4", "Key Lemma", true},
		{"a title far in the body", "Lemma 4. We prove the claim of 3 steps (Key Lemma)", "4", "Key Lemma", false},
		{"another theorem number", "Lemma 5 (Key Lemma).", "4", "Key Lemma", false},
		{"another title", "Lemma 4 (Main Lemma).", "4", "Key Lemma", false},
	}
	for _, test := range cases {
		if got := titleHead(test.text, test.number, test.title); got != test.want {
			t.Errorf("%s: titleHead = %v, want %v", test.name, got, test.want)
		}
	}
}

// namerefEvidence: a subsection* heading, a run-in paragraph* and a titled lemma, each with a label.
func namerefEvidence() *Evidence {
	heading := textBlock("heading", "section", int64(2), "Pairwise random numbers")
	heading.Owner = int64(21)
	runin := textBlock("runin", "paragraph", int64(3), "S1 Appendix Details follow here.")
	runin.Owner = int64(31)
	lemma := textBlock("lemma", "theorem", int64(4), "Lemma 4 (Key Lemma). For all S.")
	lemma.Owner = int64(41)
	records := []map[string]any{
		{"kind": "candidate", "seq": int64(2), "group": "paragraph", "role": "section", "text": "Pairwise random numbers",
			"entity": int64(2), "candidate": int64(21)},
		{"kind": "candidate", "seq": int64(6), "group": "paragraph", "role": "paragraph", "text": "S1 Appendix Details follow here.",
			"entity": int64(3), "candidate": int64(31)},
	}
	return testEvidence(records, []*Block{heading, runin, lemma})
}

func TestNamerefUse(t *testing.T) {
	e := namerefEvidence()
	e.titles = map[any]string{"s": "Pairwise random numbers", "k": "Key Lemma"}
	heading := &Target{Label: "s", Number: "", Block: "heading"}
	lemma := &Target{Label: "k", Number: "4", Block: "lemma"}
	if !e.namerefUse(heading, "Pairwise random numbers") || !e.namerefUse(lemma, "Key Lemma") {
		t.Error("a use printing the title of a target showing it must verify")
	}
	for name, use := range map[string]bool{
		"another text":        e.namerefUse(lemma, "Lemma 4"),
		"a different case":    e.namerefUse(lemma, "key lemma"),
		"a target of another": e.namerefUse(heading, "Key Lemma"),
		"an unknown label":    e.namerefUse(&Target{Label: "none", Number: "", Block: "heading"}, "Pairwise random numbers"),
	} {
		if use {
			t.Errorf("%s: the use must stay unlinked text", name)
		}
	}
}
