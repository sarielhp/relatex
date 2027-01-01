package browser

import "testing"

func TestNoticeLinksLeadWhereTheyPrint(t *testing.T) {
	for _, row := range []struct {
		href, printed string
		want          bool
	}{
		{"https://pos.sissa.it/", "https://pos.sissa.it/", true},
		{"https://doi.org/10.1109/ICIP4.2020.9", "10.1109/ICIP4.2020.9", true},
		{"https://doi.org/10.1109/ICIP4.2020.8", "10.1109/ICIP4.2020.9", false},
		{"10.1109/ICIP4.2020.9", "10.1109/ICIP4.2020.9", false},
		{"https://example.org/", "https://pos.sissa.it/", false},
		{"here", "here", false},
	} {
		if got := leadsWhereItPrints(row.href, row.printed); got != row.want {
			t.Errorf("%q printed as %q: %v", row.href, row.printed, got)
		}
	}
}
