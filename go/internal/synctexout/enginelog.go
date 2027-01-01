// The LuaLaTeX log of relatex synctex --log (decision 101, amendment 2026-12-23): the last pass's own
// log, with the attempt's temporary paths written as a plain lualatex run writes them and every line
// the instrumentation caused marked, and the paper's files that pass read.

package synctexout

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/bibstyle"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
)

// LogPrefix begins every line of the log that relatex's instrumentation caused, not the paper: a
// reader drops those lines. It is part of the manifest's stable interface.
const LogPrefix = "relatex: "

// wrapColumn is where TeX breaks a line of its log (max_print_line's default).
const wrapColumn = 79

// probeDirectory is the instrumentation's directory in the build's copy of the paper.
const probeDirectory = "_relatex_probe/"

// EngineLog is what the last LuaLaTeX pass of a build left behind.
type EngineLog struct {
	Text          []byte            // the log, as PlainLog gives it
	EngineVersion string            // "LuaHBTeX 1.24.0 (TeX Live 2026)", "" when the log does not say
	Tagged        bool              // LaTeX's tagging code was loaded
	Main          string            // the main file's path in the paper's directory
	Sources       map[string]string // the paper's files the build read, by path, with their SHA-256
	MapsToSources bool              // the line numbers are those of the paper's own files
	Adaptations   []string          // the changes relatex made to compile a paper written for pdfLaTeX
}

// attemptBuild is the instrumented build in an attempt: TeX's paths as its recorder wrote them, and
// where the build's files are now.
type attemptBuild struct {
	job, output, input      string // JOB, the output directory and the untouched copy of the paper
	copied                  string // the copy TeX read, now
	directory, working, out string // TeX's working directory, the copy and the output as TeX named them
	paper                   string // the author's directory: a TEXINPUTS entry such as ../ names it
	read                    []string
}

