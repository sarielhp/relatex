package mathexport

import "slices"

// The names of a part with a brace and the label of the brace, by the element that holds both and the brace it needs.
var labelledBraces = map[string]struct{ brace, name string }{
	"munder": {"⏟", "_(_quantity,$body,_end,_quantity,_with,_brace,_below,_labelled,$low,_end,_label)"},
	"mover":  {"⏞", "_(_quantity,$body,_end,_quantity,_with,_brace,_above,_labelled,$high,_end,_label)"},
}

// overNothing are the names of a brace over a space, which marks a width of something drawn below it.
var overNothing = map[string]string{"munder": "_(_brace,_below,_labelled,$low,_end,_label)", "mover": "_(_brace,_above,_labelled,$high,_end,_label)"}

// nameLabelledBrace says \underbrace{…}_{label} and \overbrace{…}^{label} with an end to the part and to the label. MathCAT hears "quantity
// quantity … with bottom brace below with … below".
func nameLabelledBrace(node *Node) bool {
	form, known := labelledBraces[node.Name]
	if !known || node.Has("intent") || len(node.Elements()) != 2 || slices.ContainsFunc(node.Elements(), refersOutside) {
		return false
	}
	braced, label := node.Elements()[0], node.Elements()[1]
	if braced.Name != node.Name || braced.Has("intent") || len(braced.Elements()) != 2 || signOf(braced.Elements()[1]) != form.brace || printedText([]*Node{label}) == "" {
		return false
	}
	name := form.name
	if body := braced.Elements()[:1]; len(flatParts(body[0])) == 0 {
		name = overNothing[node.Name]
	} else {
		nameArgument("body", body)
	}
	place := "low"
	if node.Name == "mover" {
		place = "high"
	}
	nameArgument(place, node.Elements()[1:])
	node.SetAttribute("intent", name)
	return true
}
