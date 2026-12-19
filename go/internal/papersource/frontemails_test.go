package papersource

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stream"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestFrontmatterPropagatesTableContractErrors(t *testing.T) {
	source, _ := pageCountSourceWithStream(t, frontpageExportStream)
	loaded, err := stream.Load(filepath.Join(source.directory, "external/output/pass-2.jsonl"), source.Root,
		map[string]any{"exit": int64(0), "timeout": false})
	if err != nil {
		t.Fatal(err)
	}
	missingRoot := t.TempDir()
	source.Root = missingRoot
	grid := paperdoc.GridFromMap(tablefixture.Grid([][]tablefixture.Cell{{{Text: "Table text"}}}, nil))
	doc := documentOf(map[string]*paperdoc.Node{"table": {Content: []*paperdoc.Span{{Type: "table_grid", Grid: grid}}}}, "table")
	front := &frontRecord{frontpage.Frontmatter{Authors: []frontpage.Author{{Name: "Ada Lovelace", Emails: []string{"ada@example.org"}}}}}
	t.Run("marked email", func(t *testing.T) {
		assertTableContractError(t, missingRoot, source.linkEmails(front, doc))
	})
	t.Run("typed front matter", func(t *testing.T) {
		assertTableContractError(t, missingRoot, source.projectFrontmatter(&StreamInspection{records: loaded.Records}, doc))
	})
	t.Run("title-note email", func(t *testing.T) {
		front.Authors[0].Emails = nil
		roles := noteEmailContractEvidence()
		probe := front.clone()
		if added, unbound, _ := probe.applyNoteEmails(roles); !added || !slices.Equal(unbound, []string{"orphan@example.org"}) {
			t.Fatalf("expected a bound e-mail and a declaration, got added=%t unbound=%q", added, unbound)
		}
		assertTableContractError(t, missingRoot, source.typeNoteEmails(roles, doc, front))
		if len(front.Authors[0].Emails) != 0 {
			t.Error("failed note binding changed the author's e-mails")
		}
	})
	if entries := source.diagnostics.Entries(); len(entries) != 0 {
		t.Errorf("schema failure emitted diagnostics: %v", entries)
	}
}

func noteEmailContractEvidence() frontmatter.StreamData {
	return frontmatter.StreamData{
		RoleFacts: []frontmatter.RoleFact{{Profile: "kernel", HasProfile: true, Role: "authors",
			Spans: []frontmatter.RoleSpanRef{{Owner: 1, First: 1, Last: 1, Inst: 1}}}},
		Flows: []frontmatter.FlowCandidate{
			{Owner: 1, Items: []frontmatter.FlowItem{{Type: "text", Text: "Ada Lovelace"}}},
			{Owner: 2, Entity: 2, Role: "footnote", Items: []frontmatter.FlowItem{{
				Type: "text", Text: "* E-mail: ada@example.org (Ada Lovelace), orphan@example.org (Someone Else)",
			}}},
		},
		NoteBodies: []frontmatter.NoteBodyRec{{Entity: 2, Title: true, PrintedText: "*"}},
	}
}

func assertTableContractError(t *testing.T, root string, err error) {
	t.Helper()
	contract, ok := errors.AsType[schema.ContractError](err)
	pathErr, isPath := errors.AsType[*fs.PathError](err)
	want := filepath.Join(root, "schemas", "rich-table.schema.json")
	if !ok || !isPath || pathErr.Path != want || !errors.Is(contract, fs.ErrNotExist) {
		t.Fatalf("got %#v, want table contract failure opening %s", err, want)
	}
}

// papers2/0448: the e-mails a typing added are named, so a record that cannot keep them declares each by name.
func TestAddedEmailsAreTheNewOnes(t *testing.T) {
	before := []frontpage.Author{{Emails: []string{"ann@x.org"}}, {}}
	after := []frontpage.Author{{Emails: []string{"ann@x.org", "a2@x.org"}}, {Emails: []string{"bob@y.org"}}}
	if got := addedEmails(before, after); !slices.Equal(got, []string{"a2@x.org", "bob@y.org"}) {
		t.Errorf("%q", got)
	}
}

