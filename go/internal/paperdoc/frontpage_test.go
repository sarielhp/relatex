package paperdoc

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestFrontmatterRecordHonorsExplicitOverride(t *testing.T) {
	doc := &Document{Frontmatter: &frontpage.Frontmatter{Title: "Typed"}}
	if got, ok := doc.FrontmatterRecord(); !ok || got["title"] != "Typed" {
		t.Fatalf("typed front matter = %v, %v", got, ok)
	}
	doc.Extra = map[string]any{"frontmatter": map[string]any{"title": "Override"}}
	if got, ok := doc.FrontmatterRecord(); !ok || got["title"] != "Override" {
		t.Fatalf("overridden front matter = %v, %v", got, ok)
	}
	doc.Extra["frontmatter"] = nil
	if got, ok := doc.FrontmatterRecord(); ok || got != nil {
		t.Fatalf("explicit null = %v, %v", got, ok)
	}
}

func frontpageDecoration(t *testing.T) frontpage.Decoration {
	t.Helper()
	id, err := frontpage.IdentifierTyped("abc", "page-decoration", []any{int64(1), "background", int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	return frontpage.Decoration{ID: id, Page: 1, Source: "background", Candidate: 1, Glyphs: 1, Text: "a",
		HasRuns: true, Runs: []frontpage.DecorationRun{{Text: "a", HasStyle: true, Style: &stylemodel.Style{
			Source: "nfss-font-id", FontID: 9, FontName: "CMR10", SizeSP: 655360,
			Encoding: "OT1", Family: "cmr", Series: "m", Shape: "n", Generic: "serif",
		}}}}
}

func TestKeepPageDecorationsOwnsTheRetainedData(t *testing.T) {
	doc := &Document{Identity: Identity{InputSHA256: "abc"}}
	rows := []frontpage.Decoration{frontpageDecoration(t)}
	if err := doc.KeepPageDecorations(rows); err != nil {
		t.Fatal(err)
	}
	want := doc.Map()["page_decorations"]
	rows[0].Runs[0].Style.FontName = "changed"
	rows[0].Runs[0].Text = "changed"
	rows[0].Text = "changed"
	if got := doc.Map()["page_decorations"]; !reflect.DeepEqual(got, want) {
		t.Errorf("mutating supplied decorations changed the document: %v", got)
	}
}

func TestKeepPageDecorationsChecksProducedRows(t *testing.T) {
	identities := []struct {
		name string
		id   Identity
	}{
		{"typed", Identity{InputSHA256: "abc"}},
		{"wire override", Identity{Extra: map[string]any{"input_sha256": "abc"}}},
	}
	for _, tc := range identities {
		t.Run(tc.name, func(t *testing.T) {
			doc := &Document{Identity: tc.id}
			row := frontpageDecoration(t)
			row.Invalid, row.Runs[0].Invalid = true, true
			if err := doc.KeepPageDecorations([]frontpage.Decoration{row}); err != nil {
				t.Fatalf("keeping a valid produced row: %v", err)
			}
			if err := doc.CheckFrontpage(); err != nil {
				t.Errorf("checking the retained row: %v", err)
			}
			row.Page = 0
			if err := doc.KeepPageDecorations([]frontpage.Decoration{row}); err == nil || err.Error() != "Invalid retained page decoration" {
				t.Errorf("keeping a row with page zero returned %v", err)
			}
		})
	}
}

func TestCheckFrontpageValidatesTheEncodedFields(t *testing.T) {
	doc := frontpageLinkDocument()
	const href = "mailto:ada@example.org"
	id, err := frontpage.IdentifierTyped("abc", "external-link", []any{href, "p", int64(0), int64(0)})
	if err != nil {
		t.Fatal(err)
	}
	row := frontpageDecoration(t)
	row.Invalid, row.Runs[0].Invalid = true, true
	doc.PageDecorations = []frontpage.Decoration{row}
	doc.Frontmatter = &frontpage.Frontmatter{
		Status: "source_bound", Title: "Title", Authors: []frontpage.Author{{Name: "Ada"}},
		Language: frontpage.DefaultLanguage, Source: frontpage.SourceRef{Path: "main.tex", SHA256: "abc"},
		Decorations: []frontpage.Decoration{row},
		Links: []frontpage.ExternalLink{{
			ID: id, Href: href, Text: "ada@example.org", Block: "p",
			Cell: "omitted", Invalid: true, InvalidPos: true,
		}},
	}
	raw := doc.Map()
	if err := frontpage.CheckNew(raw); err != nil {
		t.Fatal(err)
	}
	if err := doc.CheckFrontpage(); err != nil {
		t.Fatalf("typed check refused the valid encoded record: %v", err)
	}
	if !doc.PageDecorations[0].Invalid || !doc.PageDecorations[0].Runs[0].Invalid || !doc.Frontmatter.Links[0].InvalidPos {
		t.Fatal("checking produced records modified the document")
	}
	link := raw["frontmatter"].(map[string]any)["links"].([]any)[0].(map[string]any)
	link["start"] = "0"
	if err := frontpage.CheckNew(raw); err == nil || err.Error() != "Invalid external text link position" {
		t.Errorf("malformed encoded position returned %v", err)
	}
	rows := raw["page_decorations"].([]any)
	rows[0].(map[string]any)["unknown"] = true
	if err := frontpage.CheckNew(raw); err == nil || err.Error() != "Invalid retained page decoration" {
		t.Errorf("malformed encoded decoration returned %v", err)
	}
}

func frontpageLinkDocument() *Document {
	address := "ada@example.org"
	grid := GridFromMap(tablefixture.Grid([][]tablefixture.Cell{{{Text: "x"}, {Text: address}}}, nil))
	mathML, mathID := "<math><mi>ada@example.org</mi></math>", "m"
	return &Document{
		Identity: Identity{InputSHA256: "abc"}, BlockOrder: []string{"p"},
		Nodes: map[string]*Node{
			"p": {ID: "p", Type: "paragraph", Content: []*Span{
				{Type: "text", Text: &address}, {Type: "table_grid", Grid: grid}, {Type: "math", Node: &mathID},
			}},
			"m": {ID: "m", Type: "math", MathML: &mathML},
		},
	}
}

func TestTypedFrontpageLinksMatchRecordProjection(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	doc := frontpageLinkDocument()
	declarations := []frontpage.LinkDeclaration{{Href: "mailto:ada@example.org", Text: "ada@example.org"}}
	for _, native := range []bool{false, true} {
		if native {
			id := "native"
			doc.Nodes["p"].Content[0].ExternalLink = &id
			doc.ExternalLinks = &extlinks.Graph{Items: map[string]extlinks.LinkItem{id: {Href: declarations[0].Href}}}
		}
		links, err := doc.ProjectFrontpageLinks(root, declarations)
		if err != nil {
			t.Fatal(err)
		}
		want, err := frontpage.ProjectLinkRecords(root, declarations, doc.Map(), !native)
		if err != nil || !reflect.DeepEqual(links, want) {
			t.Fatalf("with native links %t: got %#v, want %#v (%v)", native, links, want, err)
		}
		if !native && (len(links) != 3 || links[0].HasCell || !links[1].HasCell || !links[2].HasMathNode) {
			t.Fatalf("unexpected text, grid and math links %#v", links)
		}
		if native && (len(links) != 2 || !links[0].HasCell || !links[1].HasMathNode) {
			t.Fatalf("executed link did not cover the projected link: %#v", links)
		}
		doc.Frontmatter = &frontpage.Frontmatter{Status: "source_bound", Title: "Title",
			Language: frontpage.DefaultLanguage, Source: frontpage.SourceRef{Path: "main.tex", SHA256: "abc"},
			Authors: []frontpage.Author{{Name: "Ada"}}, Links: links}
		if checkErr := doc.CheckFrontpage(); checkErr != nil {
			t.Fatal(checkErr)
		}
		if checkErr := frontpage.CheckNew(doc.Map()); checkErr != nil {
			t.Fatal(checkErr)
		}
	}
}

func TestTypedFrontpageProjectionKeepsRefusalOrder(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	doc := frontpageLinkDocument()
	doc.Nodes["p"].Content[1].Grid = nil
	id := "missing"
	doc.Nodes["p"].Content[0].ExternalLink = &id
	doc.ExternalLinks = &extlinks.Graph{Items: map[string]extlinks.LinkItem{}}
	decls := []frontpage.LinkDeclaration{{Href: "javascript:alert(1)", Text: "a"}}

	doc.BlockOrder = append(doc.BlockOrder, "absent\x00node")
	_, err := doc.ProjectFrontpageLinks(root, decls)
	assertFrontpageProjectionFailure(t, root, doc, decls, err, "key not found: \"absent\\u0000node\"")

	doc.BlockOrder = doc.BlockOrder[:1]
	_, err = doc.ProjectFrontpageLinks(root, decls)
	assertFrontpageProjectionFailure(t, root, doc, decls, err, "key not found: \"missing\"")

	doc.ExternalLinks = nil
	doc.Extra = map[string]any{"external_links": map[string]any{"items": map[string]any{id: map[string]any{}}}}
	_, err = doc.ProjectFrontpageLinks(root, decls)
	assertFrontpageProjectionFailure(t, root, doc, decls, err, "key not found: \"href\"")
}

func assertFrontpageProjectionFailure(t *testing.T, root string, doc *Document, decls []frontpage.LinkDeclaration, err error, message string) {
	t.Helper()
	if want := (stagefail.Failure{Message: message, Lookup: true}); !errors.Is(err, want) {
		t.Fatalf("got %#v, want %#v", err, want)
	}
	_, wireErr := frontpage.ProjectLinkRecords(root, decls, doc.Map(), !doc.HasExternalLinks())
	if !errors.Is(wireErr, err) {
		t.Fatalf("record projection returned %#v instead of %#v", wireErr, err)
	}
}
