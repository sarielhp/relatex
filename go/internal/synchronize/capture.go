package synchronize

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/mathsource"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/sourcetext"
)

// Schema is GlyphSourceMap::SCHEMA.
const Schema = "source-map-2.0"

var generated = map[string][]string{
	".bbl": {"bibliography", "printbibliography"},
	".toc": {"tableofcontents"},
	".lof": {"listoffigures"},
	".lot": {"listoftables"},
	".ind": {"printindex"},
}

var textSource = regexp.MustCompile(`(?i)\.(?:tex|bib|sty|cls|ltx|cfg|def|lua)\z`)

// SourceFileInput describes one inventoried source file.
type SourceFileInput struct {
	Path      string
	SHA256    string
	Directory bool
}

// TypedOptions holds typed inputs to CaptureTyped.
type TypedOptions struct {
	GlyphMap, PDF, Synctex, Stream, SourceDirectory string
	SourceFiles                                     []SourceFileInput
	Prefixes                                        map[string]string
}

// Letter is one glyph of a math word with its own box and source origin.
type Letter struct {
	Text    string
	Boxes   [][4]float64
	Origins []Origin
}

// WordRecord is one typeset word with its boxes and source origins.
type WordRecord struct {
	ID               string
	Page             int64
	Text             string
	NormalizedText   string
	Boxes            [][4]float64
	Baseline         [2]float64
	Lines            [2]int64
	SourcePrecision  string
	Origins          []Origin
	TransformUnknown bool
	Letters          []Letter
	Continues        string
}

// LogicalWord groups hyphenated word fragments with one combined source origin.
type LogicalWord struct {
	WordIDs []string
	Origin  Origin
}

// CatalogEntry describes one source file included in the map catalog.
type CatalogEntry struct {
	ID       string
	File     string
	SHA256   string
	Bytes    int64
	Role     string
	Encoding string
	Text     string
	HasText  bool
}

// Result is the typed output of CaptureTyped.
type Result struct {
	SchemaVersion   string
	PDFSHA256       string
	SynctexSHA256   string
	GlyphMapSHA256  string
	Coordinates     CoordinateSpec
	Pages           []PageSize
	SourceFiles     map[string]string
	Words           []*WordRecord
	LogicalWords    []LogicalWord
	Sources         map[string]CatalogEntry
	PrecisionPolicy string
}

type source struct {
	text    string
	spans   []*mathsource.Span
	visible *sourcetext.Visible
}

type context struct {
	file          string
	before, after int64
}

type capture struct {
	glyphs     *glyphMap
	pdf        string
	synctex    string
	stream     string
	root       string
	files      map[string]string
	resolver   *artifacts.Resolver
	inputs     *omap.Map[int64, string]
	texts      *omap.Map[string, *source]
	generated  map[int64][]string
	contexts   map[string]*context
	math       *mathPlacement
	generatedO map[int64]*Origin
}

// CaptureTyped builds the typed source map from TeX's glyph map and SyncTeX data.
func CaptureTyped(options TypedOptions) (*Result, error) {
	glyphs, err := readGlyphMap(options.GlyphMap)
	if err != nil {
		return nil, err
	}
	root, err := fspath.Real(options.SourceDirectory)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, entry := range options.SourceFiles {
		if entry.Directory {
			continue
		}
		files[entry.Path] = entry.SHA256
	}
	c := &capture{
		glyphs: glyphs, pdf: options.PDF, synctex: options.Synctex, stream: options.Stream,
		root: root, files: files, generatedO: map[int64]*Origin{},
		resolver: artifacts.New(root, files, options.Prefixes),
	}
	return c.run()
}

