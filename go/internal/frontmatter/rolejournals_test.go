package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// Front-matter profiles of journal classes (docs/reviews/collector-2026-11.md, "Front matter migration": aa, snjnl,
// achemso, svjour): fixtures of local conversions of stored papers (testdata/role-store-*.json, the role marks of the new
// build). The printed addresses are bound by the marks the page prints.

// wantTyped checks the typed affiliations (and e-mails, when want gives them) of the author at index.
func wantTyped(t *testing.T, front []FrontAuthor, index int, affiliations []string, emails ...string) {
	t.Helper()
	name, typedAffiliations, typedEmails := typedAuthor(t, front, index)
	if !slices.Equal(typedAffiliations, affiliations) {
		t.Errorf("%s: affiliations %q, want %q", name, typedAffiliations, affiliations)
	}
	if emails != nil && !slices.Equal(typedEmails, emails) {
		t.Errorf("%s: e-mails %q, want %q", name, typedEmails, emails)
	}
}

// papers3/0567 (achemso): the names carry note symbols after their commas ("Tommaso Giovannini,∗,‡,¶"), the addresses
// print the symbols before them; each author gets the addresses its symbols name. The e-mail line ("E-mail: a; b")
// names no author and is not typed.
func TestRoleRecordAchemsoBindsBySymbols(t *testing.T) {
	record := storeRecord(t, "papers3-0567")
	typed := typedFront(record)
	pisa := "Scuola Normale Superiore, Classe di Scienze, Piazza dei Cavalieri 7, 56126, Pisa, Italy"
	rome := "Department of Physics and INFN, University of Rome Tor Vergata, Via della Ricerca Scientifica 1, 00133, " +
		"Rome, Italy"
	instm := "Consorzio Interuniversitario Nazionale per la Scienza e Tecnologia dei Materiali (INSTM), UdR "
	wantTyped(t, typed, 0, []string{pisa})
	wantTyped(t, typed, 2, []string{rome, instm + "Roma Tor Vergata, Via della Ricerca Scientifica 1, 00133, Rome, Italy"})
	wantTyped(t, typed, 3, []string{pisa, instm + "Pisa-SNS, Piazza dei Cavalieri 7, 56126 Pisa, Italy."})
}

// papers3/0777 (aa): the marks print after the commas ("B. Barna,¹ R. Wünsch,²"); \aainstitutename numbers the
// institutes, and the e-mail printed inside the first goes to the author marked 1.
func TestRoleRecordAaBindsByInstituteNumbers(t *testing.T) {
	record := storeRecord(t, "papers3-0777")
	typed := typedFront(record)
	prague := "Astronomical Institute, Academy of Sciences, Boční II 1401, Prague, Czech Republic"
	wantTyped(t, typed, 0, []string{"Physics Institute, University of Szeged, Dóm tér 9, Szeged, 6723, Hungary"},
		"bob51xxxxxxxxxxxxx@example.org")
	wantTyped(t, typed, 1, []string{prague}, []string{}...)
	wantTyped(t, typed, 4, []string{prague})
	wantTyped(t, typed, 3, []string{"Department of Physics and Astronomy, University of California, Los Angeles, " +
		"CA 90095-1547, USA"})
}

// papers/0114 (sn-jnl): the addresses bind by their numbers; the "*Corresponding author(s). E-mail(s):" line (the
// profile's label "*" before \corrauthemail) goes to the one name marked "*" (Bo Wang, 1,2,3,4*).
func TestRoleRecordSnJnlBindsTheCorrespondingEmail(t *testing.T) {
	record := storeRecord(t, "papers-0114")
	typed := typedFront(record)
	// The printed abstract (the \@abstract slot, its heading trimmed) is the abstract role's text.
	if abstract := record.Abstract; !strings.HasPrefix(abstract, "High-throughput omics profiling") {
		t.Errorf("abstract %q", abstract)
	}
	toronto := ", University of Toronto, " + "Toronto, Ontario, Canada."
	wantTyped(t, typed, 1, []string{"Department of Molecular Genetics" + toronto,
		"Princess Margaret Cancer Centre, University Health Network, Toronto, Ontario, Canada."}, []string{}...)
	wantTyped(t, typed, 5, []string{"Peter Munk Cardiac Centre, University Health Network, Toronto, Ontario, Canada.",
		"Vector Institute for Artificial Intelligence, , Toronto, Ontario, Canada.", "Department of Computer Science" + toronto,
		"Department of Laboratory Medicine and Pathobiology" + toronto}, "carol52xxxxxx@example.org")
}

// A note symbol beside an address number ("1*", sn-jnl's corresponding address) does not link; the number does.
func TestSegmentLinksByTheNumberBesideANoteSymbol(t *testing.T) {
	seg := segment{label: "1*"}
	if seg.linked([]string{"2", "*"}) || !seg.linked([]string{"1"}) {
		t.Error("the star of a numbered address links")
	}
	if !(segment{label: "*"}).linked([]string{"2", "*"}) {
		t.Error("a star alone does not link")
	}
}

// papers/0015 (aa.cls 6, the svjour profile): \institutename numbers the institutes; an institute set over two lines
// ("2 Université Bordeaux 1; …" and "3 CNRS/INSU …") stays two addresses, bound by the names' marks.
func TestRoleRecordSvjourBindsByInstituteNumbers(t *testing.T) {
	record := storeRecord(t, "papers-0015")
	typed := typedFront(record)
	wantTyped(t, typed, 0, []string{"Astrophysikalisches Institut und Universitäts-Sternwarte, Schillergässchen 2-3 " +
		"D - 07745 Jena, Germany"})
	wantTyped(t, typed, 1, []string{"Université Bordeaux 1; Laboratoire d’Astrophysique de Bordeaux (LAB)",
		"CNRS/INSU - UMR5804 ; BP 89, F-33270 Floirac, France"})
	wantTyped(t, typed, 11, []string{"IRAM, 300 rue de la piscine, F-38406 Saint Martin d’Hères, France"})
}

// papers/0015 (aa.cls 6): the keywords are a slot of their own (\@keywords, set after \begin{document}), so the abstract
// ends where it prints; before, "Key words. …" was typed as the abstract's last paragraph.
func TestRoleSvjourKeepsTheKeywordsOutOfTheAbstract(t *testing.T) {
	shadow := storeShadow(t, "papers-0015-keywords")
	if text := shadow.Abstract.Text; strings.Contains(text, "Key words") || !strings.HasSuffix(text, "might be inhibited.") {
		t.Errorf("abstract ends %q", Clip(text[max(0, len(text)-80):], 80))
	}
	if !strings.HasPrefix(shadow.Keywords.Text, "Stars: circumstellar matter") {
		t.Errorf("keywords %q", shadow.Keywords.Text)
	}
}
