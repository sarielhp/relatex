package pagetree

import (
	"strings"
	"sync"
	"testing"
)

const racePage = `<html lang="en"><head><style>nav > ol { margin: 0 }</style></head><body>` +
	`<p data-x='{"a":"b&amp;c"}' hidden>One &lt;two&gt; &amp;&nbsp;three<br>four<img src="a.svg" alt=""></p>` +
	`<math><mi>x</mi><mspace width="1em"/></math><svg><path d="M0 0"/></svg>` +
	`<script>if (a < b) { go() }</script></body></html>`

// TestConcurrentParseAndWrite parses the same page in many workers while one tree is read by all:
// writing, walking, text extraction and cloning only read it, and SetAttr touches the clone.
func TestConcurrentParseAndWrite(t *testing.T) {
	tree := Parse(racePage)
	want := HTML(tree.Children[0])
	if !strings.Contains(want, "&lt;two&gt;") || !strings.Contains(want, "if (a < b)") {
		t.Fatalf("written page = %s", want)
	}
	bodyIndex, body := Child(tree.Children[0], "body")
	if bodyIndex != 1 || body == nil || len(body.Children) != 4 {
		t.Fatalf("body = %d, %+v", bodyIndex, body)
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 20 {
				again := Parse(racePage)
				if HTML(again.Children[0]) != want {
					t.Error("a reparse wrote a different page")
					return
				}
				if !strings.Contains(tree.TextContent(), "One <two>") || !strings.Contains(body.TextContent(), "if (a < b)") {
					t.Error("TextContent lost text")
					return
				}
				visited := 0
				tree.Walk(func(*Node) { visited++ })
				if visited < 5 {
					t.Errorf("Walk visited %d elements", visited)
					return
				}
				cloned := Clone(tree)
				cloned.Children[0].SetAttr("lang", "de")
				if value, _ := tree.Children[0].Attr("lang"); value != "en" {
					t.Error("Clone shares the parent's attributes")
					return
				}
				if value, ok := cloned.Children[0].Attr("lang"); !ok || value != "de" {
					t.Errorf("clone lang = %q, %v", value, ok)
					return
				}
				if !Void("br") || Void("div") {
					t.Error("Void is wrong for br or div")
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestParseMalformedInputs: an unterminated raw element, attribute or start tag panics, while an
// unterminated comment and stray end tags are skipped and the rest of the page still reads.
func TestParseMalformedInputs(t *testing.T) {
	for _, source := range []string{`<script>unterminated`, `<p a="unterminated`, `<div class`, `<p =x>`} {
		mustPanic(t, source)
	}
	if text := Parse(`<!-- unterminated`).TextContent(); text != "" {
		t.Errorf("an unterminated comment left %q", text)
	}
	if text := Parse(`<!doctype html><p>ok</p>`).TextContent(); text != "ok" {
		t.Errorf("doctype page text = %q", text)
	}
	if text := Parse(`<?xml?><p>ok</p>`).TextContent(); text != "ok" {
		t.Errorf("processing instruction page text = %q", text)
	}
	if text := Parse(`</nope><p>ok</p>`).TextContent(); text != "ok" {
		t.Errorf("stray end tag page text = %q", text)
	}
	page := Parse(`<p a=b>x &amp; y</p>`)
	paragraph := page.Children[0]
	if value, ok := paragraph.Attr("a"); !ok || value != "b" {
		t.Errorf("bare attribute = %q, %v", value, ok)
	}
	if paragraph.TextContent() != "x & y" {
		t.Errorf("entity text = %q", paragraph.TextContent())
	}
}

func mustPanic(t *testing.T, source string) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("Parse(%q) did not panic", source)
		}
	}()
	Parse(source)
}