func (c *capture) run() (*Result, error) {
	raw, err := synctexInputs(c.synctex)
	if err != nil {
		return nil, err
	}
	c.inputs = omap.New[int64, string]()
	raw.Each(func(tag int64, path string) { c.inputs.Set(tag, c.sourceName(path)) })
	c.texts, err = c.readableSources()
	if err != nil {
		return nil, err
	}
	c.generated = map[int64][]string{}
	raw.Each(func(tag int64, path string) {
		if name, _ := c.inputs.Get(tag); name == "" {
			if calls, ok := generated[extname(path)]; ok {
				c.generated[tag] = calls
			}
		}
	})
	c.contexts = c.wordContexts()
	shipped, err := c.shippedSources()
	if err != nil {
		return nil, err
	}
	c.math, err = newMathPlacement(c.texts, shipped, c.files)
	if err != nil {
		return nil, err
	}
	c.math.prepare(c.formulaSights())
	c.math.alignWords(c.glyphs.words)
	return c.assembleResult()
}

func (c *capture) assembleResult() (*Result, error) {
	visible := omap.New[string, *sourcetext.Visible]()
	c.texts.Each(func(name string, entry *source) { visible.Set(name, entry.visible) })
	aligner := newAlignment(visible)
	placements, err := aligner.align(c.items())
	if err != nil {
		return nil, err
	}
	words := make([]*WordRecord, len(c.glyphs.words))
	byID := map[string]*WordRecord{}
	for index, w := range c.glyphs.words {
		row, mapErr := c.mapWord(w, placements[w.id])
		if mapErr != nil {
			return nil, mapErr
		}
		words[index], byID[w.id] = row, row
	}
	for _, chain := range aligner.chains {
		for at := 0; at+1 < len(chain); at++ {
			byID[chain[at]].Continues = chain[at+1]
		}
	}
	logical, err := c.logicalWords(aligner.chains, placements)
	if err != nil {
		return nil, err
	}
	catalog, err := c.catalog()
	if err != nil {
		return nil, err
	}
	sourceFiles := make(map[string]string, len(c.files))
	maps.Copy(sourceFiles, c.files)
	return &Result{
		SchemaVersion:   Schema,
		PDFSHA256:       command.FileDigest(c.pdf),
		SynctexSHA256:   command.FileDigest(c.synctex),
		GlyphMapSHA256:  c.glyphs.sha256,
		Coordinates:     DefaultCoordinates,
		Pages:           c.glyphs.pageSizes(),
		SourceFiles:     sourceFiles,
		Words:           words,
		LogicalWords:    logical,
		Sources:         catalog,
		PrecisionPolicy: "TeX glyph positions and recorded lines; columns by aligning typeset and source text",
	}, nil
}

func (c *capture) sourceName(path string) string {
	absolute := c.resolver.Translate(path, c.root)
	name, inside := fspath.Cut(c.root, absolute)
	if !inside {
		return ""
	}
	for strings.HasPrefix(name, "./") {
		name = strings.TrimPrefix(name, "./")
	}
	name = strings.ReplaceAll(name, "/./", "/")
	if _, ok := c.files[name]; ok {
		return name
	}
	return ""
}

func (c *capture) readableSources() (*omap.Map[string, *source], error) {
	texts := omap.New[string, *source]()
	for _, name := range c.inputNames() {
		if texts.Has(name) {
			continue
		}
		data, err := os.ReadFile(c.resolver.Resolve(name))
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(data) {
			continue
		}
		text := string(data)
		spans := mathsource.NewSourceText(text, nil).Spans
		masks := make([]sourcetext.Span, len(spans))
		for index, span := range spans {
			masks[index] = sourcetext.Span{Start: span.Start, Stop: span.Stop}
		}
		texts.Set(name, &source{text: text, spans: spans, visible: sourcetext.New(text, masks)})
	}
	return texts, nil
}

func (c *capture) inputNames() []string {
	names := []string{}
	c.inputs.Each(func(_ int64, name string) {
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	})
	return names
}

func (c *capture) shippedSources() ([]formulaSource, error) {
	shipped := []int64{}
	for _, w := range c.glyphs.words {
		if formula := w.formula(); formula > 0 && !slices.Contains(shipped, formula) {
			shipped = append(shipped, formula)
		}
	}
	recorded, err := c.formulaSources()
	if err != nil {
		return nil, err
	}
	result := []formulaSource{}
	for _, formula := range shipped {
		if location, ok := recorded[formula]; ok {
			result = append(result, formulaSource{formula, location})
		}
	}
	return result, nil
}

