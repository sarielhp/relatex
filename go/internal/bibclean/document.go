package bibclean

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// DocumentMacros contains literal text definitions from the author's recorded TeX inputs.
// The .bib preamble and the cleaner's built-in commands take precedence.
type DocumentMacros map[string]string

// ReadDocumentMacros resolves recorder INPUTs against the archived sources. The recorder's
// PWD can be the working directory of an earlier build; only the archived copy is read.
func ReadDocumentMacros(recorder, sources, mainDir string) DocumentMacros {
	data, err := os.ReadFile(recorder)
	if err != nil {
		return nil
	}
	root, err := os.OpenRoot(sources)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	seen := map[string]bool{}
	defs := DocumentMacros{}
	pwd := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if dir, ok := strings.CutPrefix(line, "PWD "); ok {
			pwd = dir
			continue
		}
		file, input := strings.CutPrefix(line, "INPUT ")
		if !input {
			continue
		}
		name := recordedSource(sources, mainDir, pwd, file)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if source, readErr := root.ReadFile(name); readErr == nil {
			defs.addSource(string(source))
		}
	}
	maps.DeleteFunc(defs, func(_, body string) bool { return body == "" })
	return defs
}

func recordedSource(sources, mainDir, pwd, file string) string {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".tex", ".sty", ".cls":
	default:
		return ""
	}
	if filepath.IsAbs(file) {
		if name, err := filepath.Rel(sources, file); err == nil && filepath.IsLocal(name) {
			return name
		}
		relative, err := filepath.Rel(pwd, file)
		if err != nil {
			return ""
		}
		file = relative
	}
	name := filepath.Join(mainDir, file)
	if !filepath.IsLocal(name) {
		return ""
	}
	return name
}

// A source body may contain ordinary text, accents and a final xspace. In particular it
// cannot call another user command, inject markup or route an expression through math mode.
const accent = `\\(?:['\x60"^~=.](?:\pL|\{\pL\})|[uvHckrbd](?: \pL|\{\pL\}))`

var plainBody = regexp.MustCompile(`^(?:[\pL\pM\pN .,;:!?()/'-]|` + accent + `|\{` + accent + `\})+(?:\\xspace)?$`)

// Match \verb before the general control word so @ can open its literal.
var sourceTokens = regexp.MustCompile(`\\(?:verb\b|[A-Za-z@]+|.)|(?:%[^\n]*(?:\n[ \t]*|$))+`)
var sourceWhitespace = regexp.MustCompile(`[ \t\r\n]+`)

func (d DocumentMacros) addSource(source string) {
	local := DocumentMacros{}
	local.scanSource(source)
	// Recorder INPUT order does not locate a nested input between definitions in its caller.
	for name, body := range local {
		if earlier, exists := d[name]; exists && earlier != body {
			body = ""
		}
		d[name] = body
	}
}

// Comments join text across lines but never extend the preceding control word.
// Consume a verb literal and escaped control symbols before looking for the next comment.
func stripSourceComments(source string) string {
	var out strings.Builder
	start, wordEnd := 0, -1
	for pos := 0; pos < len(source); {
		match := sourceTokens.FindStringIndex(source[pos:])
		if match == nil {
			break
		}
		at := pos + match[0]
		pos += match[1]
		switch {
		case source[at] == '%':
			out.WriteString(source[start:at])
			if at == wordEnd && pos < len(source) && (isASCIIAlpha(source[pos]) || source[pos] == '@') {
				out.WriteByte(' ')
			}
			start = pos
		case source[at:pos] == `\verb`:
			pos = verbEnd(source, pos)
		case isASCIIAlpha(source[at+1]) || source[at+1] == '@':
			wordEnd = pos
		}
	}
	if start == 0 {
		return source
	}
	out.WriteString(source[start:])
	return out.String()
}

func (d DocumentMacros) scanSource(source string) {
	source = stripSourceComments(source)
	depth, groups, conditional := 0, 0, 0
	for pos := 0; pos < len(source); {
		ch := source[pos]
		pos++
		switch ch {
		case '{':
			depth++
		case '}':
			depth = max(0, depth-1)
		}
		if ch != '\\' {
			continue
		}
		cmd := readAlphaWord(source, &pos)
		if cmd == "" {
			pos = min(pos+1, len(source))
			continue
		}
		if cmd == "verb" {
			pos = verbEnd(source, pos)
			continue
		}
		if depth != 0 {
			continue
		}
		var stop bool
		pos, groups, conditional, stop = d.scanCommand(source, pos, groups, conditional, cmd)
		if stop {
			return
		}
	}
}

