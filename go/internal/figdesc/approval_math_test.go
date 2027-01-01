package figdesc

import (
	"strings"
	"testing"
)

func TestApprovalTablesRoundTripAndKeepComments(t *testing.T) {
	text := `# figures and formulas

[approval]
# figure consent
upload = true
approved = "2026-12-20"
command = "describe"

# between tables
[approval.math]
# formula consent
upload = true
approved = "2026-12-20"
command = "math draft"

[figs.a]
# figure entry
alt = "A curve."
`
	sidecar, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	if !sidecar.Approval.Upload || sidecar.Approval.Command != "describe" {
		t.Fatalf("figure approval %+v", sidecar.Approval)
	}
	if !sidecar.MathApproval.Upload || sidecar.MathApproval.Command != "math draft" {
		t.Fatalf("math approval %+v", sidecar.MathApproval)
	}
	if got := string(sidecar.Bytes()); got != text {
		t.Errorf("an unedited sidecar changed:\n%s", got)
	}
	if err := sidecar.RecordMathApproval(Approval{Upload: true, Approved: "2026-12-21", Command: "math draft"}); err != nil {
		t.Fatal(err)
	}
	updated := string(sidecar.Bytes())
	for _, kept := range []string{"# figures and formulas", "# figure consent", "# between tables", "# figure entry", `command = "describe"`} {
		if !strings.Contains(updated, kept) {
			t.Errorf("recording math lost %q:\n%s", kept, updated)
		}
	}
	if !strings.Contains(updated, `approved = "2026-12-21"`) || sidecar.Approval.Approved != "2026-12-20" {
		t.Errorf("math table not updated or figure approval changed:\n%s", updated)
	}
}

func TestApprovalMathRejectsUnknownKey(t *testing.T) {
	_, err := Parse("[approval.math]\nupload = true\nbogus = \"x\"\n")
	if err == nil || !strings.Contains(err.Error(), `line 3: unknown key "bogus"; [approval.math] takes`) {
		t.Errorf("Parse error = %v", err)
	}
}

func TestLegacyMathApprovalIsNotFigureConsent(t *testing.T) {
	sidecar, err := Parse("[approval]\nupload = true\napproved = \"2026-12-20\"\ncommand = \"math draft\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if sidecar.Approval.Upload || !sidecar.MathApproval.Upload || sidecar.MathApproval.Command != "math draft" {
		t.Errorf("legacy approval %+v %+v", sidecar.Approval, sidecar.MathApproval)
	}
}