type rawMathRecord struct {
	Kind    string          `json:"kind"`
	Formula *int64          `json:"formula"`
	Source  json.RawMessage `json:"source"`
}

type rawFormulaSource struct {
	File    string `json:"file"`
	Line    *int64 `json:"line"`
	EndLine *int64 `json:"end_line"`
}

func (c *capture) formulaSources() (map[int64]FormulaLocation, error) {
	sources := map[int64]FormulaLocation{}
	if c.stream == "" {
		return sources, nil
	}
	data, err := os.ReadFile(c.stream)
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReader(bytes.NewReader(data))
	for {
		line, readErr := reader.ReadBytes('\n')
		if bytes.Contains(line, []byte(`"kind":"math"`)) && bytes.Contains(line, []byte(`"source"`)) {
			if parseErr := parseFormulaSource(line, sources); parseErr != nil {
				return nil, parseErr
			}
		}
		if errors.Is(readErr, io.EOF) {
			return sources, nil
		}
	}
}

func parseFormulaSource(line []byte, sources map[int64]FormulaLocation) error {
	var record rawMathRecord
	if err := json.Unmarshal(line, &record); err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(record.Source)
	if record.Kind != "math" || len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("false")) {
		return nil
	}
	var rawLoc rawFormulaSource
	if err := json.Unmarshal(trimmed, &rawLoc); err != nil {
		return fmt.Errorf("expected an object for math source: %w", err)
	}
	if record.Formula == nil {
		return errors.New("key not found: \"formula\"")
	}
	loc := FormulaLocation{File: rawLoc.File}
	if rawLoc.Line != nil {
		loc.Line, loc.HasLine = *rawLoc.Line, true
	}
	if rawLoc.EndLine != nil {
		loc.EndLine, loc.HasEndLine = *rawLoc.EndLine, true
	}
	sources[*record.Formula] = loc
	return nil
}

func (c *capture) wordContexts() map[string]*context {
	words := c.glyphs.words
	own := make([]*context, len(words))
	for index, w := range words {
		own[index] = c.ownContext(w)
	}
	previous := make([]*context, len(words))
	var seen *context
	for index := range words {
		if own[index] != nil {
			seen = own[index]
		}
		previous[index] = seen
	}
	following := make([]*context, len(words))
	seen = nil
	for index := len(words) - 1; index >= 0; index-- {
		if own[index] != nil {
			seen = own[index]
		}
		following[index] = seen
	}
	result := map[string]*context{}
	for index, w := range words {
		result[w.id] = own[index]
		if own[index] == nil {
			result[w.id] = inherit(previous[index], following[index])
		}
	}
	return result
}

func (c *capture) ownContext(w *word) *context {
	beforeFile, _ := c.inputs.Get(w.tag())
	afterFile, _ := c.inputs.Get(w.afterTag())
	if afterFile != "" && afterFile != beforeFile {
		return &context{afterFile, w.after(), w.after()}
	}
	if beforeFile == "" {
		return nil
	}
	return &context{beforeFile, w.before(), w.after()}
}

func inherit(before, after *context) *context {
	if before == nil {
		return after
	}
	if after == nil {
		return before
	}
	if after.file != before.file {
		return after
	}
	return &context{before.file, before.before, max(after.before, after.after)}
}

func (c *capture) items() []*item {
	result := []*item{}
	for _, w := range c.glyphs.words {
		where := c.contexts[w.id]
		if where == nil || !c.texts.Has(where.file) || w.formula() != 0 {
			continue
		}
		if _, isGenerated := c.generated[w.tag()]; isGenerated {
			continue
		}
		chars := []string{}
		for _, g := range w.glyphs {
			for _, char := range strings.NewReplacer(" ", "", "\t", "").Replace(sourcetext.Fold(g.text)) {
				chars = append(chars, string(char))
			}
		}
		last := w.glyphs[len(w.glyphs)-1].text
		result = append(result, &item{
			key: w.id, file: where.file, before: where.before, after: where.after, chars: chars,
			lineEnd: w.lineEnd(), hyphen: slices.Contains(fold.LineBreakHyphens(), last),
		})
	}
	return result
}

