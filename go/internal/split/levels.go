package split

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// LevelsAttribute marks the first heading of a unit whose headings the split shifted up, with the
// number of levels: the file's first heading is its h1 (a file has no part above its chapter),
// the whole page keeps its own levels. Check shifts them back by exactly that number.
const LevelsAttribute = "data-split-levels"

// NumberAttribute marks a chapter's number heading ("3"), set apart from its title heading
// ("Quadtrees"): the number heading is hidden from assistive technology and the title heading
// carries "3 Quadtrees" as its name, so the chapter is one heading to a reader. Check undoes both.
const NumberAttribute = "data-split-number"

// levelled shifts the unit's headings so that its first heading is h1, and joins a chapter's
// number heading to its title heading for assistive technology. It works on a copy: the original
// elements serve the previews of other files. A main without a heading is returned as it is.
// printed are the numbers the collector saw the headings print, by id (numberAndTitle).
func levelled(main *pagetree.Node, printed map[string]string) *pagetree.Node {
	if _, found := firstHeading(main); found == nil {
		return main
	}
	copied := pagetree.Clone(main)
	parent, first := firstHeading(copied)
	shift := int(first.Name[1]-'0') - 1
	if number, title := numberAndTitle(parent, first, printed); title != nil {
		number.SetAttr("aria-hidden", "true")
		number.SetAttr(NumberAttribute, "")
		title.SetAttr("aria-label", joinedName(number, title))
	}
	if shiftLevels(copied, -shift) != nil {
		return main // a run-in title above the first heading's level: the file keeps the page's levels
	}
	first.SetAttr(LevelsAttribute, strconv.Itoa(shift))
	return copied
}

// unlevelled is the file's main as the page has it: the inverse of levelled, which fails when the
// file's headings are not an exact shift (its first heading is not h1, a level leaves 1 to 6, or a
// title's name is not its number and text).
func unlevelled(main *pagetree.Node) error {
	_, first := firstHeading(main)
	if first == nil {
		return nil
	}
	value, shifted := first.Attr(LevelsAttribute)
	if !shifted {
		return nil
	}
	shift, err := strconv.Atoi(value)
	if err != nil || shift < 0 {
		return fmt.Errorf("the heading shift %q is not a number of levels", value)
	}
	first.Attrs = withoutAttr(first.Attrs, LevelsAttribute)
	if first.Name != "h1" {
		return fmt.Errorf("the first heading of the file is %s, not h1", first.Name)
	}
	if err := restoreNumbers(main); err != nil {
		return err
	}
	return renameChecked(main, shift)
}

// restoreNumbers undoes the join of every number heading and its title heading.
func restoreNumbers(main *pagetree.Node) error {
	var failure error
	main.Walk(func(parent *pagetree.Node) {
		for index, child := range parent.Children {
			if _, marked := child.Attr(NumberAttribute); !marked || failure != nil {
				continue
			}
			title := nextHeading(parent.Children[index+1:])
			if title == nil || attrOf(child, "aria-hidden") != "true" || !plainNumberLine(child) ||
				attrOf(title, "aria-label") != joinedName(child, title) {
				failure = fmt.Errorf("the number heading #%s has no title heading named after it", attrOf(child, "id"))
				return
			}
			child.Attrs = withoutAttr(withoutAttr(child.Attrs, NumberAttribute), "aria-hidden")
			title.Attrs = withoutAttr(title.Attrs, "aria-label")
		}
	})
	return failure
}

func renameChecked(main *pagetree.Node, shift int) error {
	return shiftLevels(main, shift)
}

// runinLevel is the aria-level of a run-in title (an element with role=heading), and whether n is one.
// A run-in is a heading of the page, so the split moves its level with the h1 to h6 elements.
func runinLevel(n *pagetree.Node) (int, bool) {
	if attrOf(n, "role") != "heading" || isHeading(n) {
		return 0, false
	}
	level, err := strconv.Atoi(attrOf(n, "aria-level"))
	return level, err == nil
}

// shiftLevels moves every h1 to h6 element and every run-in title's aria-level by delta, all or none:
// a level that would leave 1 to 6 is an error and nothing changes, never a clamped level.
func shiftLevels(main *pagetree.Node, delta int) error {
	var failure error
	main.Walk(func(n *pagetree.Node) {
		level, ok := runinLevel(n)
		if isHeading(n) {
			level, ok = int(n.Name[1]-'0'), true
		}
		if ok && (level+delta < 1 || level+delta > 6) && failure == nil {
			failure = fmt.Errorf("the heading %s at level %d shifted by %d leaves levels 1 to 6", n.Name, level, delta)
		}
	})
	if failure != nil {
		return failure
	}
	main.Walk(func(n *pagetree.Node) {
		if isHeading(n) {
			n.Name = "h" + strconv.Itoa(int(n.Name[1]-'0')+delta)
		} else if level, ok := runinLevel(n); ok {
			n.SetAttr("aria-level", strconv.Itoa(level+delta))
		}
	})
	return nil
}