// papers3/0593 (vldb): the e-mails a brace list in a formula prints, one per local part; a plain address too.
func TestFormulaEmailsExpandABraceList(t *testing.T) {
	got := formulaEmails("{grace,heidi97x,ivan98}@example.org")
	want := []string{"grace@example.org", "heidi97x@example.org", "ivan98@example.org"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := formulaEmails("x+y=2, ann@x.org"); !slices.Equal(got, []string{"ann@x.org"}) {
		t.Errorf("%q", got)
	}
	if got := formulaEmails("a@b"); len(got) != 0 {
		t.Errorf("a host without a dot: %q", got)
	}
}

// papers/0077 (revtex4): \email{judy99xxxx$_$sample@example.org} prints "judy99xxxx_sample@example.org"; the declaration
// names the printed text, not the math shift around the underscore.
func TestFrontMailtoNamesTheUnderscoreAsPrinted(t *testing.T) {
	txt, link := "x", "l1"
	document := &paperdoc.Document{
		BlockOrder: []string{"p1"},
		Nodes: map[string]*paperdoc.Node{
			"p1": {Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &txt, ExternalLink: &link}}},
		},
		ExternalLinks: &extlinks.Graph{Items: map[string]extlinks.LinkItem{"l1": {Href: "mailto:judy99xxxx$_$sample@example.org"}}},
	}
	if got, err := frontMailtos(document, frontNodes(document)); err != nil || !slices.Equal(got, []string{"judy99xxxx_sample@example.org"}) {
		t.Errorf("%q", got)
	}
}

// papers5/1389 (article): an address printed as a paragraph of its own is declared, with or without its label; prose
// that holds an address is not.
func TestEmailParagraphsAreTheParagraphsThatPrintOnlyAnAddress(t *testing.T) {
	text := func(value string) *paperdoc.Node {
		v := value
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &v}}}
	}
	document := &paperdoc.Document{
		BlockOrder: []string{"p1", "p2", "p3"},
		Nodes: map[string]*paperdoc.Node{
			"p1": text("E-mail: erin94x@example.org"),
			"p2": text("Write to alice@x.org for details."),
			"p3": text("judy4@x.org"),
		},
	}
	if got := emailParagraphs(document); !slices.Equal(got, []string{"erin94x@example.org", "judy4@x.org"}) {
		t.Errorf("%q", got)
	}
}

// papers/0077 (revtex4): "judy99xxxx$_$sample@example.org" is the text "judy99xxxx", a formula "_" and the text
// "sample@example.org"; the address as printed has the underscore (another formula, a mark, is no part of it).
func TestEmailParagraphsHoldTheMathUnderscoreTheAddressPrints(t *testing.T) {
	formula := func(id string) *paperdoc.Span { n := id; return &paperdoc.Span{Type: "math", Node: &n} }
	txt := func(s string) *paperdoc.Span { v := s; return &paperdoc.Span{Type: "text", Text: &v} }
	m1, m2 := "<math><mtext>∗</mtext></math>", "<math><mrow><mtext>_</mtext></mrow></math>"
	document := &paperdoc.Document{
		BlockOrder: []string{"p1"},
		Nodes: map[string]*paperdoc.Node{
			"p1": {Type: "paragraph", Content: []*paperdoc.Span{formula("m1"), txt(" judy99xxxx"), formula("m2"), txt("sample@example.org")}},
			"m1": {MathML: &m1},
			"m2": {MathML: &m2},
		},
	}
	if got := emailParagraphs(document); !slices.Equal(got, []string{"judy99xxxx_sample@example.org"}) {
		t.Errorf("%q", got)
	}
}

// papers4/1021 (LIPIcs): the mailto: links of the blocks before the first heading, not those after it.
func TestFrontMailtosAreTheLinksBeforeTheFirstHeading(t *testing.T) {
	txt := "✉"
	l1, l2 := "l1", "l2"
	document := &paperdoc.Document{
		BlockOrder: []string{"p1", "h1", "p2"},
		Nodes: map[string]*paperdoc.Node{
			"p1": {Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &txt, ExternalLink: &l1}}},
			"h1": {Type: "heading"},
			"p2": {Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &txt, ExternalLink: &l2}}},
		},
		ExternalLinks: &extlinks.Graph{Items: map[string]extlinks.LinkItem{
			"l1": {Href: "mailto:alice100xxx@example.org"},
			"l2": {Href: "mailto:body@x.org"},
		}},
	}
	if got, err := frontMailtos(document, frontNodes(document)); err != nil || !slices.Equal(got, []string{"alice100xxx@example.org"}) {
		t.Errorf("%q", got)
	}
}

