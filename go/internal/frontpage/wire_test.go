package frontpage

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

func TestFrontmatterWireRoundTrip(t *testing.T) {
	style := &stylemodel.Style{Source: "nfss-font-id", FontID: 9, FontName: "CMR10", SizeSP: 655360,
		Encoding: "OT1", Family: "cmr", Series: "m", Shape: "n", Generic: "serif"}
	fm := &Frontmatter{
		Status: "source_bound", Title: "Ada & ℝ", Authors: []Author{{Name: "Ada", Emails: []string{"ada@example.org"}}},
		Language: DefaultLanguage, Source: SourceRef{Path: "main.tex", SHA256: "abc"},
		HasAbstract: true, Abstract: "A summary.", HasAbstractBlocks: true, AbstractBlocks: []string{"p"},
		RoleFields: &RoleFields{Profile: "article", Fields: []string{"title", "authors"}},
		Decorations: []Decoration{{ID: "d", Page: 2, Candidate: 7, Glyphs: 3, Source: "background", Text: "αℝ",
			HasRuns: true, Runs: []DecorationRun{{Text: "α", Style: style, HasStyle: true}, {Text: "ℝ", Math: true}}}},
		Links: []ExternalLink{
			{ID: "text", Block: "p", Span: 1, Start: 2, Href: "mailto:ada@example.org", Text: "ada"},
			{ID: "cell", Block: "p", HasCell: true, Cell: "c", Href: "mailto:ada@example.org", Text: "ada"},
			{ID: "null", Block: "p", HasCell: true, CellNil: true, Href: "mailto:ada@example.org", Text: "ada"},
			{ID: "math", HasMathNode: true, MathNode: "m", Href: "mailto:ada@example.org", Text: "ada"},
		},
	}
	const want = "{\"abstract\":\"A summary.\",\"abstract_blocks\":[\"p\"],\"authors\":[{\"affiliations\":[],\"emails\":[\"ada@example.org\"],\"name\":\"Ada\"}]," +
		"\"decorations\":[{\"candidate\":7,\"glyphs\":3,\"id\":\"d\",\"page\":2,\"runs\":[{\"style\":{\"encoding\":\"OT1\",\"family\":\"cmr\"," +
		"\"font_id\":9,\"font_name\":\"CMR10\",\"generic\":\"serif\",\"series\":\"m\",\"shape\":\"n\",\"size_sp\":655360,\"source\":\"nfss-font-id\"}," +
		"\"text\":\"α\"},{\"math\":true,\"text\":\"ℝ\"}],\"source\":\"background\",\"text\":\"αℝ\"}]," +
		"\"language\":{\"reason\":\"No supported literal language declaration collected\",\"status\":\"unavailable\"}," +
		"\"links\":[{\"block\":\"p\",\"href\":\"mailto:ada@example.org\",\"id\":\"text\",\"span\":1,\"start\":2,\"text\":\"ada\"}," +
		"{\"block\":\"p\",\"cell\":\"c\",\"href\":\"mailto:ada@example.org\",\"id\":\"cell\",\"span\":0,\"start\":0,\"text\":\"ada\"}," +
		"{\"block\":\"p\",\"cell\":null,\"href\":\"mailto:ada@example.org\",\"id\":\"null\",\"span\":0,\"start\":0,\"text\":\"ada\"}," +
		"{\"href\":\"mailto:ada@example.org\",\"id\":\"math\",\"math_node\":\"m\",\"text\":\"ada\"}]," +
		"\"role_fields\":{\"fields\":[\"title\",\"authors\"],\"profile\":\"article\"}," +
		"\"source\":{\"path\":\"main.tex\",\"sha256\":\"abc\"},\"status\":\"source_bound\",\"title\":\"Ada & ℝ\"}"
	checkFrontmatterRoundTrip(t, fm, want)
}

