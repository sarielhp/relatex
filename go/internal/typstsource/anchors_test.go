package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// Tests of the Typst acceptance's writer gaps (decision 154, item C-TY): every label of the model
// is placed once, as its element's label or as a link target beside it.

const blockX = `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mi>x</mi></math>`

// testRoot is the checkout the tests read their resources from.
const testRoot = "../../.."

func text(value string) map[string]any { return map[string]any{"type": "text", "text": value} }

func boldText(value string) map[string]any {
	return map[string]any{"type": "text", "text": value, "style": map[string]any{"series": "bx"}}
}

// testDocument is a document of the given top-level nodes (each with an "id") and labels
// (name => target id, number).
func testDocument(top []map[string]any, extra []map[string]any, labels map[string][2]string) map[string]any {
	nodes := map[string]any{}
	ids := []any{}
	for _, node := range top {
		nodes[markup.JSONToS(node["id"])] = node
		ids = append(ids, node["id"])
	}
	for _, node := range extra {
		nodes[markup.JSONToS(node["id"])] = node
	}
	// The nodes are a section's: blocks before the first section are front matter.
	nodes["root"] = map[string]any{"id": "root", "type": "document", "children": []any{"section"}}
	nodes["section"] = map[string]any{"id": "section", "type": "section", "children": ids}
	for _, node := range nodes {
		if _, ok := node.(map[string]any)["children"]; !ok {
			node.(map[string]any)["children"] = []any{}
		}
	}
	recorded := map[string]any{}
	for name, label := range labels {
		recorded[name] = map[string]any{"target": label[0], "number": label[1]}
	}
	return map[string]any{"root": "root", "nodes": nodes, "labels": recorded}
}

// renderTest writes the document's body (no preamble) and returns it with the labels it placed.
func renderTest(t *testing.T, document map[string]any) (string, map[string]string) {
	t.Helper()
	doc := paperdoc.FromMap(document)
	e := hosted(core.DocFacts{Document: doc, Nodes: doc.Nodes, Directory: t.TempDir(), Root: testRoot}, &testWriter{})
	indexDocument(e.ctx)
	return render(e.ctx), e.ctx.Labels.Placements()
}

// hosted gives the test exporter a Ctx on the facts whose host is the exporter itself, as writeTyped does.
// A labels state seeded beforehand (seeded) is kept.
func hosted(facts core.DocFacts, e *testWriter) *testWriter {
	host := driver{}
	var labels *core.Labels
	if e.ctx != nil {
		labels = e.ctx.Labels
	}
	e.ctx = core.New(facts, host)
	installUnits(e.ctx)
	if labels != nil {
		e.ctx.Labels = labels
	}
	return e
}

// seeded gives the test exporter's labels service the state given, on a Ctx of no facts when it has none.
func seeded(e *testWriter, state core.LabelState) *testWriter {
	if e.ctx == nil {
		e.ctx = core.New(core.DocFacts{}, nil)
	}
	e.ctx.Labels = core.NewLabels(state)
	return e
}

func display(id, math string) map[string]any {
	return map[string]any{"id": id, "type": "display_math", "content": []any{map[string]any{"type": "math", "node": math}}}
}

func mathNode(id string) map[string]any {
	return map[string]any{"id": id, "type": "math", "mathml": blockX}
}

func wantPlaced(t *testing.T, placed map[string]string, want map[string]string) {
	t.Helper()
	for name, placement := range want {
		if placed[name] != placement {
			t.Errorf("label %s placed as %q, want %q", name, placed[name], placement)
		}
	}
}

// A heading with two \labels (papers/0060, 0073): the first labels the heading, the second
// follows it as a link target.
func TestHeadingKeepsEverySecondLabel(t *testing.T) {
	heading := map[string]any{"id": "h", "type": "heading", "content": []any{text("1 Introduction")}}
	document := testDocument([]map[string]any{heading}, nil, map[string][2]string{"sec:a": {"h", "1"}, "sec:b": {"h", "1"}})
	output, placed := renderTest(t, document)
	if !strings.Contains(output, "= Introduction <sec:a>\n#metadata(none) <sec:b>") {
		t.Errorf("heading:\n%s", output)
	}
	wantPlaced(t, placed, map[string]string{"sec:a": markup.Element, "sec:b": markup.Anchor})
}

