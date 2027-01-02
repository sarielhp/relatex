package macroreport

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Condition is a branch a definition or a use stands in: of a TeX conditional (ID > 0), or an argument of a command
// that may or may not run it (Argument).
type Condition struct {
	Test     string `json:"test"`
	Branch   int    `json:"branch"`
	Argument bool   `json:"argument,omitempty"`
	id       int
	test     bool   // an argument of a test: only one of them runs
	name     string // the name a command with two branches asks about
	site     int    // the place in the source, one more than its index; 0 for none
	always   bool   // \iftrue and the \else of \iffalse: no condition at all
}

// Definition is one place that defines a macro, environment or switch.
type Definition struct {
	Name       string      `json:"name"` // an environment is "env:NAME"
	By         string      `json:"by"`   // the defining command
	File       string      `json:"file"`
	Line       int         `json:"line"`
	Args       int         `json:"args"`
	Optional   bool        `json:"optional,omitempty"`
	Default    string      `json:"default,omitempty"`
	Signature  string      `json:"signature,omitempty"` // \def parameter text or xparse specification
	Body       string      `json:"body"`
	Style      bool        `json:"style,omitempty"`  // in a class or style file that travels with the paper
	InText     bool        `json:"inText,omitempty"` // after \begin{document}
	Inside     string      `json:"inside,omitempty"` // in the body of this macro
	Conditions []Condition `json:"conditions,omitempty"`
	// InForce is "yes" or "no" when TeX's meaning at \begin{document} decides between definitions.
	InForce string `json:"inForce,omitempty"`

	form       form
	code       []tok // the body's tokens
	uses       int   // the uses read before it
	inGroup    bool  // it ends with a brace group
	preset     []tok // those of the default of an optional argument
	owner      int
	from, to   int // the whole definition in its file; to is 0 when it has no place of its own
	definesArg int // the parameter that names what the body defines, 0 when none
	tokenArgs  int // the parameters whose tokens the body looks at, one bit each
}

// Use is one place that names a command or begins an environment.
type Use struct {
	Name string
	File string
	Line int
	In   int // the definition whose body holds it, -1 in the text
	// Token says that the name itself is looked at (\ifx, \let, \string): not run.
	Token bool

	from, to int  // its place in the file; to is 0 when the name is not written there as a command that runs
	Text     bool // after \begin{document}
	under    []Condition
}

// scanner reads the files in the order TeX would.
type scanner struct {
	project      *Project
	defs         []Definition
	uses         []Use
	sites        []site
	latest       map[string]int // name to its last definition
	conditionals map[string]bool
	switches     map[string]bool
	tested       map[string]bool
	prefixes     map[string]bool // literal starts of names built by \csname
	bibliography []string
	inputPath    []string
	notes        []string
	visited      map[string]bool
	templates    map[string][]template // the files a macro's calls read
	doubts       []doubt               // what stayed open: a macro may be used where the reader cannot see
	followed     map[string]bool       // macros whose files were read at a call
	stopped      bool                  // \endinput ended the file being read
	braces       int                   // the groups open where the walk is
	ended        bool                  // \end{document} was read
	at           bool                  // @ is a letter where the command being read stands
	nonLiteral   bool                  // some definition names its macro while TeX runs
	verbatimEnvs map[string]bool
	preamble     bool
	condID       int
	files        map[string]*sourceFile
	openFile     bool             // a file it reads could not be told from the source
	unmet        map[string][]tok // the files of code it did not read, once asked

	file  string
	style bool
	owner int
	conds []Condition
	depth int // the conditions open when the file began

	asks      string // the name the last test asks about, "" for none
	asksNewif bool   // that is a \newif switch, without its \if
}

// sourceFile is a file of the paper as it was read.
type sourceFile struct {
	name   string
	source string // with \r\n as \n
	crlf   bool
	style  bool
	at     bool // @ was a letter where it was read
	mixed  bool // it was read again the other way, or TeX wrote it: it stays as it is
	tokens []tok
	dead   [][2]int    // the branches TeX never takes
	early  int         // up to here it was read before \begin{document}
	outer  []outerPart // the outermost groups and environments, once asked
}

