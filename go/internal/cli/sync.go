package cli

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/clihelp"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

// syncFragment is one page's boxes of a fragmented logical word.
type syncFragment struct {
	page  int64
	boxes [][]float64
}

// syncWord is one selected source-map entry (a decoded sourcemap.Word or a fragmented logical word
// group) paired with its original JSON map for the command's JSON report.
type syncWord struct {
	word       sourcemap.Word
	fragmented bool
	fragments  []syncFragment
	raw        map[string]any
}

// query is a sync request: forward (a source selection) or inverse (a PDF point).
type query struct {
	given                                  map[string]bool
	file                                   string
	line, column, endLine, endColumn, page int64
	horizontal, vertical                   float64
}

type editorOptions struct {
	open                bool
	sourceRoot, output  string
	arguments           []any
	hasArguments        bool
	match, origin       int64
	hasMatch, hasOrigin bool
}

const syncUsage = "DOCUMENT.json[.gz] (--source FILE --line N [--column N] | --page N --x BP --y BP)"

// syncSpec is ProductCLI#synchronize: the words a source selection or a PDF point names.
func syncSpec(root string) commandSpec {
	q := &query{given: map[string]bool{}}
	editor := &editorOptions{}
	return commandSpec{name: "sync", description: "Find the words a source selection or a PDF point names", usage: Name + " sync " + syncUsage,
		options: syncOptions(q, editor), args: clihelp.ExactArgs(1), human: syncHuman,
		run: func(rest []string) ojson.Object { return synchronize(root, rest[0], *q, *editor) }}
}

func synchronize(root, path string, q query, editor editorOptions) ojson.Object {
	payload := readBundle(root, path)
	bundle.Validate(root, payload)
	rawSourceMap, ok := payload["source_map"].(map[string]any)
	if !ok {
		failRuntime("Bundle has no source synchronization data")
	}
	direction := "inverse"
	required, allowed := []string{"page", "horizontal", "vertical"}, []string{"page", "horizontal", "vertical"}
	if q.given["file"] {
		direction = "forward"
		required, allowed = []string{"file", "line"}, []string{"file", "line", "column", "end_line", "end_column"}
	}
	for _, key := range required {
		if !q.given[key] {
			fail("a " + direction + " query needs " + strings.Join(required, ", ") + " (usage: " + Name + " sync " + syncUsage + ")")
		}
	}
	for key := range q.given {
		if !contains(allowed, key) {
			fail("a " + direction + " query takes only " + strings.Join(allowed, ", ") + " (usage: " + Name + " sync " + syncUsage + ")")
		}
	}
	sourceMap, err := sourcemap.Decode(rawSourceMap)
	if err != nil {
		panic(err)
	}
	candidates := decodeSyncWords(rawSourceMap, sourceMap)
	matches := inverse(candidates, q)
	if direction == "forward" {
		matches = forward(candidates, q)
	}
	rawMatches := make([]any, len(matches))
	for index, match := range matches {
		rawMatches[index] = match.raw
	}
	report := ojson.Object{{"status", "success"}, {"direction", direction}, {"matches", rawMatches},
		{"pdf_sha256", sourceMap.PDFSHA256}}
	if editor.open {
		report = append(report, ojson.Pair{"editor", openEditor(matches, sourceMap, editor)})
	}
	return report
}

func decodeSyncWords(rawSourceMap map[string]any, decoded *sourcemap.Map) []syncWord {
	byID := make(map[string]sourcemap.Word, len(decoded.Words))
	for _, word := range decoded.Words {
		byID[word.ID] = word
	}
	selected, err := sourcemap.Selection(rawSourceMap)
	if err != nil {
		panic(err)
	}
	result := make([]syncWord, len(selected))
	for index, raw := range selected {
		if _, fragmented := raw["fragments"]; !fragmented {
			if word, ok := byID[fetchString(raw, "id")]; ok {
				result[index] = syncWord{word: word, raw: raw}
				continue
			}
		}
		result[index] = decodeSyncGroup(raw)
	}
	return result
}

func decodeSyncGroup(raw map[string]any) syncWord {
	word := sourcemap.Word{
		ID:      fetchString(raw, "id"),
		Page:    requireInt(fetchValue(raw, "page")),
		Text:    fetchString(raw, "text"),
		Origins: decodeSyncOrigins(fetchList(raw, "origins")),
	}
	rawFragments, fragmented := raw["fragments"].([]any)
	if !fragmented {
		word.Boxes = decodeSyncBoxes(fetchList(raw, "boxes"))
		return syncWord{word: word, raw: raw}
	}
	fragments := make([]syncFragment, len(rawFragments))
	for index, value := range rawFragments {
		fragment := requireMap(value)
		fragments[index] = syncFragment{
			page:  requireInt(fetchValue(fragment, "page")),
			boxes: decodeSyncBoxes(fetchList(fragment, "boxes")),
		}
	}
	return syncWord{word: word, fragmented: true, fragments: fragments, raw: raw}
}