// A display's labels: a second one, one on its tag paragraph "(16)" (papers/0191) and one on an
// untagged display (books/0002) are all placed.
func TestDisplayPlacesTagParagraphAndSecondLabels(t *testing.T) {
	tagged := display("d1", "m1")
	tagged["semantics"] = map[string]any{"entity": int64(1)}
	tag := map[string]any{"id": "t1", "type": "paragraph", "content": []any{text("(16)")}, "semantics": map[string]any{"entity": int64(1)}}
	untagged := display("d2", "m2")
	document := testDocument([]map[string]any{tagged, tag, untagged}, []map[string]any{mathNode("m1"), mathNode("m2")},
		map[string][2]string{"eq:own": {"d1", "16"}, "eq:tag": {"t1", "16"}, "eq:untagged": {"d2", "17"}})
	output, placed := renderTest(t, document)
	if !strings.Contains(output, "$ x $ <eq:own>\n#metadata(none) <eq:tag>") {
		t.Errorf("tagged display:\n%s", output)
	}
	if !strings.Contains(output, "$ x $ <ltd-nonumber>\n#metadata(none) <eq:untagged>") {
		t.Errorf("untagged display:\n%s", output)
	}
	wantPlaced(t, placed, map[string]string{"eq:own": markup.Element, "eq:tag": markup.Anchor, "eq:untagged": markup.Anchor})
}

// A subequation row (9a) labels its display rather than the group's (9) (papers2/0245); the
// group's label follows as a link target.
func TestDisplayPrefersTheLabelOfItsPrintedTag(t *testing.T) {
	row := map[string]any{"id": "r1", "type": "math_row", "tag": "(9a)"}
	math := mathNode("m1")
	math["children"] = []any{"r1"}
	document := testDocument([]map[string]any{display("d1", "m1")}, []map[string]any{math, row},
		map[string][2]string{"eq:group": {"d1", "9"}, "eq:row": {"r1", "9a"}})
	output, placed := renderTest(t, document)
	if !strings.Contains(output, `$x$) <eq:row>`+"\n#metadata(none) <eq:group>") {
		t.Errorf("subequation:\n%s", output)
	}
	wantPlaced(t, placed, map[string]string{"eq:row": markup.Element, "eq:group": markup.Anchor})
}

// Labels on a theorem's head paragraph whose number LaTeX wrote with braces (36.4.{5},
// books/0003) and a second label on the theorem are link targets at its body's start.
func TestTheoremHeadParagraphLabelsAreLinkTargets(t *testing.T) {
	head := map[string]any{"id": "p1", "type": "paragraph", "content": []any{boldText("Claim 8.2.6."), text(" Every x is y.")}}
	theorem := map[string]any{"id": "th", "type": "theorem", "children": []any{"p1"},
		"semantics": map[string]any{"environment": "claim", "kind": "claim"}}
	document := testDocument([]map[string]any{theorem}, []map[string]any{head},
		map[string][2]string{"claim:a": {"p1", "8.2.{6}"}, "claim:b": {"th", "8.2.6"}})
	output, placed := renderTest(t, document)
	if !strings.Contains(output, "[#metadata(none) <claim:a> Every x is y.] <claim:b>") {
		t.Errorf("theorem:\n%s", output)
	}
	wantPlaced(t, placed, map[string]string{"claim:a": markup.Anchor, "claim:b": markup.Element})
}

