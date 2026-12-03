package bookindex

import (
	"strings"
	"sync"
	"testing"
)

const raceIndexText = "\\begin{theindex}\n\\item graph, \\hyperpage{3}\n\\end{theindex}\n"

// buildRaceGraph projects one aligned index entry whose page number lands in a reading block.
func buildRaceGraph() (*Graph, []Diagnostic) {
	blocks := []BlockInput{{ID: "b1", HasOwner: true, Owner: 11,
		Content: []SpanInput{{Type: "text", Text: "see graph 3"}}}}
	rows := []StreamRow{
		{Code: "index_anchor", Anchor: 1, Key: "graph", Printed: "3", Name: "book", Owner: 11},
		{Code: "index_source", File: "book.ind", Part: 1, Text: raceIndexText},
		{Code: "index_item", Level: 1},
		{Code: "index_item_owner", Item: 1, Owner: 11},
	}
	uid := func(scope string, key any) string {
		text, _ := key.(string)
		return "uid-" + scope + "-" + text
	}
	return ProjectTyped(blocks, rows, uid)
}

func raceNodes() map[string]DocNode {
	return map[string]DocNode{
		"uid-block-b1": {Type: "paragraph", Content: []SpanInput{{Type: "text", Text: "see graph 3"}}},
	}
}

func TestProjectTypedBuildsALinkedIndex(t *testing.T) {
	graph, diagnostics := buildRaceGraph()
	if graph == nil {
		t.Fatal("ProjectTyped returned no graph")
	}
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if graph.SchemaVersion != Version || len(graph.Anchors) != 1 || len(graph.Indexes) != 1 {
		t.Fatalf("graph = %+v", graph)
	}
	record := graph.Indexes[0]
	if record.Source != "book.ind" || record.Status != "aligned" || len(record.Entries) != 1 {
		t.Fatalf("index record = %+v", record)
	}
	entry := record.Entries[0]
	if entry.Term != "graph" || entry.Level != 1 || len(entry.Locators) != 1 {
		t.Fatalf("entry = %+v", entry)
	}
	locator := entry.Locators[0]
	if !locator.Placed || locator.Block != "uid-block-b1" || locator.Text != "3" || len(locator.Anchors) != 1 {
		t.Fatalf("locator = %+v", locator)
	}
	if err := ValidateGraph(raceNodes(), graph); err != nil {
		t.Fatalf("ValidateGraph: %v", err)
	}
}

func TestConcurrentIndexBuilding(t *testing.T) {
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			graph, diagnostics := buildRaceGraph()
			if graph == nil {
				t.Error("ProjectTyped returned no graph")
				return
			}
			if len(diagnostics) != 0 || len(graph.Indexes) != 1 || len(graph.Anchors) != 1 {
				t.Errorf("graph = %+v, diagnostics = %+v", graph, diagnostics)
				return
			}
			if err := ValidateGraph(raceNodes(), graph); err != nil {
				t.Errorf("ValidateGraph: %v", err)
			}
			if got := Normalize("  a \n\t b  "); got != "a b" {
				t.Errorf("Normalize = %q", got)
			}
			if got := Comparable(`\Term {ANN}`); got != `\Term{ANN}` {
				t.Errorf("Comparable = %q", got)
			}
		})
	}
	wait.Wait()
}

func TestParseIndEmptyDuplicateAndMalformed(t *testing.T) {
	if entries, ok := ParseInd(""); !ok || len(entries) != 0 {
		t.Errorf("empty .ind = %v, %v", entries, ok)
	}
	duplicate := "\\begin{theindex}\n\\item dup, 1\n\\item dup, 2\n\\end{theindex}\n"
	entries, ok := ParseInd(duplicate)
	if !ok || len(entries) != 2 || entries[0].Term != "dup" || entries[1].Term != "dup" {
		t.Errorf("duplicate entries = %+v, %v", entries, ok)
	}
	if _, ok := ParseInd("\\item , \\hyperpage{1}"); ok {
		t.Error("an entry with no term was accepted")
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			if got, ok := ParseInd(duplicate); !ok || len(got) != 2 {
				t.Errorf("concurrent ParseInd = %+v, %v", got, ok)
			}
		})
	}
	wait.Wait()
}

func TestMalformedIndexRecordsAndGraphs(t *testing.T) {
	if _, _, err := DecodeInput([]any{"not-an-object"}, nil, nil); err == nil {
		t.Error("DecodeInput accepted a non-object block")
	}
	if err := ValidateGraph(nil, &Graph{SchemaVersion: "index-0"}); err == nil || err.Error() != "Index graph is malformed" {
		t.Errorf("wrong version: %v", err)
	}
	badAnchor := &Graph{SchemaVersion: Version, Anchors: []AnchorRecord{{ID: "idx-0", Block: "uid-block-b1", Span: 0}}}
	if err := ValidateGraph(raceNodes(), badAnchor); err == nil || err.Error() != "Malformed index anchor" {
		t.Errorf("bad anchor: %v", err)
	}
	unknown := &Graph{SchemaVersion: Version, Indexes: []IndexRecord{{Entries: []IndexEntry{{
		Term: "graph", Locators: []PlacedLocator{{Kind: "page", Text: "3", Anchors: []string{"idx-99"}}},
	}}}}}
	if err := ValidateGraph(raceNodes(), unknown); err == nil || !strings.Contains(err.Error(), "unknown anchor") {
		t.Errorf("unknown anchor: %v", err)
	}
}
