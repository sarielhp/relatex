package macroreport

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Clean writes the paper's files without its plain macros: each use gives way to what the macro stands for, and the
// definitions of those and of the macros nothing uses go. Everything else stays as written. keep names macros that
// stay, with the reason.
func Clean(project Project, truth Truth, keep map[string]string) Rewritten {
	s := scanProject(&project, truth)
	a := judged(s, truth)
	kept := maps.Clone(keep)
	if kept == nil {
		kept = map[string]string{}
	}
	careful := kept[Careful] != ""
	delete(kept, Careful)
	partly := map[string]bool{} // macros with uses that stay
	for {
		r := a.rewriter(kept, careful, partly)
		result := r.run()
		again := false
		for name := range r.stayed {
			again = again || !partly[name]
			partly[name] = true
		}
		if len(r.failed) == 0 && !again {
			result.Kept, result.Uses, result.Suspects = kept, a.uses(kept), a.suspects(r)
			for name, uses := range r.stayed {
				kept[name] = "at these places another of its definitions may hold"
				result.Uses[name] = len(uses)
			}
			return result
		}
		maps.Copy(kept, r.failed)
	}
}

// uses counts the places that name the macros.
func (a *analysis) uses(kept map[string]string) map[string]int {
	uses := map[string]int{}
	for _, m := range a.macros {
		if kept[m.Name] != "" {
			uses[m.Name] += m.TextUses + m.MacroUses
		}
	}
	return uses
}

// rewriter chooses the macros to write out and to remove; what it leaves it adds to kept.
func (a *analysis) rewriter(kept map[string]string, careful bool, partly map[string]bool) *rewriter {
	r := &rewriter{s: a.s, truth: a.truth, bodies: map[string]*Definition{}, remove: map[string]bool{}, sites: map[string]map[int]string{},
		cuts: map[string][][2]int{}, places: map[string]map[string]bool{}, failed: map[string]string{}, careful: careful,
		usual: map[string]int{}, stayed: map[string]map[string]bool{}, partly: partly}
	blocked := a.blocked()
	for _, m := range a.macros {
		if m.Style || m.Kind == "switch" || m.Kind == "declaration" || a.localSetting(m) || kept[m.Name] != "" {
			continue
		}
		why := cmpOr(a.stays(m), blocked[m.Name])
		switch {
		case m.Unused && blocked[m.Name] != "":
			kept[m.Name] = blocked[m.Name]
			continue
		case m.Unused && slices.ContainsFunc(m.Definitions, frees):
			kept[m.Name] = "its name is made free, perhaps for a package that defines it"
			continue
		case m.Unused && a.removable(m):
			r.remove[m.Name] = true
		case m.Unused:
			kept[m.Name] = "nothing uses it, but its definition has no place of its own"
			continue
		case why != "":
			kept[m.Name] = why
			continue
		default:
			r.remove[m.Name], r.bodies[m.Name], r.usual[m.Name] = true, &m.Definition, m.usual
		}
		if !partly[m.Name] {
			r.cut(m)
		}
	}
	for _, use := range a.s.uses {
		if use.to == 0 || r.bodies[use.Name] == nil {
			continue
		}
		if r.sites[use.File] == nil {
			r.sites[use.File] = map[int]string{}
		}
		r.sites[use.File][use.from] = use.Name
	}
	return r
}

// frees reports \let\x\undefined, after which a package can define \x with \newcommand.
func frees(d Definition) bool {
	return d.form == formLet && len(d.code) == 1 && (d.code[0].cmd("undefined") || d.code[0].cmd("@undefined") || d.code[0].cmd("relax"))
}

// removable reports a macro all of whose definitions can be taken out of the paper's own files.
func (a *analysis) removable(m *Macro) bool {
	return !slices.ContainsFunc(m.Definitions, func(d Definition) bool {
		return d.Inside != "" || d.to == 0 || d.from >= d.to || a.s.files[d.File] == nil || a.s.files[d.File].fixed()
	})
}

