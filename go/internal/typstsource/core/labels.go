package core

import (
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
	"strings"
)

// Labels is the labels service (decision 204, Fable milestone review): each LaTeX label's Typst name and the nodes it
// targets, the numbers the writer gives labels, the labels a construct claimed for itself, and where each label was
// placed in this pass and the last one (references read the last pass's placements, so the second of the writer's
// two passes writes every reference against a complete set).
//
// The maps stay nil until the writer starts them (Reset when it indexes the document, BeginRender when it renders,
// ResetClaims for each pass): a write before then fails as a write into a nil map always has.
type Labels struct {
	names     map[string]string   // label name -> its Typst label
	byTarget  map[string][]string // node id -> the labels naming it, in label-name order
	numbers   map[string]string   // label name -> the number the writer printed for it
	merged    map[string]bool     // citation keys whose anchor merged into another entry's
	placed    map[string]string   // label name -> its placement (anchor or element) in this pass
	before    map[string]string   // the same for the last pass
	claimed   map[string]bool     // labels a construct placed itself
	equations map[string]bool     // labels an equation element carries (MarkEquation; never reset)
}

// LabelReader is the read-only view of Labels: names, targets, numbers, claims, and placements.
// Leaf renderers and reference helpers depend on it when they only inspect label state.
type LabelReader interface {
	Lookup(name string) (string, bool)
	Typst(name string) string
	Count() int
	Of(target string) []string
	Placed(name string) (string, bool)
	Before(name string) string
	Numbering() bool
	Number(name string) (string, bool)
	Merged(key string) bool
	Claimed(name string) bool
	Own(nodeID string) string
	Equation(name string) bool
}

// AnchorPlacer is the anchor-only view of Labels: it emits #metadata(none) anchors for unplaced
// labels and records them as placed anchors, without exposing index, claim, number, or reset mutators.
type AnchorPlacer interface {
	Anchors(nodeID string) string
	AnchorsOf(names []string, skip string) string
}

var (
	_ LabelReader  = (*Labels)(nil)
	_ AnchorPlacer = (*Labels)(nil)
)

// LabelState seeds a Labels (tests, and a writer built from parts): every map as given, nil left nil.
type LabelState struct {
	Names, Numbers, Placed, Before map[string]string
	ByTarget                       map[string][]string
	Merged, Claimed                map[string]bool
}

// NewLabels is a Labels holding the state given.
func NewLabels(state LabelState) *Labels {
	return &Labels{names: state.Names, byTarget: state.ByTarget, numbers: state.Numbers, merged: state.Merged,
		placed: state.Placed, before: state.Before, claimed: state.Claimed}
}

// Reset starts the label index again: no names, no targets.
func (l *Labels) Reset() {
	l.names = map[string]string{}
	l.byTarget = map[string][]string{}
}

// Define gives the label its Typst name.
func (l *Labels) Define(name, typst string) { l.names[name] = typst }

// CitationLabel is the name of a bibliography entry's label among the paper's own, which may be called "cite:" and the key as well.
func CitationLabel(key string) string { return "\x00cite:" + key }

// Target records that the label names the node.
func (l *Labels) Target(target, name string) { l.byTarget[target] = append(l.byTarget[target], name) }

// Lookup is the label's Typst name and whether it has one.
func (l *Labels) Lookup(name string) (string, bool) {
	typst, ok := l.names[name]
	return typst, ok
}

// Typst is the label's Typst name, "" for a label without one.
func (l *Labels) Typst(name string) string { return l.names[name] }

// Count is the number of labels with a Typst name.
func (l *Labels) Count() int { return len(l.names) }

// Of is the labels naming the node, in label-name order.
func (l *Labels) Of(target string) []string { return l.byTarget[target] }

// MoveTargets hands the labels naming one node to another, after its own (a note merged into the node before it).
func (l *Labels) MoveTargets(from, to string) {
	l.byTarget[to] = append(l.byTarget[to], l.byTarget[from]...)
	delete(l.byTarget, from)
}

// BeginRender starts a rendering: no numbers, no merged citations, nothing placed.
func (l *Labels) BeginRender() {
	l.numbers = map[string]string{}
	l.merged = map[string]bool{}
	l.placed = map[string]string{}
}

