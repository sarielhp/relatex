package frontmatter

import (
	"slices"
	"testing"
)

// Collector step 6, the llncs profile: fixtures of stored llncs papers (testdata/role-store-*.json). llncs sets the
// authors twice, first in a box that counts them (where \and prints nothing), and the institutes by \institutename.

// papers2/0339 (ECCV): the counting copy of the names and of the affiliations typed in \author is dropped, so the names
// line comes first and the affiliations bind by their marks.
func TestRoleLLNCSDropsTheCountingCopy(t *testing.T) {
	shadow := storeShadow(t, "papers2-0339")
	if want := []string{"Haoran Wang", "Tong Shen", "Wei Zhang", "Ling-Yu Duan", "Tao Mei"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if !slices.Equal(shadow.Authors[3].Affiliations, []string{"Peking University"}) {
		t.Errorf("fourth author %+v", shadow.Authors[3])
	}
}

// papers6/0584: a glyph without a character (\Letter) set in a box of its own is a mark, not a names line.
func TestRoleLLNCSReadsAnUnmappedGlyphAsAMark(t *testing.T) {
	shadow := storeShadow(t, "papers6-0584")
	wantNames(t, shadow, "Jinghong Zheng", "Changlong Jiang", "Jiaqi Li", "Haohong Kuang", "Hang Xu", "Tingbing Yan")
	if len(shadow.Authors) != 6 || shadow.Authors[0].Name != "Jinghong Zheng" || shadow.Authors[5].Name != "Tingbing Yan" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
}

// papers4/1100: the \thanks symbol is a formula (\star); the note's e-mail goes to the author it marks.
func TestRoleLLNCSBindsAStarNote(t *testing.T) {
	shadow := storeShadow(t, "papers4-1100")
	wantNames(t, shadow, "Heba El-Shimy", "Hind Zantout", "Michael A. Lones", "Neamat El Gayar")
	if len(shadow.Authors) != 4 || !slices.Equal(shadow.Authors[0].Emails, []string{"bob61xx@x.org"}) ||
		len(shadow.Authors[1].Emails) != 0 {
		t.Fatalf("authors %+v", shadow.Authors)
	}
}