// blocked are the names used where a use cannot be written out, and where.
func (a *analysis) blocked() map[string]string {
	blocked := map[string]string{}
	for _, use := range a.s.uses {
		if file := a.s.files[use.File]; !use.Token && (use.to == 0 || file == nil || file.fixed()) {
			name := strings.TrimPrefix(use.Name, "env:")
			blocked[name] = fmt.Sprintf("it is also used where it cannot be replaced (%s)", use.File)
		}
	}
	for _, m := range a.macros {
		for _, open := range a.s.doubts {
			if open.pattern != nil && !open.pattern.MatchString("?") && open.pattern.MatchString(m.Name) { // one that fits any name says nothing
				blocked[m.Name] = cmpOr(blocked[m.Name], "it may also be used by another way: "+open.reason)
			}
		}
	}
	for name, file := range a.s.files {
		if !file.mixed {
			continue
		}
		for _, t := range append(lex(file.source, true, nil), lex(file.source, false, nil)...) {
			if t.kind == command && a.byKey[t.text] != nil {
				blocked[t.text] = cmpOr(blocked[t.text], "it is used in a file that cannot be changed ("+name+")")
			}
		}
	}
	a.elsewhere(blocked)
	a.otherFiles(blocked)
	return blocked
}

// elsewhere blocks the names used in files that LaTeX did not read and that another version of the paper, or another computer, may.
func (a *analysis) elsewhere(blocked map[string]string) {
	for name, tokens := range a.s.unreadFiles() {
		if !a.s.needed(name) {
			continue
		}
		for _, t := range tokens {
			if t.kind == command && a.byKey[t.text] != nil {
				blocked[t.text] = cmpOr(blocked[t.text], "a file this version does not read names it ("+name+")")
			}
		}
	}
}

// mayReadMore reports that the paper may need files which LaTeX did not read and the source does not name: a macro builds the name of one
// in a branch that was not taken. Files that such a branch names are read here like any other.
func (s *scanner) mayReadMore() bool {
	return !s.project.Complete || s.project.KeepUnread || s.openFile && !s.project.OneVersion
}

// needed reports an unread file that stays in the paper.
func (s *scanner) needed(name string) bool {
	return s.mayReadMore() || s.project.Namesakes[path.Base(name)]
}

// leftOut are the paper's files of code that it does not need: the copy is without them, for they may name macros that are gone.
func (s *scanner) leftOut() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(s.unreadFiles())), s.needed)
}

// otherFiles blocks the names in files that LaTeX read and whose kind does not say that they are code: \input{table.txt}.
func (a *analysis) otherFiles(blocked map[string]string) {
	if !a.s.project.Complete {
		return
	}
	for _, name := range a.s.project.Read {
		if a.s.visited[name] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.s.project.Directory, name))
		if err != nil || !utf8.Valid(data) {
			continue
		}
		for _, t := range lex(string(data), true, nil) {
			if t.kind == command && a.byKey[t.text] != nil {
				blocked[t.text] = cmpOr(blocked[t.text], "it is used in a file that cannot be changed ("+name+")")
			}
		}
	}
}

// unreadFiles are the paper's files of code that the reading did not meet, with their tokens.
func (s *scanner) unreadFiles() map[string][]tok {
	if s.unmet != nil {
		return s.unmet
	}
	s.unmet = map[string][]tok{}
	_ = filepath.WalkDir(s.project.Directory, func(path string, entry fs.DirEntry, err error) error {
		relative, failed := filepath.Rel(s.project.Directory, path)
		name := filepath.ToSlash(relative)
		if err != nil || failed != nil || entry.IsDir() || !codeExtensions[extension(name)] || s.visited[name] {
			return nil
		}
		if data, unread := os.ReadFile(path); unread == nil {
			s.unmet[name] = lex(string(data), styleExtensions[extension(name)], nil)
		}
		return nil
	})
	return s.unmet
}

// stays says why a macro that is used stays; "" when it can be written out.
func (a *analysis) stays(m *Macro) string {
	switch {
	case m.Kind == "environment":
		return "an environment"
	case m.Unsure:
		return "nothing seems to use it, but " + m.Doubt
	case m.Setting || a.calledByOthers(m) && !m.Hides:
		return "LaTeX or a package may use it"
	case m.Hides && m.TextUses+m.MacroUses == 0:
		return "it changes a standard command, which LaTeX or a package may use"
	case m.NoEffect:
		return "the name already had a meaning, so its definition does nothing"
	case m.Grade != Grades[gradePlain] && !easy(m):
		return strings.TrimSuffix(m.Grade+": "+strings.Join(m.Causes, ", "), ": ")
	case m.Switched:
		return "its definition depends on a switch"
	case !a.removable(m):
		return "it is defined where its definition cannot be taken out"
	case m.form != formLet && m.form != formOperator && !exactArguments(m.Definition):
		return "its arguments are not of the simple kind"
	case m.form == formOperator:
		return "an operator, declared the standard way"
	case m.form == formLet && (len(m.code) != 1 || m.code[0].kind != command && m.code[0].kind != char):
		return "a copy of something else than a command"
	}
	return a.uncertain(m)
}

