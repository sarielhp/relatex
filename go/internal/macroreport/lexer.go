// Package macroreport is the source side of `relatex macros`: it reads a paper's own files, finds the macros they
// define and where they are used, joins that with what TeX said at \begin{document} and words the report. It depends
// on no converter package.
package macroreport

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// kind is what a token of a source file is.
type kind uint8

const (
	command  kind = iota // a control sequence; text is its name without the backslash
	open                 // {
	shut                 // }
	space                // white space as TeX sees it
	param                // # or #n
	char                 // any other character
	verbatim             // text TeX reads with other catcodes: never a definition or a use
)

type tok struct {
	kind kind
	text string
	line int
	// from and to are its place in the source (with \r\n read as \n); to is 0 for a token that no source wrote.
	from, to int
	at       bool // @ is a letter where it stands
}

func (t tok) is(text string) bool  { return t.kind == char && t.text == text }
func (t tok) cmd(name string) bool { return t.kind == command && t.text == name }

// skips reports a command behind which TeX skips spaces: a control word, and the control space.
func (t tok) skips() bool {
	return t.kind == command && (letterFirst(t.text, t.at) || t.text == " ")
}

func isLetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }
func starts(t tok) bool    { return t.kind == command && t.text != "" && isLetter(rune(t.text[0])) }
func isBlank(b byte) bool  { return b == ' ' || b == '\t' || b == '\r' }

// verbatimEnvironments are the environments whose content TeX does not read as code.
var verbatimEnvironments = map[string]bool{"verbatim": true, "verbatim*": true, "Verbatim": true, "Verbatim*": true,
	"BVerbatim": true, "LVerbatim": true, "lstlisting": true, "minted": true, "comment": true, "alltt": false,
	"filecontents": true, "filecontents*": true, "semiverbatim": false}

// lexer reads one file. letters are the characters that continue a control word besides a-z and A-Z.
type lexer struct {
	source   string
	at, line int
	at1      bool // @ is a letter
	expl     bool // _ and : are letters, spaces are ignored
	verbatim map[string]bool
	tokens   []tok
	mark     int // where the next token starts
	looked   int // where a ^^ notation was replaced while the name before it was read
	shift    int // how much longer the source was before its ^^ notations were replaced
}

// lex is the tokens of a file; style says that @ is a letter from the start (a package or class).
func lex(source string, style bool, extraVerbatim map[string]bool) []tok {
	l := &lexer{source: strings.ReplaceAll(source, "\r\n", "\n"), line: 1, at1: style, verbatim: extraVerbatim, looked: -1}
	for l.at < len(l.source) {
		l.step()
	}
	return l.tokens
}

// emit adds the token that ends at the reading place.
func (l *lexer) emit(k kind, text string) { l.put(k, text, l.line) }

func (l *lexer) put(k kind, text string, line int) { l.putTo(k, text, line, l.at+l.shift) }

// putTo adds a token that ends at a place of the source; the reading may already have looked at what follows.
func (l *lexer) putTo(k kind, text string, line, end int) {
	l.tokens = append(l.tokens, tok{kind: k, text: text, line: line, from: l.mark, to: end, at: l.at1})
	l.mark = end
}

// hats replaces TeX's ^^ notation at the reading place by the character it stands for.
func (l *lexer) hats() {
	for strings.HasPrefix(l.source[l.at:], "^^") && l.at+2 < len(l.source) {
		code, length, ok := longHatCode(l.source[l.at:])
		if !ok {
			code, length, ok = hatCode(l.source[l.at+2:])
			length += 2
		}
		if !ok {
			return
		}
		l.source = l.source[:l.at] + string(code) + l.source[l.at+length:]
		l.shift += length - len(string(code))
	}
}

// longHatCode is LuaTeX's ^^^^hhhh and ^^^^^^hhhhhh: the character and the length of the whole.
func longHatCode(source string) (code rune, length int, ok bool) {
	for _, carets := range []int{6, 4} {
		if len(source) < 2*carets || source[:carets] != strings.Repeat("^", carets) {
			continue
		}
		if value, err := strconv.ParseUint(source[carets:2*carets], 16, 32); err == nil {
			return visible(rune(value)), 2 * carets, true
		}
	}
	return 0, 0, false
}