// scanCommand handles one command outside braces; stop ends the scan (the document began or \endinput ran).
func (d DocumentMacros) scanCommand(source string, pos, groups, conditional int, cmd string) (int, int, int, bool) {
	switch {
	case cmd == "begingroup" || cmd == "bgroup":
		return pos, groups + 1, conditional, false
	case cmd == "endgroup" || cmd == "egroup":
		return pos, max(0, groups-1), conditional, false
	case groups != 0:
		return pos, groups, conditional, false
	case conditional == 0 && cmd == "endinput":
		return pos, groups, conditional, true
	case conditional == 0 && cmd == "begin":
		skipSpaces(source, &pos)
		name, ok := readBalancedBraces(source, &pos)
		if ok && name == "document" {
			return pos, groups, conditional, true
		}
		if ok {
			pos = environmentEnd(source, pos, name)
		}
		return pos, groups, conditional, false
	case cmd == "newif":
		skipSpaces(source, &pos)
		readMacroTarget(source, &pos)
		return pos, groups, conditional, false
	case strings.HasPrefix(cmd, "if"):
		return pos, groups, conditional + 1, false
	case cmd == "fi":
		return pos, groups, max(0, conditional-1), false
	default:
		d.readDefinition(source, cmd, &pos, conditional == 0)
		return pos, groups, conditional, false
	}
}

// Skip complete environments as units. Literal bodies can contain unmatched braces,
// \endinput and examples of \begin; only their own end marker closes them.
var environmentToken = regexp.MustCompile(`\\(?:begin|end)\s*\{([^{}]+)\}|\\.`)

func environmentEnd(source string, pos int, name string) int {
	depth := 1
	literal := name == "filecontents" || name == "filecontents*" || name == "verbatim" || name == "verbatim*"
	for pos < len(source) {
		match := environmentToken.FindStringSubmatchIndex(source[pos:])
		if match == nil {
			break
		}
		token := source[pos:]
		pos += match[1]
		if match[2] < 0 || token[match[2]:match[3]] != name {
			continue
		}
		if strings.HasPrefix(token[match[0]:], `\begin`) {
			if !literal {
				depth++
			}
			continue
		}
		depth--
		if depth == 0 {
			return pos
		}
	}
	return len(source)
}

func verbEnd(source string, pos int) int {
	if pos < len(source) && source[pos] == '*' {
		pos++
	}
	if pos == len(source) || source[pos] == '\n' {
		return pos
	}
	delimiter, size := utf8.DecodeRuneInString(source[pos:])
	body := pos + size
	end := strings.IndexAny(source[body:], string(delimiter)+"\n")
	if end < 0 {
		return len(source)
	}
	_, size = utf8.DecodeRuneInString(source[body+end:])
	return body + end + size
}

func (d DocumentMacros) readDefinition(source, cmd string, pos *int, unconditional bool) {
	var def preambleMacro
	var ok bool
	switch cmd {
	case "let":
		skipSpaces(source, pos)
		if name, named := readMacroTarget(source, pos); named {
			d[name] = ""
		}
		return
	case "newcommand", "providecommand", "renewcommand", "DeclareRobustCommand":
		def, ok = parseLaTeXMacroDef(source, pos)
	case "def", "gdef", "edef", "xdef":
		def, ok = parseTeXDef(source, pos)
	default:
		return
	}
	if !ok {
		return
	}
	earlier, exists := d[def.name]
	if cmd == "providecommand" && exists {
		return
	}
	body := sourceWhitespace.ReplaceAllString(def.body, " ")
	// Conflicting or unsupported definitions leave the command to the normal unknown-command path.
	if !unconditional || def.hasArgs || cmd == "edef" || cmd == "xdef" || cmd == "gdef" || !plainBody.MatchString(body) {
		d[def.name] = ""
		return
	}
	if cmd == "newcommand" && exists && earlier != body {
		d[def.name] = ""
		return
	}
	d[def.name] = body
}

// Leave xspace pending so cleanSequence expands the following command exactly once,
// with the same precedence, recursion guard and math route as any other command.
func (c *textCleaner) expandDocumentText(src, body string, pos *int) []textPiece {
	body, xspace := strings.CutSuffix(body, `\xspace`)
	skipSpaces(src, pos)
	pieces := c.cleanSequence(body)
	if xspace {
		pieces = append(pieces, textPiece{xspace: true})
	}
	return pieces
}

func resolveXspace(pieces []textPiece, next string) []textPiece {
	last := len(pieces) - 1
	if last < 0 || !pieces[last].xspace {
		return pieces
	}
	first, _ := utf8.DecodeRuneInString(next)
	if next == "" || strings.ContainsRune(",.'/?;:!~-){} ’–—", first) || strings.HasPrefix(next, `\\'`) {
		return pieces[:last]
	}
	pieces[last] = textPiece{text: " "}
	return pieces
}