func decodeSyncOrigins(values []any) []sourcemap.Origin {
	origins := make([]sourcemap.Origin, len(values))
	for index, value := range values {
		origin := requireMap(value)
		decoded := sourcemap.Origin{
			File:      fetchString(origin, "file"),
			Line:      requireInt(fetchValue(origin, "line")),
			Precision: fetchString(origin, "precision"),
		}
		if endLine := origin["end_line"]; endLine != nil {
			number := requireInt(endLine)
			decoded.EndLine = &number
		}
		if nativeColumn := origin["native_column"]; nativeColumn != nil {
			number := requireInt(nativeColumn)
			decoded.NativeColumn = &number
		}
		if characters, ok := origin["characters"].([]any); ok {
			decoded.Characters = make([]int64, len(characters))
			for at, character := range characters {
				decoded.Characters[at] = requireInt(character)
			}
		}
		origins[index] = decoded
	}
	return origins
}

func decodeSyncBoxes(values []any) [][]float64 {
	boxes := make([][]float64, len(values))
	for index, value := range values {
		coords := requireList(value)
		box := make([]float64, len(coords))
		for at, coord := range coords {
			number, ok := asNumber(coord)
			if !ok {
				failRuntime("Nonfinite geometry coordinate")
			}
			box[at] = number
		}
		boxes[index] = box
	}
	return boxes
}

func contains(list []string, value string) bool {
	return slices.Contains(list, value)
}

func syncOptions(q *query, editor *editorOptions) []clihelp.Option {
	integer := func(key, spec, description string, target *int64) clihelp.Option {
		return integerFlag(spec, description, func(value int64) { *target, q.given[key] = value, true })
	}
	return []clihelp.Option{
		valueFlag("--source <file>", "Forward: the source file of the selection", func(value string) error {
			q.file, q.given["file"] = normalizeSourceArg(value, fspath.Slash), true
			return nil
		}),
		integer("line", "--line <n>", "Forward: the first selected line", &q.line),
		integer("column", "--column <n>", "Forward: the first selected column", &q.column),
		integer("end_line", "--end-line <n>", "Forward: the last selected line", &q.endLine),
		integer("end_column", "--end-column <n>", "Forward: the last selected column", &q.endColumn),
		integer("page", "--page <n>", "Inverse: the PDF page", &q.page),
		numberFlag("--x <bp>", "Inverse: the horizontal position on the page, in bp", func(value float64) { q.horizontal, q.given["horizontal"] = value, true }),
		numberFlag("--y <bp>", "Inverse: the vertical position on the page, in bp", func(value float64) { q.vertical, q.given["vertical"] = value, true }),
		switchFlag("--open-editor", "Open the first match in the editor", func() { editor.open = true }),
		textFlag("--source-root <dir>", "The directory the source paths are relative to", &editor.sourceRoot),
		valueFlag("--editor-argv <json>", "The editor's command line as a JSON list", func(text string) error {
			value, err := ojson.Decode(strings.NewReader(text))
			if err != nil {
				failRuntime("%s", jsonMessage(err))
			}
			list, ok := value.([]any)
			editor.arguments, editor.hasArguments = list, true
			if !ok {
				editor.arguments = nil
			}
			return nil
		}),
		integerFlag("--match-index <n>", "Open this match rather than the first", func(value int64) { editor.match, editor.hasMatch = value, true }),
		integerFlag("--origin-index <n>", "Open this origin of the match", func(value int64) { editor.origin, editor.hasOrigin = value, true }),
		textFlag("-o, --output <dir>", "Where the editor's request is written", &editor.output),
	}
}

