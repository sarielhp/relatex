package macroreport

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// doubt is something that stayed open while the source was read: a macro may be used where the reader cannot see.
// "Unused" is said of no macro that a doubt leaves possible.
type doubt struct {
	reason  string
	pattern *regexp.Regexp // the names it may reach; nil for any
	owner   int            // the definition whose body holds it, -1 in the text: it counts when that macro runs
}

// fileDoubt is a file the reader could not name or find. Once the whole document was built, LaTeX's own list of the files it read
// settles it: all of them are read here, and any other the document does not use.
func (s *scanner) fileDoubt(reason string) {
	s.openFile = s.openFile || s.owner >= 0 || len(s.conds) > 0 // what runs in any case, LaTeX has listed
	if !s.project.Complete {
		s.doubt(reason, nil)
	}
}

func (s *scanner) doubt(reason string, pattern *regexp.Regexp) {
	s.doubts = append(s.doubts, doubt{reason: reason, pattern: pattern, owner: s.owner})
}

func (s *scanner) place(line int) string { return fmt.Sprintf("%s:%d", s.file, line) }

// hazard handles the commands that change how the rest of a file reads. It consumes nothing the walk needs.
func (s *scanner) hazard(c *cursor, t tok) bool {
	why := ""
	switch t.text {
	case "catcode":
		ahead := &cursor{tokens: c.tokens, at: c.at}
		why = catcodeDoubt(ahead)
	case "@makeother":
		ahead := &cursor{tokens: c.tokens, at: c.at}
		if target := text(ahead.argument()); target == `\%` || target == `\\` || strings.Contains(target, "#") {
			why = `\@makeother` + target
		}
	case "dospecials", "@sanitize", "scantokens", "DefineShortVerb", "MakeShortVerb", "lstMakeShortInline", "newmintinline",
		"DeclareUrlCommand":
		why = `\` + t.text
	}
	if why != "" {
		s.doubt(why+" changes how the source reads ("+s.place(t.line)+")", nil)
	}
	return false
}

// catcodeDoubt words a \catcode assignment that can hide or make commands: of % or \, to the escape character, or of a
// character computed while TeX runs; "" for any other.
func catcodeDoubt(c *cursor) string {
	c.skipSpaces()
	var character string
	switch first := c.next(); {
	case first.is("`"):
		character = c.next().text
	case first.kind == char && first.text >= "0" && first.text <= "9":
		number := first.text + digits(c)
		character = map[string]string{"37": "%", "92": `\`}[number]
		if character == "" {
			character = "other"
		}
	default:
		return `\catcode of a computed character`
	}
	if character == "%" || character == `\` {
		return `\catcode of ` + character
	}
	c.skipSpaces()
	if c.peek().is("=") {
		c.at++
		c.skipSpaces()
	}
	switch value := digits(c); {
	case value == "0":
		return `\catcode that makes an escape character`
	case value == "" && !c.peek().cmd("active"):
		return `\catcode set to a value the reader cannot tell`
	}
	return ""
}

func digits(c *cursor) string {
	return c.chars(func(text string) bool { return text >= "0" && text <= "9" })
}

// doubtful marks the macros that nothing was seen to use and that an open question may still reach, with the reason.
func (a *analysis) doubtful(live map[*Macro]bool, inside map[int][]string) {
	unsure := map[*Macro]string{}
	a.interfaces(live, unsure, inside)
	for changed := true; changed; {
		changed = false
		for _, open := range a.s.doubts {
			if open.owner >= 0 {
				owner := a.byKey[a.s.defs[open.owner].Name]
				if _, reached := unsure[owner]; !reached && !live[owner] {
					continue
				}
			}
			changed = a.spread(open, live, unsure, inside) || changed
		}
	}
	for _, m := range a.macros {
		if reason, ok := unsure[m]; ok {
			m.Unused, m.Unsure, m.Doubt = false, true, reason
		}
	}
}

// spread marks what one doubt reaches, and what the bodies of those macros use.
func (a *analysis) spread(open doubt, live map[*Macro]bool, unsure map[*Macro]string, inside map[int][]string) bool {
	changed := false
	for _, m := range a.macros {
		if _, marked := unsure[m]; marked || live[m] || open.pattern != nil && !open.pattern.MatchString(m.Name) {
			continue
		}
		a.mark(m, open.reason, live, unsure, inside)
		changed = true
	}
	return changed
}

// mark leaves a macro, and what its definitions use, uncertain.
func (a *analysis) mark(m *Macro, reason string, live map[*Macro]bool, unsure map[*Macro]string, inside map[int][]string) {
	unsure[m] = reason
	for used := range a.follow(a.bodyUses(m, inside), inside) {
		if _, marked := unsure[used]; !marked && !live[used] {
			unsure[used] = "used by " + m.display() + ", of which: " + reason
		}
	}
}

// interfaces leaves the macros of style and class files uncertain: LaTeX and packages call into them, by names they
// build, and are not read.
func (a *analysis) interfaces(live map[*Macro]bool, unsure map[*Macro]string, inside map[int][]string) {
	for _, m := range a.macros {
		if _, marked := unsure[m]; !marked && !live[m] && m.Style && m.Kind != "switch" {
			a.mark(m, "a style or class file defines it: LaTeX or a package may call it", live, unsure, inside)
		}
	}
}

// bodyUses are the names the definitions of a macro use.
func (a *analysis) bodyUses(m *Macro, inside map[int][]string) []string {
	var names []string
	for i, d := range a.s.defs {
		if d.Name == m.key {
			names = append(names, inside[i]...)
		}
	}
	return slices.Clip(names)
}
