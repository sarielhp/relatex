package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/frontmatter"
)

func TestBuildMarkedFrontRecordEmptyAuthorsNonNil(t *testing.T) {
	front, _, err := buildMarkedFrontRecord(nil, "sha", "T", "main.tex", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if front.Authors == nil {
		t.Fatal("expected non-nil Authors slice for nil input")
	}
	if len(front.Authors) != 0 {
		t.Fatalf("expected 0 authors, got %d", len(front.Authors))
	}

	authors := []frontmatter.FrontAuthor{{Name: "A"}}
	front, _, err = buildMarkedFrontRecord(nil, "sha", "T", "main.tex", authors)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(front.Authors) != 1 || front.Authors[0].Name != "A" {
		t.Fatalf("expected one author named A, got %#v", front.Authors)
	}
	authors[0].Name = "B"
	if front.Authors[0].Name != "A" {
		t.Fatalf("expected record to retain copy named A, got %q", front.Authors[0].Name)
	}
}
