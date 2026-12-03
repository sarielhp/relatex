package reading

import "testing"

// sourceFails reports whether validateSource refuses the row.
func sourceFails(row *DiagnosticRecord) bool {
	p := &pageEvidence{input: &StreamInput{End: EndRecord{Pages: int64(3), Seq: int64(9)}}}
	return p.validateSource(row) != nil
}

func pageTotalRow(source string, anchor any) *DiagnosticRecord {
	return &DiagnosticRecord{
		ValidPageTotalKeys: true, Source: source, PackageSHA256: totPagesPackage, Label: "TotPages",
		Anchor: anchor, Total: int64(3), Cached: int64(3), Shipouts: int64(3), Seq: int64(5),
	}
}

// The hyperref writer carries an anchor; totpages without hyperref writes none and is accepted only as such.
func TestPageTotalSourceAnchors(t *testing.T) {
	cases := []struct {
		name   string
		row    *DiagnosticRecord
		failed bool
	}{
		{"hyperref anchored", pageTotalRow("totpages-2.00-hyperref", "page.3"), false},
		{"hyperref no anchor", pageTotalRow("totpages-2.00-hyperref", nil), true},
		{"plain empty anchor", pageTotalRow("totpages-2.00", ""), false},
		{"plain with anchor", pageTotalRow("totpages-2.00", "page.3"), true},
		{"plain no anchor", pageTotalRow("totpages-2.00", nil), true},
		{"unknown source", pageTotalRow("totpages-2.01", ""), true},
	}
	for _, c := range cases {
		if got := sourceFails(c.row); got != c.failed {
			t.Errorf("%s: failed = %v, want %v", c.name, got, c.failed)
		}
	}
}
