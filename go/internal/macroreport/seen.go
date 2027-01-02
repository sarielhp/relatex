package macroreport

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Seen is what a build of the paper reported of the macros with several definitions: which one ran, and on which lines.
type Seen struct {
	asked []seenDefinition
	runs  map[string]map[string]map[int][]int // macro, file, line: the definitions that ran there
}

// seenDefinition is one definition of such a macro, known by its place.
type seenDefinition struct {
	macro, file string
	from        int
}

// AskDefinitions is the paper with a note at the start of the code of each definition of a macro that has several which differ; nil when it
// has none. TeX expands the note away, so the macro does what it did.
func AskDefinitions(project Project, truth Truth) (*Seen, map[string]string) {
	s := scanProject(&project, truth)
	a := judged(s, truth)
	seen := &Seen{runs: map[string]map[string]map[int][]int{}}
	notes := map[string][]sourceNote{}
	for _, m := range a.macros {
		if !a.worthAsking(m) {
			continue
		}
		for _, d := range m.Definitions {
			text := fmt.Sprintf(`\directlua{rlxseen(%d)}`, len(seen.asked))
			notes[d.File] = append(notes[d.File], sourceNote{lastGroup(s.files[d.File].source, d.from, d.to), text})
			seen.asked = append(seen.asked, seenDefinition{m.Name, d.File, d.from})
		}
	}
	if len(seen.asked) == 0 {
		return nil, nil
	}
	main := path.Clean(project.Main)
	notes[main] = append([]sourceNote{{0, strings.ReplaceAll(seenCode, "\n", " ")}}, notes[main]...)
	return seen, s.withNotes(notes)
}

// seenCode is the Lua function of the notes. It reports a definition once for each line, and a file by a number: TeX breaks long lines in its log.
// It stands in the paper, where %, #, ~ and \ are not plain characters, on one line: the lines of the paper keep their numbers.
const seenCode = `\directlua{local lines, files, count = {}, {}, 0
function rlxseen(definition)
local name, line = status.filename or "", tex.inputlineno
if files[name] == nil then
count = count + 1 files[name] = count
for at = 1, string.len(name), 12 do
local part = {string.byte(name, at, at + 11)}
texio.write_nl([[term and log]], [[rlx.file ]] .. count .. [[ ]] .. table.concat(part, [[-]]) .. [[.]])
end; end
local key = definition .. [[ ]] .. files[name] .. [[ ]] .. line
if lines[key] == nil then lines[key] = true texio.write_nl([[term and log]], [[rlx.seen ]] .. key .. [[.]]) end
end}`

// worthAsking reports a macro that stays only because several of its definitions may hold, and each of them can carry a note.
func (a *analysis) worthAsking(m *Macro) bool {
	if m.Kind != "command" || m.TokenUses > 0 || m.Hides || m.settled || len(m.Definitions) < 2 || !a.differ(m.Definitions) {
		return false
	}
	return !slices.ContainsFunc(m.Definitions, func(d Definition) bool {
		file := a.s.files[d.File]
		return d.form != formLaTeX && d.form != formDef || expands(d) || d.to <= d.from || file == nil || file.fixed() ||
			lastGroup(file.source, d.from, d.to) == 0
	})
}

// sourceNote is a text to put into a file at a place.
type sourceNote struct {
	at   int
	text string
}

// withNotes are the files with the notes in them.
func (s *scanner) withNotes(notes map[string][]sourceNote) map[string]string {
	files := map[string]string{}
	for name, all := range notes {
		slices.SortStableFunc(all, func(x, y sourceNote) int { return x.at - y.at })
		var out strings.Builder
		file, from := s.files[name], 0
		for _, next := range all {
			out.WriteString(file.source[from:next.at] + next.text)
			from = next.at
		}
		out.WriteString(file.source[from:])
		files[name] = file.ends(out.String())
	}
	return files
}

var (
	seenFile = regexp.MustCompile(`rlx\.file (\d+) ([\d-]+)\.`)
	seenRun  = regexp.MustCompile(`rlx\.seen (\d+) (\d+) (\d+)\.`)
)

