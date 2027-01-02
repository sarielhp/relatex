package macroreport

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Project is a paper as TeX saw it: its directory, the main file and the files of it that the run read.
type Project struct {
	Directory string            // the copy of the paper
	Main      string            // relative to Directory
	Read      []string          // the paper's files TeX read (the .fls recorder file), relative to Directory
	Tree      map[string]string // the other files it read: their places, by base name
	Complete  bool              // Read is of a build of the whole document, not of its preamble only
	Ran       string            // where TeX ran, which also has the files it wrote and read again; "" for none
	// Namesakes are the base names of the files that LaTeX read from another folder: with the author's TEXINPUTS, a class that the paper brings
	// along may come from there, and somebody else needs the paper's own.
	Namesakes map[string]bool
	// Seen is what LaTeX reported of the macros with several definitions; nil when it was not asked.
	Seen *Seen
	// OneVersion: only the version that was built counts. KeepUnread: the paper needs a file that is not in Read.
	OneVersion, KeepUnread bool
}

// codeExtensions are the files TeX reads as code.
var codeExtensions = map[string]bool{".tex": true, ".sty": true, ".cls": true, ".def": true, ".clo": true, ".cfg": true,
	".ldf": true, ".tikz": true, ".pgf": true, ".ltx": true, ".inc": true, ".macros": true, ".mac": true, ".fd": false}

var styleExtensions = map[string]bool{".sty": true, ".cls": true, ".clo": true, ".cfg": true, ".ldf": true, ".def": false}

// scan reads the main file and everything it includes, then what else TeX read, then the bibliography.
func (s *scanner) scan() {
	s.read(s.project.Main, false)
	s.ended, s.at = false, false
	for _, name := range s.project.Read {
		if codeExtensions[extension(name)] && !strings.HasPrefix(name, "_relatex") && !s.visited[filepath.ToSlash(filepath.Clean(name))] {
			s.read(name, styleExtensions[extension(name)])
		}
	}
	s.readBibliography()
	s.unread()
}

// read walks one file of the paper, once.
func (s *scanner) read(name string, style bool) {
	name = filepath.ToSlash(filepath.Clean(name))
	if s.visited[name] || !filepath.IsLocal(name) {
		if file := s.files[name]; file != nil && !file.style && file.at != s.at && strings.Contains(file.source, "@") {
			file.mixed = true
		}
		return
	}
	s.visited[name] = true
	data, err := os.ReadFile(filepath.Join(s.project.Directory, name))
	wrote := false
	if s.project.Ran != "" { // TeX may have written it, or written it again
		if ran, missing := os.ReadFile(filepath.Join(s.project.Ran, name)); missing == nil && (err != nil || !bytes.Equal(ran, data)) {
			data, err, wrote = ran, nil, true
		}
	}
	if err != nil {
		s.fileDoubt(name + " could not be read")
		return
	}
	file, wasStyle, depth := s.file, s.style, len(s.conds)
	s.file, s.style = name, style || wasStyle && extension(name) != ".tex"
	outer := s.depth
	s.depth = depth
	text := string(data)
	read := &sourceFile{name: name, source: strings.ReplaceAll(text, "\r\n", "\n"), crlf: 2*strings.Count(text, "\r\n") > strings.Count(text, "\n"),
		style: s.style, at: s.at, mixed: wrote, tokens: lex(text, s.style || s.at, s.verbatimEnvs)}
	s.files[name] = read
	s.walk(read.tokens)
	if s.preamble {
		read.early = len(read.source)
	}
	s.stopped, s.depth = false, outer
	s.file, s.style, s.conds = file, wasStyle, s.conds[:min(depth, len(s.conds))]
}

// include follows \input, \usepackage and their like into the paper's own files.
func (s *scanner) include(c *cursor, t tok) bool {
	switch t.text {
	case "input", "include", "subfile", "InputIfFileExists", "@input":
		s.follow(s.inputName(c), "", t)
	case "import", "subimport", "includefrom", "subincludefrom", "inputfrom", "subinputfrom":
		c.star()
		directory := text(c.argument())
		s.follow(text(c.argument()), directory, t)
	case "usepackage", "RequirePackage", "RequirePackageWithOptions":
		s.styles(c, ".sty")
	case "documentclass", "LoadClass", "LoadClassWithOptions":
		s.styles(c, ".cls")
	case "bibliography", "addbibresource", "addglobalbib":
		if value, ok := c.optional(); ok {
			s.walk(value)
		}
		for name := range strings.SplitSeq(text(c.argument()), ",") {
			s.bibliography = append(s.bibliography, strings.TrimSpace(name))
		}
	default:
		return false
	}
	return true
}

