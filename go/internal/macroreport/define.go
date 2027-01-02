package macroreport

import (
	"slices"
	"strconv"
	"strings"
)

// form is the shape of a defining command's arguments.
type form uint8

const (
	formNone        form = iota
	formLaTeX            // \newcommand{\x}[n][default]{body}
	formDef              // \def\x#1{body}
	formLet              // \let\x\y
	formNameDef          // \csdef{x}#1{body}
	formOperator         // \DeclareMathOperator{\x}{text}
	formDocument         // \NewDocumentCommand{\x}{spec}{body}
	formEnvironment      // \newenvironment{x}[n][default]{begin}{end}
	formDocumentEnv      // \NewDocumentEnvironment{x}{spec}{begin}{end}
	formDeclared         // \newtheorem{x}...: an environment a package makes
	formPaired           // \DeclarePairedDelimiter\x{l}{r}
	formSymbol           // \DeclareMathSymbol{\x}...
	formSwitch           // \newif\ifx
	formToggle           // \newtoggle{x}
	formCall             // made by a call of a defining macro
)

var definers = map[string]form{
	"newcommand": formLaTeX, "renewcommand": formLaTeX, "providecommand": formLaTeX, "DeclareRobustCommand": formLaTeX,
	"newrobustcmd": formLaTeX, "renewrobustcmd": formLaTeX, "providerobustcmd": formLaTeX, "newcommandx": formLaTeX,
	"renewcommandx": formLaTeX, "providecommandx": formLaTeX,
	"def": formDef, "gdef": formDef, "edef": formDef, "xdef": formDef,
	"let": formLet, "csdef": formNameDef, "csgdef": formNameDef, "csedef": formNameDef, "csxdef": formNameDef, "@namedef": formNameDef,
	"DeclareMathOperator": formOperator,
	"NewDocumentCommand":  formDocument, "RenewDocumentCommand": formDocument, "ProvideDocumentCommand": formDocument,
	"DeclareDocumentCommand": formDocument, "NewExpandableDocumentCommand": formDocument,
	"RenewExpandableDocumentCommand": formDocument, "DeclareExpandableDocumentCommand": formDocument,
	"newenvironment": formEnvironment, "renewenvironment": formEnvironment,
	"NewDocumentEnvironment": formDocumentEnv, "RenewDocumentEnvironment": formDocumentEnv,
	"ProvideDocumentEnvironment": formDocumentEnv, "DeclareDocumentEnvironment": formDocumentEnv,
	"newtheorem": formDeclared, "spnewtheorem": formDeclared, "declaretheorem": formDeclared, "newmdtheoremenv": formDeclared,
	"newtcbtheorem": formDeclared, "newtcolorbox": formDeclared, "newmdenv": formDeclared, "newlist": formDeclared,
	"lstnewenvironment": formDeclared, "DefineVerbatimEnvironment": formDeclared,
	"DeclarePairedDelimiter": formPaired, "DeclarePairedDelimiterX": formPaired, "DeclarePairedDelimiterXPP": formPaired,
	"DeclareMathSymbol": formSymbol, "DeclareMathAlphabet": formSymbol, "DeclareSymbolFontAlphabet": formSymbol,
	"DeclareTextFontCommand": formSymbol, "DeclareMathDelimiter": formSymbol,
	"newif": formSwitch, "newtoggle": formToggle, "newbool": formToggle, "providetoggle": formToggle, "providebool": formToggle,
}

