package paperdoc

import (
	"strings"
	"unicode/utf8"
)

// ItemLabel says where the label of a list item ends in the item's first block (decision 214): after so many whole spans, and so many
// characters of the span behind them.
type ItemLabel struct{ Spans, Characters int64 }

// NamesItemLabels tells whether the document says where the labels of its items end; an item without the record then has no label.
func NamesItemLabels(nodes map[string]*Node) bool {
	for _, node := range nodes {
		if node.ItemLabel != nil {
			return true
		}
	}
	return false
}

// Map is the label's end as its JSON object.
func (label *ItemLabel) Map() map[string]any {
	return map[string]any{"spans": label.Spans, "characters": label.Characters}
}

func (node *Node) readItemLabel(f *fields) {
	record, ok := f.rest["item_label"].(map[string]any)
	if !ok || !sameKeys(record, []string{"spans", "characters"}) {
		return
	}
	spans, wholeSpans := record["spans"].(int64)
	characters, wholeCharacters := record["characters"].(int64)
	if wholeSpans && wholeCharacters {
		node.ItemLabel = &ItemLabel{Spans: spans, Characters: characters}
		delete(f.rest, "item_label")
	}
}

// validateListItem: only a list item has a drawn marker or a label, not both.
func (v *validation) validateListItem(node *Node) {
	validateItemMarker(node)
	if node.ItemLabel == nil {
		return
	}
	if node.Type != "list_item" || node.Marker != nil || len(node.Children) == 0 {
		fail("Only a list item with a first block has a label")
	}
	if label, _ := node.ItemLabel.Split(v.node(node.Children[0]).Content); label == nil {
		fail("Invalid end of an item's label")
	}
}

// Split cuts the spans of the item's first block into those of the label and the rest. The span the label ends in is cut in two; both are
// nil when the label does not end within the spans, or is empty.
func (label *ItemLabel) Split(content []*Span) (before, after []*Span) {
	if label == nil || label.Spans < 0 || label.Characters < 0 || label.Spans+label.Characters == 0 ||
		label.Spans > int64(len(content)) || label.Characters > 0 && label.Spans == int64(len(content)) {
		return nil, nil
	}
	at := int(label.Spans)
	if label.Characters == 0 {
		return content[:at:at], content[at:]
	}
	head, tail, ok := cutText(content[at], int(label.Characters))
	if !ok {
		return nil, nil
	}
	return append(content[:at:at], head), append([]*Span{tail}, content[at+1:]...)
}

// cutText cuts a text span behind so many characters; both parts keep its style. It refuses a cut at an end of the text.
func cutText(span *Span, characters int) (head, tail *Span, ok bool) {
	if span.Type != "text" || span.Text == nil || utf8.RuneCountInString(*span.Text) <= characters {
		return nil, nil, false
	}
	letters := []rune(*span.Text)
	first, second := *span, *span
	first.Text, second.Text = new(string(letters[:characters])), new(string(letters[characters:]))
	return &first, &second, strings.TrimSpace(*first.Text) != ""
}