// inputName is the file \input names, braced or ended by a space; "" when a command builds it.
func (s *scanner) inputName(c *cursor) string {
	c.skipSpaces()
	if c.peek().kind == open {
		group := c.group()
		for _, t := range group {
			if t.kind == command {
				s.walk(group)
				return "\x00" + text(group)
			}
		}
		return text(group)
	}
	return c.chars(func(string) bool { return true })
}

// template is a file a macro's body reads, or a name it builds by \csname from its parameters.
type template struct {
	directory, name string
	csname          bool
}

// computed marks a file name that a command builds.
const computed = "\x00"

func (s *scanner) follow(name, directory string, t tok) {
	jobname := strings.TrimSuffix(filepath.Base(s.project.Main), filepath.Ext(s.project.Main))
	name = strings.ReplaceAll(strings.TrimPrefix(name, computed), `\jobname`, jobname)
	if name == "" {
		return
	}
	if strings.Contains(directory+name, `\`) {
		// What the preamble reads by a computed name, TeX has recorded, and it is read later.
		if s.owner >= 0 || !s.preamble {
			s.fileDoubt(`\` + t.text + "{" + name + "} names its file by a command (" + s.place(t.line) + ")")
		}
		return
	}
	if s.owner >= 0 {
		of := s.defs[s.owner].Name
		s.templates[of] = append(s.templates[of], template{directory: directory, name: name})
		return
	}
	s.open(filepath.Join(directory, name), t)
}

// open reads a file the text names; one the paper does not have and TeX did not read leaves a doubt.
func (s *scanner) open(path string, t tok) {
	if found := s.resolve(path, ".tex"); found != "" {
		s.read(found, false)
		return
	}
	base := filepath.Base(path)
	if t.text != "InputIfFileExists" && s.project.Tree[base] == "" && s.project.Tree[base+".tex"] == "" {
		s.fileDoubt(path + " is read but is not among the paper's files (" + s.place(t.line) + ")")
	}
}

// followCall reads the files a call of a macro reads.
func (s *scanner) followCall(name string, given []string) {
	if len(s.templates[name]) == 0 {
		return
	}
	if s.owner >= 0 {
		s.passOn(name, given)
		return
	}
	s.followed[name] = true
	replace := parameters(given)
	for _, of := range s.templates[name] {
		if of.csname {
			s.useBuilt(replace.Replace(of.name), name)
			continue
		}
		path := filepath.Join(replace.Replace(of.directory), replace.Replace(of.name))
		if file := s.resolve(path, ".tex"); file != "" {
			s.read(file, false)
			continue
		}
		s.fileDoubt(`a call of \` + strings.TrimPrefix(name, "env:") + " reads a file that was not found (" + s.file + ")")
	}
}

// notLiteral are the parts of a built name that only TeX can tell.
var notLiteral = regexp.MustCompile(`\\[\p{L}@]+ ?|\\.|#[0-9]|[#{}]`)

// useBuilt is a use of the name a call builds; an argument that is not literal leaves any name open.
func (s *scanner) useBuilt(built, by string) {
	if strings.ContainsAny(built, `\#{}`) {
		parts := notLiteral.Split(built, -1)
		for i, part := range parts {
			parts[i] = regexp.QuoteMeta(part)
		}
		s.doubt(`a call of \`+by+" builds a name that is not literal ("+s.file+")", regexp.MustCompile("^"+strings.ToValidUTF8(strings.Join(parts, ".*"), ".*")+"$"))
		return
	}
	s.use(built, 0)
}

// passOn gives the macro whose body is being read the files and built names of a call in it.
func (s *scanner) passOn(name string, given []string) {
	of := s.defs[s.owner].Name
	if of == name {
		return
	}
	replace := parameters(given)
	for _, inner := range s.templates[name] {
		outer := template{replace.Replace(inner.directory), replace.Replace(inner.name), inner.csname}
		if !slices.Contains(s.templates[of], outer) {
			s.templates[of] = append(s.templates[of], outer)
		}
	}
}

// parameters puts the arguments of a call for #1, #2...
func parameters(given []string) *strings.Replacer {
	var pairs []string
	for i, value := range given {
		pairs = append(pairs, "#"+strconv.Itoa(i+1), value)
	}
	return strings.NewReplacer(pairs...)
}

// unread are the doubts about the macros that read files or build names and that no call in the text was seen to run,
// or that a copy of may run: they matter when the macro is reached some other way.
func (s *scanner) unread() {
	copied := map[string]bool{}
	for _, use := range s.uses {
		copied[use.Name] = copied[use.Name] || use.Token
	}
	for i, d := range s.defs {
		name := strings.TrimPrefix(d.Name, "env:")
		templates := s.templates[d.Name]
		if s.project.Complete { // the files it may read are known
			templates = slices.DeleteFunc(slices.Clone(templates), func(of template) bool { return !of.csname })
			s.openFile = s.openFile || len(templates) < len(s.templates[d.Name])
		}
		if len(templates) > 0 && (!s.followed[d.Name] || copied[name]) {
			s.doubts = append(s.doubts, doubt{reason: `an \input or \csname in \` + name + " was not followed",
				pattern: builtBy(templates), owner: i})
		}
	}
}

// builtBy are the names the templates of one macro may build; nil, for any, when one reads a file.
func builtBy(templates []template) *regexp.Regexp {
	var names []string
	for _, of := range templates {
		if !of.csname {
			return nil
		}
		names = append(names, parameterMark.ReplaceAllString(regexp.QuoteMeta(of.name), ".*"))
	}
	return regexp.MustCompile("^(" + strings.Join(names, "|") + ")$")
}

var parameterMark = regexp.MustCompile(`#+[1-9]`)

// resolve is the paper's file of that name, "" when the paper has none.
func (s *scanner) resolve(name, suffix string) string {
	names := []string{name}
	if extension(name) != suffix {
		names = []string{name + suffix, name}
	}
	directories := append([]string{filepath.Dir(s.project.Main), filepath.Dir(s.file), "."}, s.inputPath...)
	for _, candidate := range names {
		for _, directory := range directories {
			path := filepath.Join(directory, candidate)
			if info, err := os.Stat(filepath.Join(s.project.Directory, path)); err == nil && info.Mode().IsRegular() && filepath.IsLocal(path) {
				return path
			}
		}
		if at := slices.IndexFunc(s.project.Read, func(read string) bool { return read == candidate || strings.HasSuffix(read, "/"+candidate) }); at >= 0 {
			return s.project.Read[at]
		}
	}
	return ""
}

func (s *scanner) styles(c *cursor, suffix string) {
	if value, ok := c.optional(); ok {
		s.walk(value)
	}
	for name := range strings.SplitSeq(text(c.argument()), ",") {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, `\#`) {
			continue
		}
		if found := s.resolve(name, suffix); found != "" && extension(found) == suffix && s.owner < 0 && s.ran(found) {
			s.read(found, true)
		}
	}
}

// ran reports whether TeX read a class or style file; before the run every one may be.
func (s *scanner) ran(name string) bool {
	return s.project.Read == nil || slices.Contains(s.project.Read, filepath.ToSlash(filepath.Clean(name)))
}

func (s *scanner) addInputPath(code []tok) {
	c := &cursor{tokens: code}
	for !c.done() {
		if c.peek().kind == open {
			s.inputPath = append(s.inputPath, text(c.group()))
			continue
		}
		c.at++
	}
}

// readBibliography records the commands the bibliography names: they are uses, in the text.
func (s *scanner) readBibliography() {
	files := []string{strings.TrimSuffix(filepath.Base(s.project.Main), filepath.Ext(s.project.Main)) + ".bbl"}
	for _, name := range s.bibliography {
		if extension(name) != ".bib" {
			name += ".bib"
		}
		files = append(files, name)
	}
	for _, name := range files {
		found := s.resolve(name, extension(name))
		if found == "" && extension(name) == ".bib" && s.resolve(files[0], ".bbl") == "" {
			s.doubts = append(s.doubts, doubt{reason: "the bibliography " + name + " is not among the paper's files", owner: -1})
		}
		if found == "" || s.visited[found] {
			continue
		}
		s.visited[found] = true
		data, err := os.ReadFile(filepath.Join(s.project.Directory, found))
		if err != nil {
			continue
		}
		for _, t := range lex(string(data), false, nil) {
			if t.kind == command {
				s.uses = append(s.uses, Use{Name: t.text, File: found, Line: t.line, In: -1})
			}
		}
	}
}