func TestDecorationRunStyleRequiresExplicitPresence(t *testing.T) {
	id := testIdentifier(t, "page-decoration", []any{int64(1), "background", int64(1)})
	rows := []Decoration{{ID: id, Page: 1, Source: "background", Candidate: 1, Glyphs: 1, Text: "a",
		HasRuns: true, Runs: []DecorationRun{{Text: "a", Style: &stylemodel.Style{
			Source: "nfss-font-id", FontID: 9, FontName: "CMR10", SizeSP: 655360,
			Encoding: "OT1", Family: "cmr", Series: "m", Shape: "n", Generic: "serif",
		}}}}}
	raw := EncodeDecorations(rows)
	run := raw[0].(map[string]any)["runs"].([]any)[0].(map[string]any)
	if _, present := run["style"]; present {
		t.Error("encoded a style without HasStyle")
	}
	want := failError("Invalid styled decoration run")
	if err := CheckDecorations(rows, DocumentView{InputSHA256: "abc"}); !errors.Is(err, want) {
		t.Errorf("typed check returned %#v, want %#v", err, want)
	}
	doc := noticeDocument()
	doc["page_decorations"] = raw
	assertFailure(t, CheckNew(doc), want.Error(), false)
}

func TestProducedMathDecorationRunTakesPrecedenceOverStyle(t *testing.T) {
	id := testIdentifier(t, "page-decoration", []any{int64(1), "background", int64(1)})
	style := &stylemodel.Style{}
	run := DecorationRun{Text: "ℝ", Math: true, HasStyle: true, Style: style}
	rows := []Decoration{{ID: id, Page: 1, Source: "background", Candidate: 1, Glyphs: 1, Text: "ℝ",
		HasRuns: true, Runs: []DecorationRun{run}}}
	doc := noticeDocument()
	doc["page_decorations"] = EncodeDecorations(rows)
	encodedRun := doc["page_decorations"].([]any)[0].(map[string]any)["runs"].([]any)[0].(map[string]any)
	if want := (map[string]any{"text": "ℝ", "math": true}); !reflect.DeepEqual(encodedRun, want) {
		t.Errorf("encoded math run = %v, want %v", encodedRun, want)
	}
	view := DocumentView{InputSHA256: "abc", HasPageDecorations: true, PageDecorations: rows}
	if err := CheckProduced(view, nil); err != nil {
		t.Errorf("produced check refused math run: %v", err)
	}
	if got := rows[0].Runs[0]; got != run {
		t.Errorf("produced check changed the supplied run: %+v", got)
	}
	if err := CheckNew(doc); err != nil {
		t.Errorf("encoded record refused math run: %v", err)
	}
	encodedRun["style"] = stylemodel.StyleToMap(*style)
	assertFailure(t, CheckNew(doc), "Invalid styled decoration run", false)
	assertFailure(t, CheckStored(doc), "Invalid styled decoration run", false)
}

func TestWireNormalizesNilListsToEmptyArrays(t *testing.T) {
	fm := &Frontmatter{Status: "source_bound", Title: "A", Authors: []Author{{Name: "Ada"}},
		Language: DefaultLanguage, Source: SourceRef{Path: "main.tex", SHA256: "abc"}}
	const want = "{\"authors\":[{\"affiliations\":[],\"emails\":[],\"name\":\"Ada\"}],\"decorations\":[]," +
		"\"language\":{\"reason\":\"No supported literal language declaration collected\",\"status\":\"unavailable\"},\"links\":[]," +
		"\"source\":{\"path\":\"main.tex\",\"sha256\":\"abc\"},\"status\":\"source_bound\",\"title\":\"A\"}"
	checkFrontmatterRoundTrip(t, fm, want)
	fm.Authors[0].Affiliations, fm.Authors[0].Emails = []string{}, []string{}
	fm.Decorations, fm.Links = []Decoration{}, []ExternalLink{}
	checkFrontmatterRoundTrip(t, fm, want)

	rows := EncodeDecorations([]Decoration{{}, {HasRuns: true}})
	if _, present := rows[0].(map[string]any)["runs"]; present {
		t.Fatal("absent runs must remain absent")
	}
	if runs := rows[1].(map[string]any)["runs"]; !reflect.DeepEqual(runs, []any{}) {
		t.Fatalf("present nil runs encoded as %#v", runs)
	}
	if got := EncodeDecorations(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil decorations encoded as %#v", got)
	}
}

