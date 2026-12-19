package paperdoc

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/language"
)

func exampleBuildInput(t *testing.T) BuildInput {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	diags := diagnostics.New(profile, nil, false)
	sha := strings.Repeat("a", 64)
	text := "Hello world"
	return BuildInput{
		Root:     root,
		Identity: Identity{InputSHA256: sha},
		Reading: &readingIn{
			verified:      true,
			notesVerified: true,
			structure: &structureIn{
				verified: true,
				nodes:    []*structureNodeIn{{id: 0, role: "document", content: []structureItemIn{{block: new("b1")}}}},
			},
			blocks: []*blockIn{{id: "b1", kind: "paragraph", entity: 1, content: []*spanIn{{kind: "text", text: &text}}}},
		},
		MathRetention:   MathRetentionIn{Status: "verified"},
		LanguageRecords: []language.Record{{Code: "document_language", Source: "babel", Language: "english"}},
		Diagnostics:     diags,
	}
}

func TestBuildTypedAndValidateTyped(t *testing.T) {
	input := exampleBuildInput(t)
	sha := input.Identity.InputSHA256
	doc, err := BuildTyped(input)
	if err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != "paper-0.1" || len(doc.BlockOrder) != 1 {
		t.Fatalf("unexpected built document: %+v", doc)
	}
	if checkErr := ValidateTyped(doc); checkErr != nil {
		t.Fatal(checkErr)
	}
	t.Run("front matter", func(t *testing.T) {
		doc.Frontmatter = &frontpage.Frontmatter{
			Status: "source_bound", Title: "Title", Authors: []frontpage.Author{{Name: "Ada"}},
			Language: frontpage.DefaultLanguage, Source: frontpage.SourceRef{Path: "main.tex", SHA256: sha},
		}
		if checkErr := ValidateTyped(doc); checkErr != nil {
			t.Fatal(checkErr)
		}
		doc.Frontmatter.Title = ""
		want := PaperError{Message: "Invalid source-bound paper metadata"}
		if got := ValidateTyped(doc); !errors.Is(got, want) {
			t.Errorf("ValidateTyped = %#v, want %#v", got, want)
		}
	})
}

func TestTypedHelpersExternalHrefAndDrawnRule(t *testing.T) {
	w, h, d := int64(473625), int64(473625), int64(0)
	rule := &Span{Type: "rule", WidthSP: &w, HeightSP: &h, DepthSP: &d}
	text := &Span{Type: "text", Text: new("x")}
	if !DrawnRuleSpan(rule) || LeadingRuleSpans([]*Span{rule, rule, text}) != 2 {
		t.Fatal("DrawnRuleSpan / LeadingRuleSpans mismatch")
	}
	linkID := "n-" + strings.Repeat("c", 64)
	doc := &Document{
		ExternalLinks: &extlinks.Graph{
			Items: map[string]extlinks.LinkItem{linkID: {Href: "https://example.org", Native: 1}},
		},
	}
	if got, err := ExternalHrefTyped(doc, &Span{Type: "text", ExternalLink: &linkID}); err != nil || got != "https://example.org" {
		t.Fatalf("ExternalHrefTyped = %v, %v", got, err)
	}
	if _, err := ExternalHrefTyped(doc, &Span{ExternalLink: new("absent")}); !errors.Is(err, (PaperError{Message: `key not found: "absent"`, Lookup: true})) {
		t.Fatalf("missing link = %#v", err)
	}
	if err := ValidateCitationsTyped(nil, nil, []string{"absent"}); !errors.Is(err, (PaperError{Message: "Incomplete paper citation graph: key not found: absent"})) {
		t.Fatalf("missing citation owner = %#v", err)
	}
	if got := ExternalHrefDoc(doc, &Span{Type: "text", ExternalLink: &linkID}); got != "https://example.org" {
		t.Fatalf("ExternalHrefDoc = %v", got)
	}
	rawDoc := map[string]any{
		"nodes":          map[string]any{"bad": map[string]any{"children": "not-a-list"}},
		"external_links": doc.ExternalLinks.Record(),
	}
	if got := ExternalHref(rawDoc, map[string]any{"type": "text", "external_link": linkID}); got != "https://example.org" {
		t.Fatalf("ExternalHref(rawDoc) = %v", got)
	}
}