var primitiveConditionals = strings.Fields(`if ifx ifcat ifnum ifdim ifodd ifvmode ifhmode ifmmode ifinner ifvoid ifhbox
ifvbox ifeof iftrue iffalse ifcase ifdefined ifcsname iffontchar ifincsname ifabsnum ifabsdim ifprimitive ifpdfprimitive ifpdf ifx@`)

func newScanner(project *Project, conditionals []string) *scanner {
	s := &scanner{project: project, latest: map[string]int{}, conditionals: map[string]bool{}, switches: map[string]bool{},
		tested: map[string]bool{}, prefixes: map[string]bool{}, visited: map[string]bool{}, templates: map[string][]template{}, followed: map[string]bool{}, verbatimEnvs: map[string]bool{},
		files: map[string]*sourceFile{}, preamble: true, owner: -1}
	for _, name := range append(primitiveConditionals, conditionals...) {
		s.conditionals[name] = true
	}
	return s
}

// walk reads a token list in the scanner's present context.
func (s *scanner) walk(tokens []tok) {
	outer := s.braces
	c := &cursor{tokens: tokens}
	for !c.done() && !s.stopped && !s.ended {
		t := c.next()
		switch t.kind {
		case command:
			s.at = t.at
			s.command(c, t)
		case open:
			s.braces++
		case shut:
			s.braces--
		}
	}
	s.braces = outer
}

func (s *scanner) command(c *cursor, t tok) {
	switch {
	case s.hazard(c, t):
	case s.definition(c, t):
	case s.conditional(c, t):
	case s.include(c, t):
	case s.structure(c, t):
	default:
		s.uses = append(s.uses, Use{Name: t.text, File: s.file, Text: !s.preamble, Line: t.line, In: s.owner, from: t.from, to: t.to,
			under: slices.Clone(s.conds)})
		s.call(c, t)
	}
}

func (s *scanner) use(name string, line int) {
	s.uses = append(s.uses, Use{Name: name, File: s.file, Text: !s.preamble, Line: line, In: s.owner})
}

// tokenUse records a name that is looked at and not run.
func (s *scanner) tokenUse(name string, line int) {
	s.uses = append(s.uses, Use{Name: name, File: s.file, Text: !s.preamble, Line: line, In: s.owner, Token: true})
}

// tokenUses records every name of the tokens as looked at.
func (s *scanner) tokenUses(tokens []tok) {
	for _, t := range tokens {
		s.comparesParameter(t)
		if t.kind == command && t.text != "csname" && t.text != "endcsname" {
			s.tokenUse(t.text, t.line)
		}
	}
}

// comparesParameter notes that the macro whose body is being read looks at the tokens of an argument.
func (s *scanner) comparesParameter(t tok) {
	if s.owner >= 0 && t.kind == param && len(t.text) == 2 {
		s.defs[s.owner].tokenArgs |= 1 << (t.text[1] - '0')
	}
}

// structure handles the commands whose arguments are names.
func (s *scanner) structure(c *cursor, t tok) bool {
	switch t.text {
	case "endinput":
		s.stopped = s.owner < 0 && len(s.conds) == s.depth
	case "begin":
		s.begin(c, t)
	case "end":
		if c.word() == "document" && s.owner < 0 && len(s.conds) == 0 && s.braces == 0 {
			s.ended = true
			s.markDead(c.tokens[c.at:])
		}
	case "csname":
		s.builtName(c.csnameParts(), t.line)
	case "@nameuse", "csuse", "csname@use":
		s.builtName(c.argument(), t.line)
	case "letcs", "csletcs":
		c.argument()
		s.builtName(c.argument(), t.line)
	case "string", "meaning", "detokenize", "show", "noexpand":
		s.tokenUses(c.argument())
	default:
		return false
	}
	return true
}

func (s *scanner) begin(c *cursor, t tok) {
	c.skipSpaces()
	mark := c.at
	name := c.word()
	if name == "document" && s.owner < 0 {
		if file := s.files[s.file]; file != nil && s.preamble {
			file.early = t.from
		}
		s.preamble = false
	}
	if name == "" {
		s.walk(c.tokens[mark:min(c.at, len(c.tokens))])
		s.doubt(`\begin of a name built while TeX runs (`+s.place(t.line)+`)`, nil)
		return
	}
	s.use("env:"+name, t.line)
	if index, ok := s.latest["env:"+name]; ok {
		s.verbatimCall(s.defs[index], name, t.line)
	}
	s.followCall("env:"+name, nil)
}

