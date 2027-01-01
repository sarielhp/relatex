package evidence

import (
	"slices"
	"testing"
)

// biblatex sorts a citation without the keys it has no entry for, and under the entry's key for an alias; natbib's order has every key.
func TestTheKeysOfASortedCitation(t *testing.T) {
	for _, test := range []struct {
		source, sorted            string
		requested, want, unsorted []string // want nil: refused
	}{
		{biblatexSource, "b,a", []string{"a", "b"}, []string{"b", "a"}, nil},
		{biblatexSource, "", []string{"none"}, []string{"none"}, []string{"none"}},
		{biblatexSource, "a", []string{"none", "a"}, []string{"a", "none"}, []string{"none"}},
		{biblatexSource, "a", []string{"alias"}, []string{"a"}, []string{"alias"}},
		{biblatexSource, "a", []string{"alias", "other"}, []string{"a"}, []string{"alias", "other"}},
		{biblatexSource, "a,b", []string{"a"}, nil, nil},
		{"natbib-command-hooks", "a", []string{"none", "a"}, nil, nil},
		{"natbib-command-hooks", "", []string{"none"}, nil, nil},
	} {
		c := &citationEvidence{}
		got, err := c.sortedKeys(CitationEvent{Source: test.source, Keys: test.sorted}, test.requested)
		unsorted := []string(nil)
		for _, cited := range c.unsorted {
			unsorted = append(unsorted, cited.key)
		}
		if !slices.Equal(got, test.want) || (err != nil) != (test.want == nil) || !slices.Equal(unsorted, test.unsorted) {
			t.Errorf("%q for %v: %v, %v, without an entry %v", test.sorted, test.requested, got, err, unsorted)
		}
	}
}
