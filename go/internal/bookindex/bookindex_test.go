package bookindex

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const sampleInd = `\begin{theindex}

  \item \textbf{bold}, \hyperxindexformat{\textbf}{5}

  \indexspace

  \item graph, \hyperpage{1, 2}
    \subitem tree, \hyperpage{1}, \hyperpage{5}

  \indexspace

  \item net, \hyperpage{1--3}
  \item sample, \hyperpage{1},
		\hyperxindexformat{\see{random sample}}{3}
  \item 2-SAT, 12, iv

\end{theindex}
`

func TestParseInd(t *testing.T) {
	entries, ok := ParseInd(sampleInd)
	if !ok || len(entries) != 6 {
		t.Fatalf("entries %v ok %v", entries, ok)
	}
	want := []Entry{
		{Level: 1, Term: `\textbf{bold}`, Locators: []Locator{{Kind: "page", Text: "5", Page: "5"}}},
		{Level: 1, Term: "graph", Locators: []Locator{{Kind: "page", Text: "1", Page: "1"}, {Kind: "page", Text: "2", Page: "2"}}},
		{Level: 2, Term: "tree", Locators: []Locator{{Kind: "page", Text: "1", Page: "1"}, {Kind: "page", Text: "5", Page: "5"}}},
		{Level: 1, Term: "net", Locators: []Locator{{Kind: "page", Text: "1–3", Page: "1"}}},
		{Level: 1, Term: "sample", Locators: []Locator{{Kind: "page", Text: "1", Page: "1"}, {Kind: "see", Target: "random sample"}}},
		{Level: 1, Term: "2-SAT", Locators: []Locator{{Kind: "page", Text: "12", Page: "12"}, {Kind: "page", Text: "iv", Page: "iv"}}},
	}
	for index := range entries {
		entries[index].parts, entries[index].first = nil, 0
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("got %#v", entries)
	}
}

func TestKeyPath(t *testing.T) {
	cases := map[string][]string{
		`graph!tree|hyperpage`:        {"graph", "tree"},
		`epsilon-net@$\epsilon$-net`:  {`$\epsilon$-net`},
		`ANN@\Term {ANN}|see{approx}`: {`\Term {ANN}`},
		`a"!b!c`:                      {"a!b", "c"},
		`net|(`:                       {"net"},
		`x@y!z@w`:                     {"y", "w"},
	}
	for key, want := range cases {
		if got, _ := KeyPath(key); !reflect.DeepEqual(got, want) {
			t.Errorf("KeyPath(%q) = %q, want %q", key, got, want)
		}
	}
	if _, encap := KeyPath(`net|(hyperpage`); encap != "(hyperpage" {
		t.Errorf("encap %q", encap)
	}
	if Comparable(`\Term {ANN}`) != Comparable(`\Term{ANN}`) {
		t.Error("control word spacing differs")
	}
}

