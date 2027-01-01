package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestPageTitleFromPDFTitle(t *testing.T) {
	tests := []struct {
		name        string
		metadata    *paperdoc.Metadata
		wantTitle   string
		rejectTitle string
		forbidH1    bool
	}{
		{
			name:      "no metadata",
			metadata:  nil,
			wantTitle: "<title>Reading copy</title>",
		},
		{
			name:        "pdf title",
			metadata:    &paperdoc.Metadata{PDFTitle: "A <b>  Title"},
			wantTitle:   "<title>A &lt;b&gt; Title</title>",
			rejectTitle: "<title>Reading copy</title>",
			forbidH1:    true,
		},
		{
			name:      "blank pdf title",
			metadata:  &paperdoc.Metadata{PDFTitle: "  "},
			wantTitle: "<title>Reading copy</title>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			paper := landmarkPaper()
			paper.doc.Metadata = tt.metadata
			out := paper.Render()

			if !strings.Contains(out, tt.wantTitle) {
				t.Errorf("Render() output does not contain %q: %q", tt.wantTitle, out)
			}
			if tt.rejectTitle != "" && strings.Contains(out, tt.rejectTitle) {
				t.Errorf("Render() output unexpectedly contains %q", tt.rejectTitle)
			}
			if tt.forbidH1 && strings.Contains(out, "<h1") {
				t.Errorf("Render() output unexpectedly contains an h1")
			}
		})
	}
}
