package macroreport

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Macro is one name the paper's files define, with all that was found about it.
type Macro struct {
	Name string `json:"name"` // without "env:" or "toggle:"
	Kind string `json:"kind"` // command, environment, declaration (a theorem-like environment) or switch
	// The definition shown: the one TeX has at \begin{document} when that is known, else the last.
	Definition
	Definitions []Definition `json:"definitions"`
	TextUses    int          `json:"textUses"`
	MacroUses   int          `json:"macroUses"`
	Grade       string       `json:"grade,omitempty"` // "" for declarations and switches
	Causes      []string     `json:"causes,omitempty"`

	Unused bool `json:"unused,omitempty"` // certainly: nothing is open
	// Unsure: not seen in use, but something open may reach it; Doubt says what.
	Unsure    bool     `json:"notSeen,omitempty"`
	Doubt     string   `json:"doubt,omitempty"`
	TokenUses int      `json:"tokenUses,omitempty"` // places that look at the name itself
	Twice     bool     `json:"definedTwice,omitempty"`
	Hides     bool     `json:"hidesStandard,omitempty"`
	Setting   bool     `json:"setting,omitempty"` // a name LaTeX or a package calls itself to learn a setting
	Switched  bool     `json:"dependsOnSwitch,omitempty"`
	NoEffect  bool     `json:"noEffect,omitempty"` // only \providecommand, of a name that was already defined
	Notes     []string `json:"notes,omitempty"`

	key     string
	settled bool // every use has the last of its definitions
	usual   int  // one more than the number of the definition that LaTeX reported in use, 0 when it was not asked
}

// Switch is a \newif, a toggle, or a name the paper asks "is it defined" about.
type Switch struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`  // newif, toggle or tested
	Value string `json:"value"` // at \begin{document}
}

// Report is everything `relatex macros` knows.
type Report struct {
	Main     string   `json:"main"`
	Macros   []Macro  `json:"macros"`
	Switches []Switch `json:"switches,omitempty"`
	// ByCommand are names a paper file defined while TeX read it with no definition written out for them.
	ByCommand []string `json:"definedByCommands,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

var settingNames = regexp.MustCompile(`^(the.+|.+name|label.+|.+stretch|.+skip|.+sep|.+fraction|.+width|.+height|` +
	`.+indent|.+margin|.+autorefname|qedsymbol|footnote(rule|text|mark)?|familydefault|sfdefault|rmdefault|ttdefault|` +
	`bibfont|baselinestretch|arraystretch|pagemark|.*pagestyle)$`)

var calledByName = regexp.MustCompile(`(^input@path$|^Ginput@path$|autorefname|^theH.+|crefname|^l@.+|^theoremstyle.+|^(ps|fps|ftype|ext|fnum)@.+)$`)

type analysis struct {
	s        *scanner
	truth    Truth
	macros   []*Macro
	byKey    map[string]*Macro
	packages map[string]string // the package file that uses a name the paper defines again, once asked
	versions map[string]bool   // author macros that run or drop their argument by the version
	usesOf   map[string][]int  // name: the places of its uses, once asked
}

func analyze(s *scanner, truth Truth) Report {
	a := judged(s, truth)
	report := Report{Main: s.project.Main, Macros: []Macro{}, Switches: a.switches(), ByCommand: a.byCommand(), Notes: s.notes}
	for _, m := range a.macros {
		if !a.localSetting(m) {
			report.Macros = append(report.Macros, *m)
		}
	}
	slices.SortStableFunc(report.Macros, func(x, y Macro) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Name, y.Name))
	})
	return report
}

// judged is every macro of the paper with what was found about it.
func judged(s *scanner, truth Truth) *analysis {
	a := &analysis{s: s, truth: truth, byKey: map[string]*Macro{}, versions: map[string]bool{}}
	a.collect()
	a.findVersions()
	a.countUses()
	for _, m := range a.macros {
		a.judge(m)
	}
	a.reach()
	return a
}

// localSetting reports a standard command that a macro's body changes for itself: no macro of the author's.
func (a *analysis) localSetting(m *Macro) bool {
	return m.Hides && !slices.ContainsFunc(m.Definitions, func(d Definition) bool { return d.Inside == "" })
}