// forward is SourceMap.forward: the words whose origins overlap the selection.
func forward(candidates []syncWord, q query) []syncWord {
	finish := q.line
	if q.given["end_line"] {
		finish = q.endLine
	}
	if !(q.line > 0 && finish >= q.line) {
		failRuntime("Invalid source selection lines")
	}
	if (q.given["column"] && q.column <= 0) || (q.given["end_column"] && q.endColumn <= 0) {
		failRuntime("Invalid source selection column")
	}
	start := 1.0
	if q.given["column"] {
		start = float64(q.column)
	}
	finishColumn := math.Inf(1)
	switch {
	case q.given["end_column"]:
		finishColumn = float64(q.endColumn)
	case q.given["column"] && !q.given["end_line"]:
		finishColumn = float64(q.column + 1)
	}
	if finish == q.line && finishColumn <= start {
		failRuntime("Reversed source selection")
	}
	matches := []syncWord{}
	for _, word := range candidates {
		for _, origin := range word.word.Origins {
			if overlaps(origin, q.file, [2]float64{float64(q.line), float64(finish)}, [2]float64{start, finishColumn}) {
				matches = append(matches, word)
				break
			}
		}
	}
	return narrowest(matches, q)
}

func normalizeSourceArg(value string, slash func(string) string) string { return slash(value) }

// overlaps is SourceMap.origin_overlaps?: an origin covers line..end_line, its characters the
// first column on its first line and the end column on its last.
func overlaps(origin sourcemap.Origin, file string, lines, columns [2]float64) bool {
	first := float64(origin.Line)
	last := first
	if origin.EndLine != nil {
		last = float64(*origin.EndLine)
	}
	if origin.File != file || first > lines[1] || last < lines[0] {
		return false
	}
	if len(origin.Characters) < 2 {
		return true
	}
	begin, end := float64(origin.Characters[0]+1), float64(origin.Characters[1]+1)
	return compare(first, begin, lines[1], columns[1]) < 0 && compare(last, end, lines[0], columns[0]) > 0
}

// compare is [a, b] <=> [c, d].
func compare(a, b, c, d float64) int {
	switch {
	case a < c:
		return -1
	case a > c:
		return 1
	case b < d:
		return -1
	case b > d:
		return 1
	}
	return 0
}

// inverse is SourceMap.inverse: the words with a box on the page around the point.
func inverse(candidates []syncWord, q query) []syncWord {
	matches := []syncWord{}
	if q.given["file"] {
		return matches
	}
	for _, word := range candidates {
		for _, box := range word.boxesOnPage(q.page) {
			if contains4(box, q.horizontal, q.vertical) {
				matches = append(matches, word)
				break
			}
		}
	}
	return matches
}

// boxesOnPage is SourceWordGroups.boxes: a word's (or its fragments') boxes on the page.
func (w syncWord) boxesOnPage(page int64) [][]float64 {
	if !w.fragmented {
		if w.word.Page == page {
			return w.word.Boxes
		}
		return nil
	}
	result := [][]float64{}
	for _, fragment := range w.fragments {
		if fragment.page == page {
			result = append(result, fragment.boxes...)
		}
	}
	return result
}

// contains4 is Geometry.contains?.
func contains4(box []float64, x, y float64) bool {
	if len(box) != 4 {
		failRuntime("Invalid geometry vector")
	}
	for _, number := range box {
		if math.IsInf(number, 0) || math.IsNaN(number) {
			failRuntime("Nonfinite geometry coordinate")
		}
	}
	if !(box[0] <= box[2] && box[1] <= box[3]) {
		failRuntime("Reversed geometry box")
	}
	return x >= box[0] && x <= box[2] && y >= box[1] && y <= box[3]
}

// openEditor is ProductCLI#open_source_editor with SourceEditor#open: an explicit local
// opening of the selected origin's file.
func openEditor(matches []syncWord, sourceMap *sourcemap.Map, options editorOptions) ojson.Object {
	if options.sourceRoot == "" || !options.hasArguments {
		failRuntime("Opening an editor requires --source-root and --editor-argv; placeholders: {file}, {line}, {column}")
	}
	selected := candidate(matches, options.match, options.hasMatch, "--match-index")
	origin := candidate(selected.word.Origins, options.origin, options.hasOrigin, "--origin-index")
	output := options.output
	if output == "" {
		// The editor's scratch is relatex's own, in the cache: never in the calling directory.
		output = filepath.Join(command.CacheRoot(), "editor")
	}
	scratch := filepath.Join(workspaceRoot(output), "_scratch")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		panic(systemFailureAt(err, "rb_dir_s_mkdir"))
	}
	workspace := makeTemporary(scratch, "editor-")
	root := realpath(options.sourceRoot)
	resolver := artifacts.New(root, sourceMap.SourceFiles, nil)
	words := []string{}
	for _, argument := range options.arguments {
		text, ok := argument.(string)
		if !ok {
			failRuntime("Editor arguments must be a nonempty string array")
		}
		words = append(words, text)
	}
	if len(words) == 0 {
		failRuntime("Editor arguments must be a nonempty string array")
	}
	return launch(resolver, origin, words, workspace)
}