// A \label in a bibliography entry (\label{LastBibItem}, papers/0210) is a link target there.
func TestBibliographyEntryLabelIsALinkTarget(t *testing.T) {
	entry := map[string]any{"id": "b1", "type": "paragraph", "content": []any{text("[1] A. Author, A title.")}}
	document := testDocument([]map[string]any{entry}, nil, map[string][2]string{"LastBibItem": {"b1", "1"}})
	document["citations"] = map[string]any{"entries": []any{map[string]any{"id": "e1", "key": "a", "number": "1", "blocks": []any{"b1"}}},
		"calls": []any{}}
	output, placed := renderTest(t, document)
	if !strings.Contains(output, `#bibitem("1")[A. Author, A title. #metadata(none) <LastBibItem>] <a>`) {
		t.Errorf("bibliography:\n%s", output)
	}
	wantPlaced(t, placed, map[string]string{"LastBibItem": markup.Anchor})
}

// The marks round a label are the paper's: WSPC prints "1." (papers/0124), LIPIcs a bare "1" (papers4/1021).
func TestTheMarksRoundAnEntrysLabelAreThePapers(t *testing.T) {
	for printed, want := range map[string]string{
		"[1] A. Author.": `#bibitem("1")[A. Author.]`,
		"1. A. Author.":  `#bibitem("1", open: "", close: ".")[A. Author.]`,
		"1 A. Author.":   `#bibitem("1", open: "", close: "")[A. Author.]`,
		"(1) A. Author.": `#bibitem("1", open: "(", close: ")")[A. Author.]`,
	} {
		entry := map[string]any{"id": "b1", "type": "paragraph", "content": []any{text(printed)}}
		document := testDocument([]map[string]any{entry}, nil, nil)
		document["citations"] = map[string]any{"entries": []any{map[string]any{"id": "e1", "key": "a", "number": "1", "blocks": []any{"b1"}}},
			"calls": []any{}}
		if output, _ := renderTest(t, document); !strings.Contains(output, want) {
			t.Errorf("%s: want %s in\n%s", printed, want, output)
		}
	}
}

// An author-year item prints no label, so its entry's number is "" (decision 196, citations rule 2;
// papers3:0599): the item is written without one, its text whole.
func TestAnAuthorYearItemHasNoLabel(t *testing.T) {
	entry := map[string]any{"id": "b1", "type": "paragraph", "content": []any{text("Author, A. (1999). A title.")}}
	document := testDocument([]map[string]any{entry}, nil, map[string][2]string{"LastBibItem": {"b1", "402"}})
	document["citations"] = map[string]any{"entries": []any{map[string]any{"id": "e1", "key": "a", "number": "", "blocks": []any{"b1"}}},
		"calls": []any{}}
	output, _ := renderTest(t, document)
	if !strings.Contains(output, `#bibitem(none)[Author, A. (1999). A title. #metadata(none) <LastBibItem>]`) {
		t.Errorf("bibliography:\n%s", output)
	}
}

// The page total (lastpage's \label{TotPages}, papers/0097, 14 stored items) places its label, and a
// reference to it links there with the printed total.
func TestPageTotalPlacesItsLabel(t *testing.T) {
	total := map[string]any{"id": "total", "type": "document_page_total", "count": 9,
		"content": []any{map[string]any{"type": "reference", "label": "TotPages", "target": "total", "text": "9"}}}
	cite := map[string]any{"id": "p", "type": "paragraph", "content": []any{text("ACM, 2020, "),
		map[string]any{"type": "reference", "label": "TotPages", "target": "total", "text": "9"}, text(" pages.")}}
	document := testDocument([]map[string]any{cite, total}, nil, map[string][2]string{"TotPages": {"total", "9"}})
	output, placed := renderTest(t, document)
	wantPlaced(t, placed, map[string]string{"TotPages": markup.Anchor})
	if !strings.Contains(output, "#link(<TotPages>)[9] pages.") {
		t.Errorf("the reference does not link to the page total:\n%s", output)
	}
}

// testWriter holds a test's Ctx (the writer itself keeps none: decision 204).
type testWriter struct{ ctx *core.Ctx }
