package structure

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/area/floats"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/printtree"
)

func context(seq, entity, parent int64, role string) map[string]any {
	return map[string]any{"seq": seq, "kind": "context", "entity": entity, "parent": parent, "role": role}
}

func block(id string, entity int64) map[string]any { return map[string]any{"id": id, "entity": entity} }

func TestAsideIsDisplaced(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6"}, context(2, 1, 0, "section"), context(3, 2, 0, "section"),
		context(4, 3, 1, "paragraph"), context(5, 4, 2, "paragraph")}
	got, err := report(records, []map[string]any{block("b1", 3), block("b2", 4), block("b3", 3)})
	if err != nil {
		t.Fatal(err)
	}
	bytes, _ := canonjson.Marshal(got)
	want := `{"discarded_entities":[2],"displaced":["b2"],"nodes":[{"content":[{"structure":1}],"id":0,"role":"document"},` +
		`{"content":[{"block":"b1"},{"block":"b2"},{"block":"b3"}],"id":1,"role":"section"}],"status":"verified"}`
	if string(bytes) != want {
		t.Errorf("report = %s", bytes)
	}
}

// A document-level block printed between a section's blocks and a later subsection must not
// reopen the nodes it left behind; the later blocks join the open container as displaced.
func TestDocumentBlockBetweenSectionsDoesNotInterleave(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6"}, context(2, 1, 0, "section"), context(3, 2, 1, "section"),
		context(4, 3, 1, "section")}
	got, err := report(records, []map[string]any{block("b1", 2), block("b2", 0), block("b3", 3)})
	if err != nil {
		t.Fatal(err)
	}
	if got["status"] != "verified" {
		t.Errorf("report = %v", got)
	}
}

func TestFailures(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6"}
	cases := map[string][]map[string]any{
		"Duplicate structural entity":                 {header, context(2, 1, 0, "section"), context(3, 1, 0, "section")},
		"Invalid structural parent":                   {header, context(2, 1, 0, "paragraph"), context(3, 2, 1, "section")},
		"List context without external list protocol": {header, context(2, 1, 0, "ordered_list")},
	}
	for want, records := range cases {
		if _, err := report(records, nil); err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
	if _, err := report([]map[string]any{header}, []map[string]any{block("b1", 9)}); err == nil || err.Error() != "Unknown block context" {
		t.Errorf("unknown context: %v", err)
	}
	if got := Report([]map[string]any{{"protocol": "0.5"}}, nil, nil); got["status"] != "unavailable" {
		t.Errorf("old protocol: %v", got)
	}
}

// A theorem set in a float's body (the print tree's direct member of the float) keeps its own node, printed with the
// float in the container open where the float is printed (here a later section).
func TestFloatMemberJoinsTheFloatsContainer(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6"}, context(2, 1, 0, "section"), context(3, 2, 1, "paragraph"),
		context(4, 3, 1, "paragraph"), {"kind": "float", "type": "context", "entity": int64(3), "parent": int64(1)},
		context(6, 4, 1, "theorem"), context(8, 5, 0, "section"), context(9, 6, 5, "paragraph")}
	tree := floats.New([]printtree.Entity{
		{ID: 1, Type: "float", Class: printtree.ClassBox, Info: map[string]any{"context": int64(3)}},
		{ID: 2, Type: "theorem", Class: printtree.ClassScope, Parent: 1, Info: map[string]any{"context": int64(4)}}}, nil)
	var got map[string]any
	err := func() (err error) {
		defer stagefail.Recover(&err)
		got = Report(records, tree, []map[string]any{block("a", 2), block("b", 6), block("figure", 3), block("step", 4), block("c", 6)})
		return nil
	}()
	if err != nil {
		t.Fatal(err)
	}
	bytes, _ := canonjson.Marshal(got["nodes"])
	want := `[{"content":[{"structure":1},{"structure":5}],"id":0,"role":"document"},{"content":[{"block":"a"}],"id":1,"role":"section"},` +
		`{"content":[{"block":"b"},{"block":"figure"},{"structure":4},{"block":"c"}],"id":5,"role":"section"},` +
		`{"content":[{"block":"step"}],"id":4,"role":"theorem"}]`
	if string(bytes) != want {
		t.Errorf("nodes = %s", bytes)
	}
}

// A figure behind a listing stands beside it; between two lines of one it stays where the lines are read.
func TestFloatStandsBehindAnEndedListing(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6"}, context(2, 1, 0, "section"), context(3, 2, 1, "code"),
		context(4, 3, 1, "paragraph"), {"kind": "float", "type": "context", "entity": int64(3), "parent": int64(1)}}
	for name, c := range map[string]struct {
		blocks []map[string]any
		want   string
	}{
		"after":  {[]map[string]any{block("a", 2), block("figure", 3), block("text", 1)}, `{"content":[{"structure":2},{"block":"figure"},{"block":"text"}],"id":1,"role":"section"}`},
		"last":   {[]map[string]any{block("a", 2), block("figure", 3)}, `{"content":[{"structure":2},{"block":"figure"}],"id":1,"role":"section"}`},
		"inside": {[]map[string]any{block("a", 2), block("figure", 3), block("b", 2)}, `{"content":[{"block":"a"},{"block":"figure"},{"block":"b"}],"id":2,"role":"code"}`},
	} {
		var got map[string]any
		err := func() (err error) {
			defer stagefail.Recover(&err)
			got = Report(records, floats.New(nil, nil), c.blocks)
			return nil
		}()
		if err != nil {
			t.Fatal(name, err)
		}
		if nodes, _ := canonjson.Marshal(got["nodes"]); !strings.Contains(string(nodes), c.want) {
			t.Errorf("%s: nodes = %s", name, nodes)
		}
	}
}

