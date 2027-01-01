package browser

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/split"
)

func decoded(t *testing.T, text string) ojson.Object {
	t.Helper()
	value, err := ojson.Decode(bytes.NewReader([]byte(text)))
	if err != nil {
		t.Fatal(err)
	}
	return value.(ojson.Object)
}

// bookPages is a small book read on its check pages: the frame (a header link and the contents list
// whose links lead into main), chapter 1 (the document element and a part opened), chapter 2 (both
// continued, a link back into chapter 1) and the notes (a back link into chapter 2).
func bookPages(t *testing.T) []pageInventory {
	t.Helper()
	frame := `{"blocks":[],"structures":[],"ids":["main","contents"],"pageBreaks":[],"citationAnchors":[],"citationBacklinks":[],"brokenLinks":2,"nativeMath":true,
"unsafeNodes":1,"resources":["https://relatex.local/preview.js"],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	chapter1 := `{"blocks":[{"id":"p1"}],"structures":[{"id":"d","type":"document","children":["s1"]},{"id":"s1","type":"section","children":["p1"]}],
"ids":["main","contents","d","s1","p1"],"pageBreaks":[{"id":"page-1"}],"citationAnchors":[],"citationBacklinks":[],"brokenLinks":1,"nativeMath":true,"unsafeNodes":1,
"resources":["https://relatex.local/preview.js","https://relatex.local/figs/a.png"],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	chapter2 := `{"blocks":[{"id":"p2"}],"structures":[{"id":"","type":"document","children":[""]},{"id":"","type":"section","children":["s2"]},{"id":"s2","type":"section","children":["p2"]}],
"ids":["main","contents","s2","p2"],"pageBreaks":[],"citationAnchors":[],"citationBacklinks":[],"brokenLinks":3,"nativeMath":false,"unsafeNodes":2,
"resources":["https://relatex.local/figs/a.png"],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	notes := `{"blocks":[{"id":"n1p"}],"structures":[],"ids":["main","contents","n1","n1p"],"pageBreaks":[],"citationAnchors":[],"citationBacklinks":[],"brokenLinks":3,
"nativeMath":true,"unsafeNodes":1,"resources":[],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	contents := `"#main","#p1","#s2"`
	return []pageInventory{
		{"frame", decoded(t, frame), decoded(t, `{"continued":[],"shells":[],"links":[`+contents+`]}`)},
		{"chapter-1", decoded(t, chapter1), decoded(t, `{"continued":[null,null],"shells":[0,0],"links":[`+contents+`]}`)},
		{"chapter-2", decoded(t, chapter2), decoded(t, `{"continued":["d","s1",null],"shells":[1,0,0],"links":[`+contents+`,"#p1","#n1"]}`)},
		{"notes", decoded(t, notes), decoded(t, `{"continued":[],"shells":[],"links":[`+contents+`,"#p2"]}`)},
	}
}

// The address in the notices of the first page is in neither count of links: with it a split book's pages did not join (code review 25).
func TestTheMarksLeaveOutTheAddressesOfNotices(t *testing.T) {
	body := `<div class="print-notices"><a href="https://example.org/notice">a</a></div><a href="#x">b</a><a href="https://example.org">c</a>`
	marks := asMap(longPage(t, body, marksScript)[0])
	if links := asListVal(marks["links"]); !equalValues(links, []any{"#x", "https://example.org"}) {
		t.Errorf("links %v", links)
	}
}

// TestMergeInventoriesJoinsTheCheckPages: the joined inventory is the whole page's: main's entries in
// order, a continued structure's children joined to the one it continues, the frame's entries once,
// counts summed beyond the frame, a flag false on any page false, links resolved over all the pages.
func TestMergeInventoriesJoinsTheCheckPages(t *testing.T) {
	pages := bookPages(t)
	frame := string(ojson.Marshal(pages[0].inventory))
	merged, err := mergeInventories(pages)
	if err != nil {
		t.Fatal(err)
	}
	if string(ojson.Marshal(pages[0].inventory)) != frame {
		t.Fatal("merge changed the frame")
	}
	asList(pages[1].inventory.Get("blocks"))[0].(ojson.Object).Set("id", "changed")
	want := `{"blocks":[{"id":"p1"},{"id":"p2"},{"id":"n1p"}],` +
		`"structures":[{"id":"d","type":"document","children":["s1"]},{"id":"s1","type":"section","children":["p1","s2"]},{"id":"s2","type":"section","children":["p2"]}],` +
		`"ids":["main","contents","d","s1","p1","s2","p2","n1","n1p"],"pageBreaks":[{"id":"page-1"}],"citationAnchors":[],"citationBacklinks":[],"brokenLinks":0,"nativeMath":false,"unsafeNodes":2,` +
		`"resources":["https://relatex.local/preview.js","https://relatex.local/figs/a.png"],"scripts":["preview.js"],` +
		`"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	if got := string(ojson.Marshal(merged)); got != want {
		t.Errorf("merged:\n%s\nwant:\n%s", got, want)
	}
}

// TestMergeInventoriesRefusesPagesThatDoNotJoin: a page without the frame's entries, another title, a
// continued structure nothing opened, a link count the marks do not account for, and a link no page
// resolves are each refused or counted broken; nothing is dropped to make the pages join.
func TestMergeInventoriesRefusesPagesThatDoNotJoin(t *testing.T) {
	cases := map[string]func(pages []pageInventory){
		"frame id missing": func(pages []pageInventory) {
			pages[2].inventory = pages[2].inventory.Set("ids", []any{"main", "s2", "p2"})
		},
		"other title": func(pages []pageInventory) {
			pages[3].inventory = pages[3].inventory.Set("frontmatter", decoded(t,
				`{"metadata":{"title":"Chapter","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}`))
		},
		"continued unopened": func(pages []pageInventory) {
			pages[2].marks = pages[2].marks.Set("continued", []any{"elsewhere", "s1", nil})
		},
		"marks disagree": func(pages []pageInventory) {
			pages[1].inventory = pages[1].inventory.Set("brokenLinks", int64(5))
		},
		"field missing": func(pages []pageInventory) {
			pages[1].inventory = pages[1].inventory[1:]
		},
	}
	for name, change := range cases {
		pages := bookPages(t)
		change(pages)
		if _, err := mergeInventories(pages); err == nil {
			t.Errorf("%s: joined", name)
		}
	}
	pages := bookPages(t)
	pages[3].marks = pages[3].marks.Set("links", []any{"#main", "#p1", "#s2", "#p2", "#gone"})
	pages[3].inventory = pages[3].inventory.Set("brokenLinks", int64(4))
	merged, err := mergeInventories(pages)
	if err != nil || merged.Get("brokenLinks") != int64(1) {
		t.Errorf("a link no page resolves: %v, %v", merged.Get("brokenLinks"), err)
	}
}

// citationPage is one check page of a citation book: the common frame fields and the page's
// blocks, ids, citation anchors, back links and own broken-link count.
func citationPage(t *testing.T, blocks, ids, anchors, backlinks string, broken int) ojson.Object {
	t.Helper()
	return decoded(t, fmt.Sprintf(`{"blocks":%s,"structures":[],"ids":%s,"pageBreaks":[],
"citationAnchors":%s,"citationBacklinks":%s,"brokenLinks":%d,"nativeMath":true,"unsafeNodes":1,
"resources":[],"scripts":[],"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[]}}`,
		blocks, ids, anchors, backlinks, broken))
}

// citationObjectList decodes a JSON array whose entries stay objects in the inventory's form.
func citationObjectList(t *testing.T, text string) []any {
	t.Helper()
	return asList(decoded(t, `{"rows":`+text+`}`).Get("rows"))
}

// citationBookPages is a book whose chapter pages hold the citation anchors (entry a cited from
// both chapters) and whose bibliography page holds the entry ids and back links.
func citationBookPages(t *testing.T) []pageInventory {
	t.Helper()
	contents := `["#main","#p1","#p2"]`
	marks := func(links string) ojson.Object {
		return decoded(t, `{"continued":[],"shells":[],"links":`+links+`}`)
	}
	return []pageInventory{
		{"frame", citationPage(t, `[]`, `["main","contents"]`, `[]`, `[]`, 2), marks(contents)},
		{"chapter-1", citationPage(t, `[{"id":"p1"}]`, `["main","contents","p1"]`,
			`[{"id":"cite-1","entry":"#e1"},{"id":"cite-2","entry":"#e2"}]`, `[]`, 3),
			marks(`["#main","#p1","#p2","#e1","#e2"]`)},
		{"chapter-2", citationPage(t, `[{"id":"p2"}]`, `["main","contents","p2"]`,
			`[{"id":"cite-3","entry":"#e1"}]`, `[]`, 2),
			marks(`["#main","#p1","#p2","#e1"]`)},
		{"bibliography", citationPage(t, `[{"id":"bib"}]`, `["main","contents","e1","e2","bib"]`, `[]`,
			`[{"entry":"#e1","href":"#cite-1"},{"entry":"#e1","href":"#cite-3"},{"entry":"#e2","href":"#cite-2"}]`, 5),
			marks(`["#main","#p1","#p2","#cite-1","#cite-3","#cite-2"]`)},
	}
}

// TestMergeInventoriesChecksCitationBacklinksJoinsTheBook: back links and citation anchors on
// different check pages join, merge to no broken links, and the comparison accepts; a removed,
// swapped or dangling back link and a cite id on two pages are each refused.
func TestMergeInventoriesChecksCitationBacklinksJoinsTheBook(t *testing.T) {
	merged, err := mergeInventories(citationBookPages(t))
	if err != nil {
		t.Fatal(err)
	}
	if merged.Get("brokenLinks") != int64(0) {
		t.Fatalf("brokenLinks = %v, want 0", merged.Get("brokenLinks"))
	}
	if message := failure(func() { verifyCitationBacklinks(readDOM(merged.Plain())) }); message != "" {
		t.Fatalf("joined citation book refused: %s", message)
	}
	changes := map[string]struct {
		change func([]pageInventory)
		want   string
	}{
		"removed back link": {func(pages []pageInventory) {
			pages[3].inventory = pages[3].inventory.Set("citationBacklinks",
				citationObjectList(t, `[{"entry":"#e1","href":"#cite-3"},{"entry":"#e2","href":"#cite-2"}]`))
		}, "Invalid citation back links"},
		"swapped back links": {func(pages []pageInventory) {
			pages[3].inventory = pages[3].inventory.Set("citationBacklinks",
				citationObjectList(t, `[{"entry":"#e1","href":"#cite-3"},{"entry":"#e1","href":"#cite-1"},{"entry":"#e2","href":"#cite-2"}]`))
		}, "Invalid citation back links"},
		"dangling back link": {func(pages []pageInventory) {
			pages[3].inventory = pages[3].inventory.Set("citationBacklinks",
				citationObjectList(t, `[{"entry":"#e1","href":"#cite-99"},{"entry":"#e1","href":"#cite-3"},{"entry":"#e2","href":"#cite-2"}]`))
		}, "Invalid citation back links"},
		"duplicated citation anchor": {func(pages []pageInventory) {
			pages[2].inventory = pages[2].inventory.Set("citationAnchors",
				citationObjectList(t, `[{"id":"cite-1","entry":"#e1"}]`))
		}, "Invalid or duplicated citation link anchor"},
	}
	for name, test := range changes {
		pages := citationBookPages(t)
		test.change(pages)
		merged, err := mergeInventories(pages)
		if err != nil {
			t.Errorf("%s: merge failed: %v", name, err)
			continue
		}
		if message := failure(func() { verifyCitationBacklinks(readDOM(merged.Plain())) }); message != test.want {
			t.Errorf("%s: got %q, want %q", name, message, test.want)
		}
	}
}

// TestMergeInventoriesHoldsCitationAnchorsOnAPage: a page holding both an anchor and its back
// link resolves the back link itself, so its own broken-link count agrees.
func TestMergeInventoriesHoldsCitationAnchorsOnAPage(t *testing.T) {
	marks := decoded(t, `{"continued":[],"shells":[],"links":["#main","#e1","#cite-1"]}`)
	pages := []pageInventory{
		{"frame", citationPage(t, `[]`, `["main"]`, `[]`, `[]`, 0),
			decoded(t, `{"continued":[],"shells":[],"links":["#main"]}`)},
		{"part", citationPage(t, `[]`, `["main","e1"]`,
			`[{"id":"cite-1","entry":"#e1"}]`, `[{"entry":"#e1","href":"#cite-1"}]`, 0), marks},
	}
	merged, err := mergeInventories(pages)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Get("brokenLinks") != int64(0) {
		t.Fatalf("brokenLinks = %v, want 0", merged.Get("brokenLinks"))
	}
	if message := failure(func() { verifyCitationBacklinks(readDOM(merged.Plain())) }); message != "" {
		t.Fatalf("citation page refused: %s", message)
	}
}

// TestGateRefusesAPageOverTheLimits: a page over the byte or the element limit is refused, named.
func TestGateRefusesAPageOverTheLimits(t *testing.T) {
	if err := gatePage("small.html", "<html><body><main><p>x</p></main></body></html>"); err != nil {
		t.Fatal(err)
	}
	many := "<html><body><main>" + strings.Repeat("<i></i>", MaxPageElements) + "</main></body></html>"
	var large *PageTooLarge
	if err := gatePage("many.html", many); !errors.As(err, &large) || large.Elements <= MaxPageElements {
		t.Errorf("elements: %v", err)
	}
	long := "<html><body><main><p>" + strings.Repeat("x", MaxPageBytes) + "</p></main></body></html>"
	_, _, err := CheckBook("", t.TempDir(), nil, Book{Files: []split.File{{Name: "long.html", HTML: long}}})
	var fatal *Fatal
	if !errors.As(err, &large) || errors.As(err, &fatal) || !strings.Contains(err.Error(), "long.html") {
		t.Errorf("bytes: %v", err)
	}
}

// TestCheckBookGatesBeforeAnyBrowser: a book with one page over the limits never reaches the
// browser: the endpoint is not even asked for its version.
func TestCheckBookGatesBeforeAnyBrowser(t *testing.T) {
	fake := (&fakeCDP{}).start(t)
	book := Book{Pages: []split.CheckPage{{Name: split.FrameName, HTML: "<html><body><main></main></body></html>"},
		{Name: "relatex-check-chapter-01.html", HTML: "<html><body><main>" + strings.Repeat("<i></i>", MaxPageElements) + "</main></body></html>"}}}
	_, _, err := CheckBook("", t.TempDir(), map[string]any{}, book)
	var large *PageTooLarge
	if !errors.As(err, &large) || large.Name != "relatex-check-chapter-01.html" {
		t.Fatalf("err = %v", err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.versions != 0 || len(fake.answers) != 0 {
		t.Errorf("the browser was contacted: %d versions, %v", fake.versions, fake.answers)
	}
}

// TestMergeAxeSumsTheFiles: a rule's elements are counted over the files, its nodes name their file.
func TestMergeAxeSumsTheFiles(t *testing.T) {
	violation := func(count int64, target string) []any {
		return []any{map[string]any{"id": "color-contrast", "impact": "serious", "count": count,
			"nodes": []any{map[string]any{"target": []any{target}, "failure": "f"}}}}
	}
	files := []namedAxe{
		{"index.html", Measurement{Tags: []string{"wcag2a"}, Themes: map[string][]any{"light": {}, "dark": violation(2, "#a")}}},
		{"chapter-01.html", Measurement{Tags: []string{"wcag2a"}, Themes: map[string][]any{"light": violation(1, "#b"), "dark": violation(3, "#c")}}},
	}
	result := mergeAxe(files)
	files[0].result.Tags[0] = "changed"
	node := fetchList(asMap(files[0].result.Themes["dark"][0]), "nodes")[0]
	fetchList(asMap(node), "target")[0] = "changed"
	merged := result.Record()
	want := `{"axe":"4.14.0","pages":2,"tags":["wcag2a"],"themes":{"dark":[{"count":5,"files":["index.html","chapter-01.html"],` +
		`"id":"color-contrast","impact":"serious","nodes":[{"failure":"f","file":"index.html","target":["#a"]},{"failure":"f","file":"chapter-01.html","target":["#c"]}]}],` +
		`"light":[{"count":1,"files":["chapter-01.html"],"id":"color-contrast","impact":"serious","nodes":[{"failure":"f","file":"chapter-01.html","target":["#b"]}]}]}}`
	if got := generate(merged); got != want || merged["pages"] != int64(2) {
		t.Fatalf("joined measurement: %s", got)
	}
}
