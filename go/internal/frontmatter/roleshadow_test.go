package frontmatter

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// roleFixture is the role facts and the flow candidates they name, cut from the stream of a real run of a test
// document (test/role_marks_probe_test.rb's article and amsart sources); the front matter the retired source reader typed is
// kept in the fixtures and read by no test.
func roleFixture(t *testing.T, name string) (records []map[string]any, front map[string]any) {
	t.Helper()
	file, err := os.Open(filepath.Join("testdata", name))
	if os.IsNotExist(err) {
		t.Skip("the store fixtures are not in this tree (they are not published)")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	fixture := value.(map[string]any)
	for _, record := range fixture["records"].([]any) {
		records = append(records, record.(map[string]any))
	}
	return records, fixture["frontmatter"].(map[string]any)
}

func author(name string, affiliations, emails []string) RoleAuthor {
	return RoleAuthor{Name: name, Affiliations: affiliations, Emails: emails}
}

func wantAuthors(t *testing.T, got, want []RoleAuthor) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("authors %+v, want %+v", got, want)
	}
	for index := range want {
		if got[index].Name != want[index].Name || !slices.Equal(got[index].Affiliations, want[index].Affiliations) ||
			!slices.Equal(got[index].Emails, want[index].Emails) {
			t.Errorf("author %d is %+v, want %+v", index+1, got[index], want[index])
		}
	}
}

// The article (kernel profile): three authors, the first with a \thanks, two sharing an address, lines of one block.
func TestRoleShadowReadsTheArticleFrontMatter(t *testing.T) {
	records, _ := roleFixture(t, "role-article.json")
	shadow, ok := RoleShadow(records)
	if !ok || shadow.Profile != "kernel" {
		t.Fatalf("profile %q, %v", shadow.Profile, ok)
	}
	if shadow.Title.Text != "A Title for the Article" || shadow.Title.Style != "" {
		t.Errorf("title %+v", shadow.Title)
	}
	wantAuthors(t, shadow.Authors, []RoleAuthor{
		author("Ann Author", []string{"Department of Things", "Somewhere University"}, []string{"ann@example.org"}),
		author("Bob Writer", []string{"Department of Things", "Somewhere University"}, []string{"bob@example.org"}),
		author("Carol Third", []string{"Other Institute"}, []string{}),
	})
	if shadow.Abstract.Text != "An abstract with "+formulaMark+formulaMark+" in it." {
		t.Errorf("abstract %q", shadow.Abstract.Text)
	}
}

// The amsart document: printed in capitals (the style, not the text, says so), addresses by author, keywords.
func TestRoleShadowReadsTheAmsartFrontMatter(t *testing.T) {
	records, _ := roleFixture(t, "role-amsart.json")
	shadow, ok := RoleShadow(records)
	if !ok || shadow.Profile != "amsart" {
		t.Fatalf("profile %q, %v", shadow.Profile, ok)
	}
	if shadow.Title != (RoleText{Text: "AN AMS TITLE", Style: "uppercase"}) || shadow.NamesStyle != "uppercase" {
		t.Errorf("title %+v, names style %q", shadow.Title, shadow.NamesStyle)
	}
	wantAuthors(t, shadow.Authors, []RoleAuthor{
		author("ANN AUTHOR", []string{"Dept of Things, Somewhere U"}, []string{"ann@example.org"}),
		author("BOB WRITER", []string{"Dept of Things, Somewhere U", "Elsewhere"}, []string{"bob@example.org"}),
	})
	if shadow.Abstract.Text != "The abstract of an AMS paper." || shadow.Keywords.Text != "graphs, trees" {
		t.Errorf("abstract %q, keywords %q", shadow.Abstract.Text, shadow.Keywords.Text)
	}
}

// A stream with no facts of a profile (no roles-0.1) says nothing; one that names no profile is a fact of its own.
func TestRoleShadowNeedsAProfile(t *testing.T) {
	if _, ok := RoleShadow(nil); ok {
		t.Error("a stream without role facts has no shadow")
	}
	none := []map[string]any{{"kind": "role", "type": "fact", "role": "profile", "unobserved": "no profile"}}
	if _, ok := RoleShadow(none); ok || !RoleNoProfile(none) {
		t.Error("no profile is reported as such")
	}
}

// A tap that never ran (no keywords typed) is an observed absence; an undefined one is unobserved.
func TestRoleShadowTellsAnAbsenceFromAMissingTap(t *testing.T) {
	facts := []map[string]any{
		{"kind": "role", "type": "fact", "role": "title", "profile": "p", "unobserved": "tap not executed"},
		{"kind": "role", "type": "fact", "role": "abstract", "profile": "p", "unobserved": "tap undefined: abstract"},
	}
	shadow, _ := RoleShadow(facts)
	if !shadow.roles["title"].observed || shadow.roles["abstract"].observed || shadow.roles["abstract"].why != "tap undefined: abstract" {
		t.Errorf("roles %+v", shadow.roles)
	}
}
