package pdftag

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// What a cross-reference's annotation says of itself (/Contents): the name the web page gives the link, "Go to Line 23"
// (decision 111, amendment 7). The destination hyperref wrote is named by what stood around the label ("algorithm.1" for
// the second line of Algorithm 1) or by a count of its own ("Item.3" for the first item of a second list).

// documentLabel is a label of the document: its number, and the counter that number is printed from.
type documentLabel struct {
	Target  string `json:"target"`
	Number  string `json:"number"`
	Counter string `json:"counter"`
}

// referenceName is the printed words with the kind before them, unless they say it or it would be an English word in another
// language.
func referenceName(text, kind string, foreign bool) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || kind == "" || foreign || strings.Contains(strings.ToLower(text), strings.ToLower(kind)) {
		return text
	}
	return kind + " " + text
}

// numberedPaper is the document as the page's naming reads it: what its nodes number and print.
func (b *builder) numberedPaper() *paperdoc.Document {
	paper := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{}, Labels: map[string]*paperdoc.Label{}}
	if b.doc.Language.Tag != "" {
		paper.Language = map[string]any{"tag": b.doc.Language.Tag}
	}
	for id, n := range b.doc.Nodes {
		made := &paperdoc.Node{ID: id, Type: n.Type, Children: n.Children, Number: n.Number, Tag: n.Tag,
			Semantics: &paperdoc.Semantics{Counter: n.Semantics.Counter, Title: n.Semantics.Title,
				PrintedHead: n.Semantics.PrintedHead, PrintedNumber: n.Semantics.PrintedNumber}}
		if n.Semantics.Kind != "" {
			made.Semantics.Kind = &n.Semantics.Kind
		}
		if n.Type == "note" {
			made.Semantics.NoteKind = paperdoc.NoteKind(n.Semantics.NoteKind)
		}
		for _, item := range n.Content {
			made.Content = append(made.Content, &paperdoc.Span{Type: item.Type, Text: &item.Text})
		}
		paper.Nodes[id] = made
	}
	for name, label := range b.doc.Labels {
		paper.Labels[name] = &paperdoc.Label{Target: label.Target, Number: &label.Number, Counter: label.Counter}
	}
	return paper
}

// nameLinks names the Links that hold references or calls of notes by what these name. A Link with several of different
// names has the words they print.
func (t *tagger) nameLinks() {
	var naming *htmlkit.ReferenceNames
	var paper *paperdoc.Document
	english := false
	words, names := map[string][]string{}, map[string][]string{}
	t.eachReference(func(link string, reference noteCall) {
		if naming == nil {
			paper = t.builder.numberedPaper()
			naming, english = htmlkit.NewReferenceNames(paper), htmlkit.EnglishOf(paper)
		}
		kind, fixed := naming.Kind(reference.label, reference.target)
		if note := paper.Nodes[reference.target]; reference.label == "" && note != nil && note.Type == "note" {
			kind, fixed = htmlkit.NoteName(note), true
		}
		if reference.page || naming.OtherNumber(reference.text, reference.label) {
			kind = ""
		}
		words[link] = append(words[link], strings.TrimSpace(reference.text))
		names[link] = append(names[link], referenceName(reference.text, kind, fixed && !english))
	})
	for link, all := range names {
		name := all[0]
		if slices.ContainsFunc(all, func(other string) bool { return other != name }) {
			name = strings.Join(words[link], " ")
		}
		t.builder.leaves[link].name = name
	}
}
