package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

func TestEmailTypedExpandsABraceList(t *testing.T) {
	typed := []string{"ann@example.org", "bob@example.org"}
	if !EmailTyped("{ann, bob}@example.org", typed) || EmailTyped("{ann,carol}@example.org", typed) || EmailTyped("alice50@x.org", typed) {
		t.Error("brace list")
	}
}

// The e-mails \maketitle printed are read from the maketitle tap's items (jheppub's "E-mail:" line, papers/0164).
func TestTitleEmailsReadTheMaketitleTap(t *testing.T) {
	items := []any{}
	for _, word := range []string{"E-mail:", "alice@x.org,", "judy4@x.org"} {
		items = append(items, map[string]any{"type": "text", "text": word, "space": " "})
	}
	records := []map[string]any{
		{"kind": "flow_candidate", "owner": int64(7), "items": items},
		{"kind": "role", "type": "fact", "role": "frontmatter", "tap": "maketitle",
			"spans": []any{map[string]any{"owner": int64(7), "first": int64(1), "last": int64(3)}}},
	}
	if got := strings.Join(TitleEmails(records), " "); got != "alice@x.org judy4@x.org" {
		t.Errorf("emails %q", got)
	}
}

// PACS lines the record has no field for are declared (epl2, papers6/0689).
func TestRoleRecordDeclaresThePACSLines(t *testing.T) {
	shadow := RoleFront{Profile: "epl2", PACS: RoleText{Text: "PACS 73.23.Hk – Coulomb blockade"}, roles: map[string]roleState{}}
	if record := shadow.Record(); !strings.Contains(strings.Join(record.Unobserved, "\n"), "pacs: the PACS lines") ||
		!strings.Contains(strings.Join(record.Unobserved, "\n"), "; printed text «PACS 73.23.Hk – Coulomb blockade»") {
		t.Errorf("unobserved %v", record.Unobserved)
	}
}

// The lines amsart's \urladdr prints ("URL: http://…", label and address) have no field in the record: each is declared
// with its printed text (papers4/0961).
func TestRoleRecordDeclaresTheWebLines(t *testing.T) {
	shadow := RoleFront{Profile: "amsart", WebLines: []string{"URL: http://www.math.example.edu/~ada"}, roles: map[string]roleState{}}
	joined := strings.Join(shadow.Record().Unobserved, "\n")
	if !strings.Contains(joined, "urladdr: an author's web address") || !strings.Contains(joined, "; printed text «URL: http://www.math.example.edu/~ada»") {
		t.Errorf("unobserved %v", joined)
	}
	if joined := strings.Join((RoleFront{Profile: "amsart", roles: map[string]roleState{}}).Record().Unobserved, "\n"); strings.Contains(joined, "urladdr") {
		t.Errorf("declared without a web line: %v", joined)
	}
}

// A declaration names the printed text it declares lost, whole, so the observed check accepts that text and no other;
// a text with a formula or a guillemet names none. An abstract it does not type names its beginning before the first
// formula, when that beginning is long enough to place it (papers6/1437's jheppub abstract).
func TestDeclarationsNameThePrintedText(t *testing.T) {
	if got := PrintedText(" PACS 73.23.Hk –\n Coulomb  blockade "); got != "; printed text «PACS 73.23.Hk – Coulomb blockade»" {
		t.Errorf("printed text %q", got)
	}
	for _, text := range []string{"", "a " + formulaMark + " b", "«quoted»"} {
		if got := PrintedText(text); got != "" {
			t.Errorf("%q names %q", text, got)
		}
	}
	abstract := "We explore the phenomenological consequences of hidden sector interactions, through the " + formulaMark + "-symmetric portal."
	if got := AbstractBegins(abstract); got != "; printed abstract begins «We explore the phenomenological consequences of hidden sector interactions, through the»" {
		t.Errorf("abstract begins %q", got)
	}
	if got := AbstractBegins("The " + formulaMark + " model is new."); got != "" {
		t.Errorf("short beginning %q", got)
	}
	if got := AbstractBegins(strings.Repeat("word ", 100)); len([]rune(got)) > abstractBeginsMax+len("; printed abstract begins «»") {
		t.Errorf("long beginning %q", got)
	}
}

// An abstract set by hand in no role is named by its full printed text: every paragraph, white space as one space, each
// formula as its mark (author's ruling, 2026-11-22); a text too short to place, longer than any abstract or holding a
// guillemet names none.
func TestAHandSetAbstractNamesItsFullText(t *testing.T) {
	paragraphs := []string{" We explore the consequences of hidden\nsector interactions, through the " + formulaMark + "-symmetric portal.",
		"We  also bound them."}
	want := "; printed abstract «We explore the consequences of hidden sector interactions, through the " + formulaMark +
		"-symmetric portal. We also bound them.»"
	if got := PrintedAbstract(paragraphs); got != want {
		t.Errorf("printed abstract %q", got)
	}
	for _, text := range []string{"The " + formulaMark + " model is new.", strings.Repeat("words ", 1300),
		"We explore the consequences of «hidden» sector interactions in detail."} {
		if got := PrintedAbstract([]string{text}); got != "" {
			t.Errorf("%.40q names %.60q", text, got)
		}
	}
}

func TestRoleFrontPointerMutatorsUpdateAuthors(t *testing.T) {
	front := RoleFront{
		Authors: []RoleAuthor{
			{Name: "Ann Lee", Affiliations: []string{"https://example.org", "Dept of Math"}},
			{Name: "Bob Ray"},
		},
		printed: map[string][]string{"authors": {"deptofmath"}},
		upper:   map[string]bool{},
	}
	front.dropStrayWebAddresses()
	if !slices.Equal(front.Authors[0].Affiliations, []string{"Dept of Math"}) {
		t.Errorf("affiliations after dropStrayWebAddresses = %v", front.Authors[0].Affiliations)
	}
	front.bindContactEmails("Ann Lee, Univ, alice@x.org; Bob Ray, bob@x.org")
	if !slices.Equal(front.Authors[0].Emails, []string{"alice@x.org"}) || !slices.Equal(front.Authors[1].Emails, []string{"bob@x.org"}) {
		t.Errorf("emails after bindContactEmails = %v, %v", front.Authors[0].Emails, front.Authors[1].Emails)
	}
}