// builtName is \csname ... \endcsname and its like: a use when the name is literal, else a doubt about every name
// its literal parts fit.
func (s *scanner) builtName(parts []tok, line int) {
	for len(parts) > 0 && parts[0].kind == space {
		parts = parts[1:]
	}
	pattern, literal, open := "^", "", false
	for _, t := range parts {
		switch t.kind {
		case char, space:
			literal += t.text
			pattern += regexp.QuoteMeta(t.text)
			open = false
		default:
			if !open {
				pattern += ".*"
				open = true
			}
		}
	}
	if !strings.Contains(pattern, ".*") {
		if literal != "" {
			s.use(literal, line)
		}
		return
	}
	if s.owner >= 0 && onlyParameters(parts) {
		of := s.defs[s.owner].Name
		s.templates[of] = append(s.templates[of], template{name: text(parts), csname: true})
		return
	}
	s.doubt(`\csname `+text(parts)+` builds a name while TeX runs (`+s.place(line)+`)`, regexp.MustCompile(pattern+"$"))
	s.walk(parts)
}

// onlyParameters reports a built name whose only open parts are parameters.
func onlyParameters(parts []tok) bool {
	return !slices.ContainsFunc(parts, func(t tok) bool { return t.kind != char && t.kind != space && t.kind != param })
}

// csnameParts are the tokens up to \endcsname.
func (c *cursor) csnameParts() []tok {
	start := c.at
	for !c.done() {
		if c.next().cmd("endcsname") {
			return c.tokens[start : c.at-1]
		}
	}
	return c.tokens[start:]
}

// conditional follows \if.. \else \or \fi.
func (s *scanner) conditional(c *cursor, t tok) bool {
	switch t.text {
	case "else", "or":
		if len(s.conds) > 0 {
			s.closeBranch(s.conds[len(s.conds)-1].site-1, c, t)
		}
		s.alternative(c)
	case "fi":
		if len(s.conds) > 0 {
			s.closeBranch(s.conds[len(s.conds)-1].site-1, c, t)
			s.conds = s.conds[:len(s.conds)-1]
		}
	case "iffalse":
		if s.skipBranch(c) {
			s.conds = append(s.conds, Condition{Test: `\iffalse`, Branch: 1, always: true})
		}
	case "iftrue":
		s.conds = append(s.conds, Condition{Test: `\iftrue`, always: true})
	default:
		if !s.conditionals[t.text] {
			return false
		}
		s.condID++
		test := s.test(c, t)
		s.conds = append(s.conds, Condition{Test: test, id: s.condID, name: s.asks, site: s.openSite(c, t, s.asks, s.asksNewif) + 1})
		s.use(t.text, t.line)
	}
	return true
}

func (s *scanner) alternative(c *cursor) {
	if len(s.conds) == 0 {
		return
	}
	top := &s.conds[len(s.conds)-1]
	if top.always {
		s.skipBranch(c)
		s.conds = s.conds[:len(s.conds)-1]
		return
	}
	top.Branch++
}

// skipBranch drops the tokens of a branch TeX never takes; true when an \else follows that it does take.
func (s *scanner) skipBranch(c *cursor) bool {
	depth, start := 0, c.at
	defer func() { s.markDead(c.tokens[min(start, len(c.tokens)):min(c.at, len(c.tokens))]) }()
	for !c.done() {
		t := c.next()
		if t.kind != command {
			continue
		}
		switch {
		case s.conditionals[t.text]:
			depth++
		case t.text == "fi" && depth == 0:
			return false
		case t.text == "fi":
			depth--
		case t.text == "else" && depth == 0:
			return true
		}
	}
	return false
}

func (s *scanner) markDead(skipped []tok) {
	if file := s.files[s.file]; file != nil && len(skipped) > 0 {
		file.dead = append(file.dead, [2]int{skipped[0].from, skipped[len(skipped)-1].to})
	}
}