// firstHeading is the first heading in document order below main and the element that holds it.
func firstHeading(main *pagetree.Node) (parent, heading *pagetree.Node) {
	var visit func(n *pagetree.Node) bool
	visit = func(n *pagetree.Node) bool {
		for _, child := range n.Children {
			if isHeading(child) {
				parent, heading = n, child
				return true
			}
			if visit(child) {
				return true
			}
		}
		return false
	}
	visit(main)
	return parent, heading
}

// JoinedTitle returns the IDs of a hidden number and the visible heading that
// speaks it. Script-free readers need the visible destination in the link itself.
func JoinedTitle(main *pagetree.Node) (numberID, titleID string) {
	parent, first := firstHeading(main)
	if first == nil || attrOf(first, "aria-hidden") != "true" {
		return "", ""
	}
	run := leadingHeadings(parent)
	if _, marked := first.Attr(NumberAttribute); !marked || len(run) < 2 || run[0] != first {
		return "", ""
	}
	return attrOf(first, "id"), attrOf(run[1], "id")
}

// numberAndTitle are the heading a section opens with, when it is a chapter's bare number, and the
// heading right after it; the title is nil for any other opening. Where the collector saw the heading
// print its number (printed, the heading-number switch), the opening is the number when it reads as
// that number (paperdoc.ChapterNumber of each), and never for a heading observed unnumbered; elsewhere a single
// word that paperdoc.ChapterNumber reads is the number, the frozen legacy reading.
func numberAndTitle(parent, first *pagetree.Node, printed map[string]string) (number, title *pagetree.Node) {
	run := leadingHeadings(parent)
	if len(run) < 2 || run[0] != first || attrOf(first, "aria-hidden") != "" {
		return nil, nil
	}
	if _, hidden := run[1].Attr("hidden"); hidden || strings.EqualFold(attrOf(run[1], "aria-hidden"), "true") {
		return nil, nil
	}
	words := strings.Fields(first.TextContent())
	if len(words) != 1 || !isNumberLine(words[0], first, printed) || !plainNumberLine(first) || attrOf(run[1], "aria-label") != "" {
		return nil, nil
	}
	return first, run[1]
}

// A number heading can have just one text node but still contain a
// picture or a focusable link. Never hide that content as a bare number.
func plainNumberLine(heading *pagetree.Node) bool {
	plain := true
	heading.Walk(func(node *pagetree.Node) {
		switch node.Name {
		case "a", "img", "svg", "button", "summary", "input", "select", "textarea":
			plain = false
		}
		if _, focus := node.Attr("tabindex"); focus || attrOf(node, "aria-label") != "" {
			plain = false
		}
	})
	return plain
}

// isNumberLine: the heading's one word is its chapter number (numberAndTitle).
func isNumberLine(word string, heading *pagetree.Node, printed map[string]string) bool {
	if number, observed := printed[attrOf(heading, "id")]; observed {
		return number != "" && paperdoc.ChapterNumber(number) == paperdoc.ChapterNumber(word)
	}
	return paperdoc.ChapterNumber(word) != ""
}

// nextHeading is the first heading among nodes, white space and page markers aside.
func nextHeading(nodes []*pagetree.Node) *pagetree.Node {
	for _, n := range nodes {
		switch {
		case n.Name == "" && strings.TrimSpace(n.Text) == "", isPageMarker(n):
		case isHeading(n):
			return n
		default:
			return nil
		}
	}
	return nil
}

// joinedName keeps the printed number and the title's alternatives in one name.
func joinedName(number, title *pagetree.Node) string {
	return strings.Join(strings.Fields(number.TextContent()+" "+title.HeadingText()), " ")
}

func attrOf(n *pagetree.Node, name string) string {
	value, _ := n.Attr(name)
	return value
}

func withoutAttr(attrs []pagetree.Attribute, name string) []pagetree.Attribute {
	kept := make([]pagetree.Attribute, 0, len(attrs))
	for _, a := range attrs {
		if a.Name != name {
			kept = append(kept, a)
		}
	}
	return kept
}
