package core

import (
	"testing"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A repeated key names its last item; an author-year item prints no label; a block lists the entries it prints first.
func TestCitationsIndex(t *testing.T) {
	calls := map[string]CitationCall{"c1": {ID: "c1", Keys: []string{"k"}}}
	entries := []CitationEntry{
		{ID: "e1", Key: "k", Number: "1", FirstBlock: "b1"},
		{ID: "e2", Key: "k", Number: "2", FirstBlock: "b1"},
		{ID: "e3", Key: "ay", FirstBlock: ""},
	}
	index := NewCitations(calls, entries)
	if index.Cited(entries[0]) || !index.Cited(entries[1]) || !index.Cited(entries[2]) {
		t.Fatal("Cited: the last item of a key is the one it names")
	}
	if label, ok := index.Label("k"); !ok || label != "2" {
		t.Fatalf("Label(k) = %q, %v", label, ok)
	}
	if _, ok := index.Label("ay"); ok {
		t.Fatal("an author-year item has a label")
	}
	if got := index.InBlock("b1"); len(got) != 2 || len(index.InBlock("")) != 0 {
		t.Fatalf("InBlock = %v", got)
	}
	if call, ok := index.Call("c1"); !ok || call.Keys[0] != "k" || len(index.Entries()) != 3 {
		t.Fatal("Call or Entries lost a record")
	}
}

// Link targets come from the links rows and the items records; a record without a target maps to nothing.
func TestExternalHref(t *testing.T) {
	legacy := &paperdoc.Document{Extra: map[string]any{"external_links": map[string]any{
		"links": []any{map[string]any{"id": "l1", "href": "https://a"}, map[string]any{"id": "l2", "href": false}},
		"items": map[string]any{"i1": map[string]any{"url": "https://b"}},
	}}}
	ctx := New(DocFacts{Document: legacy}, nil)
	if ctx.ExternalHref("l1") != "https://a" || ctx.ExternalHref("i1") != "https://b" || ctx.ExternalHref("l2") != "" {
		t.Fatal("ExternalHref read legacy records wrong")
	}
	typed := &paperdoc.Document{ExternalLinks: &extlinks.Graph{
		SchemaVersion: extlinks.Version,
		Items: map[string]extlinks.LinkItem{
			"l1": {Href: "https://typed-a", Native: 1},
			"l2": {Href: "", Native: 2},
		},
	}}
	ctxTyped := New(DocFacts{Document: typed}, nil)
	if ctxTyped.ExternalHref("l1") != "https://typed-a" || ctxTyped.ExternalHref("l2") != "" || ctxTyped.ExternalHref("absent") != "" {
		t.Fatal("ExternalHref read typed graph wrong")
	}
}
