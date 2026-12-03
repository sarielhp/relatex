package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// Collector step 6, the elsarticle profile: fixtures of stored elsarticle papers (testdata/role-store-*.json). The names
// are one line (\elsauthors), the addresses another role (\elsaddress), each opened by its raised letter.

// papers2/0389: an address set on two lines goes on after its mark (the comma that ends its first line kept); the letter
// of a mark captured in a box of its own is no address.
func TestRoleElsarticleReadsAnAddressOverTwoLines(t *testing.T) {
	shadow := storeShadow(t, "papers2-0389")
	if want := []string{"Yunlong Zhu", "Zuling Chang", "Martianus Frederic Ezerman", "Qiang Wang"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	want := []string{"School of Physical and Mathematical Sciences, Nanyang Technological University, 21 Nanyang Link, Singapore 637371."}
	if !slices.Equal(shadow.Authors[2].Affiliations, want) {
		t.Errorf("third author %+v", shadow.Authors[2])
	}
}

// papers6/1119, the unlabelled \address form: names, their address in \footnotesize, the next names; a names line after
// an address line opens the next author entry (lines: sized).
func TestRoleElsarticleSplitsTheUnlabelledGroupsBySize(t *testing.T) {
	shadow := storeShadow(t, "papers6-1119")
	if want := []string{"Gaurav Tomar", "Sunghyun Kang", "Stefano Scopel"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if !slices.Equal(shadow.Authors[2].Affiliations, []string{"Department of Physics, Sogang University, Seoul, Korea, 121-742"}) {
		t.Errorf("third author %+v", shadow.Authors[2])
	}
}

// papers6/0933: two \footnotetext typed inside the abstract environment are set at the foot of the page, not in it.
func TestRoleAbstractLeavesOutFootnotes(t *testing.T) {
	shadow := storeShadow(t, "papers6-0933")
	if text := shadow.Abstract.Text; !strings.HasPrefix(text, "Retrieval-Augmented Generation") {
		t.Errorf("abstract %.80q", text)
	}
}

func TestSizeGroupsLeavesSeveralEntries(t *testing.T) {
	spans := []roleSpan{{inst: 1, size: 10}, {inst: 2, size: 8}, {inst: 2, size: 10}}
	if got := sizeGroups(spans); got[2].inst != 2 {
		t.Errorf("groups %+v", got)
	}
	got := sizeGroups([]roleSpan{{inst: 1, size: 10}, {inst: 1, size: 10}, {inst: 1, size: 8}, {inst: 1}, {inst: 1, size: 10}})
	if insts := []int64{got[0].inst, got[1].inst, got[2].inst, got[3].inst, got[4].inst}; !slices.Equal(insts, []int64{1, 1, 1, 1, 2}) {
		t.Errorf("instances %v", insts)
	}
}

// papers5/1359: a mark of four letters ("a,b,c,d,") is longer than a short run of small glyphs but still a mark; a long
// address measured in a box without its letter gives way to the labelled line.
func TestRoleElsarticleReadsLongMarkLists(t *testing.T) {
	shadow := storeShadow(t, "papers5-1359")
	if want := []string{"I.S. Burmistrov", "V. Yu. Kachorovskii", "I.V. Gornyi", "A.D. Mirlin"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if len(shadow.Authors[0].Affiliations) != 4 || len(shadow.Authors[2].Affiliations) != 4 ||
		shadow.Authors[2].Affiliations[2] != "Institut für Theorie der kondensierten Materie, Karlsruhe Institute of Technology, 76128 Karlsruhe, Germany" {
		t.Errorf("affiliations %+v", shadow.Authors)
	}
}