// suspects are the macros written out that change a command which a package uses too: when the PDF differs, it is likely by them.
func (a *analysis) suspects(r *rewriter) map[string]string {
	suspects := map[string]string{}
	for name := range a.indexedHeadings(r) {
		suspects[name] = "the table of contents runs its \\index too, and " + PDFChanges + " without such macros"
	}
	for _, m := range a.macros {
		if m.Hides && r.remove[m.Name] {
			if file := a.packaged(m.Name); file != "" {
				suspects[m.Name] = "it changes a command that " + file + " uses, and " + PDFChanges + " without such macros"
			}
		}
	}
	return suspects
}

// heading matches the commands whose argument LaTeX writes to another file, as the one for the table of contents.
var heading = regexp.MustCompile(`(?i)section|chapter|caption|paragraph|part$|^addcontentsline$`)

// indexedHeadings are the robust macros with an \index in a heading. Such a macro goes to the table of contents by its name, and runs there
// again; the \index of its code alone is left out there.
func (a *analysis) indexedHeadings(r *rewriter) map[string]bool {
	indexed, found := map[string]bool{}, map[string]bool{}
	for name, d := range r.bodies {
		if d.By == `\DeclareRobustCommand` && slices.ContainsFunc(d.code, func(t tok) bool { return t.cmd("index") }) {
			indexed[name] = true
		}
	}
	if len(indexed) == 0 {
		return found
	}
	for _, file := range a.s.files {
		next, inside := false, []bool{false} // the next group is a heading; the open ones are in one
		for _, t := range file.tokens {
			switch {
			case t.kind == open:
				inside, next = append(inside, next || inside[len(inside)-1]), false
			case t.kind == shut && len(inside) > 1:
				inside = inside[:len(inside)-1]
			case t.kind != command:
			case heading.MatchString(t.text):
				next = true
			case indexed[t.text] && (next || inside[len(inside)-1]):
				found[t.text] = true
			}
		}
	}
	return found
}

// packaged is a file of a class or package that LaTeX read and that uses a command the paper defines again; "" for none.
func (a *analysis) packaged(name string) string {
	if a.packages == nil {
		a.packages = map[string]string{}
		hidden := map[string]bool{}
		for _, m := range a.macros {
			hidden[m.Name] = hidden[m.Name] || m.Hides
		}
		for _, base := range sorted(a.s.project.Tree) {
			if !codeExtensions[extension(base)] && filepath.Ext(base) != ".cbx" && filepath.Ext(base) != ".bbx" {
				continue
			}
			data, err := os.ReadFile(a.s.project.Tree[base])
			if err != nil {
				continue
			}
			for _, used := range usedNames(lex(string(data), true, nil)) {
				if hidden[used] {
					a.packages[used] = cmpOr(a.packages[used], base)
				}
			}
		}
	}
	return a.packages[name]
}

// usedNames are the commands of a file but where it defines them.
func usedNames(tokens []tok) []string {
	var names []string
	c := &cursor{tokens: tokens}
	for !c.done() {
		t := c.next()
		if t.kind != command {
			continue
		}
		if _, defines := definers[t.text]; defines || strings.HasPrefix(t.text, "DeclareMath") {
			c.star()
			c.name()
			continue
		}
		names = append(names, t.text)
	}
	return names
}

// uncertain says why the definition shown may not be the one a use gets.
func (a *analysis) uncertain(m *Macro) string {
	switch {
	case len(m.Conditions) > 0 && m.InForce != "yes":
		return "whether its definition is read is not certain"
	case !m.InText && a.compare(m.Name, m.Definition) == disagrees:
		return "LaTeX has another meaning of it at \\begin{document}"
	case a.missing(m):
		return "LaTeX does not know it at \\begin{document}"
	}
	return ""
}

// fixed reports a file that is not written again: a class or style file, or one that means two things.
func (f *sourceFile) fixed() bool { return f.style || f.mixed }

