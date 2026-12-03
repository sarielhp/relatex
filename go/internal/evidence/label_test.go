package evidence

import "testing"

// An author-year label keeps what natbib's "et~al." expands to and a tie; they read as the
// spaces the PDF prints, and the label is then a supported one. A numbered "1." label is too.
func TestNormalizedLabel(t *testing.T) {
	for label, want := range map[string]string{
		`Amodei et~al., 2016`: "Amodei et al., 2016",
		`Ali et\protect \unskip \protect \penalty \@M \ \ignorespaces al., 2019`: "Ali et al., 2019",
		`Chirita et\penalty \@M \kern 3ptal., 2007`:                              "Chirita et al., 2007",
		`{Ö}zkale, 2014`:               "Özkale, 2014",
		`De Oliveira and Coello, 2013`: "De Oliveira and Coello, 2013",
	} {
		got := normalizedLabel(label)
		if got != want {
			t.Errorf("normalizedLabel(%q) = %q, want %q", label, got, want)
		}
		if !bibliographyLabel.MatchString(got) {
			t.Errorf("label %q rejected", got)
		}
	}
	if !bibliographyLabel.MatchString("12.") || bibliographyLabel.MatchString(`a\b, 2012`) {
		t.Error("numbered label with a period, or a label with a macro, misjudged")
	}
}

// An author-year label whose year is empty (\citeauthoryear{Netflix}{}) reads as the authors and the
// guard's comma (papers6/1039, test/cases/20261124-authoryear-empty-year); a bare comma or a macro is
// still refused.
func TestAuthorYearLabelWithoutYear(t *testing.T) {
	for _, label := range []string{"Netflix,", "Geiger, Lenz, and Urtasun,"} {
		if !bibliographyLabel.MatchString(label) {
			t.Errorf("label %q rejected", label)
		}
	}
	for _, label := range []string{",", `a\b,`, "Netflix, x"} {
		if bibliographyLabel.MatchString(label) {
			t.Errorf("label %q accepted", label)
		}
	}
}