// hatCode is the character written behind ^^ and how many bytes write it.
func hatCode(rest string) (code rune, length int, ok bool) {
	if len(rest) > 1 && isHex(rest[0]) && isHex(rest[1]) {
		if value, err := strconv.ParseUint(rest[:2], 16, 8); err == nil {
			return visible(rune(value)), 2, true
		}
	}
	code = rune(rest[0])
	if code >= 128 || code == '\n' {
		return 0, 0, false
	}
	return visible(code ^ 64), 1, true
}

// visible reads a control character as a space.
func visible(code rune) rune {
	if code < 32 {
		return ' '
	}
	return code
}

func isHex(b byte) bool { return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') }

func (l *lexer) step() {
	if l.at != l.looked { // else the last command's end is where this token starts
		l.mark = l.at + l.shift
	}
	l.hats()
	if l.at >= len(l.source) {
		return
	}
	c := l.source[l.at]
	switch {
	case c == '%':
		l.comment()
	case c == '\\':
		l.controlSequence()
	case c == '{':
		l.at++
		l.emit(open, "{")
	case c == '}':
		l.at++
		l.emit(shut, "}")
	case c == '#':
		l.parameter()
	case c == '\n' || isBlank(c):
		l.whitespace()
	default:
		r, size := utf8.DecodeRuneInString(l.source[l.at:])
		l.at += size
		l.emit(char, string(r))
	}
}

// comment drops the rest of the line, its end and the next line's indentation, as TeX does.
func (l *lexer) comment() {
	end := strings.IndexByte(l.source[l.at:], '\n')
	if end < 0 {
		l.at = len(l.source)
		return
	}
	l.at += end + 1
	l.line++
	for l.at < len(l.source) && isBlank(l.source[l.at]) {
		l.at++
	}
}

// whitespace is one space, or \par when it holds an empty line.
func (l *lexer) whitespace() {
	lines, first := 0, l.line
	for l.at < len(l.source) && (isBlank(l.source[l.at]) || l.source[l.at] == '\n') {
		if l.source[l.at] == '\n' {
			lines++
		}
		l.at++
	}
	l.line = first + lines
	atLineStart := len(l.tokens) == 0 || l.tokens[len(l.tokens)-1].line < first
	if lines >= 2 || (lines == 1 && atLineStart) {
		l.put(command, "par", first)
		return
	}
	if !l.expl {
		l.put(space, " ", first)
	}
}

func (l *lexer) parameter() {
	l.at++
	text := "#"
	if l.at < len(l.source) && l.source[l.at] >= '1' && l.source[l.at] <= '9' {
		text += l.source[l.at : l.at+1]
		l.at++
	}
	l.emit(param, text)
}

func (l *lexer) letter(r rune) bool {
	return isLetter(r) || (l.at1 && r == '@') || (l.expl && (r == '_' || r == ':')) || (r > 127 && unicode.IsLetter(r))
}

func (l *lexer) controlSequence() {
	l.at++
	if l.at >= len(l.source) {
		return
	}
	l.hats()
	r, size := utf8.DecodeRuneInString(l.source[l.at:])
	if !l.letter(r) {
		l.at += size
		name := string(r)
		if r == '\n' {
			l.line++
			name = " "
		}
		l.emit(command, name)
		return
	}
	start, end := l.at, l.at+l.shift
	for l.at < len(l.source) {
		l.hats()
		r, size = utf8.DecodeRuneInString(l.source[l.at:])
		if !l.letter(r) {
			break
		}
		l.at += size
		end = l.at + l.shift
	}
	name := l.source[start:l.at]
	if end != l.at+l.shift {
		l.looked = l.at
	}
	l.putTo(command, name, l.line, end)
	l.after(name)
}

// after changes the reading for the commands that change how the following text is read.
func (l *lexer) after(name string) {
	switch name {
	case "makeatletter":
		l.at1 = true
	case "makeatother":
		l.at1 = false
	case "ExplSyntaxOn":
		l.expl = true
	case "ExplSyntaxOff":
		l.expl = false
	case "verb":
		l.verb()
	case "lstinline", "lstinline*":
		l.inline(1)
	case "mintinline":
		l.inline(2)
	case "url", "path", "nolinkurl", "href":
		l.urlArgument()
	case "begin":
		l.environment()
	}
}

// verbatimUpTo emits the text up to the first occurrence of end, which it consumes.
func (l *lexer) verbatimUpTo(end string) {
	stop := strings.Index(l.source[l.at:], end)
	if stop < 0 {
		return
	}
	text := l.source[l.at : l.at+stop]
	l.at += stop + len(end)
	l.emit(verbatim, text)
	l.line += strings.Count(text, "\n")
}

func (l *lexer) skipStar() {
	if l.at < len(l.source) && l.source[l.at] == '*' {
		l.at++
	}
}

func (l *lexer) verb() {
	l.skipBlanks()
	l.skipStar()
	l.skipBlanks()
	if l.at >= len(l.source) || l.source[l.at] == '\n' {
		return
	}
	_, size := utf8.DecodeRuneInString(l.source[l.at:])
	delimiter := l.source[l.at : l.at+size]
	l.at += size
	l.verbatimUpTo(delimiter)
}

func (l *lexer) skipBlanks() {
	for l.at < len(l.source) && isBlank(l.source[l.at]) {
		l.at++
	}
}

// inline is \lstinline[options]{code} or \mintinline[options]{language}{code}; the code may stand between two
// equal characters.
func (l *lexer) inline(arguments int) {
	l.skipStar()
	l.skipBlanks()
	if l.at < len(l.source) && l.source[l.at] == '[' {
		l.at++
		l.verbatimUpTo("]")
	}
	if arguments == 2 && l.at < len(l.source) && l.source[l.at] == '{' {
		l.at++
		l.verbatimUpTo("}")
	}
	l.skipBlanks()
	if l.at >= len(l.source) {
		return
	}
	_, size := utf8.DecodeRuneInString(l.source[l.at:])
	delimiter := l.source[l.at : l.at+size]
	l.at += size
	if delimiter == "{" {
		delimiter = "}"
	}
	l.verbatimUpTo(delimiter)
}

// urlArgument keeps a %, # or _ inside the address from being read as TeX.
func (l *lexer) urlArgument() {
	if l.at >= len(l.source) || l.source[l.at] != '{' {
		return
	}
	depth, end := 0, l.at
	for ; end < len(l.source) && l.source[end] != '\n'; end++ {
		switch l.source[end] {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth == 0 {
			break
		}
	}
	address := l.source[l.at+1 : end]
	// With a parameter it is the code of a macro, whose calls give the address.
	if depth != 0 || strings.Contains(address, "\\") || parameterMark.MatchString(address) && !strings.Contains(address, "%") {
		return
	}
	l.at++
	l.emit(open, "{")
	l.at = end
	l.emit(verbatim, address)
	l.at++
	l.emit(shut, "}")
}

// environment skips the content of a verbatim environment that just began.
func (l *lexer) environment() {
	rest := l.source[l.at:]
	if !strings.HasPrefix(rest, "{") {
		return
	}
	end := strings.IndexByte(rest, '}')
	if end < 0 {
		return
	}
	name := rest[1:end]
	if !verbatimEnvironments[name] && !l.verbatim[name] {
		return
	}
	l.at++
	l.emit(open, "{")
	for _, r := range name {
		l.at += len(string(r))
		l.emit(char, string(r))
	}
	l.at++
	l.emit(shut, "}")
	closing := "\\end{" + name + "}"
	stop := strings.Index(l.source[l.at:], closing)
	if stop < 0 {
		stop = len(l.source) - l.at
	}
	text := l.source[l.at : l.at+stop]
	l.at += stop
	l.emit(verbatim, text)
	l.line += strings.Count(text, "\n")
}

// text is the tokens as source text again, without comments and the spaces around them: for names.
func text(tokens []tok) string { return strings.TrimSpace(raw(tokens)) }

// raw is the tokens as source text again, without comments, with every space TeX keeps.
func raw(tokens []tok) string {
	var out strings.Builder
	for i, t := range tokens {
		switch t.kind {
		case command:
			out.WriteString("\\" + t.text)
			if starts(t) && i+1 < len(tokens) && tokens[i+1].kind == char && isLetter([]rune(tokens[i+1].text)[0]) {
				out.WriteByte(' ')
			}
		default:
			out.WriteString(t.text)
		}
	}
	return out.String()
}