func checkFrontmatterRoundTrip(t *testing.T, fm *Frontmatter, want string) {
	t.Helper()
	wire := fm.Map()
	data, err := canonjson.Marshal(wire)
	if err != nil || string(data) != want {
		t.Fatalf("marshal got %s (%v), want %s", data, err, want)
	}
	raw, err := canonjson.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(raw, wire) {
		t.Fatalf("field types differ after JSON decoding: %#v != %#v", raw, wire)
	}
	decoded, err := decodeFrontmatter(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Map(); !reflect.DeepEqual(got, wire) {
		t.Fatalf("round trip changed fields: %#v != %#v", got, wire)
	}
}

func TestFrontmatterRecordRefusalOrder(t *testing.T) {
	cases := []struct {
		name string
		edit func(doc, front map[string]any)
		want string
	}{
		{"node shape before inventories", func(doc, _ map[string]any) {
			doc["nodes"] = map[string]any{"p": map[string]any{"content": []any{false}}}
			doc["page_decorations"] = false
		}, "expected an object, got bool"},
		{"standalone inventory shape before front shape", func(doc, _ map[string]any) {
			doc["page_decorations"], doc["frontmatter"] = false, "invalid"
		}, "Invalid page-decoration inventory"},
		{"retired field before role fields", func(_, fm map[string]any) {
			fm[LegacySourceKey], fm[RoleFieldsKey] = nil, "invalid"
		}, "A new front matter record carries the retired source reader's abstract_source"},
		{"role fields before record keys and decoration semantics", func(doc, fm map[string]any) {
			fm[RoleFieldsKey], fm["extra"] = map[string]any{"profile": "article", "fields": []any{"authors", "authors"}}, true
			doc["page_decorations"] = []any{nil}
		}, invalidRoleFields},
		{"abstract blocks require abstract", func(_, fm map[string]any) {
			delete(fm, "abstract")
			fm["authors"] = nil
		}, invalidMetadata},
		{"every author shape before email syntax or metadata semantics", func(_, fm map[string]any) {
			fm["status"] = "invalid"
			fm["authors"] = []any{Author{Name: "Ada", Emails: []string{"invalid"}}.record(), map[string]any{"name": "Bob"}}
		}, "Invalid structured paper author"},
		{"email syntax before inventory shapes", func(_, fm map[string]any) {
			fm["authors"] = []any{Author{Name: "Ada", Emails: []string{"invalid"}}.record()}
			fm["decorations"] = nil
		}, "Invalid metadata email"},
		{"decoration shape before link shape", func(_, fm map[string]any) {
			fm["decorations"], fm["links"] = nil, nil
		}, "Invalid page-decoration inventory"},
		{"link inventory shape before abstract block shape", func(_, fm map[string]any) {
			fm["links"], fm["abstract_blocks"] = nil, false
		}, "Invalid external-link inventory"},
		{"standalone decoration semantics before metadata semantics", func(doc, fm map[string]any) {
			doc["page_decorations"], fm["status"] = []any{nil}, "invalid"
		}, "Invalid retained page decoration"},
		{"abstract binding before language and link payload", func(_, fm map[string]any) {
			fm["language"], fm["links"], fm["abstract"] = nil, []any{nil}, "wrong"
		}, "Structured AMS abstract differs from source or retained summary"},
		{"language before retained decoration and link payload", func(_, fm map[string]any) {
			fm["language"], fm["decorations"], fm["links"] = nil, []any{nil}, []any{nil}
		}, "Unsupported metadata language assertion"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := abstractDocument()
			fm := observedRecord("First part. Second part.")
			doc["frontmatter"] = fm
			tc.edit(doc, fm)
			assertFailure(t, CheckNew(doc), tc.want, false)
		})
	}
}

