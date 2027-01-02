package macroreport

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// emitter writes tokens as source text that TeX reads as the same tokens again. It follows what it has written: where a
// space would be skipped, where a letter would join a command's name, and where the text is surely a formula.
type emitter struct {
	out     []byte
	tokens  []written
	word    bool // a control word was written and nothing behind it: a letter would join it
	skips   bool // TeX skips spaces here
	early   bool // the preamble, where a space prints nothing
	pending bool // a space belongs here that no source wrote; the next one in the source will do
	levels  []level
	opens   []int // the places of the open braces among the tokens
	entered *bool // what the next group is, when the command before it says so: a formula or not
}

// written is a token of the output and the place where its text starts.
type written struct {
	tok
	start int
	back  int // for a closing brace: how many tokens before it the opening one is
}

// level is an open group: whether it is a formula, and how a $ began one.
type level struct {
	math    bool
	dollars int
}

func newEmitter() *emitter { return &emitter{levels: []level{{}}} }

func (e *emitter) math() bool { return e.levels[len(e.levels)-1].math }

// letterFirst reports text that would continue a control word's name.
func letterFirst(text string, at bool) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return (&lexer{at1: at}).letter(r)
}

// put writes a token that is not a space as text.
func (e *emitter) put(t tok, text string) {
	if blank(text) { // its line end is the space
		e.pending = false
	}
	e.flush()
	if blank(text) { // an empty line, which is \par
		e.raw(text)
		e.skips = false
		e.add(t, len(e.out))
		return
	}
	first := text
	if t.kind == char { // its source may be the ^^ notation
		first = t.text
	}
	if e.word && letterFirst(first, t.at) {
		e.out = append(e.out, ' ')
	}
	e.add(t, len(e.out))
	e.out = append(e.out, text...)
	e.word = t.kind == command && letterFirst(t.text, t.at)
	e.skips = t.skips()
	e.follow(t)
}

// add notes a token whose text starts at a place.
func (e *emitter) add(t tok, start int) {
	back := 0
	switch {
	case t.kind == open:
		e.opens = append(e.opens, len(e.tokens))
	case t.kind == shut && len(e.opens) > 0:
		back = len(e.tokens) - e.opens[len(e.opens)-1]
		e.opens = e.opens[:len(e.opens)-1]
	}
	e.tokens = append(e.tokens, written{t, start, back})
}

// verbatimReaders read their argument character by character: two spaces or a line end there are not the one space TeX had.
var verbatimReaders = strings.Fields("index glossary sindex url nolinkurl path")

// inVerbatim reports a place in the argument of such a command.
func (e *emitter) inVerbatim() bool {
	return slices.ContainsFunc(e.opens, func(at int) bool {
		return at > 0 && e.tokens[at-1].kind == command && slices.Contains(verbatimReaders, e.tokens[at-1].text)
	})
}

// fontCommands end their argument with \check@icr, before which \xspace gives no space.
var fontCommands = strings.Fields("emph textbf textit textsl textsc texttt textsf textrm textmd textup textnormal")

// inArgument reports a place in the argument of a command that may print something directly behind it: there, \xspace sees that command's
// code and not the closing brace.
func (e *emitter) inArgument() bool {
	if len(e.opens) == 0 {
		return false
	}
	before := e.tokens[:e.opens[len(e.opens)-1]]
	for len(before) > 0 && before[len(before)-1].kind == space {
		before = before[:len(before)-1]
	}
	if len(before) == 0 {
		return false
	}
	last := before[len(before)-1]
	return last.kind == shut || last.is("]") || last.kind == command && !slices.Contains(fontCommands, last.text)
}

// group puts braces around the tokens from one on.
func (e *emitter) group(first int) {
	e.insert(first, "{")
	e.out = append(e.out, '}')
	e.word, e.skips = false, false
	e.tokens = slices.Insert(e.tokens, first, written{tok{kind: open, text: "{"}, e.tokens[first].start - 1, 0})
	e.tokens = append(e.tokens, written{tok{kind: shut, text: "}"}, len(e.out) - 1, len(e.tokens) - first})
}

// raw writes text that is no token: a comment, or what the source had between two tokens.
func (e *emitter) raw(text string) {
	if text != "" {
		if strings.Contains(text, "%") {
			e.flush()
		}
		e.out = append(e.out, text...)
		e.word = false
	}
}

func blank(text string) bool { return strings.TrimLeft(text, " \t\r\n") == "" && text != "" }

var onlyBraces = regexp.MustCompile(`^%[%{} \t]*\n[ \t]*`)

// tidy leaves out a comment without words that stood behind something which is gone, and is now alone on its line.
func (e *emitter) tidy(text string, f *sourceFile, at int) string {
	found := onlyBraces.FindString(text)
	before := strings.TrimRight(f.source[strings.LastIndexByte(f.source[:at], '\n')+1:at], " \t")
	if found == "" || before == "" || !e.lineEmpty() && len(e.out) > 0 {
		return text
	}
	return text[len(found):]
}

// flush writes the pending space.
func (e *emitter) flush() {
	if e.pending {
		e.space(" ", true)
	}
}

