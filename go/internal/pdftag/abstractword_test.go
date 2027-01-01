package pdftag

import (
	"slices"
	"testing"
)

func abstractDocument(above, first []contentItem) *document {
	doc := &document{Root: "d", BlockOrder: []string{"above", "first", "h"}, Nodes: map[string]node{
		"d":     {ID: "d", Type: "document", Children: []string{"above", "first", "h"}},
		"above": {ID: "above", Type: "paragraph", Content: above}, "first": {ID: "first", Type: "paragraph", Content: first},
	}}
	heading := node{ID: "h", Type: "heading"}
	heading.Semantics.Level = 1
	doc.Nodes["h"] = heading
	doc.Frontmatter.AbstractBlocks = []string{"first"}
	doc.markAbstractWord()
	return doc
}

func fontItem(font int64, text string) contentItem {
	item := contentItem{Type: "text", Text: text}
	item.Style.Font = font
	return item
}

// The word over the abstract is an H1, as a section's heading is: alone, or before the P of the abstract it is run into.
func TestTheWordOverTheAbstractIsAnH(t *testing.T) {
	word, dash, body, name := fontItem(1, "Abstract"), fontItem(2, "—We count."), fontItem(2, "We count."), fontItem(2, "Ann")
	for label, test := range map[string]struct {
		doc  *document
		want []string
	}{
		"alone":   {abstractDocument([]contentItem{word}, []contentItem{body}), []string{"H1", "P", "H1"}},
		"run in":  {abstractDocument([]contentItem{name}, []contentItem{word, dash}), []string{"P", "H1", "P", "H1"}},
		"no word": {abstractDocument([]contentItem{name}, []contentItem{body}), []string{"P", "P", "H1"}},
	} {
		roles := []string{}
		for _, kid := range newBuilder(test.doc).build("d")[0].kids {
			roles = append(roles, kid.role)
		}
		if !slices.Equal(roles, test.want) {
			t.Errorf("%s: %v, want %v", label, roles, test.want)
		}
	}
}
