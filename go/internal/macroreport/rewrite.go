package macroreport

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// Rewritten is a paper without some of its macros.
type Rewritten struct {
	Files    map[string]string // the changed files, by name
	Replaced map[string]int    // macros written out, with the places where they were
	Removed  []string          // macros whose definitions went because nothing uses them
	Kept     map[string]string // the other macros and why each stays
	Uses     map[string]int    // the places that name each of those
	// LeftOut are the paper's files of code that it does not need, for the copy to be without them.
	LeftOut  []string
	Closer   bool              // at some places the copy can stay closer to the paper: braces more, or an \xspace that stays
	Careful  bool              // it does
	Suspects map[string]string // macros written out that may be needed all the same, and why
}

// rewriter writes the paper's files again with the calls of some macros replaced by what they stand for. It works on
// TeX's tokens: what it writes is read as the tokens TeX had before, once it had expanded those macros.
type rewriter struct {
	s               *scanner
	truth           Truth
	bodies          map[string]*Definition     // the macros to write out
	remove          map[string]bool            // the macros whose definitions go
	sites           map[string]map[int]string  // file, place: the macro called there
	cuts            map[string][][2]int        // file: the definitions that go, in order
	places          map[string]map[string]bool // macro: where its calls stood
	failed          map[string]string
	running         []string // the macros being written out
	most            int      // the length a file may grow to, and the tokens it may take
	steps           int
	stopped         bool
	defined         map[string][][2]int // file: where definitions stand, once asked
	closer, careful bool
	keepComments    bool                       // those behind a cut stay
	usual           map[string]int             // macros with several definitions: see Macro.usual
	stayed          map[string]map[string]bool // the uses of those that stay, with their definitions
	partly          map[string]bool            // those of which some stay
	site            tok                        // the call in the text that is being written out
	siteFile        *sourceFile
	exceptions      map[string]bool // what \xspace puts no space before, once asked
}

// piece is a run of tokens with the file they stand in and, for the code of a body, the arguments of its call.
type piece struct {
	tokens    []tok
	file      *sourceFile
	given     []piece
	call      bool // given are the arguments of a call, perhaps none
	asWritten bool // with the comments and line ends of the source; else tokens only
	from, to  int
	inside    []string // the macros whose code this is, from the outside in
	at        bool     // @ is a letter where the code is written
	up        *place   // what stands behind the tokens; nil in a file
}

const mostNesting = 40

func (r *rewriter) fail(name, reason string) {
	if _, ok := r.failed[name]; !ok {
		r.failed[name] = reason
	}
}

// file is the file's new text.
func (r *rewriter) file(f *sourceFile) string {
	e := newEmitter()
	r.most, r.steps, r.stopped = 1<<20+4*len(f.source), 0, false
	r.write(e, piece{tokens: f.tokens, file: f, asWritten: true, to: len(f.source)})
	text := string(e.out)
	return f.ends(text)
}