func (c *capture) mapWord(w *word, found *placement) (*WordRecord, error) {
	where := c.contexts[w.id]
	if where == nil {
		where = &context{}
	}
	origin, err := c.originFor(w, found, where)
	if err != nil {
		return nil, err
	}
	precision := "none"
	origins := []Origin{}
	if origin != nil {
		precision = origin.Precision
		origins = append(origins, *origin)
	}
	letters, err := c.letters(w)
	if err != nil {
		return nil, err
	}
	text := w.text()
	return &WordRecord{
		ID:               w.id,
		Page:             w.page,
		Text:             text,
		NormalizedText:   norm.NFKC.String(text),
		Boxes:            [][4]float64{w.box()},
		Baseline:         w.baseline(),
		Lines:            [2]int64{w.before(), w.after()},
		SourcePrecision:  precision,
		Origins:          origins,
		TransformUnknown: w.unknown(),
		Letters:          letters,
	}, nil
}

func (c *capture) letters(w *word) ([]Letter, error) {
	origins, err := c.math.letterOrigins(w.id)
	if err != nil || origins == nil {
		return nil, err
	}
	letters := make([]Letter, len(origins))
	for index, origin := range origins {
		g := w.glyphs[index]
		letters[index] = Letter{
			Text:    g.text,
			Boxes:   [][4]float64{g.box()},
			Origins: []Origin{origin},
		}
	}
	return letters, nil
}

func (c *capture) originFor(w *word, found *placement, where *context) (*Origin, error) {
	if formula := w.formula(); formula > 0 {
		if tokens, err := c.math.wordOrigin(w.id); err != nil || tokens != nil {
			return tokens, err
		}
		if mathOrig, err := c.math.origin(formula, where.file, where.before, where.after); err != nil || mathOrig != nil {
			return mathOrig, err
		}
	}
	if _, isGenerated := c.generated[w.tag()]; isGenerated {
		return c.generatedOrigin(w.tag())
	}
	if found != nil && found.precision == "exact" {
		return c.originOf(found)
	}
	if w.attached > 0 {
		if attached, err := c.math.origin(w.attached, where.file, where.before, where.after); err != nil || attached != nil {
			return attached, err
		}
	}
	if found != nil {
		return c.originOf(found)
	}
	if _, known := c.files[where.file]; where.file != "" && known {
		return lineOrigin(c.files, where.file, where.before, where.after)
	}
	return nil, nil
}

func (c *capture) generatedOrigin(tag int64) (*Origin, error) {
	if origin, ok := c.generatedO[tag]; ok {
		return origin, nil
	}
	names := c.generated[tag]
	var origin *Origin
	for _, name := range c.texts.Keys() {
		entry, _ := c.texts.Get(name)
		index := slices.IndexFunc(entry.visible.Calls, func(call sourcetext.Call) bool { return slices.Contains(names, call.Name) })
		if index >= 0 {
			call := entry.visible.Calls[index]
			var err error
			origin, err = c.spanOrigin(name, call.Start, call.Stop, "macro")
			if err != nil {
				return nil, err
			}
			break
		}
	}
	c.generatedO[tag] = origin
	return origin, nil
}

func (c *capture) originOf(found *placement) (*Origin, error) {
	if found.precision == "line" {
		return lineOrigin(c.files, found.file, found.lines[0], found.lines[1])
	}
	return c.spanOrigin(found.file, found.start, found.stop, found.precision)
}

func lineOrigin(files map[string]string, file string, before, after int64) (*Origin, error) {
	sha, ok := files[file]
	if !ok {
		return nil, fmt.Errorf("key not found: %q", file)
	}
	line := max(before, 1)
	origin := &Origin{File: file, Line: line, Precision: "line", SourceSHA256: sha}
	if after > line {
		origin.EndLine, origin.HasEndLine = after, true
	}
	return origin, nil
}

