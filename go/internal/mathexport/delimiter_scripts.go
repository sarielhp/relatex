package mathexport

import "strings"

// TeX places the scripts of one character by the font's shifts alone, however tall the character is (The TeXbook, appendix G,
// rule 18a). A browser starts from the ends of the character, and those of a delimiter lie far from the line: the index of
// ‖U‖ stood a third of an em lower than that of U. A box of a letter's height around the delimiter gives its scripts the
// places of a letter's. A delimiter of a size of its own is a box to TeX too, with its scripts at the ends.

const scriptDelimiters = "()[]{}|∣‖∥⟨⟩⌊⌋⌈⌉"

// letterHeight is a height the superscript of a math font is not raised for.
const letterHeight = "0.5em"

// delimiterScripts puts the delimiters of a projected formula that carry scripts in such boxes.
func delimiterScripts(root *Node) {
	for _, node := range root.Descendants() {
		if node.Name != "msub" && node.Name != "msup" && node.Name != "msubsup" {
			continue
		}
		parts := node.Elements()
		if len(parts) < 2 || !plainDelimiter(parts[0]) {
			continue
		}
		box := &Node{Name: "mpadded"}
		box.SetAttribute("height", letterHeight)
		box.SetAttribute("depth", "0")
		box.setElements(parts[:1])
		parts = append([]*Node{box}, parts[1:]...)
		node.setElements(parts)
	}
}

func plainDelimiter(node *Node) bool {
	text, _ := node.TextValue()
	plain := node.Name == "mi" || node.Name == "mo" && node.Get("stretchy") == "false"
	return plain && text != "" && strings.Contains(scriptDelimiters, text) && !node.Has("minsize")
}
