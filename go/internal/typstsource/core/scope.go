package core

import "strings"

// RuleScope is the rule-scoping service (decision 204): Typst scopes #set and #let rules to the content block that
// holds them, so a rule written inside a block moves before the top-level block that contains it (hoisted). It also
// tracks, in a book, the latest of each document-wide rule, which every chapter file repeats.
type RuleScope struct {
	depth    int               // content blocks open around what is being written
	hoisted  []string          // rules moved out of the open blocks, written before the top-level block
	switched bool              // an equation numbering was switched inside a block since the last hoist
	active   map[string]string // a book's latest rule by kind, nil outside a book
}

// ScopeReader is the read-only view of RuleScope: whether no block is open, whether equation
// numbering switched inside an open block, and a book's latest active rule by kind.
type ScopeReader interface {
	TopLevel() bool
	Switched() bool
	ActiveRule(kind string) string
}

// ScopeNester is the nesting-only view of RuleScope: it pushes and pops block depth around a
// render callback without exposing rule hoisting, numbering switches, book lifecycle, or reset.
type ScopeNester interface {
	Nested(render func() string) string
	NestedList(render func() []string) []string
}

var (
	_ ScopeReader = (*RuleScope)(nil)
	_ ScopeNester = (*RuleScope)(nil)
)

// Nested renders inside a content block.
func (s *RuleScope) Nested(render func() string) string {
	s.depth++
	defer func() { s.depth-- }()
	return render()
}

// NestedList renders a list of parts inside a content block.
func (s *RuleScope) NestedList(render func() []string) []string {
	s.depth++
	defer func() { s.depth-- }()
	return render()
}

// TopLevel reports whether no content block is open.
func (s *RuleScope) TopLevel() bool { return s.depth == 0 }

// Scoped is a #set or #let line where it is written: at the top level the line itself, inside a block "" (the line
// is hoisted). A book records it as the latest rule of its kind.
func (s *RuleScope) Scoped(line string) string {
	s.track(line)
	if s.depth == 0 {
		return line
	}
	s.hoisted = append(s.hoisted, line)
	return ""
}

// Hoist is the rules hoisted so far, one per line, when no block is open: they are then written, and the switch
// is forgotten. Inside a block, or with nothing hoisted, it is "", false.
func (s *RuleScope) Hoist() (string, bool) {
	if s.depth != 0 || len(s.hoisted) == 0 {
		return "", false
	}
	lines := strings.Join(s.hoisted, "\n")
	s.hoisted = nil
	s.switched = false
	return lines, true
}

// SwitchInside records an equation numbering switched inside an open block (none at the top level).
func (s *RuleScope) SwitchInside() {
	if s.depth > 0 {
		s.switched = true
	}
}

// Switched reports whether an equation numbering was switched inside a block since the last hoist.
func (s *RuleScope) Switched() bool { return s.switched }

// Reset starts a pass: no block open, nothing hoisted, no switch.
func (s *RuleScope) Reset() {
	s.depth = 0
	s.switched = false
	s.hoisted = nil
}

// BeginBook starts tracking a book's document-wide rules; EndBook stops.
func (s *RuleScope) BeginBook() { s.active = map[string]string{} }

// EndBook stops tracking a book's rules.
func (s *RuleScope) EndBook() { s.active = nil }

// ActiveRule is the book's latest rule of the kind ("heading", "equation", "figure:image", "figure:table").
func (s *RuleScope) ActiveRule(kind string) string { return s.active[kind] }

func (s *RuleScope) track(line string) {
	if s.active == nil {
		return
	}
	switch {
	case strings.HasPrefix(line, "#set heading("):
		s.active["heading"] = line
	case strings.HasPrefix(line, "#set math.equation("):
		s.active["equation"] = line
	case strings.HasPrefix(line, "#show figure.where(kind: image):"):
		s.active["figure:image"] = line
	case strings.HasPrefix(line, "#show figure.where(kind: table):"):
		s.active["figure:table"] = line
	}
}