// ReadEngineLog reads the log of an attempt's instrumented build; nil when the build left none or its
// last pass was cut off. directory is the paper's, and paper is whether a path in it is the author's own
// (the build's copy also holds files relatex made, such as converted figures).
func ReadEngineLog(attempt, directory string, paper func(path string) bool) *EngineLog {
	build := findBuild(attempt)
	if build == nil || build.interrupted() {
		return nil
	}
	build.paper = filepath.ToSlash(directory)
	raw, err := os.ReadFile(filepath.Join(build.output, build.job+".log"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	log := &EngineLog{Text: PlainLog(raw, build.directory, build.working, build.out), EngineVersion: engineVersion(raw),
		Tagged: bytes.Contains(raw, []byte("tagpdf.sty")), Sources: map[string]string{}, MapsToSources: true,
		Adaptations: build.adaptations()}
	for _, path := range build.sources(paper) {
		original := filepath.Join(build.input, filepath.FromSlash(path))
		log.Sources[path] = command.FileDigest(original)
		log.MapsToSources = log.MapsToSources && sameLines(original, filepath.Join(build.copied, filepath.FromSlash(path)))
		if path == build.relative(build.directory+"/"+build.job+filepath.Ext(path)) && strings.EqualFold(filepath.Ext(path), ".tex") {
			log.Main = path
		}
	}
	return log
}

// findBuild is the attempt's newest instrumented build that wrote a recorder file.
func findBuild(attempt string) *attemptBuild {
	recorders, _ := filepath.Glob(filepath.Join(attempt, "layers", "*-engine", "source-probe-*", "external", "output", "*.fls"))
	newest, written := "", time.Time{}
	for _, path := range recorders {
		if info, err := os.Stat(path); err == nil && !info.ModTime().Before(written) {
			newest, written = path, info.ModTime()
		}
	}
	if newest == "" {
		return nil
	}
	output := filepath.Dir(newest)
	build := &attemptBuild{job: strings.TrimSuffix(filepath.Base(newest), ".fls"), output: output,
		input:  filepath.Join(filepath.Dir(filepath.Dir(output)), "input", "files"),
		copied: filepath.Join(filepath.Dir(output), "working")}
	data, err := os.ReadFile(newest)
	if err != nil || !build.readRecorder(string(data)) {
		return nil
	}
	return build
}

// readRecorder takes TeX's working directory and the files it read from its recorder file.
func (b *attemptBuild) readRecorder(text string) bool {
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if directory, found := strings.CutPrefix(line, "PWD "); found && b.directory == "" {
			b.directory = filepath.ToSlash(directory)
		}
		if path, found := strings.CutPrefix(line, "INPUT "); found {
			b.read = append(b.read, filepath.ToSlash(path))
		}
	}
	at := strings.LastIndex(b.directory+"/", "/external/working/")
	if at < 0 {
		return false
	}
	b.working, b.out = b.directory[:at]+"/external/working", b.directory[:at]+"/external/output"
	return true
}

// interrupted is whether the build's last pass was stopped by its time limit: its log ends anywhere.
func (b *attemptBuild) interrupted() bool {
	receipts, _ := filepath.Glob(filepath.Join(b.output, "pass-*-stage.json"))
	if len(receipts) == 0 {
		return true
	}
	slices.Sort(receipts) // at most six passes: one digit each
	data, err := os.ReadFile(receipts[len(receipts)-1])
	var stage struct {
		Timeout bool `json:"timeout"`
	}
	return err != nil || json.Unmarshal(data, &stage) != nil || stage.Timeout
}

var adaptationLine = regexp.MustCompile(`(?m)^\\RequirePackage\[([^\]]*)\]\{relatex-compat\}$`)

// adaptations are the compatibility changes the build was made with (decision 082): the paper is then
// typeset as pdfLaTeX would, and a plain lualatex run breaks some of its lines otherwise.
func (b *attemptBuild) adaptations() []string {
	wrapper, _ := os.ReadFile(filepath.Join(b.output, "inject.tex"))
	match := adaptationLine.FindSubmatch(wrapper)
	if match == nil {
		return []string{}
	}
	return strings.Split(string(match[1]), ",")
}

// relative is a path TeX read as a path in the paper's directory, "" for any other file.
func (b *attemptBuild) relative(path string) string {
	if !strings.HasPrefix(path, "/") && !filepath.IsAbs(path) {
		path = b.directory + "/" + path
	}
	path = filepath.ToSlash(filepath.Clean(path))
	inside, found := strings.CutPrefix(path, b.working+"/")
	if !found {
		inside, found = strings.CutPrefix(path, b.paper+"/")
	}
	if !found || strings.HasPrefix(inside, probeDirectory) {
		return ""
	}
	return inside
}

// convertedFigure is the PDF relatex makes of an EPS figure before the build.
const convertedFigure = "-eps-converted-to.pdf"

// sources are the paper's files the build read, sorted: those the recorder names, the EPS figure of
// each converted one, and the bibliography, whose files other programs read.
func (b *attemptBuild) sources(paper func(string) bool) []string {
	found := map[string]bool{}
	add := func(path string) {
		if path != "" && !found[path] && regular(filepath.Join(b.input, filepath.FromSlash(path))) && paper(path) {
			found[path] = true
		}
	}
	for _, path := range b.read {
		inside := b.relative(path)
		add(inside)
		if figure, converted := strings.CutSuffix(inside, convertedFigure); converted {
			add(figure + ".eps")
		}
	}
	for _, path := range b.bibliography() {
		add(path)
	}
	names := make([]string, 0, len(found))
	for path := range found {
		names = append(names, path)
	}
	slices.Sort(names)
	return names
}

var (
	bibliographyData  = regexp.MustCompile(`\\(bibdata|bibstyle)\{([^{}]*)\}`)
	bibliographyInput = regexp.MustCompile(`<bcf:datasource[^>]*>([^<]*)</bcf:datasource>`)
)

// bibliography are the files behind the typeset bibliography: the paper's own JOB.bbl when that is
// what TeX read, else the databases and the style the build's BibTeX or Biber was given.
func (b *attemptBuild) bibliography() []string {
	folder := b.relative(b.directory + "/" + b.job)
	folder = strings.TrimSuffix(folder, b.job)
	typeset, supplied := filepath.Join(b.output, b.job+".bbl"), folder+b.job+".bbl"
	if !regular(typeset) {
		return nil
	}
	if own := filepath.Join(b.input, filepath.FromSlash(supplied)); regular(own) && command.FileDigest(own) == command.FileDigest(typeset) {
		return []string{supplied}
	}
	paths := []string{}
	for _, match := range bibliographyData.FindAllStringSubmatch(bibstyle.Auxiliary(b.output, b.job), -1) {
		extension := ".bib"
		if match[1] == "bibstyle" {
			extension = ".bst"
		}
		for name := range strings.SplitSeq(match[2], ",") {
			paths = append(paths, folder+strings.TrimSuffix(strings.TrimSpace(name), extension)+extension)
		}
	}
	control, _ := os.ReadFile(filepath.Join(b.output, b.job+".bcf"))
	for _, match := range bibliographyInput.FindAllStringSubmatch(string(control), -1) {
		paths = append(paths, folder+strings.TrimPrefix(match[1], "./"))
	}
	return paths
}

// sameLines is whether the build's copy of a source has the lines of the original: it is the original,
// or a legacy-encoded file converted to UTF-8 line by line.
func sameLines(original, copied string) bool {
	before, err := os.ReadFile(original)
	if err != nil {
		return false
	}
	after, err := os.ReadFile(copied)
	if err != nil {
		return false
	}
	return bytes.Equal(before, after) || bytes.Count(before, []byte("\n")) == bytes.Count(after, []byte("\n"))
}

var engineBanner = regexp.MustCompile(`\AThis is (\S+), Version (\S+ \([^)]*\))`)

// engineVersion is the engine and version the log's first line names.
func engineVersion(log []byte) string {
	match := engineBanner.FindSubmatch(log)
	if match == nil {
		return ""
	}
	return string(match[1]) + " " + string(match[2])
}

var (
	// ownMessage is a message the instrumentation writes at the start of a line, up to its end: another
	// file's "(" may follow on the same line.
	ownMessage = regexp.MustCompile("\\A(?:(?:Lua-only attribute|Custom whatsit) relatex\\.\\S+ = \\d+|" +
		"(?:Inserting|Removing) `relatex\\.[^']*' (?:in|from) `[^']*'\\.|\\\\ltd@\\S+=\\\\\\w+)")
	// ownLine is a line that is the instrumentation's as a whole.
	ownLine = regexp.MustCompile(`\A(?:(?:Package|Class) relatex\S* (?:Info|Warning|Error)\b|\(relatex\S*\) |relatex-hook-class: )`)
	// boundary is the start of a message: never the rest of a line TeX broke.
	boundary = regexp.MustCompile(`\A(?:\z|[()!\[]|(?:Over|Under)full |(?:Package|Class|LaTeX|File|Document) |` +
		`(?:Lua-only|Custom|Inserting|Removing|luaotfload) |l\.\d)`)
)

// PlainLog is the log of an instrumented build as the paper's own lualatex would write it. directory is
// TeX's working directory, working the build's copy of the paper and output its output directory, as
// TeX named them. Paths into the copy become the paper's ("./paper.tex"); the files the
// instrumentation loads and what they print, whole "(file ...)" blocks, stand on lines of their own
// that begin with LogPrefix, so dropping those lines leaves the parentheses that name the current file
// balanced. Every other line, box warnings included, is kept byte for byte.
func PlainLog(raw []byte, directory, working, output string) []byte {
	up, err := filepath.Rel(directory, working)
	if err != nil {
		up = "."
	}
	paths := strings.NewReplacer("**"+output+"/inject.tex", LogPrefix+"**inject.tex",
		"("+output+"/inject.tex", "\n"+LogPrefix+"(inject.tex\n",
		working+"/"+probeDirectory, probeDirectory, directory+"/", "./", working+"/", filepath.ToSlash(up)+"/", output+"/", "./")
	var text strings.Builder
	for _, group := range wrappedLines(string(raw)) {
		joined := strings.Join(group, "")
		if strings.Contains(joined, output+"/") || strings.Contains(joined, working+"/") || ownMessage.MatchString(joined) {
			text.WriteString(unbreakable(strings.Trim(paths.Replace(joined), "\n")) + "\n")
			continue
		}
		text.WriteString(strings.Join(group, "\n") + "\n")
	}
	marked := markMessages(markBlocks(text.String()))
	if !bytes.HasSuffix(raw, []byte("\n")) {
		marked = strings.TrimSuffix(marked, "\n")
	}
	return []byte(marked)
}

// wrappedLines are the log's lines, each with those TeX broke off it at wrapColumn.
func wrappedLines(text string) [][]string {
	groups := [][]string{}
	open := false
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		if open && !boundary.MatchString(line) {
			groups[len(groups)-1] = append(groups[len(groups)-1], line)
		} else {
			groups = append(groups, []string{line})
		}
		open = len(line) == wrapColumn || len([]rune(line)) == wrapColumn
	}
	return groups
}