// cut marks the definitions of a macro as gone. Between two lines of text the line of a definition gives a second space, which goes
// with it; to be careful, the braces of its code stay.
func (r *rewriter) cut(m *Macro) {
	for _, d := range m.Definitions {
		if file := r.s.files[d.File]; d.from >= file.early && givesSpace(file.source, d.from, d.to) {
			r.closer = true
			if inner := lastGroup(file.source, d.from, d.to); r.careful && inner > 0 {
				r.cuts[d.File] = append(r.cuts[d.File], [2]int{d.from, inner - 1}, [2]int{inner, d.to - 1})
				continue
			}
		}
		r.cuts[d.File] = append(r.cuts[d.File], [2]int{d.from, d.to})
	}
}

// givesSpace reports a part of the source that has its lines for itself, with text and no empty line before it.
func givesSpace(source string, from, to int) bool {
	rest, _, _ := strings.Cut(source[to:], "\n")
	lines := strings.Split(source[:from], "\n")
	if strings.TrimSpace(rest) != "" || strings.TrimSpace(lines[len(lines)-1]) != "" {
		return false
	}
	for _, line := range slices.Backward(lines[:len(lines)-1]) {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "%") {
			return line != ""
		}
	}
	return false
}

// lastGroup is the place behind the brace that opens the group at the end of a part of the source; 0 when none ends it.
func lastGroup(source string, from, to int) int {
	var opened []int
	last := 0
	for _, t := range lex(source[from:to], true, nil) {
		switch last = 0; {
		case t.kind == open:
			opened = append(opened, from+t.to)
		case t.kind == shut && len(opened) > 0:
			last, opened = opened[len(opened)-1], opened[:len(opened)-1]
		}
	}
	return last
}

// run writes every file of the paper that changes.
func (r *rewriter) run() Rewritten {
	result := Rewritten{Files: map[string]string{}, Replaced: map[string]int{}}
	for name, ranges := range r.cuts {
		r.cuts[name] = wholeLines(r.s.files[name].source, ranges, r.keepComments)
	}
	for _, name := range sorted(r.s.files) {
		file := r.s.files[name]
		r.left(file)
		if file.fixed() || len(r.cuts[name]) == 0 && len(r.sites[name]) == 0 {
			continue
		}
		result.Files[name] = r.file(file)
	}
	for _, name := range sorted(r.remove) {
		switch {
		case r.bodies[name] == nil:
			result.Removed = append(result.Removed, name)
		case !r.partly[name] || len(r.places[name]) > 0:
			result.Replaced[name] = len(r.places[name])
		}
	}
	result.LeftOut, result.Closer, result.Careful = r.s.leftOut(), r.closer, r.careful
	return result
}

// wholeLines joins ranges with only blanks between them, and widens one that leaves nothing on its lines but a comment
// to the whole lines.
func wholeLines(source string, ranges [][2]int, keepComments bool) [][2]int {
	slices.SortFunc(ranges, func(x, y [2]int) int { return x[0] - y[0] })
	var joined [][2]int
	for _, part := range ranges {
		if last := len(joined) - 1; last >= 0 && part[0] <= joined[last][1]+len(blanks(source[joined[last][1]:])) {
			joined[last][1] = max(joined[last][1], part[1])
			continue
		}
		joined = append(joined, part)
	}
	for i, part := range joined {
		joined[i] = widen(source, part, keepComments)
	}
	return joined
}

func blanks(text string) string { return text[:len(text)-len(strings.TrimLeft(text, " \t"))] }

func widen(source string, part [2]int, keepComments bool) [2]int {
	start := strings.LastIndexByte(source[:part[0]], '\n') + 1
	rest := source[part[1]:]
	rest = rest[len(blanks(rest)):]
	if !blank(source[start:part[0]]+" ") || rest != "" && rest[0] != '\n' && rest[0] != '%' {
		return part
	}
	if comment, _, _ := strings.Cut(rest, "\n"); keepComments && strings.Trim(comment, "%{} \t") != "" {
		return part
	}
	end := len(source)
	if line := strings.IndexByte(rest, '\n'); line >= 0 {
		end = len(source) - len(rest) + line + 1
	}
	// An empty line before and one behind would leave two.
	if before := source[:start]; before == "" || strings.HasSuffix(before, "\n\n") {
		for end < len(source) {
			line, _, found := strings.Cut(source[end:], "\n")
			if !found || !blank(line+" ") {
				break
			}
			end += len(line) + 1
		}
	}
	return [2]int{start, end}
}
