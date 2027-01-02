package macroreport

import (
	"slices"
	"strings"
)

// place is where the tokens of a piece end up: behind them comes what follows there.
type place struct {
	piece piece
	at    int // the next token of the piece
	up    *place
}

// ahead is the token TeX finds behind the reading place, before it expands anything: the one of the call, of an argument, or of what
// stands behind the call. known is false where the source does not say, as at the end of the code of a macro that stays.
func (r *rewriter) ahead(p piece, at int, skipSpaces bool) (next tok, direct, known bool) {
	here := &place{piece: p, at: at, up: p.up}
	for here != nil {
		if r.steps++; r.steps > r.most { // empty arguments in empty arguments double the way each time
			return tok{}, false, false
		}
		if here.at >= len(here.piece.tokens) {
			here = here.up
			continue
		}
		t := here.piece.tokens[here.at]
		skipped := here.at > 0 && here.piece.tokens[here.at-1].skips()
		here = &place{piece: here.piece, at: here.at + 1, up: here.up}
		switch {
		case t.kind == space && (skipSpaces || skipped):
		case t.kind == param && here.piece.call && len(t.text) == 2:
			if number := int(t.text[1] - '0'); number <= len(here.piece.given) {
				here = &place{piece: here.piece.given[number-1], up: here}
			}
		case t.kind == param:
			return t, false, false
		case (t.kind == shut || t.is("]")) && r.inDefinition(here.piece.file, t):
			return t, false, false // what stands behind the calls of that macro, or where its default goes, is not known
		default:
			return t, samePiece(here.piece, p), true
		}
	}
	return tok{}, false, false
}

func samePiece(a, b piece) bool {
	return len(a.tokens) == len(b.tokens) && len(a.tokens) > 0 && &a.tokens[0] == &b.tokens[0]
}

// inDefinition reports a token inside the code of a definition.
func (r *rewriter) inDefinition(f *sourceFile, t tok) bool {
	if r.defined == nil {
		r.defined = map[string][][2]int{}
		for _, d := range r.s.defs {
			if d.to > d.from {
				r.defined[d.File] = append(r.defined[d.File], [2]int{d.from, d.to})
			}
		}
		for name, ranges := range r.defined {
			r.defined[name] = merged(ranges)
		}
	}
	return f != nil && within(r.defined[f.name], t.from)
}

// optionalGiven reads the optional argument of a call, or takes its default.
func (r *rewriter) optionalGiven(p piece, c *cursor, d *Definition) (piece, bool) {
	next, direct, known := r.ahead(p, c.at, true)
	switch {
	case !known:
		return piece{}, false
	case !next.is("["):
		return piece{tokens: d.preset, file: r.s.files[d.File], call: true, at: p.at, inside: append(slices.Clone(p.inside), d.Name)}, true
	case !direct:
		return piece{}, false // it comes from another macro's argument
	}
	start := c.at
	value, ok := c.optional()
	if !ok || len(value) == 0 && c.at <= start {
		return piece{}, false
	}
	end := c.tokens[c.at-1]
	if inner, bare, last := ungrouped(value); last > 0 {
		return p.part(inner, bare, last), true
	}
	from := end.from
	if len(value) > 0 {
		from = c.tokens[c.at-len(value)-2].to
	}
	return p.part(value, from, end.from), true
}

// ungrouped is an optional argument without the braces around the whole of it, which TeX takes off, and the places between them.
func ungrouped(value []tok) (inner []tok, from, to int) {
	if len(value) < 2 || value[0].kind != open || value[len(value)-1].kind != shut {
		return value, 0, 0
	}
	group := &cursor{tokens: value}
	if inner = group.group(); !group.done() {
		return value, 0, 0
	}
	return inner, value[0].to, value[len(value)-1].from
}

// xspaceExceptions is the name under which the package keeps what gets no space before it.
const xspaceExceptions = "@xspace@exceptions@tlp"

const usualExceptions = `,.'/?;:!~-)\ \/\bgroup\egroup\@sptoken\space\@xobeysp\footnote\footnotemark`

// xspace writes what \xspace at the end of a macro's code comes to: a space, or nothing. Where that cannot be told, \xspace stays.
func (r *rewriter) xspace(e *emitter, p piece, c *cursor, t tok) {
	next, _, known := r.ahead(p, c.at, false)
	if known && next.kind == shut && !e.math() && e.inArgument() {
		r.closer, known = true, !r.careful
	}
	switch wanted, sure := r.wantsSpace(next, 0); {
	case !known || !sure:
		e.put(t, `\xspace`)
	case wanted && !e.math():
		e.pending = true
	}
}

// wantsSpace follows \xspace: no space before the exceptions, one before all else. It expands a macro it finds.
func (r *rewriter) wantsSpace(next tok, depth int) (wanted, sure bool) {
	if r.exceptions == nil {
		list := meaningBody(r.truth.Names[xspaceExceptions])
		if list == "" {
			list = usualExceptions
		}
		r.exceptions = map[string]bool{}
		for _, t := range lex(list, true, nil) {
			r.exceptions[string(rune('0'+t.kind))+t.text] = true
		}
	}
	switch next.kind {
	case space, open, shut:
		return false, true
	case verbatim, param:
		return false, false
	}
	if next.is("]") { // it goes with the brackets of an argument, and something else follows
		return false, false
	}
	switch next.kind {
	case char:
		return !r.exceptions[string(rune('0'+char))+next.text], true
	}
	if r.exceptions[string(rune('0'+command))+next.text] {
		return false, true
	}
	if slices.Contains([]string{"fi", "else", "or", "expandafter", "csname", "empty", "@empty", "noexpand", "unexpanded", "romannumeral", "number", "the"}, next.text) || depth > 5 {
		return false, false
	}
	index, own := r.s.latest[next.text]
	if !own {
		return true, true
	}
	switch d := r.s.defs[index]; {
	case d.By == `\DeclareRobustCommand` || d.Optional || d.form == formDocument:
		return true, true // it begins with something that TeX does not expand
	case (d.form == formLaTeX || d.form == formDef || d.form == formLet) && len(d.code) > 0:
		return r.wantsSpace(d.code[0], depth+1)
	}
	return false, false
}

// easy reports a macro beyond the plain ones that can be written out: with an optional argument of LaTeX's kind, or with \xspace.
func easy(m *Macro) bool {
	for _, cause := range m.Causes {
		if cause != `\xspace` && (cause != "optional argument" || m.form != formLaTeX || !exactArguments(m.Definition)) {
			return false
		}
	}
	return m.Grade == Grades[gradeOptional] || m.Grade == Grades[gradeReadsAhead] && strings.Join(m.Causes, "") != ""
}
