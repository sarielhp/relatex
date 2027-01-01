package html

import "testing"

// Each printed label names its entry; a range prints its ends, and the note after the labels holds no citation.
func TestCitationCluster(t *testing.T) {
	entry := func(id int64, number string) map[string]any { return map[string]any{"id": id, "number": number} }
	numbers := []map[string]any{entry(7, "7"), entry(8, "8"), entry(9, "9"), entry(10, "10")}
	for _, test := range []struct {
		text string
		want []string
	}{
		{" [7], [8], [9], [10]", []string{"7", "8", "9", "10"}},
		{" [7–10]", []string{"7", "10"}},
		{" [10,\u20097]", []string{"10", "7"}},
		{" [7,8, Theorem 9]", []string{"7", "8"}},
		{" [78]", []string{}},
	} {
		cluster := &citationCluster{id: 1, found: map[int]bool{}, entries: numbers, texts: make([]string, 4)}
		compareCited(t, test.text, cluster.read(test.text), test.want)
	}
	years := func() *citationCluster {
		return &citationCluster{id: 2, entries: []map[string]any{entry(1, "Qi, 2017a"), entry(2, "Qi, 2017b")},
			texts: []string{"Qi, C.; and Su, H. 2017a. Pointnet.", "Qi, C. 2017b. Pointnet++."}}
	}
	compareCited(t, "authors", years().read(" (Qi and Su 2017a; 2017b)"), []string{"Qi and Su 2017a", "2017b"})
	compareCited(t, "another author", years().read(" (Li 2017a; 2017b)"), []string{})
	compareCited(t, "too few", years().read(" (Qi 2017a)"), []string{})
}

func compareCited(t *testing.T, text string, found []textCitation, want []string) {
	t.Helper()
	if len(found) != len(want) {
		t.Fatalf("%s: %v, want %v", text, found, want)
	}
	for index, cited := range found {
		if got := cited.end - cited.start; got != len(want[index]) {
			t.Errorf("%s: citation %d has %d characters, want %q", text, index, got, want[index])
		}
	}
}
