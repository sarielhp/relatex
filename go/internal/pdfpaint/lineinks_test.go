package pdfpaint

import "testing"

func TestIsLineFont(t *testing.T) {
	for name, want := range map[string]bool{"line10": true, "ABCDEF+LINEW10": true, "LINE10": true, "lcircle10": false, "CMMI10": false, "": false} {
		if IsLineFont(name) != want {
			t.Errorf("IsLineFont(%q) = %v", name, !want)
		}
	}
}
