package macroreport

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// site is a place where the source asks about a switch, \ifdraft A\else B\fi or \@ifundefined{draft}{A}{B}, with its two branches.
type site struct {
	file     string
	test     string // as the report words it
	name     string // the name asked about, without \if for a \newif
	newif    bool
	from, to int
	branches [2]siteBranch
	unusable bool // its branches cannot be cut out
	taken    int  // the branch every run took; -1 when none ran, -2 when both did
}

type siteBranch struct {
	from, to int  // the text between the commands
	skips    bool // TeX skips spaces where it starts
	missing  bool // there is no \else
	lead     [2]int
}

// openSite begins a place that asks with \if...; c stands behind the test.
func (s *scanner) openSite(c *cursor, t tok, name string, newif bool) int {
	at := c.at - 1
	start := min(at, len(c.tokens)-1)
	for start >= 0 && c.tokens[start].from != t.from {
		start--
	}
	if name == "" || t.to == 0 || at < 0 || at >= len(c.tokens) || start < 0 {
		return -1
	}
	last := c.tokens[at]
	s.sites = append(s.sites, site{file: s.file, test: compact(raw(c.tokens[start : at+1])), name: name, newif: newif, from: t.from, taken: -1,
		branches: [2]siteBranch{{from: last.to, skips: last.skips()}, {}}, unusable: waiting(c.tokens[:start])})
	return len(s.sites) - 1
}

// newest are the last three tokens TeX had before a place, the last one first: without the spaces it skips.
func newest(before []tok) [3]tok {
	var last [3]tok
	found := 0
	for i := len(before) - 1; i >= 0 && found < len(last); i-- {
		if before[i].kind == space && i > 0 && before[i-1].skips() {
			continue
		}
		last[found] = before[i]
		found++
	}
	return last
}

// waiting reports that the tokens before a test act on it: \expandafter, \expandafter\x, \unless.
func waiting(before []tok) bool {
	last := newest(before)
	return last[0].cmd("expandafter") || last[0].cmd("unless") || last[1].cmd("expandafter")
}

func compact(test string) string { return strings.Join(strings.Fields(test), " ") }

// closeBranch ends a branch at the \else or \fi just read.
func (s *scanner) closeBranch(index int, c *cursor, t tok) {
	if index < 0 {
		return
	}
	at := &s.sites[index]
	if at.file != s.file || t.to == 0 { // it ends in another file
		at.unusable = true
		return
	}
	number := 0
	if at.branches[1].from > 0 {
		number = 1
	}
	branch := &at.branches[number]
	branch.to = t.from
	// \ifx A\expandafter\b\else: the \expandafter ends the conditional early, and goes with it.
	switch last := newest(c.tokens[:c.at-1]); {
	case last[1].cmd("expandafter") && last[0].kind == shut: // \def\x{\expandafter}\fi: it does nothing here
	case last[0].cmd("expandafter") || last[1].cmd("expandafter") && last[2].cmd("expandafter"):
		at.unusable = true
		return
	case last[1].cmd("expandafter"):
		branch.lead = [2]int{last[1].from, last[1].to}
	}
	switch {
	case t.text == "else" && number == 0:
		at.branches[1] = siteBranch{from: t.to, skips: true}
	case t.text == "fi":
		if number == 0 {
			at.branches[1] = siteBranch{from: t.from, to: t.from, missing: true}
		}
		at.to = t.to
	default:
		at.unusable = true
	}
}

