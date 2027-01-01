package html

import "testing"

func TestLandmarksLanguage(t *testing.T) {
	de := landmarkPaper()
	de.accessible = true
	de.doc.Language = map[string]any{"tag": "de"}

	wantHeader := `<header lang="en">` + statusNotice + de.contentsLink() + `</header>`
	if got := de.pageHeader(); got != wantHeader {
		t.Errorf("German pageHeader() = %q, want %q", got, wantHeader)
	}
	wantSkip := `<a class="skip-link" href="#main" lang="en">Skip to main content</a>`
	if got := de.skipLink(); got != wantSkip {
		t.Errorf("German skipLink() = %q, want %q", got, wantSkip)
	}

	en := landmarkPaper()
	en.accessible = true
	en.doc.Language = map[string]any{"tag": "en-GB"}

	wantHeader = `<header>` + statusNotice + en.contentsLink() + `</header>`
	if got := en.pageHeader(); got != wantHeader {
		t.Errorf("English pageHeader() = %q, want %q", got, wantHeader)
	}
	if got := en.skipLink(); got != SkipLink {
		t.Errorf("English skipLink() = %q, want %q", got, SkipLink)
	}
}
