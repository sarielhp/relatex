package browser

import (
	"bytes"
	"errors"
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
	frame := `{"blocks":[],"structures":[],"ids":["main","contents"],"pageBreaks":[],"brokenLinks":2,"nativeMath":true,
"unsafeNodes":1,"resources":["https://relatex.local/preview.js"],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	chapter1 := `{"blocks":[{"id":"p1"}],"structures":[{"id":"d","type":"document","children":["s1"]},{"id":"s1","type":"section","children":["p1"]}],
"ids":["main","contents","d","s1","p1"],"pageBreaks":[{"id":"page-1"}],"brokenLinks":1,"nativeMath":true,"unsafeNodes":1,
"resources":["https://relatex.local/preview.js","https://relatex.local/figs/a.png"],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	chapter2 := `{"blocks":[{"id":"p2"}],"structures":[{"id":"","type":"document","children":[""]},{"id":"","type":"section","children":["s2"]},{"id":"s2","type":"section","children":["p2"]}],
"ids":["main","contents","s2","p2"],"pageBreaks":[],"brokenLinks":3,"nativeMath":false,"unsafeNodes":2,
"resources":["https://relatex.local/figs/a.png"],"scripts":["preview.js"],
"frontmatter":{"metadata":{"title":"A Book","authors":["A"]},"links":[{"id":"x","href":"https://example.org"}]}}`
	notes := `{"blocks":[{"id":"n1p"}],"structures":[],"ids":["main","contents","n1","n1p"],"pageBreaks":[],"brokenLinks":3,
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
		`"ids":["main","contents","d","s1","p1","s2","p2","n1","n1p"],"pageBreaks":[{"id":"page-1"}],"brokenLinks":0,"nativeMath":false,"unsafeNodes":2,` +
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