// BeginPass starts a pass: this pass's placements become the last pass's, and nothing is placed yet.
func (l *Labels) BeginPass() {
	l.before = l.placed
	l.placed = map[string]string{}
}

// Place records where the label stands in this pass.
func (l *Labels) Place(name, placement string) { l.placed[name] = placement }

// Placed is the label's placement in this pass and whether it has one.
func (l *Labels) Placed(name string) (string, bool) {
	placement, ok := l.placed[name]
	return placement, ok
}

// Before is the label's placement in the last pass, "" for none.
func (l *Labels) Before(name string) string { return l.before[name] }

// Placements is every placement of this pass, by label name. The map is the service's own: read it, never write it.
func (l *Labels) Placements() map[string]string { return l.placed }

// Numbering reports whether the writer is giving labels numbers (it renders: BeginRender ran).
func (l *Labels) Numbering() bool { return l.numbers != nil }

// SetNumber records the number the writer printed for the label.
func (l *Labels) SetNumber(name, number string) { l.numbers[name] = number }

// Number is the number the writer printed for the label and whether it printed one.
func (l *Labels) Number(name string) (string, bool) {
	number, ok := l.numbers[name]
	return number, ok
}

// Merge records that the citation's anchor merged into another entry's.
func (l *Labels) Merge(key string) { l.merged[key] = true }

// Merged reports whether the citation's anchor merged into another entry's.
func (l *Labels) Merged(key string) bool { return l.merged[key] }

// ResetClaims forgets every claimed label (a pass starts).
func (l *Labels) ResetClaims() { l.claimed = map[string]bool{} }

// Claim records that a construct placed the label itself.
func (l *Labels) Claim(name string) { l.claimed[name] = true }

// Claimed reports whether a construct placed the label itself.
func (l *Labels) Claimed(name string) bool { return l.claimed[name] }

// Own is the node's first label no other element claimed, "" for none.
func (l *Labels) Own(nodeID string) string {
	for _, name := range l.Of(nodeID) {
		if !l.Claimed(name) {
			return name
		}
	}
	return ""
}

// LabelSuffix is a label on an element: @label can refer to it when it is numbered, #link otherwise. A label LaTeX
// numbered otherwise than this element prints is no reference to it: a link target only, so references keep the
// number LaTeX printed. "" for no label or one already placed.
func (c *Ctx) LabelSuffix(name string, numbered bool, printed *string) string {
	if name == "" {
		return ""
	}
	if _, ok := c.Labels.Placed(name); ok {
		return ""
	}
	if printed != nil && text.ComparableNumber(c.LabelNumber(name)) != text.ComparableNumber(*printed) {
		numbered = false
	}
	c.Labels.Place(name, markup.Anchor)
	if numbered {
		c.Labels.Place(name, markup.Element)
	}
	return " <" + c.Labels.Typst(name) + ">"
}

// MarkEquation records that the label names an equation element (a numbered display carries it).
func (l *Labels) MarkEquation(name string) {
	if l.equations == nil {
		l.equations = map[string]bool{}
	}
	l.equations[name] = true
}

// Equation reports whether the label names an equation element.
func (l *Labels) Equation(name string) bool { return l.equations[name] }

// Anchors is the node's labels not placed yet, as link targets (#metadata) where they are written.
func (l *Labels) Anchors(nodeID string) string { return l.AnchorsOf(l.Of(nodeID), "") }

// AnchorsOf is the names not placed yet, other than skip (the element's own label, placed after its body), as link
// targets: the second label of a heading or display, a label on a theorem's head paragraph. Their references print
// LaTeX's number through a link.
func (l *Labels) AnchorsOf(names []string, skip string) string {
	parts := []string{}
	for _, name := range names {
		if l.Claimed(name) || name == skip {
			continue
		}
		if _, ok := l.Placed(name); ok {
			continue
		}
		l.Place(name, markup.Anchor)
		parts = append(parts, "#metadata(none) <"+l.Typst(name)+">")
	}
	return strings.Join(parts, " ")
}