// definition records the definition a defining command makes; false when t is none.
func (s *scanner) definition(c *cursor, t tok) bool {
	shape, ok := definers[t.text]
	if !ok {
		return false
	}
	d := Definition{By: `\` + t.text, Line: t.line, form: shape, from: definitionStart(c)}
	first, file := len(s.defs), s.file
	defer func() { s.definitionEnd(first, file, d.from, c) }()
	switch shape {
	case formLaTeX, formOperator, formDocument, formPaired, formSymbol:
		s.commandDefinition(c, d)
	case formDef, formNameDef:
		s.primitiveDefinition(c, d)
	case formLet:
		s.letDefinition(c, d)
	case formEnvironment, formDocumentEnv, formDeclared:
		s.environmentDefinition(c, d)
	default:
		s.switchDefinition(c, d)
	}
	return true
}

// definitionStart is the place of the defining command just read, or of the \long or \global before it.
func definitionStart(c *cursor) int {
	at := c.at - 1
	for before := at - 1; before >= 0; before-- {
		t := c.tokens[before]
		if t.kind == command && slices.Contains([]string{"long", "global", "protected", "outer"}, t.text) {
			at = before
		} else if t.kind != space {
			break
		}
	}
	return c.tokens[at].from
}

// definitionEnd gives the definition read last its end: of those added since, the one that starts at its place.
func (s *scanner) definitionEnd(first int, file string, from int, c *cursor) {
	if c.at == 0 || c.at > len(c.tokens) {
		return
	}
	for i := first; i < len(s.defs); i++ {
		if s.defs[i].from == from && s.defs[i].File == file {
			s.defs[i].to = c.tokens[c.at-1].to
			return
		}
	}
}

// commandDefinition reads the forms that name a command first.
func (s *scanner) commandDefinition(c *cursor, d Definition) {
	if c.star() {
		d.By += "*"
	}
	mark := c.at
	d.Name = c.name()
	named := min(c.at, len(c.tokens))
	var extra []tok
	switch d.form {
	case formLaTeX:
		s.arguments(c, &d)
		d.code = c.argument()
	case formOperator:
		d.code = c.argument()
	case formDocument:
		extra = c.argument() // the specification: its defaults run as the body does
		d.Signature = text(extra)
		d.Args, d.Optional = signatureArguments(d.Signature)
		d.code = c.argument()
	case formPaired:
		s.arguments(c, &d)
		left, right := c.argument(), c.argument()
		d.code = join(left, right)
		d.Args = max(d.Args, 1)
		if d.By != `\DeclarePairedDelimiter` {
			d.code = join(d.code, c.argument())
		}
		d.Optional = true
	case formSymbol:
		for c.skipSpaces(); c.peek().kind == open; c.skipSpaces() {
			extra = join(extra, c.group())
		}
		d.code = extra
	}
	if d.Name == "" {
		s.definesParameter(c.tokens[mark:named])
		s.tokenUses(c.tokens[mark:named])
		s.walk(join(d.preset, d.code))
		return
	}
	index := s.add(d)
	if len(d.preset) > 0 {
		s.body(index, d.preset) // it runs when the macro does
	}
	switch d.form {
	case formOperator:
		s.defs[index].Body = `\operatorname` + strings.TrimPrefix(d.By, `\DeclareMathOperator`) + "{" + raw(d.code) + "}"
		s.body(index, d.code)
	case formDocument:
		s.body(index, join(extra, d.code))
	default:
		s.body(index, d.code)
	}
}

// join is the two token lists with a space between.
func join(left, right []tok) []tok {
	if len(left) == 0 {
		return right
	}
	return append(append(append([]tok{}, left...), tok{kind: space, text: " "}), right...)
}

// definesParameter notes that the macro whose body is being read defines what a parameter names.
func (s *scanner) definesParameter(target []tok) {
	s.nonLiteral = true
	if s.owner < 0 {
		return
	}
	for _, t := range target {
		if t.kind == param && len(t.text) == 2 {
			s.defs[s.owner].definesArg, _ = strconv.Atoi(t.text[1:])
			return
		}
	}
}

// arguments reads [n][default].
func (s *scanner) arguments(c *cursor, d *Definition) {
	count, ok := c.optional()
	if !ok {
		return
	}
	d.Args, _ = strconv.Atoi(text(count))
	value, ok := c.optional()
	if !ok {
		return
	}
	value, _, _ = ungrouped(value)
	d.Optional, d.Default, d.preset = true, raw(value), value
	d.Args = max(d.Args-1, 0)
}

// signatureArguments counts an xparse specification's arguments: the mandatory ones, and whether any may be left out.
func signatureArguments(spec string) (mandatory int, optional bool) {
	depth := 0
	for _, r := range spec {
		switch {
		case r == '{':
			depth++
		case r == '}':
			depth--
		case depth > 0:
		case r == 'm' || r == 'r' || r == 'v' || r == 'R':
			mandatory++
		case strings.ContainsRune("odsOtDeE", r):
			optional = true
		}
	}
	return mandatory, optional
}

// verbatimArguments reports a command with an xparse v argument.
func verbatimArguments(d Definition) bool {
	if d.form != formDocument && d.form != formDocumentEnv {
		return false
	}
	depth := 0
	for _, r := range d.Signature {
		switch {
		case r == '{':
			depth++
		case r == '}':
			depth--
		case depth == 0 && r == 'v':
			return true
		}
	}
	return false
}

// primitiveDefinition reads \def\x<parameters>{body} and \csdef{x}<parameters>{body}.
func (s *scanner) primitiveDefinition(c *cursor, d Definition) {
	mark := c.at
	if d.form == formNameDef {
		d.Name = c.word()
	} else {
		d.Name = c.name()
	}
	target := c.tokens[mark:min(c.at, len(c.tokens))]
	start := c.at
	for !c.done() && c.peek().kind != open {
		c.at++
	}
	parameters := c.tokens[start:c.at]
	// TeX skips the spaces behind the name; every later one is a delimiter.
	for len(parameters) > 0 && parameters[0].kind == space && d.form == formDef && starts(tok{kind: command, text: d.Name}) {
		parameters = parameters[1:]
	}
	d.Signature = raw(parameters)
	for _, t := range parameters {
		if t.kind == param {
			d.Args++
		}
	}
	if !c.done() {
		d.code = c.group()
	}
	if d.Name == "" {
		s.definesParameter(target)
		s.tokenUses(target)
		s.walk(d.code)
		return
	}
	if d.Name == "input@path" {
		s.addInputPath(d.code)
	}
	s.body(s.add(d), d.code)
}

func (s *scanner) letDefinition(c *cursor, d Definition) {
	target := c.at
	defer func() { // \let#1\undefined, \let\old#1: the argument is a name, not what it stands for
		for _, t := range c.tokens[target:min(c.at, len(c.tokens))] {
			s.comparesParameter(t)
		}
	}()
	d.Name = c.name()
	c.skipSpaces()
	if c.peek().is("=") {
		c.at++
		c.skipSpaces()
	}
	if c.done() {
		return
	}
	start := c.at
	if c.next().cmd("csname") {
		c.csnameParts()
	}
	d.code = c.tokens[start:c.at]
	if d.Name == "" {
		s.walk(d.code)
		return
	}
	mark := len(s.uses)
	s.body(s.add(d), d.code)
	for i := mark; i < len(s.uses); i++ {
		s.uses[i].Token = true // a copy holds the meaning: the name cannot be replaced by a body there
	}
}

// environmentDefinition reads the forms that name an environment.
func (s *scanner) environmentDefinition(c *cursor, d Definition) {
	if c.star() {
		d.By += "*"
	}
	if d.By == `\declaretheorem` || d.By == `\newmdtheoremenv` || d.By == `\newmdenv` || d.By == `\DefineVerbatimEnvironment` {
		s.skipOptions(c)
	}
	if d.By == `\newtcbtheorem` || d.By == `\newtcolorbox` {
		s.skipOptions(c)
	}
	name := c.word()
	if name == "" {
		return
	}
	d.Name = "env:" + name
	var end, spec []tok
	switch d.form {
	case formEnvironment:
		s.arguments(c, &d)
		d.code, end = c.argument(), c.argument()
	case formDocumentEnv:
		spec = c.argument()
		d.Signature = text(spec)
		d.Args, d.Optional = signatureArguments(d.Signature)
		d.code, end = c.argument(), c.argument()
	default:
		s.declared(c, &d, name)
	}
	if len(end) > 0 {
		d.code = append(append(append([]tok{}, d.code...), tok{kind: char, text: "…"}), end...)
	}
	s.body(s.add(d), join(d.preset, join(spec, d.code)))
}

func (s *scanner) skipOptions(c *cursor) {
	if value, ok := c.optional(); ok {
		s.walk(value)
	}
}

// declared reads what follows the name of a declared environment: its title, as its body.
func (s *scanner) declared(c *cursor, d *Definition, name string) {
	switch d.By {
	case `\newtheorem`, `\newtheorem*`, `\spnewtheorem`, `\spnewtheorem*`, `\newmdtheoremenv`:
		if shared, ok := c.optional(); ok {
			s.use("env:"+text(shared), d.Line)
		}
		d.code = c.argument()
		s.skipOptions(c)
	case `\lstnewenvironment`, `\DefineVerbatimEnvironment`:
		s.verbatimEnvs[name] = true
	}
}

func (s *scanner) switchDefinition(c *cursor, d Definition) {
	if d.form == formSwitch {
		d.Name = c.name()
		if !strings.HasPrefix(d.Name, "if") {
			return
		}
		s.conditionals[d.Name] = true
	} else {
		d.Name = c.word()
		if d.Name == "" {
			return
		}
		d.Name = "toggle:" + d.Name
	}
	s.switches[d.Name] = true
	s.add(d)
}