// argumentSite is a test whose branches are the last two arguments of a command; groups are the places of its arguments' braces.
func (s *scanner) argumentSite(t tok, command, name string, groups [][2]tok) {
	if t.to == 0 || len(groups) != 3 || strings.ContainsAny(name, "\\# ") || name == "" {
		return
	}
	next := site{file: s.file, test: `\` + command + "{" + name + "}", name: strings.TrimPrefix(name, `\`), from: t.from, to: groups[2][1].to, taken: -1}
	for i := range next.branches {
		next.branches[i] = siteBranch{from: groups[i+1][0].to, to: groups[i+1][1].from}
	}
	s.sites = append(s.sites, next)
}

// Versions are the switches of a paper: what it takes to write the one version that is built.
type Versions struct {
	a     *analysis
	sites []site
}

// FindSwitches reads the places where the paper's own text asks about a switch that its preamble sets once.
func FindSwitches(project Project, truth Truth) *Versions {
	s := scanProject(&project, truth)
	a := judged(s, truth)
	ours := func(at site) bool { return s.files[at.file] != nil && !s.files[at.file].fixed() }
	v := &Versions{a: a, sites: slices.DeleteFunc(s.sites, func(at site) bool { return !ours(at) })}
	for i := range v.sites {
		at := &v.sites[i]
		if at.to == 0 || !v.setOnce(*at) {
			at.unusable = true
		}
	}
	return v
}

// engineNames tell the programs that build a paper apart; the copy must still build with the others.
var engineNames = regexp.MustCompile(`(?i)^(if)?((pdf|lua|xe|hv|hb|e|p|up|tu|v|aleph)*(la)?tex(version|revision)?|pdf|pdf(output|mapfile|outline|strcmp)|directlua|XeTeX.*|.*engine.*)$|^HCode$`)

var testedNames = regexp.MustCompile(`[\p{L}@]+`)

// byEngine reports a name whose definition or value differs between the programs: itself the name of one, set or defined where such a
// name decides, or by a macro of which that is true.
func (v *Versions) byEngine(name string, seen map[string]bool) bool {
	s := v.a.s
	if seen[name] {
		return false
	}
	seen[name] = true
	if !s.switches["if"+name] && engineNames.MatchString(name) {
		return true
	}
	decides := func(conditions []Condition, owner int) bool {
		return owner >= 0 && v.byEngine(s.defs[owner].Name, seen) || slices.ContainsFunc(conditions, func(c Condition) bool {
			return c.name != "" && v.byEngine(c.name, seen) || c.name == "" && slices.ContainsFunc(testedNames.FindAllString(c.Test, -1), engineNames.MatchString)
		})
	}
	for _, d := range s.defs {
		if (d.Name == name || d.Name == "if"+name) && decides(d.Conditions, d.owner) {
			return true
		}
	}
	for _, use := range s.uses { // \drafttrue, and the calls of a macro that sets something
		if (use.Name == name || use.Name == name+"true" || use.Name == name+"false") && !use.Token && decides(use.under, use.In) {
			return true
		}
	}
	return false
}

// setOnce reports a name that only the preamble defines or sets, outside of macros that run in the text.
func (v *Versions) setOnce(at site) bool {
	if v.byEngine(at.name, map[string]bool{}) {
		return false
	}
	if at.newif {
		if !v.a.s.switches["if"+at.name] {
			return false
		}
		for _, use := range v.a.s.uses {
			if (use.Name == at.name+"true" || use.Name == at.name+"false") && !v.early(use.In, use.Text, 0) {
				return false
			}
		}
		return v.definedEarly("if" + at.name)
	}
	// A name that the paper does not define and LaTeX knows is a question about the class or a package.
	_, own := v.a.s.latest[at.name]
	return v.definedEarly(at.name) && (own || !v.a.truth.known[at.name])
}

func (v *Versions) definedEarly(name string) bool {
	for _, d := range v.a.s.defs {
		if d.Name == name && !v.early(d.owner, d.InText, 0) {
			return false
		}
	}
	return true
}

// early reports code that runs in the preamble only: written there, or in a macro that is called only there.
func (v *Versions) early(owner int, inText bool, depth int) bool {
	if owner < 0 {
		return !inText
	}
	if depth > 4 {
		return false
	}
	for _, use := range v.a.s.uses {
		if use.Name == v.a.s.defs[owner].Name && (use.Token || !v.early(use.In, use.Text, depth+1)) {
			return false
		}
	}
	return true
}

// Ask is the paper with a note to the log in every branch of every switch; nil when it has none. The notes are expanded away, so that
// they stand wherever a conditional does.
func (v *Versions) Ask() map[string]string {
	notes := map[string][]sourceNote{}
	for i, at := range v.sites {
		if at.unusable {
			continue
		}
		for number, branch := range at.branches {
			text := fmt.Sprintf(`\directlua{texio.write_nl([[term and log]],[[rlx.branch %d %d.]])}`, i, number)
			if branch.skips {
				text += `\empty`
			}
			if branch.missing {
				text = `\else` + text
			}
			notes[at.file] = append(notes[at.file], sourceNote{branch.from, text})
		}
	}
	if len(notes) == 0 {
		return nil
	}
	return v.a.s.withNotes(notes)
}

var branchNote = regexp.MustCompile(`rlx\.branch (\d+) ([01])\.`)

// Answer reads the notes of that build.
func (v *Versions) Answer(log string) {
	for _, found := range branchNote.FindAllStringSubmatch(log, -1) {
		index, err := strconv.Atoi(found[1])
		if err != nil || index >= len(v.sites) {
			continue
		}
		if at, number := &v.sites[index], int(found[2][0]-'0'); at.taken == -1 {
			at.taken = number
		} else if at.taken != number {
			at.taken = -2
		}
	}
	v.follow()
}

// follow gives a place that never ran the answer of the others that ask the same.
func (v *Versions) follow() {
	answers := map[string]int{}
	for _, at := range v.sites {
		if at.taken == -1 || at.unusable {
			continue
		}
		if before, asked := answers[at.test]; asked && before != at.taken {
			answers[at.test] = -2
			continue
		}
		answers[at.test] = at.taken
	}
	for i := range v.sites {
		at := &v.sites[i]
		if at.taken != -1 {
			continue
		}
		if answer, asked := answers[at.test]; asked {
			at.taken = answer
		} else if value := v.a.truth.Names["if"+at.name].True; at.newif && value != nil {
			at.taken = one(!*value)
		}
	}
}

// Write is the paper with only the branches that were taken, and without the switches nothing asks about any more. The tests in keep stay.
// Replaced are the tests, with their places.
func (v *Versions) Write(keep map[string]string) Rewritten {
	r := &rewriter{s: v.a.s, truth: v.a.truth, bodies: map[string]*Definition{}, remove: map[string]bool{}, sites: map[string]map[int]string{},
		cuts: map[string][][2]int{}, places: map[string]map[string]bool{}, failed: map[string]string{}, keepComments: true}
	tests, kept := map[string]int{}, map[string]string{}
	open := map[string]bool{} // the \newif switches some place still asks about
	for _, at := range v.sites {
		why := keep[at.test]
		switch {
		case why != "":
		case at.unusable:
			why = "it does not only tell versions apart"
		case at.taken == -2:
			why = "both branches are used"
		case at.taken == -1:
			why = "no branch of it is used"
		}
		if why != "" {
			kept[at.test] = cmpOr(kept[at.test], why)
			open[at.name] = true
			continue
		}
		tests[at.test]++
		chosen := at.branches[at.taken]
		if blanks := chosen.from + leading(v.a.s.files[at.file].source[chosen.from:chosen.to]); chosen.skips && blanks < chosen.to {
			chosen.from = blanks
		}
		r.cuts[at.file] = append(r.cuts[at.file], [2]int{at.from, chosen.from}, [2]int{chosen.to, at.to})
		if chosen.lead[1] > 0 {
			r.cuts[at.file] = append(r.cuts[at.file], chosen.lead)
		}
	}
	v.dropSwitches(r, open)
	result := r.run()
	result.Replaced, result.Kept = tests, kept
	return result
}

// leading counts the blanks at the start of a branch that has more on that line.
func leading(text string) int {
	blanks := len(text) - len(strings.TrimLeft(text, " \t"))
	if rest := text[blanks:]; strings.HasPrefix(rest, "\n") || strings.HasPrefix(rest, "%") {
		return 0
	}
	return blanks
}

// dropSwitches cuts \newif\ifdraft, \drafttrue and \draftfalse where no place asks any more.
func (v *Versions) dropSwitches(r *rewriter, open map[string]bool) {
	asked := map[string]int{}
	for _, at := range v.sites {
		if at.newif && !open[at.name] {
			asked[at.name]++
		}
	}
	for name, places := range asked {
		for _, use := range v.switchParts(name, places) {
			r.cuts[use.File] = append(r.cuts[use.File], [2]int{use.from, use.to})
		}
	}
}

// switchParts are the places that make and set a \newif switch; nil unless they can all go, with the places that ask.
func (v *Versions) switchParts(name string, places int) []Use {
	s := v.a.s
	if v.named("if"+name, name+"true", name+"false") {
		return nil
	}
	var parts []Use
	for _, use := range s.uses {
		switch use.Name {
		case "if" + name:
			places--
			if use.Token {
				return nil
			}
		case name + "true", name + "false":
			if use.Token {
				return nil
			}
			parts = append(parts, use)
		}
	}
	for _, d := range s.defs {
		if d.Name == "if"+name {
			if d.form != formSwitch {
				return nil
			}
			parts = append(parts, Use{File: d.File, from: d.from, to: d.to})
		}
	}
	fixed := func(use Use) bool { return use.to <= use.from || s.files[use.File] == nil || s.files[use.File].fixed() }
	if places != 0 || slices.ContainsFunc(parts, fixed) {
		return nil
	}
	return parts
}

// named reports names in a file of the paper that this version does not read.
func (v *Versions) named(names ...string) bool {
	for name, tokens := range v.a.s.unreadFiles() {
		if v.a.s.needed(name) && slices.ContainsFunc(tokens, func(t tok) bool { return t.kind == command && slices.Contains(names, t.text) }) {
			return true
		}
	}
	return false
}