func (c *capture) spanOrigin(file string, start, stop int, precision string) (*Origin, error) {
	entry, _ := c.texts.Get(file)
	return spanOrigin(entry, c.files, file, entry.visible.LineOf(start), entry.visible.LineOf(stop-1), start, stop, precision)
}

func spanOrigin(entry *source, files map[string]string, file string, line, endLine, start, stop int, precision string) (*Origin, error) {
	visible := entry.visible
	first, ok := visible.LineStart(line)
	last, endOK := visible.LineStart(endLine)
	if !ok || !endOK {
		return nil, fmt.Errorf("index %d outside of array bounds", max(line, endLine)-1)
	}
	firstBytes, lastBytes, _ := visible.ByteOffsets(line, endLine, start-first, stop-last)
	return &Origin{
		File:         file,
		Line:         int64(line),
		EndLine:      int64(endLine),
		HasEndLine:   endLine != line,
		Precision:    precision,
		SourceSHA256: files[file],
		Characters:   [2]int64{int64(start - first), int64(stop - last)},
		HasChars:     true,
		ByteOffsets:  [2]int64{int64(firstBytes), int64(lastBytes)},
		HasBytes:     true,
	}, nil
}

func (c *capture) logicalWords(chains [][]string, placements map[string]*placement) ([]LogicalWord, error) {
	result := []LogicalWord{}
	for _, keys := range chains {
		spans := make([]*placement, len(keys))
		valid := true
		for index, key := range keys {
			spans[index] = placements[key]
			valid = valid && spans[index] != nil && spans[index].precision == "exact" && spans[index].file == spans[0].file
		}
		if !valid {
			continue
		}
		origin, err := c.spanOrigin(spans[0].file, spans[0].start, spans[len(spans)-1].stop, "exact")
		if err != nil {
			return nil, err
		}
		result = append(result, LogicalWord{WordIDs: append([]string(nil), keys...), Origin: *origin})
	}
	return result, nil
}

func (c *capture) catalog() (map[string]CatalogEntry, error) {
	names := c.texts.Keys()
	for name := range c.files {
		if textSource.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	result := map[string]CatalogEntry{}
	for _, name := range names {
		path := c.resolver.Resolve(name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if len(data) > 16*1024*1024 {
			return nil, failError("Source catalog text exceeds size limit")
		}
		entry, err := catalogEntry(name, path, data)
		if err != nil {
			return nil, err
		}
		result[name] = entry
	}
	return result, nil
}

func catalogEntry(name, path string, data []byte) (CatalogEntry, error) {
	hash := command.FileDigest(path)
	info, err := os.Stat(path)
	if err != nil {
		return CatalogEntry{}, err
	}
	identity, err := canonjson.Marshal([]any{name, hash})
	if err != nil {
		return CatalogEntry{}, err
	}
	sum := sha256.Sum256(identity)
	entry := CatalogEntry{
		ID: "source:" + hex.EncodeToString(sum[:]), File: name,
		SHA256: hash, Bytes: info.Size(), Role: "original", Encoding: "unavailable",
	}
	if utf8.Valid(data) {
		entry.Encoding, entry.Text, entry.HasText = "UTF-8", string(data), true
	}
	return entry, nil
}

func (c *capture) formulaSights() []formulaSight {
	sights := []formulaSight{}
	for _, w := range c.glyphs.words {
		where := c.contexts[w.id]
		if where == nil {
			where = &context{}
		}
		for _, formula := range []int64{w.formula(), w.attached} {
			if formula > 0 {
				sights = append(sights, formulaSight{formula, where.file, where.before, where.after})
			}
		}
	}
	return sights
}

func extname(path string) string {
	trimmed := strings.TrimLeft(filepath.Base(path), ".")
	ext := filepath.Ext(trimmed)
	if ext == "." {
		return ""
	}
	return ext
}