// Answer reads the log of that build; main is the paper's main file, from whose folder LaTeX ran.
func (seen *Seen) Answer(log, main string) {
	files := map[string]string{}
	for _, found := range seenFile.FindAllStringSubmatch(log, -1) {
		for code := range strings.SplitSeq(found[2], "-") {
			if value, err := strconv.ParseUint(code, 10, 8); err == nil {
				files[found[1]] += string([]byte{byte(value)})
			}
		}
	}
	for _, found := range seenRun.FindAllStringSubmatch(log, -1) {
		definition, err := strconv.Atoi(found[1])
		line, failed := strconv.Atoi(found[3])
		if err != nil || failed != nil || definition >= len(seen.asked) {
			continue
		}
		name, file := seen.asked[definition].macro, path.Join(path.Dir(path.Clean(main)), files[found[2]])
		if seen.runs[name] == nil {
			seen.runs[name] = map[string]map[int][]int{}
		}
		if seen.runs[name][file] == nil {
			seen.runs[name][file] = map[int][]int{}
		}
		seen.runs[name][file][line] = append(seen.runs[name][file][line], definition)
	}
}

// usual is the definition of a macro that ran on the most lines of the paper's own files; -1 when none did.
func (seen *Seen) usual(name string, files map[string]*sourceFile) int {
	lines := map[int]int{}
	for file, ran := range seen.runs[name] {
		for _, definitions := range ran {
			for _, definition := range definitions {
				lines[definition] += one(files[file] != nil)
			}
		}
	}
	best := -1
	for _, definition := range slices.Sorted(maps.Keys(lines)) {
		if lines[definition] > 0 && (best < 0 || lines[definition] > lines[best]) {
			best = definition
		}
	}
	return best
}

// seenInUse takes the definition of a macro that LaTeX used, where it reported one.
func (a *analysis) seenInUse(m *Macro) {
	seen := a.s.project.Seen
	if seen == nil || !a.worthAsking(m) {
		return
	}
	usual := seen.usual(m.Name, a.s.files)
	if usual < 0 {
		return
	}
	for i, d := range m.Definitions {
		m.Definitions[i].InForce = "no"
		if d.File == seen.asked[usual].file && d.from == seen.asked[usual].from {
			m.Definitions[i].InForce, m.usual = "yes", usual+1
		}
	}
}

// certain reports that a use in the text, and everything around it that TeX may read as one argument, ran only the usual definition.
func (r *rewriter) certain(name string, file *sourceFile, t tok) bool {
	usual := r.usual[name]
	if usual == 0 {
		return true
	}
	if file == nil || r.inDefinition(file, t) {
		return false
	}
	ran := false
	for line := t.line; line <= file.argumentEnd(t); line++ {
		for _, definition := range r.s.project.Seen.runs[name][file.name][line] {
			if definition != usual-1 {
				return false
			}
			ran = true
		}
	}
	return ran
}

// argumentEnd is the last line of the outermost group, environment or formula around a token: TeX may read it whole, and then runs what is in it
// when it is at the end.
func (f *sourceFile) argumentEnd(t tok) int {
	if f.outer == nil {
		f.outer = outermost(f.tokens)
	}
	for _, part := range f.outer {
		if part.from <= t.from && t.from < part.to {
			return part.line
		}
	}
	return t.line
}

// outerPart is such a part of a file, with the line it ends on.
type outerPart struct{ from, to, line int }

// outermost finds them in a file's tokens.
func outermost(tokens []tok) []outerPart {
	parts := []outerPart{}
	var closers []string // what closes each part that is open
	start := 0
	c := &cursor{tokens: tokens}
	for !c.done() {
		t := c.next()
		opens, closes := brackets(c, t)
		if opens == "$" && slices.Contains(closers, "$") {
			opens, closes = "", "$"
		}
		if opens != "" {
			if len(closers) == 0 {
				start = t.from
			}
			closers = append(closers, opens)
			continue
		}
		at := lastIndex(closers, closes)
		if closes == "" || at < 0 {
			continue
		}
		if closers = closers[:at]; at == 0 {
			last := c.tokens[c.at-1]
			parts = append(parts, outerPart{start, max(last.to, t.to), cmp.Or(last.line, t.line)})
		}
	}
	return parts
}

// brackets says what closes the part that a token opens, or what it closes itself. The document is no part of its own.
func brackets(c *cursor, t tok) (opens, closes string) {
	switch {
	case t.kind == open:
		return "}", ""
	case t.kind == shut:
		return "", "}"
	case t.is("$"):
		return "$", ""
	case t.cmd("["):
		return `\]`, ""
	case t.cmd("("):
		return `\)`, ""
	case t.cmd("]"), t.cmd(")"):
		return "", `\` + t.text
	case t.cmd("begin"), t.cmd("end"):
		name := c.word()
		switch {
		case name == "document":
		case t.text == "begin":
			return "end " + name, ""
		default:
			return "", "end " + name
		}
	}
	return "", ""
}

func lastIndex(words []string, word string) int {
	for i, found := range slices.Backward(words) {
		if found == word {
			return i
		}
	}
	return -1
}