func (a *analysis) collect() {
	for _, d := range a.s.defs {
		m := a.byKey[d.Name]
		if m == nil {
			m = &Macro{Name: d.Name, Kind: "command", key: d.Name}
			if name, ok := strings.CutPrefix(d.Name, "env:"); ok {
				m.Name, m.Kind = name, "environment"
			}
			if name, ok := strings.CutPrefix(d.Name, "toggle:"); ok {
				m.Name, m.Kind = name, "switch"
			}
			a.byKey[d.Name] = m
			a.macros = append(a.macros, m)
		}
		switch d.form {
		case formSwitch, formToggle:
			m.Kind = "switch"
		case formDeclared:
			m.Kind = "declaration"
		}
		m.Definitions = append(m.Definitions, d)
	}
}

// findVersions marks the macros defined one way in one branch and another way in another.
func (a *analysis) findVersions() {
	for _, m := range a.macros {
		for i, x := range m.Definitions {
			for _, y := range m.Definitions[i+1:] {
				if branches(x, y) && x.Body != y.Body {
					a.versions[`\`+m.Name] = true
				}
			}
		}
	}
}

// branches reports whether two definitions stand in different branches of one conditional.
func branches(x, y Definition) bool {
	for _, p := range x.Conditions {
		for _, q := range y.Conditions {
			if p.id == q.id && p.Branch != q.Branch && (!p.Argument || p.test) {
				return true
			}
		}
	}
	return false
}

// switching reports whether a condition can differ between versions of the paper.
func (a *analysis) switching(c Condition) bool {
	name := strings.TrimPrefix(c.Test, `\`)
	_, tests := commandsWithBranches[name]
	return !c.Argument || tests || a.versions[c.Test]
}

// exclusive reports whether TeX cannot run both definitions in one version.
func (a *analysis) exclusive(x, y Definition) bool {
	if branches(x, y) {
		return true
	}
	for _, p := range x.Conditions {
		for _, q := range y.Conditions {
			if p.Argument && q.Argument && p.Test != q.Test && a.versions[p.Test] && a.versions[q.Test] {
				return true
			}
		}
	}
	return false
}

func (a *analysis) countUses() {
	for _, use := range a.s.uses {
		for _, m := range a.used(use.Name) {
			switch {
			case use.Token:
				m.TokenUses++
			case use.In < 0:
				m.TextUses++
			default:
				m.MacroUses++
			}
		}
	}
}

// used are the macros a use names. \begin{x} runs \x and \endx as well as an environment x, and \x or \endx also name
// an environment that no command hides.
func (a *analysis) used(name string) []*Macro {
	var found []*Macro
	add := func(key string) {
		if m := a.byKey[key]; m != nil {
			found = append(found, m)
		}
	}
	if environment, ok := strings.CutPrefix(name, "env:"); ok {
		add(name)
		add(environment)
		add("end" + environment)
		return found
	}
	add(name)
	if len(found) == 0 {
		add("env:" + name)
	}
	if environment, ok := strings.CutPrefix(name, "end"); ok && len(found) == 0 {
		add("env:" + environment)
	}
	return found
}

func (a *analysis) judge(m *Macro) {
	a.inForce(m)
	a.settle(m)
	a.seenInUse(m)
	m.Definition = m.Definitions[shown(m.Definitions)]
	m.Style = !slices.ContainsFunc(m.Definitions, func(d Definition) bool { return !d.Style })
	if m.Kind == "command" || m.Kind == "environment" {
		a.judgeGrade(m)
	}
	if m.Kind == "switch" {
		return
	}
	m.Setting = settingNames.MatchString(m.Name)
	a.judgeStandard(m)
	a.judgeRepeats(m)
	m.Switched = slices.ContainsFunc(m.Definitions, func(d Definition) bool { return slices.ContainsFunc(d.Conditions, a.switching) })
	a.judgeNotes(m)
}

// shown is the definition the report shows.
func shown(definitions []Definition) int {
	best := len(definitions) - 1
	for i, d := range definitions {
		if d.InForce == "yes" {
			best = i
		}
	}
	return best
}

// judgeStandard says whether the name was the TeX tree's before the paper defined it.
func (a *analysis) judgeStandard(m *Macro) {
	entry, changed := a.truth.Paper[m.Name]
	// A definition that a condition skips changes nothing, so the name TeX has is not one it replaced.
	ran := slices.ContainsFunc(m.Definitions, func(d Definition) bool { return d.InText || d.Inside != "" || len(d.Conditions) == 0 })
	tree := entry.Hides || (!changed && ran && a.truth.known[m.Name])
	own := slices.ContainsFunc(m.Definitions, func(d Definition) bool { return !strings.HasPrefix(d.By, `\providecommand`) })
	m.Hides = tree && own
	m.NoEffect = tree && !own && m.Definitions[len(m.Definitions)-1].InForce != "yes"
	if changed && entry.Replaced != "" && !entry.Hides {
		m.Notes = append(m.Notes, "a file loaded later defines it again: "+entry.Replaced)
	}
}

// judgeRepeats finds a name defined twice in one version; \providecommand followed by \renewcommand is the usual way to
// force a definition and does not count.
func (a *analysis) judgeRepeats(m *Macro) {
	if m.Setting {
		return
	}
	var top []Definition
	for _, d := range m.Definitions {
		if d.Inside == "" {
			top = append(top, d)
		}
	}
	for i, x := range top {
		for _, y := range top[i+1:] {
			// Definitions under two different conditionals are a matter of the switches, listed with them.
			if a.exclusive(x, y) || conditional(x) && conditional(y) && !nested(x, y) {
				continue
			}
			if strings.HasPrefix(x.By, `\providecommand`) && strings.HasPrefix(y.By, `\renewcommand`) {
				m.addNote(`\providecommand then \renewcommand, which forces the second definition`)
				continue
			}
			m.Twice = true
		}
	}
}

// nested reports two definitions of which one stands in every conditional and branch of the other: both run.
func nested(x, y Definition) bool {
	shared := min(len(x.Conditions), len(y.Conditions))
	return slices.EqualFunc(x.Conditions[:shared], y.Conditions[:shared],
		func(p, q Condition) bool { return p.id == q.id && p.Branch == q.Branch })
}

// conditional reports a definition that stands in a TeX conditional.
func conditional(d Definition) bool {
	return slices.ContainsFunc(d.Conditions, func(c Condition) bool { return !c.Argument })
}

func (m *Macro) addNote(note string) {
	if !slices.Contains(m.Notes, note) {
		m.Notes = append(m.Notes, note)
	}
}

// judgeNotes adds what a reader of the report should know about this macro.
func (a *analysis) judgeNotes(m *Macro) {
	if m.Inside != "" {
		m.addNote(`set inside \` + strings.TrimPrefix(m.Inside, "env:"))
	}
	if m.InText && !slices.ContainsFunc(m.Definitions, func(d Definition) bool { return !d.InText }) {
		m.addNote(lateNote)
	}
	if a.missing(m) {
		m.addNote("not defined at \\begin{document}: skipped or removed in this version")
	}
}

// missing reports a name all of whose definitions stand in the preamble and that TeX does not know.
func (a *analysis) missing(m *Macro) bool {
	early := !slices.ContainsFunc(m.Definitions, func(d Definition) bool { return d.InText || d.Inside != "" })
	return early && m.Kind != "declaration" && !a.truth.known[m.Name]
}

// undefinedIn are the commands of the body that nothing defines.
func (a *analysis) undefinedIn(m *Macro) []string {
	var missing []string
	depth := 0
	for _, t := range m.code {
		if t.kind == command && starts(t) && !strings.ContainsAny(t.text, "@:_") && !a.truth.known[t.text] && a.byKey[t.text] == nil {
			missing = append(missing, t.text)
		}
		if t.kind == command && (listed(causeWords[gradeDefines], t.text) || t.text == "def" || t.text == "csname") {
			depth++
		}
	}
	if depth > 0 {
		return nil
	}
	slices.Sort(missing)
	return slices.Compact(missing)
}

// reach marks unused what nothing in the text leads to, through the bodies of the macros that are used.
func (a *analysis) reach() {
	inside := map[int][]string{}
	var queue []string
	for _, use := range a.s.uses {
		if use.In < 0 {
			queue = append(queue, use.Name)
		} else {
			inside[use.In] = append(inside[use.In], use.Name)
		}
	}
	for _, m := range a.macros {
		if a.calledByOthers(m) {
			queue = append(queue, m.key)
		}
	}
	live := a.follow(queue, inside)
	for _, m := range a.macros {
		m.Unused = !live[m] && m.Kind != "switch"
	}
	a.doubtful(live, inside)
	for _, m := range a.macros {
		if !m.Unused {
			continue
		}
		for _, name := range a.undefinedIn(m) {
			m.addNote(`uses \` + name + ", which is not defined at \\begin{document}")
		}
	}
}

// follow is every macro reached from the names, through the bodies of those reached.
func (a *analysis) follow(queue []string, inside map[int][]string) map[*Macro]bool {
	definitionsOf := map[*Macro][]int{}
	for i, d := range a.s.defs {
		definitionsOf[a.byKey[d.Name]] = append(definitionsOf[a.byKey[d.Name]], i)
	}
	live := map[*Macro]bool{}
	queue = slices.Clone(queue)
	for len(queue) > 0 {
		name := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, m := range a.used(name) {
			if live[m] {
				continue
			}
			live[m] = true
			for _, index := range definitionsOf[m] {
				queue = append(queue, inside[index]...)
			}
		}
	}
	return live
}

// calledByOthers reports a name that LaTeX or a package may call without the text writing it.
func (a *analysis) calledByOthers(m *Macro) bool {
	entry := a.truth.Paper[m.Name]
	return m.Hides || entry.Replaced != "" || calledByName.MatchString(m.Name) || m.Setting && m.Kind == "command"
}

func (a *analysis) switches() []Switch {
	var switches []Switch
	for name := range a.s.switches {
		kind, value := "newif", "not known"
		if toggle, ok := strings.CutPrefix(name, "toggle:"); ok {
			kind, name = "toggle", toggle
			// A true toggle is \@firstoftwo, a false one \@secondoftwo: their meanings, not their names.
			if body := meaningBody(a.truth.Names["etb@tgl@"+toggle]); body == "#1" || body == "#2" {
				value = boolWord(body == "#1")
			}
		}
		lookup := name
		if kind == "toggle" {
			lookup = "if" + name // a \newbool is a conditional; a toggle of the same name as a \newif is not
		}
		if meaning, ok := a.truth.Names[lookup]; ok && meaning.True != nil && (kind == "newif" || value == "not known") {
			value = boolWord(*meaning.True)
		}
		switches = append(switches, Switch{Name: name, Kind: kind, Value: value})
	}
	for name := range a.s.tested {
		value := "not defined"
		if a.truth.known[name] {
			value = "defined"
		}
		switches = append(switches, Switch{Name: name, Kind: "tested", Value: value})
	}
	slices.SortFunc(switches, func(x, y Switch) int { return cmp.Or(cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Name, y.Name)) })
	return switches
}

func boolWord(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// byCommand are the names that appeared while a paper file was read and that no definition in the source names.
func (a *analysis) byCommand() []string {
	// Packages define names too when a paper file calls them: only a paper that builds names is asked, about names it uses.
	if !a.s.nonLiteral {
		return nil
	}
	used := map[string]bool{}
	for _, use := range a.s.uses {
		used[use.Name] = true
	}
	derived := map[string]bool{}
	var environments []string
	for key := range a.byKey {
		if name, ok := strings.CutPrefix(key, "env:"); ok {
			derived[name], derived["end"+name], derived["the"+name] = true, true, true
			environments = append(environments, name)
		}
		if name, ok := strings.CutPrefix(key, "if"); ok {
			derived[name+"true"], derived[name+"false"] = true, true
		}
	}
	var names []string
	for name, entry := range a.truth.Paper {
		if !used[name] || entry.Hides || a.byKey[name] != nil || derived[name] || a.byKey["env:"+name] != nil {
			continue
		}
		if !plainName(name) || !strings.Contains(a.truth.Names[name].Cmd, "call") || a.truth.known["c@"+strings.TrimPrefix(name, "the")] {
			continue
		}
		ofEnvironment := slices.ContainsFunc(environments, func(e string) bool { return len(e) > 2 && strings.Contains(name, e) })
		if !ofEnvironment && !strings.HasPrefix(name, "theH") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func plainName(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool { return !isLetter(r) })
}
