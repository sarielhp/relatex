package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func titleDocument(pdfTitle string) *paperdoc.Document {
	words, formula := "Bounds for ", "m"
	mathML := `<math><semantics><mrow><mi>𝑛</mi><mo>&#x2062;</mo><mi>𝑘</mi></mrow><annotation>nk</annotation></semantics></math>`
	return &paperdoc.Document{
		BlockOrder: []string{"h"},
		Metadata:   &paperdoc.Metadata{PDFTitle: pdfTitle},
		Nodes: map[string]*paperdoc.Node{
			"h": {Type: "heading", Content: []*paperdoc.Span{{Type: "text", Text: &words}, {Type: "math", Node: &formula}}},
			"m": {Type: "math", MathML: &mathML},
		},
	}
}

// The order of a page's name: the title role's words, the PDF's title, the first heading, the main file.
func TestChooseTitle(t *testing.T) {
	bare := &paperdoc.Document{}
	for name, tc := range map[string]struct {
		document *paperdoc.Document
		declared string
		want     pageTitle
	}{
		"declared":  {titleDocument("From PDF"), " A \n Title ", pageTitle{"A Title", "declared"}},
		"pdf":       {titleDocument("From PDF"), "", pageTitle{"From PDF", "pdf"}},
		"heading":   {titleDocument(""), "", pageTitle{"notes.tex: Bounds for nk", "heading"}},
		"main file": {bare, "", pageTitle{"notes.tex", "main_file"}},
	} {
		if got := chooseTitle(tc.document, tc.declared, "src/notes.tex"); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
	}
}

// A stand-in title is recorded in the metadata, and a typed title leaves none.
func TestRecordPageTitle(t *testing.T) {
	s := &Source{main: "notes.tex"}
	document := titleDocument("")
	s.recordPageTitle(document)
	if text, source := document.TitleFallback(); text != "notes.tex: Bounds for nk" || source != "heading" {
		t.Errorf("got %q from %q", text, source)
	}
	typed := titleDocument("")
	typed.Extra = map[string]any{"frontmatter": map[string]any{"title": "Typed"}}
	s.recordPageTitle(typed)
	if text, _ := typed.TitleFallback(); text != "" {
		t.Errorf("a typed title got the stand-in %q", text)
	}
}

// A generic heading names no document: the next one that does, else the file's name alone.
func TestGenericHeadingsAreSkipped(t *testing.T) {
	for _, words := range []string{"Introduction", "Contents", "Abstract", "Chapter 1", "Appendix B", "References."} {
		if !genericHeading.MatchString(words) {
			t.Errorf("%q is not taken as generic", words)
		}
	}
	for _, words := range []string{"Introduction to Sheaves", "Related Work"} {
		if genericHeading.MatchString(words) {
			t.Errorf("%q is taken as generic", words)
		}
	}
}

// A heading's number is not part of the name; a word that only looks like one stays.
func TestHeadingNumberIsTakenOff(t *testing.T) {
	for in, want := range map[string]string{"2 Related Work": "Related Work", "3.1. Setup": "Setup", "IV. Results": "Results", "I Agree": "I Agree", "A Proof": "A Proof"} {
		if got := headingNumber.ReplaceAllString(in, ""); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