// ends gives a text the file's line ends.
func (f *sourceFile) ends(text string) string {
	if f.crlf {
		return strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

// write writes the tokens of a piece, with the calls among them replaced.
func (r *rewriter) write(e *emitter, p piece) {
	at := p.from
	skipped := false // TeX skips the spaces that come next in the source
	c := &cursor{tokens: p.tokens}
	for !c.done() && !r.tooLong(e) {
		t := c.next()
		if p.asWritten {
			e.raw(e.tidy(r.uncut(p.file, at, t.from), p.file, at))
			e.early = t.from < p.file.early
			at = t.to
		}
		text := r.text(p, t)
		switch {
		case text == "":
			skipped = t.skips() && r.cutEndsAt(p.file, t.to)
			continue
		case t.kind == space:
			e.space(text, !skipped)
			continue
		case t.kind == param && p.call && len(t.text) == 2:
			r.argument(e, p, int(t.text[1]-'0'), c.at)
			skipped = false
			continue
		}
		if name := r.sites[p.file.name][t.from]; name != "" && r.bodies[name] != nil && t.to > 0 && r.writes(name, p, t) {
			r.call(e, p, c, name)
			last := c.tokens[c.at-1]
			at, skipped = last.to, last.skips()
			continue
		}
		if p.call && t.cmd("xspace") {
			r.xspace(e, p, c, t)
			continue
		}
		if p.call && !p.writable(t) {
			r.fail(p.inside[len(p.inside)-1], `it uses \`+t.text+`, a name that cannot be written in the text`)
		}
		e.put(t, text)
		skipped = e.skips
	}
	if p.asWritten {
		e.raw(e.tidy(r.uncut(p.file, at, p.to), p.file, at))
	}
}

// writes reports that a call is written out. A use of a macro with several definitions stays where another may hold.
func (r *rewriter) writes(name string, p piece, t tok) bool {
	file, at := p.file, t
	if !p.asWritten {
		file, at = r.siteFile, r.site
	}
	if r.certain(name, file, at) {
		return true
	}
	if r.stayed[name] == nil {
		r.stayed[name] = map[string]bool{}
	}
	r.stayed[name][fmt.Sprintf("%s:%d", p.file.name, t.from)] = true
	return false
}

// tooLong counts a token, and stops a file that macros make many times longer: nested, they can double it each time.
func (r *rewriter) tooLong(e *emitter) bool {
	r.steps++
	if !r.stopped && len(r.running) > 0 && (len(e.out) > r.most || r.steps > r.most) {
		r.stopped = true
		r.fail(r.running[len(r.running)-1], "written out, it would make the file many times longer")
	}
	return r.stopped
}

// writable reports a token of a macro's code that can be written where the code goes: \x@y needs @ as a letter.
func (p piece) writable(t tok) bool {
	return t.kind != command || len(t.text) < 2 || !strings.ContainsAny(t.text, "@_:") || p.at && !strings.ContainsAny(t.text, "_:")
}

// text is a token's own text in its file, less the definitions that go.
func (r *rewriter) text(p piece, t tok) string {
	if t.to == 0 {
		return raw([]tok{t})
	}
	if p.asWritten {
		return r.uncut(p.file, t.from, t.to)
	}
	if t.kind == space {
		return " "
	}
	return p.file.source[t.from:t.to]
}

// uncut is the source from one place to another without the definitions that go.
func (r *rewriter) uncut(f *sourceFile, from, to int) string {
	cuts := r.cuts[f.name]
	first := sort.Search(len(cuts), func(i int) bool { return cuts[i][1] > from })
	if first == len(cuts) || cuts[first][0] >= to {
		return f.source[min(from, to):to]
	}
	var out strings.Builder
	for _, cut := range cuts[first:] {
		if cut[0] >= to {
			break
		}
		out.WriteString(f.source[from:max(from, cut[0])])
		from = min(to, cut[1])
	}
	if from < to {
		out.WriteString(f.source[from:to])
	}
	return out.String()
}

// cutEndsAt reports a cut that ends with a token, and not with its line.
func (r *rewriter) cutEndsAt(f *sourceFile, at int) bool {
	cuts := r.cuts[f.name]
	i := sort.Search(len(cuts), func(i int) bool { return cuts[i][1] >= at })
	return i < len(cuts) && cuts[i][1] == at
}

func (r *rewriter) argument(e *emitter, p piece, number, next int) {
	if number <= len(p.given) {
		given := p.given[number-1]
		given.up = &place{piece: p, at: next, up: p.up}
		given.asWritten = given.asWritten && !e.inVerbatim()
		r.write(e, given)
	}
}

// call writes what a macro stands for, and puts c behind its arguments.
func (r *rewriter) call(e *emitter, p piece, c *cursor, name string) {
	d := r.bodies[name]
	called := c.tokens[c.at-1]
	at := called.at
	if p.call {
		at = p.at
	}
	if len(p.inside) >= mostNesting || slices.Contains(p.inside, name) {
		r.fail(name, "it uses itself")
		return
	}
	if behindExpandafter(e.tokens) {
		r.fail(name, `\expandafter acts on it`)
		return
	}
	start := c.at
	var given []piece
	ok, optional := true, piece{}
	if d.Optional {
		value, read := r.optionalGiven(p, c, d)
		given, ok = append(given, value), read
		optional = value
	}
	mandatory, read := r.given(p, c, d.Args)
	given, ok = append(given, mandatory...), ok && read
	if !ok {
		r.fail(name, "a use does not show all its arguments ("+r.place(p, c)+")")
		return
	}
	if r.places[name] == nil {
		r.places[name] = map[string]bool{}
	}
	r.places[name][fmt.Sprintf("%s:%d", p.file.name, called.from)] = true
	if p.asWritten {
		e.raw(comments(p.file.source, c.tokens[start-1:c.at], optional))
	}
	if p.asWritten {
		defer func(file *sourceFile, site tok) { r.siteFile, r.site = file, site }(r.siteFile, r.site)
		r.siteFile, r.site = p.file, called
	}
	first := len(e.tokens)
	r.running = append(r.running, name)
	r.write(e, piece{tokens: d.code, file: r.s.files[d.File], given: given, call: true, at: at, up: &place{piece: p, at: c.at, up: p.up},
		inside: append(slices.Clone(p.inside), name)})
	r.running = r.running[:len(r.running)-1]
	r.enclose(e, name, first, len(given))
	if p.asWritten && !c.done() {
		r.keepGroup(e, first, c.peek())
	}
}

// keepGroup sees to a group that is now all there is between two signs: what reads up to the second one, as LaTeX's tagging reads a formula,
// gets it without its braces. To be careful, a second pair goes around it.
func (r *rewriter) keepGroup(e *emitter, first int, next tok) {
	if first == 0 || first >= len(e.tokens) {
		return
	}
	before, last := e.tokens[first-1], e.tokens[len(e.tokens)-1]
	between := before.is("$") && next.is("$") || before.cmd("(") && next.cmd(")") || before.is("[") && next.is("]")
	if between && last.kind == shut && last.back == len(e.tokens)-1-first {
		r.closer = true
		if r.careful {
			e.group(first)
		}
	}
}

// comments are the comments between a call's arguments, which would go with the call; the empty ones at line ends may. Those in an argument are
// written with it.
func comments(source string, call []tok, optional piece) string {
	var out strings.Builder
	depth := 0
	for i, t := range call {
		if i > 0 && depth == 0 && !(optional.asWritten && optional.from <= call[i-1].to && t.from <= optional.to) {
			for line := range strings.Lines(source[call[i-1].to:t.from]) {
				if at := strings.IndexByte(line, '%'); at >= 0 && strings.Trim(line, "% \t\n") != "" {
					out.WriteString(strings.TrimSuffix(line[at:], "\n") + "\n")
				}
			}
		}
		depth += map[kind]int{open: 1, shut: -1}[t.kind]
	}
	return out.String()
}

func (r *rewriter) place(p piece, c *cursor) string {
	return fmt.Sprintf("%s:%d", p.file.name, c.tokens[min(c.at, len(c.tokens))-1].line)
}

func behindExpandafter(tokens []written) bool {
	for _, t := range tokens[max(0, len(tokens)-3):] {
		if t.cmd("expandafter") {
			return true
		}
	}
	return false
}

// given reads the arguments of a call.
func (r *rewriter) given(p piece, c *cursor, count int) ([]piece, bool) {
	var given []piece
	for range count {
		c.skipSpaces()
		if c.done() || c.peek().kind == shut || c.peek().cmd("par") {
			return nil, false
		}
		start := c.at
		if c.peek().kind != open {
			t := c.next()
			if t.kind == param && p.call {
				// The parameter of the body is the whole argument only when the call gave one token or a group for it.
				return nil, false
			}
			given = append(given, p.part(c.tokens[start:c.at], t.from, t.to))
			continue
		}
		inner := c.group()
		end := c.tokens[c.at-1]
		if end.kind != shut {
			return nil, false
		}
		given = append(given, p.part(inner, c.tokens[start].to, end.from))
	}
	return given, true
}

// part is a run of the piece's tokens, read as the piece is.
func (p piece) part(tokens []tok, from, to int) piece {
	p.tokens, p.from, p.to = tokens, from, to
	return p
}

// enclose puts braces where the call stood for one argument of the command before it, and now is more than one.
func (r *rewriter) enclose(e *emitter, name string, first, arguments int) {
	body := e.tokens[first:]
	before := e.tokens[:first]
	for len(before) > 0 && before[len(before)-1].kind == space {
		before = before[:len(before)-1]
	}
	if len(before) == 0 {
		return
	}
	previous := before[len(before)-1]
	script := (previous.is("^") || previous.is("_")) && oneCommand(body)
	argument := reads(before, r.arguments) > 0
	switch {
	case len(body) == 0 && !e.pending:
		if argument {
			e.raw("{}")
			e.skips = false
			e.add(tok{kind: open, text: "{"}, len(e.out)-2)
			e.add(tok{kind: shut, text: "}"}, len(e.out)-1)
		}
	case argument && arguments > 0:
		where := ""
		if r.siteFile != nil {
			where = fmt.Sprintf(" (%s:%d)", r.siteFile.name, r.site.line)
		}
		r.fail(name, `it stands without braces as the argument of another command`+where)
	case (script || argument) && units(body) > 1:
		e.pending = false // the space would stand before the brace
		e.group(first)
	case previous.kind == command && len(body) > 0 && (body[0].is("[") || body[0].is("*")):
		e.insert(first, "{}")
	}
}

// oneCommand reports tokens that are one command with its arguments: \mathbb{R}.
func oneCommand(tokens []written) bool {
	if len(tokens) < 2 || tokens[0].kind != command {
		return false
	}
	depth := 0
	for _, t := range tokens[1:] {
		switch t.kind {
		case open:
			depth++
		case shut:
			depth--
		default:
			if depth == 0 {
				return false
			}
		}
	}
	return true
}

// readers are commands whose meaning does not show that they read an argument.
var readers = strings.Fields("sqrt mathbf mathrm mathcal mathbb mathfrak mathsf mathit mathtt mathscr mathnormal boldsymbol bm text operatorname")

// accents read an argument once amsmath is loaded; TeX's own expand what follows until they find it.
var accents = strings.Fields("hat widehat check tilde widetilde acute grave dot ddot dddot ddddot breve bar vec mathring")

func (r *rewriter) arguments(name string) int {
	if slices.Contains(readers, name) || slices.Contains(accents, name) && r.truth.known["mathaccentV"] {
		return 1
	}
	return r.truth.Reads[name]
}

// left keeps the macros that the file still names, in code that runs, though their definitions would go.
func (r *rewriter) left(f *sourceFile) {
	cuts, dead := merged(r.cuts[f.name]), merged(f.dead)
	for _, t := range f.tokens {
		if t.kind == command && r.remove[t.text] && !r.partly[t.text] && r.sites[f.name][t.from] == "" && !within(cuts, t.from) && !within(dead, t.from) {
			r.fail(t.text, fmt.Sprintf("its name also stands where no use could be read (%s:%d)", f.name, t.line))
		}
	}
}

// merged are the ranges in order, those that overlap as one.
func merged(ranges [][2]int) [][2]int {
	var all [][2]int
	for _, part := range slices.SortedFunc(slices.Values(ranges), func(a, b [2]int) int { return cmp.Compare(a[0], b[0]) }) {
		if last := len(all) - 1; last >= 0 && part[0] <= all[last][1] {
			all[last][1] = max(all[last][1], part[1])
		} else {
			all = append(all, part)
		}
	}
	return all
}

// within reports a place in one of the merged ranges.
func within(ranges [][2]int, at int) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i][1] > at })
	return i < len(ranges) && ranges[i][0] <= at
}

// names in order.
func sorted[V any](of map[string]V) []string { return slices.Sorted(maps.Keys(of)) }