var placeholder = regexp.MustCompile(`\{(?:file|line|column)\}`)

func launch(resolver *artifacts.Resolver, origin sourcemap.Origin, words []string, workspace string) ojson.Object {
	file := resolver.Resolve(origin.File)
	column := int64(1)
	switch {
	case origin.NativeColumn != nil:
		column = *origin.NativeColumn
	case len(origin.Characters) > 0:
		column = origin.Characters[0] + 1
	}
	replacements := map[string]string{
		"{file}":   file,
		"{line}":   strconv.FormatInt(origin.Line, 10),
		"{column}": strconv.FormatInt(column, 10),
	}
	arguments := make([]any, len(words))
	for index, word := range words {
		words[index] = placeholder.ReplaceAllStringFunc(word, func(key string) string { return replacements[key] })
	}
	executable := command.Executable(words[0])
	if executable == "" {
		failRuntime("Editor executable unavailable")
	}
	words[0] = executable
	for index, word := range words {
		arguments[index] = word
	}
	log := filepath.Join(workspace, "editor.log")
	logFile, err := os.Create(log)
	if err != nil {
		panic(systemCall(err))
	}
	defer func() {
		if err := logFile.Close(); err != nil {
			panic(systemCall(err))
		}
	}()
	environment := map[string]string{"TMPDIR": filepath.Join(workspace, "_tmp"), "XDG_CACHE_HOME": filepath.Join(workspace, "_cache"),
		"XDG_CONFIG_HOME": filepath.Join(workspace, "_config")}
	if runtime.GOOS == "windows" {
		environment["TMP"], environment["TEMP"] = environment["TMPDIR"], environment["TMPDIR"]
	}
	for _, directory := range environment {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			panic(systemFailureAt(err, "rb_dir_s_mkdir"))
		}
	}
	process := overload.Command(words[0], words[1:]...)
	process.Env = command.Environment(environment)
	process.Stdout, process.Stderr = logFile, logFile
	process.SysProcAttr = command.DetachedAttributes()
	if err := process.Start(); err != nil {
		panic(systemCall(err))
	}
	go func() { _ = process.Wait() }()
	return ojson.Object{{"status", "launched"}, {"pid", int64(process.Process.Pid)}, {"arguments", arguments}, {"log", log},
		{"source_precision", origin.Precision}, {"scope", "Explicit local editor opening; no content qualification"}}
}

func candidate[T any](candidates []T, index int64, given bool, flag string) T {
	if len(candidates) == 0 {
		failRuntime("Source query has no candidates")
	}
	if !given && len(candidates) > 1 {
		failRuntime("Source query is ambiguous; select %s", flag)
	}
	if index < 0 || index >= int64(len(candidates)) {
		failRuntime("Invalid %s", flag)
	}
	return candidates[index]
}

// extent is the source range of an origin: first line and column, last line and column.
type extent struct{ line, column, endLine, endColumn float64 }

func extentOf(origin sourcemap.Origin) (extent, bool) {
	if len(origin.Characters) < 2 {
		return extent{}, false
	}
	first := float64(origin.Line)
	last := first
	if origin.EndLine != nil {
		last = float64(*origin.EndLine)
	}
	return extent{first, float64(origin.Characters[0]), last, float64(origin.Characters[1])}, true
}

// inside is whether e lies within outer and is not the same range.
func (e extent) inside(outer extent) bool {
	return e != outer && compare(outer.line, outer.column, e.line, e.column) <= 0 &&
		compare(e.endLine, e.endColumn, outer.endLine, outer.endColumn) <= 0
}

// narrowest drops, among the math words a selection overlaps, those whose range holds the
// range of another match: clicking on g(s) also overlaps the equation number, whose range is
// the whole row, and the token the user chose is the better answer.
func narrowest(matches []syncWord, q query) []syncWord {
	lines := [2]float64{float64(q.line), float64(max(q.line, q.endLine))}
	ranges := make([]extent, len(matches))
	mathWord := make([]bool, len(matches))
	for index, word := range matches {
		for _, origin := range word.word.Origins {
			if found, ok := extentOf(origin); ok && origin.Precision == "math" &&
				origin.File == q.file && found.line <= lines[1] && found.endLine >= lines[0] {
				ranges[index], mathWord[index] = found, true
				break
			}
		}
	}
	kept := []syncWord{}
	for index, word := range matches {
		wider := false
		for other := range matches {
			wider = wider || (mathWord[index] && mathWord[other] && ranges[other].inside(ranges[index]))
		}
		if !wider {
			kept = append(kept, word)
		}
	}
	return kept
}