// test words a conditional, and notes the names it asks about. The compared tokens are consumed.
func (s *scanner) test(c *cursor, t tok) string {
	var words strings.Builder
	words.WriteString(`\` + t.text)
	take := 0
	s.asks, s.asksNewif = "", s.switches[t.text]
	if s.asksNewif {
		s.asks = strings.TrimPrefix(t.text, "if")
	}
	switch t.text {
	case "if", "ifx", "ifcat":
		take = 2
	case "ifdefined":
		take = 1
	case "ifcsname":
		name := text(c.csnameParts())
		s.tested[name] = true
		s.tokenUse(name, t.line)
		if !strings.ContainsAny(name, `\#`) {
			s.asks = name
		}
		return words.String() + " " + name
	}
	var names []string
	for range take {
		c.skipSpaces()
		next := c.next()
		if t.text == "ifx" || t.text == "ifdefined" {
			s.comparesParameter(next)
		}
		if next.kind != command {
			words.WriteString(next.text)
			continue
		}
		words.WriteString(`\` + next.text)
		names = append(names, next.text)
		if t.text == "if" || t.text == "ifcat" {
			s.use(next.text, next.line) // these expand their operands
			continue
		}
		s.tokenUse(next.text, next.line)
	}
	s.noteTested(t.text, names)
	return words.String()
}

// noteTested keeps the names a test asks "is it defined" about.
func (s *scanner) noteTested(test string, names []string) {
	if test == "ifdefined" && len(names) == 1 {
		s.tested[names[0]], s.asks = true, names[0]
	}
	if test != "ifx" || len(names) != 2 {
		return
	}
	for i, name := range names {
		if name == "undefined" || name == "@undefined" {
			s.tested[names[1-i]], s.asks = true, names[1-i]
		}
	}
}

// commandsWithBranches run one of their later arguments or none; the number is how many they test first.
var commandsWithBranches = tests(1, "@ifundefined", "IfFileExists", "ifthenelse", "iftoggle", "ifbool", "ifdef", "ifundef", "ifcsdef",
	"ifcsundef", "@ifpackageloaded", "@ifclassloaded", "ifdefempty", "ifstrempty", "ifblank").and(2, "ifdefstring", "ifstrequal")

type testArguments map[string]int

func tests(count int, names ...string) testArguments { return testArguments{}.and(count, names...) }

func (t testArguments) and(count int, names ...string) testArguments {
	for _, name := range names {
		t[name] = count
	}
	return t
}

// looksAtTokens are the tests that compare or ask about their argument without expanding it.
var looksAtTokens = []string{"ifstrequal", "ifstrempty", "ifblank", "ifdef", "ifundef"}

// call reads the braced arguments of a command whose arguments matter: a test's branches, and an author macro's,
// which its body may drop or define.
func (s *scanner) call(c *cursor, t tok) {
	if tested, ok := commandsWithBranches[t.text]; ok {
		s.branchArguments(c, t, tested)
		return
	}
	var given []string
	defer func() { s.followCall(t.text, given) }()
	index, ok := s.latest[t.text]
	if !ok || s.defs[index].form == formLet {
		return
	}
	definition := s.defs[index]
	s.verbatimCall(definition, t.text, t.line)
	if definition.Args == 0 && !definition.Optional {
		return
	}
	given = s.callArguments(c, t, definition)
	if !exactArguments(definition) {
		given = nil // a file or a built name that needs one of them stays open
	}
}

// callArguments walks the arguments of a call and gives them as #1, #2...
func (s *scanner) callArguments(c *cursor, t tok, definition Definition) []string {
	var given []string
	if definition.Optional {
		given = s.optionalArgument(c, definition)
	}
	for range definition.Args {
		c.skipSpaces()
		if c.peek().kind != open {
			s.lookedAtBare(*c, definition, len(given)+1)
			break
		}
		group := c.group()
		given = append(given, text(group))
		position := len(given)
		if definition.tokenArgs&(1<<position) != 0 {
			s.tokenUses(group)
		}
		if position == definition.definesArg && s.owner < 0 {
			s.definedByCall(group, t)
			continue
		}
		s.condID++
		s.inArgument(Condition{Test: `\` + t.text, Branch: position, Argument: true, id: s.condID}, group)
	}
	return given
}

// lookedAtBare marks the names written without braces where the body looks at the tokens of its arguments.
func (s *scanner) lookedAtBare(ahead cursor, definition Definition, from int) {
	for position := from; position <= 9 && !ahead.done(); position++ {
		argument := ahead.argument()
		if definition.tokenArgs&(1<<position) != 0 {
			s.tokenUses(argument)
		}
	}
}

// optionalArgument walks the [..] of a call; LaTeX's form has it, or its default, as #1.
func (s *scanner) optionalArgument(c *cursor, definition Definition) []string {
	value, present := c.optional()
	if present {
		s.walk(value)
	}
	switch {
	case definition.form != formLaTeX:
		return nil
	case !present:
		return []string{definition.Default}
	}
	return []string{text(value)}
}

// exactArguments reports a command whose arguments the reader puts at their places: #1#2... of \def, LaTeX's count and
// default, mandatory arguments of xparse.
func exactArguments(d Definition) bool {
	switch d.form {
	case formLaTeX:
		return !strings.HasSuffix(d.By, "x") && !strings.Contains(d.By, "commandx")
	case formDef, formNameDef:
		return plainParameters.MatchString(d.Signature)
	case formDocument:
		return strings.Trim(d.Signature, "m+ ") == ""
	}
	return false
}

var plainParameters = regexp.MustCompile(`^(#[1-9])*$`)

// verbatimCall notes a command or environment that reads an argument verbatim.
func (s *scanner) verbatimCall(definition Definition, name string, line int) {
	if verbatimArguments(definition) {
		s.doubt(`\`+name+` reads its argument verbatim, which the source reader does not model (`+s.place(line)+`)`, nil)
	}
}

func (s *scanner) branchArguments(c *cursor, t tok, tested int) {
	name, asks := t.text, ""
	var groups [][2]tok
	defer func() { s.argumentSite(t, name, asks, groups) }()
	s.condID++
	of := s.condID // one test: its arguments are branches of it
	there := false // the file asked about is one of the paper's: that branch runs, and the other never does
	for argument := 1; argument <= tested+2; argument++ {
		c.skipSpaces()
		if c.peek().kind != open {
			return
		}
		first := c.peek()
		group := c.group()
		groups = append(groups, [2]tok{first, c.tokens[c.at-1]})
		if argument <= tested {
			if slices.Contains(looksAtTokens, name) {
				s.tokenUses(group)
			}
			if argument == 1 && (name == "@ifundefined" || name == "ifcsdef" || name == "ifcsundef") {
				s.tested[text(group)] = true
				s.tokenUse(text(group), 0)
				asks = text(group)
				continue
			}
			s.walk(group)
			path := text(group)
			there = name == "IfFileExists" && !strings.ContainsAny(path, `\#`) && s.resolve(path, ".tex") != ""
			continue
		}
		if there && argument == tested+2 {
			s.markDead(group)
			continue
		}
		s.inArgument(Condition{Test: `\` + name, Branch: argument, Argument: true, test: true, id: of, name: asks, always: there}, group)
	}
}

// inArgument walks a group as an argument of a command; conditionals opened in it end with it.
func (s *scanner) inArgument(condition Condition, group []tok) {
	depth := len(s.conds)
	s.conds = append(s.conds, condition)
	s.walk(group)
	s.conds = s.conds[:min(depth, len(s.conds))]
}

// definedByCall records the macro a defining macro makes of one argument.
func (s *scanner) definedByCall(group []tok, t tok) {
	c := &cursor{tokens: group}
	c.skipSpaces()
	if first := c.next(); first.kind == command {
		s.add(Definition{Name: first.text, By: `\` + t.text, Line: first.line, form: formCall})
	}
}

// add records a definition in the present context and returns its index.
func (s *scanner) add(d Definition) int {
	d.File, d.Style, d.InText, d.owner = s.file, s.style, !s.preamble, s.owner
	d.uses, d.inGroup = len(s.uses), s.braces > 0
	if s.owner >= 0 {
		d.Inside = s.defs[s.owner].Name
	}
	for _, condition := range s.conds {
		if !condition.always {
			d.Conditions = append(d.Conditions, condition)
		}
	}
	d.Body = raw(d.code)
	s.defs = append(s.defs, d)
	s.latest[d.Name] = len(s.defs) - 1
	return len(s.defs) - 1
}

// body walks a definition's code as its own context.
func (s *scanner) body(index int, code []tok) {
	owner, conds := s.owner, s.conds
	s.owner, s.conds = index, nil
	s.walk(code)
	s.owner, s.conds = owner, conds
}

func extension(name string) string { return strings.ToLower(filepath.Ext(name)) }