func block(id string, owner int64, texts ...string) map[string]any {
	content := []any{}
	for _, text := range texts {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	return map[string]any{"id": id, "owner": owner, "content": content}
}

func TestProject(t *testing.T) {
	ind := "\\begin{theindex}\n  \\item graph, \\hyperpage{1, 2}\n    \\subitem tree, 2\n  \\item net, 3\n\\end{theindex}\n"
	rows := []any{
		map[string]any{"code": "index_anchor", "anchor": int64(1), "key": "graph", "printed": "1", "owner": int64(1), "name": ""},
		map[string]any{"code": "index_anchor", "anchor": int64(2), "key": "graph!tree", "printed": "2", "owner": int64(2), "name": ""},
		map[string]any{"code": "index_anchor", "anchor": int64(3), "key": "graph", "printed": "2", "owner": int64(2), "name": ""},
		map[string]any{"code": "index_anchor", "anchor": int64(4), "key": "net", "printed": "4", "owner": int64(99), "name": ""},
	}
	typed := []any{
		map[string]any{"kind": "index", "type": "source", "file": "/x/book.ind", "part": int64(1), "parts": int64(1), "text": ind},
		map[string]any{"kind": "index", "type": "item", "item": int64(1), "level": int64(1)},
		map[string]any{"kind": "index", "type": "item", "item": int64(2), "level": int64(2)},
		map[string]any{"kind": "index", "type": "item", "item": int64(3), "level": int64(1)},
		map[string]any{"kind": "index", "type": "item_owner", "item": int64(1), "owner": int64(10)},
		map[string]any{"kind": "index", "type": "item_owner", "item": int64(2), "owner": int64(11)},
		map[string]any{"kind": "index", "type": "item_owner", "item": int64(3), "owner": int64(12)},
	}
	blocks := []any{block("b1", 1, "Graphs are here."), block("b2", 2, "Trees too."),
		block("b10", 10, "graph, 1, 2"), block("b11", 11, " tree, 2"), block("b12", 12, "net, 3")}
	inspection := map[string]any{"diagnostics": rows, "typed_records": typed, "reading": map[string]any{"blocks": blocks}}
	uid := func(scope string, key any) string { return fmt.Sprintf("%s-%v", scope, key) }
	graph, losses := Project(inspection, uid)
	if graph == nil {
		t.Fatal("no graph")
	}
	if len(graph["anchors"].([]any)) != 3 {
		t.Fatalf("anchors %v", graph["anchors"])
	}
	codes := []string{}
	for _, loss := range losses {
		codes = append(codes, loss.Code)
	}
	if !reflect.DeepEqual(codes, []string{"index.anchor_unplaced", "index.page_unmatched"}) {
		t.Fatalf("losses %v", losses)
	}
	index := graph["indexes"].([]any)[0].(map[string]any)
	if index["status"] != "aligned" {
		t.Fatalf("index %v", index)
	}
	entries := index["entries"].([]any)
	second := entries[0].(map[string]any)["locators"].([]any)[1].(map[string]any)
	if second["block"] != "block-b10" || second["start"] != int64(10) || !reflect.DeepEqual(second["anchors"], []any{"idx-3"}) {
		t.Fatalf("locator %v", second)
	}
	tree := entries[1].(map[string]any)["locators"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(tree["anchors"], []any{"idx-2"}) || tree["start"] != int64(7) {
		t.Fatalf("subentry %v", tree)
	}
	document := map[string]any{"index": graph, "nodes": map[string]any{}}
	for _, value := range blocks {
		b := value.(map[string]any)
		document["nodes"].(map[string]any)[uid("block", b["id"])] = map[string]any{"type": "paragraph", "content": b["content"]}
	}
	Validate(document)
	if links := Links(document)["block-b10"]; len(links) != 2 {
		t.Fatalf("links %v", links)
	}
}

// A number at the end of a term is told from a page number by the keys of the paper (code review 25).
func TestATermThatEndsWithANumber(t *testing.T) {
	p := &projection{}
	for _, written := range [][2]string{{"Part", "1"}, {"Part, 1", "1"}, {"Act, 2!scene", "4"}, {"Act", "3"}, {"Year, 1999", "7"}} {
		path, _ := KeyPath(written[0])
		p.issued.add(anchor{path: strings.Join(path, "\x00"), page: written[1]})
	}
	entries, ok := ParseInd("\\item Part, 1\n\\item Part, 1, 1\n\\item Act, 2\n\\subitem scene, 4\n\\item Act, 3\n\\item Year, 1999, 7\n\\item Other, 5, 6\n")
	if !ok {
		t.Fatal("unread")
	}
	want := []string{"Part|1", "Part, 1|1", "Act, 2|", "scene|4", "Act|3", "Year, 1999|7", "Other|5 6"}
	parent := ""
	for index, entry := range entries {
		if entry.Level == 1 {
			parent = ""
		}
		own := p.issued.named(entry, parent, "")
		if entry.Level == 1 {
			parent = own.Term + "\x00"
		}
		pages := make([]string, len(own.Locators))
		for at, locator := range own.Locators {
			pages[at] = locator.Page
		}
		if got := own.Term + "|" + strings.Join(pages, " "); got != want[index] {
			t.Errorf("%q, want %q", got, want[index])
		}
	}
}

func TestProjectMisaligned(t *testing.T) {
	rows := []any{
		map[string]any{"kind": "index", "type": "source", "file": "book.ind", "part": int64(1), "text": "\\item a, 1\n\\item b, 2\n"},
		map[string]any{"kind": "index", "type": "item", "item": int64(1), "level": int64(1)},
	}
	graph, losses := Project(map[string]any{"typed_records": rows, "reading": map[string]any{"blocks": []any{}}}, func(string, any) string { return "" })
	if len(losses) != 1 || losses[0].Code != "index.unstructured" || graph["indexes"].([]any)[0].(map[string]any)["status"] != "unaligned" {
		t.Fatalf("graph %v losses %v", graph, losses)
	}
}

func TestRangeWithDashApart(t *testing.T) {
	rows := []any{
		map[string]any{"code": "index_anchor", "anchor": int64(1), "key": "net|(", "printed": "3", "owner": int64(1), "name": ""},
	}
	typed := []any{
		map[string]any{"kind": "index", "type": "source", "file": "b.ind", "part": int64(1), "text": "\\item net, \\hyperpage{3--5}\n"},
		map[string]any{"kind": "index", "type": "item", "item": int64(1), "level": int64(1)},
		map[string]any{"kind": "index", "type": "item_owner", "item": int64(1), "owner": int64(10)},
	}
	blocks := []any{block("b1", 1, "Nets."), block("b10", 10, "net, 3", "–", "5")}
	graph, losses := Project(map[string]any{"diagnostics": rows, "typed_records": typed, "reading": map[string]any{"blocks": blocks}},
		func(scope string, key any) string { return fmt.Sprintf("%s-%v", scope, key) })
	entry := graph["indexes"].([]any)[0].(map[string]any)["entries"].([]any)[0].(map[string]any)
	locator := entry["locators"].([]any)[0].(map[string]any)
	if len(losses) != 0 || locator["text"] != "3" || locator["start"] != int64(5) || locator["span"] != int64(0) {
		t.Fatalf("locator %v losses %v", locator, losses)
	}
}