func TestRetainedLinksKeepLookupErrorsAndPayloadOrder(t *testing.T) {
	doc := abstractDocument()
	fm := observedRecord("First part. Second part.")
	doc["frontmatter"] = fm
	const href = "mailto:ada@example.org"
	link := ExternalLink{Href: href, Text: "First", Block: "p1", Span: 1, HasStart: true}
	link.ID = testIdentifier(t, "external-link", []any{href, "p1", int64(1), int64(0)})
	fm["links"] = encodeExternalLinks([]ExternalLink{link})
	assertFailure(t, CheckNew(doc), "index 1 outside of array bounds: -1...1", true)

	link.Span, link.Start = 0, math.MaxInt64
	link.ID = testIdentifier(t, "external-link", []any{href, "p1", int64(0), int64(math.MaxInt64)})
	fm["links"] = encodeExternalLinks([]ExternalLink{link})
	assertFailure(t, CheckNew(doc), "External link payload differs from observed text span", false)
	link.ID = strings.Repeat("n-", 33)
	fm["links"] = encodeExternalLinks([]ExternalLink{link})
	assertFailure(t, CheckNew(doc), "Invalid retained external link", false)

	link = ExternalLink{Href: href, Text: "ada", HasMathNode: true, MathNode: "missing"}
	link.ID = testIdentifier(t, "external-link", []any{href, "missing"})
	fm["links"] = encodeExternalLinks([]ExternalLink{link})
	assertFailure(t, CheckNew(doc), "key not found: \"missing\"", true)
}

func testIdentifier(t *testing.T, scope string, key any) string {
	t.Helper()
	id, err := IdentifierTyped("abc", scope, key)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMalformedAbstractMathReturnsTheXMLFailure(t *testing.T) {
	doc := DocumentView{BlockOrder: []string{"p"}, Nodes: map[string]DocNode{
		"p": {Type: "paragraph", Content: []DocSpan{{Type: "math", Node: "m"}}},
		"m": {Type: "math", MathML: "<math>"},
	}}
	_, err := AbstractSummaryTyped(doc, []string{"p"})
	assertFailure(t, err, "XML syntax error on line 1: unexpected EOF", false)
}

func TestProducedFrontmatterMatchesRecordRefusalOrder(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Frontmatter, *DocumentView)
		want string
	}{
		{"role fields before missing abstract", func(fm *Frontmatter, _ *DocumentView) {
			fm.RoleFields = &RoleFields{Profile: "article", Fields: []string{"title", "title"}}
			fm.HasAbstractBlocks = true
		}, invalidRoleFields},
		{"missing abstract before author shape", func(fm *Frontmatter, _ *DocumentView) {
			fm.HasAbstractBlocks, fm.Authors = true, nil
		}, invalidMetadata},
		{"later author shape before earlier email syntax", func(fm *Frontmatter, _ *DocumentView) {
			fm.Authors = []Author{{Name: "Ada", Emails: []string{"invalid"}}, {}}
		}, "Invalid structured paper author"},
		{"email syntax before standalone decoration and status", func(fm *Frontmatter, doc *DocumentView) {
			fm.Authors[0].Emails = []string{"invalid"}
			doc.HasPageDecorations, doc.PageDecorations = true, []Decoration{{}}
		}, "Invalid metadata email"},
		{"standalone decoration before invalid status", func(fm *Frontmatter, doc *DocumentView) {
			fm.Status = ""
			doc.HasPageDecorations, doc.PageDecorations = true, []Decoration{{}}
		}, "Invalid retained page decoration"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fm := &Frontmatter{Status: "source_bound", Title: "A", Authors: []Author{{Name: "Ada"}},
				Language: DefaultLanguage, Source: SourceRef{Path: "main.tex", SHA256: "abc"}}
			doc := DocumentView{InputSHA256: "abc", Frontmatter: fm}
			tc.edit(fm, &doc)
			raw := map[string]any{"identity": map[string]any{"input_sha256": "abc"}, "frontmatter": fm.Map()}
			if doc.HasPageDecorations {
				raw["page_decorations"] = EncodeDecorations(doc.PageDecorations)
			}
			assertFailure(t, CheckProduced(doc, nil), tc.want, false)
			assertFailure(t, CheckNew(raw), tc.want, false)
		})
	}
}