// space writes a space that TeX keeps (kept) or skips in the source, so that it does the same with it here.
func (e *emitter) space(text string, kept bool) {
	line := strings.Contains(text, "\n")
	kept, e.pending = kept || e.pending, false
	switch {
	case e.early && len(e.levels) == 1:
	case kept && !e.math() && (e.skips || e.afterSpace() || e.lineEmpty()):
		e.raw("{}")
		e.skips = false
	case !kept && !e.skips && !e.math():
		if !line {
			return
		}
		e.out = append(e.out, '%')
		text = text[strings.IndexByte(text, '\n'):]
	}
	if line && e.lineEmpty() {
		text = text[strings.IndexByte(text, '\n')+1:]
	}
	e.raw(text)
	if kept {
		e.add(tok{kind: space, text: " "}, len(e.out))
	}
}

// afterSpace reports that a space was written last: TeX keeps both, but the source would show one.
func (e *emitter) afterSpace() bool {
	return len(e.tokens) > 0 && e.tokens[len(e.tokens)-1].kind == space
}

// lineEmpty reports that a line end was written last, but for blanks: another one would make an empty line.
func (e *emitter) lineEmpty() bool {
	line := strings.TrimRight(string(e.out[max(0, len(e.out)-200):]), " \t")
	return strings.HasSuffix(line, "\n")
}

// mathEnvironments hold a formula; those inside one (cases, aligned) change nothing.
var mathEnvironments = strings.Fields("equation align gather multline flalign alignat xalignat eqnarray displaymath math dmath")

// textCommands read an argument as text, in a formula too.
var textCommands = strings.Fields(`text mbox hbox fbox makebox parbox textrm textbf textit textsf texttt textsc textnormal emph intertext
shortintertext footnote caption label ref eqref cite tag`)

// follow keeps track of formulas.
func (e *emitter) follow(t tok) {
	top := &e.levels[len(e.levels)-1]
	entered := e.entered
	e.entered = nil
	switch {
	case t.kind == open:
		inside := level{math: top.math}
		if entered != nil {
			inside.math = *entered
		}
		e.levels = append(e.levels, inside)
	case t.kind == shut && len(e.levels) > 1:
		e.levels = e.levels[:len(e.levels)-1]
		e.environment()
	case t.is("$"):
		e.dollar(top)
	case t.cmd("[") || t.cmd("("):
		top.math = true
	case t.cmd("]") || t.cmd(")"):
		top.math = false
	case t.cmd("ensuremath"):
		e.entered = new(true)
	case t.kind == command && slices.Contains(textCommands, t.text):
		e.entered = new(false)
	}
}

// dollar is one $: the second of $$ changes nothing.
func (e *emitter) dollar(top *level) {
	second := len(e.tokens) > 1 && e.tokens[len(e.tokens)-2].is("$")
	switch {
	case second && top.dollars == 1:
		top.dollars = 2
	case second && top.dollars == 0:
	case top.dollars > 0:
		top.dollars, top.math = 0, false
	default:
		top.dollars, top.math = 1, true
	}
}

// environment follows \begin{x} and \end{x}, whose closing brace was just written.
func (e *emitter) environment() {
	at := len(e.tokens) - 2
	name := ""
	for ; at > 0 && e.tokens[at].kind == char && len(name) < 20; at-- {
		name = e.tokens[at].text + name
	}
	if at < 1 || e.tokens[at].kind != open || !slices.Contains(mathEnvironments, strings.TrimSuffix(name, "*")) {
		return
	}
	switch before := e.tokens[at-1]; {
	case before.cmd("begin"):
		e.levels[len(e.levels)-1].math = true
	case before.cmd("end"):
		e.levels[len(e.levels)-1].math = false
	}
}

// insert puts text before the token at index.
func (e *emitter) insert(index int, text string) {
	start := e.tokens[index].start
	e.out = slices.Insert(e.out, start, []byte(text)...)
	for i := index; i < len(e.tokens); i++ {
		e.tokens[i].start += len(text)
	}
}

// units are the arguments TeX would read from the tokens: a group or a single token each.
func units(tokens []written) int {
	count, depth := 0, 0
	for _, t := range tokens {
		switch {
		case t.kind == open:
			depth++
			continue
		case t.kind == shut:
			depth--
		case t.kind == space && depth == 0:
			continue
		}
		if depth == 0 {
			count++
		}
	}
	return count
}

// reads returns how many arguments the command at the end of the tokens, or before the arguments there, still reads. As for TeX, an
// argument is a group or one token, which can be a command too.
func reads(tokens []written, arguments func(string) int) int {
	given := 0
	for i := len(tokens) - 1; i >= 0 && given < 9; i-- {
		switch t := tokens[i]; {
		case t.kind == space:
			continue
		case t.kind == open || t.cmd("par"): // an argument goes over no paragraph
			return 0
		case t.kind == shut:
			if t.back == 0 {
				return 0
			}
			i -= t.back
		case t.is("]"):
			if before := optionalStart(tokens, i); before >= 0 {
				return max(0, arguments(tokens[before].text)-given)
			}
		case t.kind == command:
			if more := arguments(t.text) - given; more > 0 {
				return more
			}
		}
		given++
	}
	return 0
}

// optionalStart is the command whose optional argument ends at a "]", or -1.
func optionalStart(tokens []written, end int) int {
	for i := end - 1; i > 0 && end-i < 200; i-- {
		switch t := tokens[i]; {
		case t.kind == shut:
			i -= t.back
		case t.kind == open:
			return -1
		case t.is("["):
			if tokens[i-1].kind == command {
				return i - 1
			}
			return -1
		}
	}
	return -1
}
