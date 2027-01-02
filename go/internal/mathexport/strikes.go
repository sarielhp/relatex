package mathexport

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// Struck parts: <menclose notation="updiagonalstrike"> around one mrow, which mathml.ReadStrikes writes for the
// cancel package; the part under the arrow of \cancelto is the base of an msup with the target as superscript.

// strikeCommands are the cancel package's commands by the notation they print.
var strikeCommands = map[string]string{mathml.StrikeUp: "cancel", mathml.StrikeDown: "bcancel",
	mathml.StrikeUp + " " + mathml.StrikeDown: "xcancel",
	// The arrow alone is a stroke; TeX writes it with its target (cancelTo).
	mathml.StrikeArrow: "cancel"}

// strikeCommand is the command that prints a struck part.
func strikeCommand(node *Node) string {
	command, ok := strikeCommands[node.Get("notation")]
	if !ok {
		fail("Unsupported menclose notation: %s", node.Get("notation"))
	}
	return command
}

func (t *TeX) struck(node *Node) string {
	return "\\" + strikeCommand(node) + "{" + t.parts(node, 1)[0] + "}"
}

func (t *Typst) struck(node *Node) string {
	arguments := map[string]string{"bcancel": ", inverted: #true", "xcancel": ", cross: #true"}[strikeCommand(node)]
	return "cancel(" + t.parts(node, 1)[0] + arguments + ")"
}

// isCancelTo is whether a node is what \cancelto writes: an msup on the part under the arrow.
func isCancelTo(node *Node) bool {
	if node.Name != "msup" {
		return false
	}
	children := node.Elements()
	return len(children) == 2 && children[0].Name == mathml.StrikeElement && children[0].Get("notation") == mathml.StrikeArrow
}

// strikeNames hands out the argument names of the struck parts of a formula: speech-s1, speech-s2...
type strikeNames struct {
	next   int
	arrows int
	bases  []*Node
}

// scripted are the elements whose first part carries scripts or marks: "crossed out x superscript 2" would not say whether
// the 2 is struck, so that part's end is said.
var scripted = []string{"msub", "msup", "msubsup", "munder", "mover", "munderover", "mmultiscripts"}

// struckBase is the struck part that carries a node's scripts, nil when it has none.
func struckBase(node *Node) *Node {
	if !slices.Contains(scripted, node.Name) || isCancelTo(node) {
		return nil
	}
	for children := node.Elements(); len(children) > 0; children = node.Elements() {
		node = children[0]
		switch {
		case node.Name == mathml.StrikeElement:
			return node
		case len(node.Elements()) != 1 || !slices.Contains([]string{"mrow", "mstyle", "mpadded"}, node.Name):
			return nil
		}
	}
	return nil
}

// nameStrikes says what a stroke does: MathCAT reads menclose as "up diagonal, cross out, enclosing x end enclosure".
// The words are "crossed out x" and, where more than one token is struck, "crossed out x plus y, end crossed out";
// the arrow of \cancelto then says "goes to 0".
func nameStrikes(node *Node, names *strikeNames) {
	if base := struckBase(node); base != nil {
		names.bases = append(names.bases, base)
	}
	for _, child := range node.Elements() {
		nameStrikes(child, names)
	}
	if isCancelTo(node) {
		nameCancelTo(node, names)
		return
	}
	if node.Name != mathml.StrikeElement || len(node.Elements()) != 1 {
		return
	}
	names.next++
	name := "speech-s" + strconv.Itoa(names.next)
	intent := "_crossed-out:prefix($" + name + ")"
	if !oneToken(node) || slices.Contains(names.bases, node) {
		intent = "_end-crossed-out:postfix(" + intent + ")"
	}
	node.SetAttribute("intent", intent)
	node.Elements()[0].SetAttribute("arg", name)
}

// nameCancelTo says where the arrow points: the struck part, already named, goes to the target.
func nameCancelTo(node *Node, names *strikeNames) {
	names.arrows++
	part, target := "speech-g"+strconv.Itoa(names.arrows), "speech-t"+strconv.Itoa(names.arrows)
	node.SetAttribute("intent", "_goes-to:infix($"+part+",$"+target+")")
	node.Elements()[0].SetAttribute("arg", part)
	node.Elements()[1].SetAttribute("arg", target)
}

// oneToken is whether a part shows one token without a space: its end is heard.
func oneToken(node *Node) bool {
	shown := 0
	for _, part := range node.Descendants() {
		if len(part.Elements()) == 0 {
			shown += len(strings.Fields(strings.Map(plainLetter, tokenText(part))))
		}
	}
	return shown == 1
}

// strikeEnd says where a struck part ends.
const strikeEnd = ", end crossed out"

// cancelTo reads the struck part and where its arrow points.
func (s *speaker) cancelTo(node *Node) speech {
	part, target := s.speak(node.Elements()[0]), joinedSpeech([]speech{s.speak(node.Elements()[1])})
	if part.text == "" || target.text == "" {
		s.fail()
		return speech{}
	}
	return speech{part.text + " goes to " + target.text, 2}
}

// strike reads a struck part.
func (s *speaker) strike(node *Node) speech {
	part := joinedSpeech([]speech{s.speak(node.Elements()[0])})
	switch {
	case part.text == "":
		s.fail()
		return speech{}
	case oneToken(node):
		return speech{"crossed out " + part.text, 1}
	}
	return speech{"crossed out " + part.text + strikeEnd, 2}
}
