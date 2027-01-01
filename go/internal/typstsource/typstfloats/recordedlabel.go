package typstfloats

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// recordedLabel reads the label the document names (decision 214) as itemLabelMatch reads one from the item's text, so no word of the
// text is taken for a label. inBody tells that no list prints the item's label by itself ("Case I:"), or that it has none: the text
// stays whole, without a bullet or number before it. named tells that the document names the labels of its items; ok is false in
// another document, and for a label with a formula in it, in which a bullet may be read.
func recordedLabel(item, first *paperdoc.Node, named, ordered, explicit bool) (match []int, form *itemLabelForm, labelText string, inBody, ok bool) {
	before, after := item.ItemLabel.Split(first.Content)
	if before == nil && named && item.Marker == nil { // an item without a label
		return nil, nil, "", ordered || explicit, true
	}
	label := markup.Marked(&paperdoc.Node{Content: before})
	if before == nil || strings.Contains(label, markup.Marker) {
		return nil, nil, "", before != nil && (ordered || explicit), false
	}
	// The spaces behind the label go with it.
	rest := markup.Marked(&paperdoc.Node{Content: after})
	end := len(label) + len(rest) - len(strings.TrimLeft(rest, " \t\n\v\f\r"))
	match, form, labelText = itemLabelMatch(strtext.Strip(label)+" ", ordered, explicit, false)
	whole := match != nil && match[1] > len(strtext.Strip(label))
	if !whole || ordered && form == nil {
		return nil, nil, "", ordered || explicit, true
	}
	return []int{0, end}, form, labelText, false, true
}
