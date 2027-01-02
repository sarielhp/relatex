package macroreport

import (
	"slices"
	"strconv"
	"strings"
)

// verdict is what TeX's meaning says of one definition.
type verdict uint8

const (
	cannotTell verdict = iota // its body is expanded, built or not recorded
	disagrees
	agrees
)

// inForce marks the definitions of the preamble that TeX's meaning at \begin{document} agrees with, when more than one
// is written or it stands under a condition. "yes" only for the single one that fits; where two fit, or another may,
// neither is marked.
func (a *analysis) inForce(m *Macro) {
	if len(m.Definitions) < 2 && len(m.Definitions[0].Conditions) == 0 || m.Kind == "switch" || m.Kind == "declaration" {
		return
	}
	verdicts := make([]verdict, len(m.Definitions))
	fits, open := 0, 0
	for i, d := range m.Definitions {
		if d.InText || d.Inside != "" {
			continue
		}
		verdicts[i] = a.compare(m.Name, d)
		fits += one(verdicts[i] == agrees)
		open += one(verdicts[i] == cannotTell)
	}
	if fits == 0 {
		return
	}
	for i := range m.Definitions {
		switch {
		case verdicts[i] == disagrees:
			m.Definitions[i].InForce = "no"
		case verdicts[i] == agrees && fits == 1 && open == 0:
			m.Definitions[i].InForce = "yes"
		}
	}
}

// settle marks the last of several definitions that the preamble makes one after the other, when everything that uses the name comes
// after it and TeX's meaning is that one: then no use has the meaning of an earlier one.
func (a *analysis) settle(m *Macro) {
	if len(m.Definitions) < 2 || m.Kind != "command" {
		return
	}
	last := 0
	for i, d := range m.Definitions {
		if d.InText || d.Inside != "" || len(d.Conditions) > 0 || d.inGroup || d.Style {
			return
		}
		if !strings.HasPrefix(d.By, `\providecommand`) {
			last = i
		}
	}
	if a.compare(m.Name, m.Definitions[last]) != agrees || !a.usedAfter(m.key, m.Definitions[last].uses) {
		return
	}
	for i := range m.Definitions {
		m.Definitions[i].InForce = "no"
	}
	m.Definitions[last].InForce = "yes"
	m.settled = true
}

// usedAfter reports that a macro runs only after the first uses were read, through other macros too.
func (a *analysis) usedAfter(name string, first int) bool {
	if a.usesOf == nil {
		a.usesOf = map[string][]int{}
		for i, use := range a.s.uses {
			for _, m := range a.used(use.Name) {
				a.usesOf[m.key] = append(a.usesOf[m.key], i)
			}
		}
	}
	seen := map[string]bool{name: true}
	for queue := []string{name}; len(queue) > 0; queue = queue[1:] {
		for _, i := range a.usesOf[queue[0]] {
			use := a.s.uses[i]
			if use.Token || i < first && (use.In < 0 || expands(a.s.defs[use.In])) {
				return false
			}
			if use.In < 0 {
				continue
			}
			if by := a.s.defs[use.In].Name; !seen[by] {
				seen[by] = true
				queue = append(queue, by)
			}
		}
	}
	return true
}

// compare holds one definition against TeX's meaning of the name: parameters and replacement text, every space, and
// both parts of an environment.
func (a *analysis) compare(name string, d Definition) verdict {
	switch d.form {
	case formDef, formNameDef:
		if expands(d) {
			return cannotTell
		}
		return a.holds(name, d.Signature, d.Body)
	case formLaTeX:
		return a.latex(name, d, d.Body)
	case formLet:
		return a.copyOf(name, d)
	case formOperator:
		return a.contains(name, normal(raw(d.code)))
	case formDocument:
		return a.code(name, d.Body)
	case formEnvironment:
		begin, end, _ := strings.Cut(d.Body, "…")
		return min(a.latex(name, d, begin), a.holds("end"+name, "", end))
	}
	return cannotTell
}

// expands reports a definition whose body TeX expands where it is made.
func expands(d Definition) bool {
	return slices.Contains([]string{`\edef`, `\xdef`, `\csedef`, `\csxdef`}, d.By)
}

