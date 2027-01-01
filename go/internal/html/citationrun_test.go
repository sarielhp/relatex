package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func runPiece(kind, value string, link int64) *paperdoc.Span {
	return testSpan(map[string]any{"type": kind, "text": value, "citation_link": link})
}

// An uninterrupted run of one link's pieces is one link holding plain spans: the identities, href,
// id and name stand on it once, and another link's piece starts another link.
func TestCitationRunIsOneLink(t *testing.T) {
	p := citationPaper("entry")
	content := []*paperdoc.Span{runPiece("text", "Smith", 3), runPiece("text", ",", 3), runPiece("text", "2020", 3)}
	inBlocks(p, content)
	got := p.spans(content)
	want := `<a data-citation-run data-citation-link="3" href="#b" id="cite-3"><span data-kind="text">Smith</span>` +
		`<span data-kind="text">,</span><span data-kind="text">2020</span></a>`
	if got != want {
		t.Errorf("run of text:\n got %s\nwant %s", got, want)
	}
}

// A run does not cross another link's piece, and a link of one piece is written as before.
func TestCitationRunEnds(t *testing.T) {
	a, b, other := runPiece("text", "1", 3), runPiece("text", "2", 3), runPiece("text", "3", 4)
	gap := testSpan(map[string]any{"type": "text", "text": " ", "line_break": true})
	for _, tc := range []struct {
		name    string
		content []*paperdoc.Span
		want    int
	}{
		{"two pieces", []*paperdoc.Span{a, b}, 2},
		{"another link", []*paperdoc.Span{a, other}, 1},
		{"a line break", []*paperdoc.Span{a, gap, b}, 1},
	} {
		if got := citationRunEnd(tc.content, 0, joinRun{}); got != tc.want {
			t.Errorf("%s: end %d, want %d", tc.name, got, tc.want)
		}
	}
	if got := citationRunEnd([]*paperdoc.Span{a, b}, 0, joinRun{boundary: 1}); got != 1 {
		t.Errorf("a run crossed a run-in heading's edge: end %d", got)
	}
}

// The stylesheet gains the run's rules only on a page with a run.
func TestCitationRunCSSOnlyWithRun(t *testing.T) {
	p := citationPaper("entry")
	page := "<style>x</style>"
	if got := p.withCitationRunCSS(page); got != page {
		t.Errorf("stylesheet changed: %s", got)
	}
	p.citationRuns = true
	if got := p.withCitationRunCSS(page); !strings.Contains(got, citationRunCSS+"</style>") {
		t.Errorf("rules missing: %s", got)
	}
}

// A run is hidden and out of the Tab order only when all its pieces are; a partly hidden one is
// named by what shows.
func TestCitationRunHiddenPieces(t *testing.T) {
	hidden := `<span aria-hidden="true" data-kind="text">a</span>`
	shown := `<span data-kind="text">b</span>`
	spans := []*paperdoc.Span{runPiece("text", "a", 3), runPiece("math", "b", 3)}
	for _, tc := range []struct {
		name   string
		pieces []string
		hidden bool
		label  string
	}{
		{"all hidden", []string{hidden, hidden}, true, `aria-label="aa"`},
		{"partly hidden", []string{hidden, shown}, false, `aria-label="b"`},
		{"all shown", []string{shown, shown}, false, `aria-label="bb"`},
	} {
		p := citationPaper("entry")
		inBlocks(p, spans)
		got := p.citationRunLink(spans, tc.pieces)
		tag, _, _ := strings.Cut(got, ">")
		if strings.Contains(tag, `tabindex="-1" aria-hidden="true"`) != tc.hidden || !strings.Contains(tag, tc.label) {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
}