// papers5/1345 (article, address at the end) and papers6/0076 (centred address under \maketitle): the hand-set address
// paragraph right before the paragraph that gives the author's typed e-mail is declared by its exact printed text; an
// address that is a typed affiliation, a paragraph that holds an e-mail or one before another paragraph is not.
func TestAnAddressBlockBeforeTheAuthorsEmailIsDeclaredByItsText(t *testing.T) {
	text := func(value string) *paperdoc.Node {
		v := value
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &v}}}
	}
	doc := &paperdoc.Document{
		BlockOrder: []string{"p0", "p1", "p2", "p3", "p4"},
		Nodes: map[string]*paperdoc.Node{
			"p0": text("Some body paragraph."), "p1": text("Department of Mathematics, Macquarie University, Australia"),
			"p2": text("bob101xxxx@example.org"), "p3": text("Write to judy4@x.org"), "p4": text("Email address: bob101xxxx@example.org"),
		},
	}
	lines := func(affiliations ...string) []string {
		diags := diagnostics.New(map[string]any{"codes": map[string]any{"frontmatter.unsupported": map[string]any{"level": "alert"}}}, nil, false)
		front := FrontSummary{Authors: []frontpage.Author{{Name: "A", Emails: []string{"bob101xxxx@example.org"}, Affiliations: affiliations}}}
		(&Source{diagnostics: diags}).declareAddressBlocks(doc, front)
		return diags.Lines("whatever")
	}
	got := lines()
	if len(got) != 1 || !strings.Contains(got[0], "printed text «Department of Mathematics, Macquarie University, Australia»") {
		t.Errorf("declared: %q", got)
	}
	if got := lines("Department of Mathematics, Macquarie University, Australia"); len(got) != 0 {
		t.Errorf("typed affiliation: %q", got)
	}
}

// papers4/0971 (jcappub's \collaboration) and papers3/0768 (a centred address under \maketitle): a paragraph between the title and
// the abstract that no typed value holds is declared by its exact printed text; the paragraphs the record types, the title's
// own, the abstract's and a paragraph with an e-mail or after the abstract are not.
func TestAFrontParagraphNoTypedValueHoldsIsDeclaredByItsText(t *testing.T) {
	text := func(value string) *paperdoc.Node {
		v := value
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &v}}}
	}
	front := &frontRecord{frontpage.Frontmatter{
		Title: "Dark Matter", AbstractBlocks: []string{"p5"}, HasAbstractBlocks: true,
		Authors: []frontpage.Author{{Name: "S. Aiello", Affiliations: []string{"INFN, Sezione di Catania"}}},
	}}
	document := &paperdoc.Document{
		BlockOrder: []string{"p0", "p1", "p2", "p3", "p4", "p5", "p6"},
		Nodes: map[string]*paperdoc.Node{
			"p0": text("Prepared for submission"), "p1": text("Dark Matter"), "p2": text("The KM3NeT Collaboration"),
			"p3": text("S. Aiello"), "p4": text("INFN, Sezione di Catania"), "p5": text("We search for dark matter."),
			"p6": text("Something after the abstract"),
		},
	}
	diags := diagnostics.New(map[string]any{"codes": map[string]any{"frontmatter.unsupported": map[string]any{"level": "alert"}}}, nil, false)
	(&Source{diagnostics: diags}).declareFrontBlocks(document, front)
	got := diags.Lines("whatever")
	if len(got) != 1 || !strings.Contains(got[0], "printed text «The KM3NeT Collaboration»") {
		t.Errorf("declared: %q", got)
	}
}

func TestToFrontpageViewPrefersMainBlockOrderAndDeclareFrontBlocksAllowsNoAbstract(t *testing.T) {
	doc := &paperdoc.Document{
		MainBlockOrder: []string{"p1", "p2"},
		BlockOrder:     []string{"p1", "p2", "n1"},
		Nodes: map[string]*paperdoc.Node{
			"p1": {ID: "p1", Type: "paragraph"},
			"p2": {ID: "p2", Type: "paragraph"},
			"n1": {ID: "n1", Type: "paragraph"},
		},
	}
	if view := toFrontpageView(doc); !slices.Equal(view.BlockOrder, []string{"p1", "p2"}) {
		t.Fatalf("BlockOrder = %v, want MainBlockOrder", view.BlockOrder)
	}
	diags := diagnostics.New(map[string]any{"codes": map[string]any{"frontmatter.unsupported": map[string]any{"level": "alert"}}}, nil, false)
	front := &frontRecord{frontpage.Frontmatter{Title: "A Title", Authors: []frontpage.Author{{Name: "Ada"}}}}
	(&Source{diagnostics: diags}).declareFrontBlocks(doc, front)
}