// unbreakable pads a rewritten line that happens to be as long as one TeX breaks, so that a reader
// that joins broken lines does not take the next line into it.
func unbreakable(line string) string {
	if len([]rune(line)) == wrapColumn {
		return line + " "
	}
	return line
}

// markBlocks puts each "(_relatex_probe/file ...)" block on lines of its own, marked. A block that does
// not close, or that holds a box warning or a file of the paper, is left as it is: nothing of the
// paper's may be marked.
func markBlocks(text string) string {
	var out strings.Builder
	for {
		at := strings.Index(text, "("+probeDirectory)
		if at < 0 {
			break
		}
		length := blockLength(text[at:])
		if length == 0 {
			out.WriteString(text[:at+1])
			text = text[at+1:]
			continue
		}
		before := strings.TrimRight(text[:at], " ")
		out.WriteString(before)
		if before != "" && !strings.HasSuffix(before, "\n") {
			out.WriteString("\n")
		}
		for line := range strings.SplitSeq(text[at:at+length], "\n") {
			out.WriteString(unbreakable(LogPrefix+line) + "\n")
		}
		text = strings.TrimPrefix(strings.TrimLeft(text[at+length:], " "), "\n")
	}
	out.WriteString(text)
	return out.String()
}

// blockLength is the length of the parenthesised block text begins with, 0 when it is not one to mark.
func blockLength(text string) int {
	depth := 0
	for index, letter := range text {
		switch letter {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth > 0 {
			continue
		}
		block := text[:index+1]
		if strings.Contains(block, "(./") || strings.Contains(block, "\nOverfull ") || strings.Contains(block, "\nUnderfull ") {
			return 0
		}
		return len(block)
	}
	return 0
}

// markMessages marks the instrumentation's messages outside its own files.
func markMessages(text string) string {
	var out strings.Builder
	for line := range strings.Lines(text) {
		if ownLine.MatchString(line) {
			out.WriteString(LogPrefix + line)
			continue
		}
		message := ownMessage.FindString(line)
		if message == "" {
			out.WriteString(line)
			continue
		}
		out.WriteString(LogPrefix + message + "\n")
		if rest := strings.TrimLeft(line[len(message):], " "); rest != "\n" {
			out.WriteString(rest)
		}
	}
	return out.String()
}

// WriteLog puts the log at path and then its manifest at path.json, each through a temporary file beside
// it, creating the directory when it is missing: the manifest is never newer than its log.
func WriteLog(path string, log, manifest []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	for _, file := range []struct {
		path string
		data []byte
	}{{path, log}, {path + ".json", manifest}} {
		if err := canonjson.WriteAtomic(file.path, file.data); err != nil {
			return err
		}
	}
	return nil
}