// latex compares a \newcommand form: with an optional argument the body is kept under \NAME and the default in NAME.
func (a *analysis) latex(name string, d Definition, body string) verdict {
	var written strings.Builder
	first := 1
	if d.Optional {
		written.WriteString("[#1]")
		first = 2
	}
	for i := first; i < first+d.Args; i++ {
		written.WriteString("#" + strconv.Itoa(i))
	}
	parameters := written.String()
	for _, kept := range []string{`\` + name, name + " ", `\` + name + " ", name} {
		if d.Optional && kept == name {
			continue
		}
		if a.holds(kept, parameters, body) == agrees {
			if d.Optional && !a.defaultIs(name, d.Default) {
				return disagrees
			}
			return agrees
		}
	}
	if _, known := a.truth.Names[name]; !known {
		return cannotTell
	}
	return disagrees
}

func (a *analysis) defaultIs(name, value string) bool {
	for _, kept := range []string{name, name + " "} {
		if strings.HasSuffix(normal(meaningBody(a.truth.Names[kept])), normal("{"+value+"}")) {
			return true
		}
	}
	return false
}

// holds compares the meaning kept under one name.
func (a *analysis) holds(kept, parameters, body string) verdict {
	meaning, known := a.truth.Names[kept]
	if !known {
		return cannotTell
	}
	if strings.Count(meaning.Meaning, "->") > 1 {
		return cannotTell // where the parameter text ends cannot be told from the meaning
	}
	before, after, macro := strings.Cut(meaning.Meaning, "->")
	if macro && normal(before) == normal(parameters) && normal(after) == normal(body) {
		return agrees
	}
	return disagrees
}

// copyOf compares a \let alias with the meaning its target has now.
func (a *analysis) copyOf(name string, d Definition) verdict {
	copied, known := a.truth.Names[name]
	if !known || len(d.code) == 0 || d.code[0].kind != command {
		return cannotTell
	}
	target, ok := a.truth.Names[d.code[0].text]
	if ok && target.Cmd == copied.Cmd && target.Meaning == copied.Meaning {
		return agrees
	}
	return cannotTell // the target may have changed since the copy
}

func (a *analysis) contains(name, body string) verdict {
	for _, kept := range []string{name, `\` + name, name + " ", `\` + name + " "} {
		if meaning, ok := a.truth.Names[kept]; ok && body != "" && strings.Contains(normal(meaningBody(meaning)), body) {
			return agrees
		}
	}
	return cannotTell
}

// code compares an xparse command's code; two with the same code and other specifications both fit.
func (a *analysis) code(name, body string) verdict {
	meaning, known := a.truth.Names[name+" code"]
	if !known {
		return cannotTell
	}
	if normal(meaningBody(meaning)) == normal(body) {
		return agrees
	}
	return disagrees
}

// meaningBody is the replacement text of a macro's meaning, or what a \let alias stands for.
func meaningBody(m Meaning) string {
	if _, body, ok := strings.Cut(m.Meaning, "->"); ok {
		return body
	}
	return m.Meaning
}

// normal is a text as TeX's tokens: one form for the spaces TeX drops behind a command's name, which a meaning prints
// and a source may leave out. Every other space stays.
func normal(source string) string {
	var out strings.Builder
	swallow := false
	for _, t := range lex(source, true, nil) {
		switch {
		case t.kind == space && swallow:
			continue
		case t.kind == space:
			out.WriteString(" ")
			swallow = true
		case t.kind == command:
			out.WriteString("\\" + t.text + "\x00")
			swallow = t.text == " " || starts(t)
		default:
			for _, r := range t.text { // an address is one token in a source and its characters in a meaning
				out.WriteString(string(r) + "\x00")
			}
			swallow = false
		}
	}
	return out.String()
}

// DefinitionsDiffer is why a macro stays when nothing says which of its definitions holds.
const DefinitionsDiffer = "several definitions that differ, and which one a use gets is not certain"

// judgeGrade grades the definition shown, and says "unknown" where replacing a use by its body could change what is
// printed.
func (a *analysis) judgeGrade(m *Macro) {
	m.Grade, m.Causes = grade(m.Definition, a.s.conditionals)
	why := ""
	switch {
	case m.TokenUses > 0:
		why = `the name itself is looked at (\ifx, \let, \string)`
	case !slices.ContainsFunc(m.Definitions, func(d Definition) bool { return d.Inside == "" }):
		why = "set while another macro runs"
	case !m.settled && m.usual == 0 && a.differ(m.Definitions):
		why = DefinitionsDiffer
	case m.form == formLet && !a.sameAsTarget(m):
		why = "a copy of a meaning that may have changed since"
	case expands(m.Definition) && !unexpandable(m.code) && a.holds(m.Name, m.Signature, m.Body) != agrees:
		why = "expanded where it is defined"
	}
	if why != "" {
		m.Grade = Grades[gradeUnknown]
		m.Causes = append(m.Causes, why)
	}
}

// differ reports two definitions that may each have run and that are not the same. A use made while only the earlier
// one held has its meaning, whatever is in force later. Only a branch TeX did not take beside the one in force is out.
func (a *analysis) differ(definitions []Definition) bool {
	inForce := definitions[shown(definitions)]
	var first *Definition
	for i := range definitions {
		d := &definitions[i]
		if d.InForce == "no" && (inForce.InForce == "yes" && a.exclusive(*d, inForce) || strings.HasPrefix(d.By, `\providecommand`)) {
			continue
		}
		if first == nil {
			first = d
			continue
		}
		if d.Body != first.Body || d.Args != first.Args || d.Signature != first.Signature || d.Default != first.Default ||
			d.Optional != first.Optional {
			return true
		}
	}
	return false
}

func unexpandable(code []tok) bool {
	return !slices.ContainsFunc(code, func(t tok) bool { return t.kind == command || t.kind == param })
}

// sameAsTarget reports a \let whose target can stand in its place: a character, or a name that TeX still holds with the
// same meaning and that the paper does not define again later.
func (a *analysis) sameAsTarget(m *Macro) bool {
	if len(m.code) == 0 {
		return false
	}
	if m.code[0].kind != command {
		return true
	}
	// A meaning the source gives the target anywhere else may be the one copied, or the one a use would get.
	if target := a.byKey[m.code[0].text]; target != nil && (len(target.Definitions) > 1 || a.truth.Paper[target.Name].Hides ||
		target.Definitions[0].InText || target.Definitions[0].Inside != "") {
		return false
	}
	return !m.InText && m.Inside == "" && a.copyOf(m.Name, m.Definition) == agrees
}