// A proof a section interrupted (a block_part record of type continued, papers2/0268) is one node per part: the later part, in the new
// section, continues the first part's node; a continuation of a part without a node, or of another role, names none.
func TestContinuedProofNamesItsFirstPart(t *testing.T) {
	continued := func(entity, of int64) map[string]any {
		return map[string]any{"kind": "block_part", "type": "continued", "entity": entity, "of": of, "role": "proof"}
	}
	records := []map[string]any{{"kind": "header", "protocol": "0.6"}, context(2, 1, 0, "section"), context(3, 2, 1, "proof"),
		context(4, 3, 0, "section"), context(5, 4, 3, "proof"), continued(4, 2), context(6, 5, 3, "theorem"),
		continued(5, 2), continued(6, 9)}
	got, err := report(records, []map[string]any{block("b1", 2), block("b2", 4), block("b3", 5)})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[any]map[string]any{}
	for _, value := range got["nodes"].([]any) {
		node := value.(map[string]any)
		byID[node["id"]] = node
	}
	if byID[int64(4)]["continues"] != int64(2) {
		t.Errorf("continuation = %v", byID[int64(4)])
	}
	for _, id := range []int64{2, 5} {
		if _, ok := byID[id]["continues"]; ok {
			t.Errorf("node %d continues: %v", id, byID[id])
		}
	}
}

// papers5/1257 (revtex): the page's footnote text, owned by section I, prints after the first paragraphs of section II, so section II's
// heading looked like an aside of section I. A heading opens its section; the footnote text alone is the aside.
func TestSectionHeadingIsNoAsideBeforeTheOpenContainersFootnote(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6"}, context(2, 1, 0, "section"), context(3, 2, 0, "section"),
		context(4, 3, 1, "paragraph"), context(5, 4, 2, "paragraph")}
	heading := map[string]any{"id": "h2", "entity": int64(2), "type": "section"}
	got, err := report(records, []map[string]any{block("b1", 3), heading, block("b2", 4), block("note", 3)})
	if err != nil {
		t.Fatal(err)
	}
	bytes, _ := canonjson.Marshal(got)
	if !strings.Contains(string(bytes), `"displaced":["note"]`) || !strings.Contains(string(bytes), `{"block":"h2"},{"block":"b2"}`) {
		t.Errorf("report = %s", bytes)
	}
}

// A beamer allowframebreaks frame whose list breaks across pages: the continuation page's heading is an aside inside
// the open item so the frame section and list stay open for the continuation items; another frame's heading or a plain
// section heading still closes the list and opens its own section.
func TestBrokenBeamerFrameContinuationKeepsNestedListOpen(t *testing.T) {
	header := map[string]any{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"lists-0.1"}}
	framePage := func(entity, frame, page int64) map[string]any {
		return map[string]any{"kind": "frame", "type": "page", "entity": entity, "frame": frame, "page": page}
	}
	base := []map[string]any{
		header,
		context(2, 1, 0, "section"), framePage(1, 1, 1),
		context(3, 3, 1, "unordered_list"),
		context(4, 4, 3, "list_item"), context(5, 5, 3, "list_item"),
		context(6, 6, 3, "list_item"), context(7, 7, 3, "list_item"),
		context(8, 25, 0, "section"),
	}
	heading := func(id string, entity int64) map[string]any {
		return map[string]any{"id": id, "entity": entity, "type": "section"}
	}
	blocks := []map[string]any{heading("h1", 1), block("b1", 4), block("b2", 5), heading("h2", 25), block("b3", 6), block("b4", 7)}
	got, err := report(append(append([]map[string]any{}, base...), framePage(25, 1, 2)), blocks)
	if err != nil {
		t.Fatal(err)
	}
	bytes, _ := canonjson.Marshal(got)
	if !strings.Contains(string(bytes), `"displaced":["h2"]`) ||
		!strings.Contains(string(bytes), `{"content":[{"structure":4},{"structure":5},{"structure":6},{"structure":7}],"id":3,"role":"unordered_list"}`) {
		t.Errorf("continuation split list: %s", bytes)
	}
	// Near miss: a heading of another frame (or no frame record) is not an aside of frame 1 and closes the list.
	otherFrame, err := report(append(append([]map[string]any{}, base...), framePage(25, 2, 2)), blocks)
	if err != nil {
		t.Fatal(err)
	}
	otherBytes, _ := canonjson.Marshal(otherFrame)
	if !strings.Contains(string(otherBytes), `"id":25,"role":"section"`) {
		t.Errorf("other frame heading did not open its own section: %s", otherBytes)
	}
}

// A section heading block whose section was already closed joins the open container as displaced
// rather than reopening the closed section and interleaving blocks.
func TestClosedSectionHeadingIsDisplaced(t *testing.T) {
	records := []map[string]any{
		{"kind": "header", "protocol": "0.6"},
		context(2, 1, 0, "section"),
		context(3, 2, 0, "section"),
		context(4, 3, 1, "paragraph"),
		context(5, 4, 2, "paragraph"),
	}
	heading := func(id string, entity int64) map[string]any {
		return map[string]any{"id": id, "entity": entity, "type": "section"}
	}
	got, err := report(records, []map[string]any{
		heading("h1", 1), block("b1", 3),
		heading("h2", 2), block("b2", 4),
		heading("h1_late", 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	bytes, _ := canonjson.Marshal(got)
	if got["status"] != "verified" || !strings.Contains(string(bytes), `"displaced":["h1_late"]`) {
		t.Errorf("report = %s", bytes)
	}
}
