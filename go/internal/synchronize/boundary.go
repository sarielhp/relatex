package synchronize

import (
	"errors"

	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Options are GlyphSourceMap.new's arguments.
type Options struct {
	GlyphMap, PDF, Synctex, Stream, SourceDirectory string
	SourceFiles                                     []any
	Prefixes                                        map[string]string
}

// Capture is GlyphSourceMap.new(...).capture.
func Capture(options Options) map[string]any {
	files := make([]SourceFileInput, 0, len(options.SourceFiles))
	for _, value := range options.SourceFiles {
		row, ok := value.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", value)
		}
		dirVal, hasDir := row["directory"]
		if !hasDir {
			stagefail.LookupFail("directory")
		}
		if dirVal != nil && dirVal != false {
			files = append(files, SourceFileInput{Directory: true})
			continue
		}
		pathVal, hasPath := row["path"]
		if !hasPath {
			stagefail.LookupFail("path")
		}
		pathText, ok := pathVal.(string)
		if !ok {
			stagefail.Fail("expected a string, got %T", pathVal)
		}
		shaVal, hasSHA := row["sha256"]
		if !hasSHA {
			stagefail.LookupFail("sha256")
		}
		shaText, ok := shaVal.(string)
		if !ok {
			stagefail.Fail("expected a string, got %T", shaVal)
		}
		files = append(files, SourceFileInput{
			Path:   pathText,
			SHA256: shaText,
		})
	}
	res, err := CaptureTyped(TypedOptions{
		GlyphMap:        options.GlyphMap,
		PDF:             options.PDF,
		Synctex:         options.Synctex,
		Stream:          options.Stream,
		SourceDirectory: options.SourceDirectory,
		SourceFiles:     files,
		Prefixes:        options.Prefixes,
	})
	if err != nil {
		stagefail.Fail("%v", err)
	}
	result, err := res.Map()
	if err != nil {
		panic(err)
	}
	return result
}

// Map encodes a captured source map at the canonical JSON boundary.
func (res *Result) Map() (map[string]any, error) {
	groups, err := res.groups()
	if err != nil {
		return nil, err
	}
	words := make([]any, len(res.Words))
	for index, word := range res.Words {
		words[index] = wordToMap(word)
	}
	logical := make([]any, len(groups))
	for index, group := range groups {
		logical[index] = group.Map()
	}
	pages := make([]any, len(res.Pages))
	for index, page := range res.Pages {
		pages[index] = map[string]any{"number": page.Number, "width": page.Width, "height": page.Height}
	}
	sourceFiles := map[string]any{}
	for name, sha := range res.SourceFiles {
		sourceFiles[name] = sha
	}
	sources := map[string]any{}
	for name, entry := range res.Sources {
		record := map[string]any{
			"id": entry.ID, "file": entry.File, "sha256": entry.SHA256,
			"bytes": entry.Bytes, "role": entry.Role, "encoding": entry.Encoding,
		}
		if entry.HasText {
			record["text"] = entry.Text
		}
		sources[name] = record
	}
	coordinates := res.Coordinates
	if coordinates == (CoordinateSpec{}) {
		coordinates = DefaultCoordinates
	}
	out := map[string]any{
		"schema_version":   res.SchemaVersion,
		"pdf_sha256":       res.PDFSHA256,
		"synctex_sha256":   res.SynctexSHA256,
		"glyph_map_sha256": res.GlyphMapSHA256,
		"coordinates":      map[string]any{"unit": coordinates.Unit, "origin": coordinates.Origin, "source": coordinates.Source},
		"pages":            pages,
		"source_files":     sourceFiles,
		"words":            words,
		"logical_words":    logical,
		"sources":          sources,
		"precision_policy": res.PrecisionPolicy,
	}
	out["index"] = res.index(groups).Map()
	return out, nil
}

func wordToMap(w *WordRecord) map[string]any {
	boxes := make([]any, len(w.Boxes))
	for index, b := range w.Boxes {
		boxes[index] = []any{b[0], b[1], b[2], b[3]}
	}
	origins := make([]any, len(w.Origins))
	for index, o := range w.Origins {
		origins[index] = originToMap(o)
	}
	row := map[string]any{
		"id":               w.ID,
		"page":             w.Page,
		"text":             w.Text,
		"normalized_text":  w.NormalizedText,
		"boxes":            boxes,
		"baseline":         []any{w.Baseline[0], w.Baseline[1]},
		"lines":            []any{w.Lines[0], w.Lines[1]},
		"source_precision": w.SourcePrecision,
		"origins":          origins,
	}
	if w.TransformUnknown {
		row["transform_unknown"] = true
	}
	if w.Continues != "" {
		row["continues"] = w.Continues
	}
	if len(w.Letters) > 0 {
		letters := make([]any, len(w.Letters))
		for index, l := range w.Letters {
			lboxes := make([]any, len(l.Boxes))
			for at, b := range l.Boxes {
				lboxes[at] = []any{b[0], b[1], b[2], b[3]}
			}
			lorigins := make([]any, len(l.Origins))
			for at, o := range l.Origins {
				lorigins[at] = originToMap(o)
			}
			letters[index] = map[string]any{"text": l.Text, "boxes": lboxes, "origins": lorigins}
		}
		row["letters"] = letters
	}
	return row
}

func originToMap(o Origin) map[string]any {
	return sourceOrigin(o).Map()
}

func sourceOrigin(o Origin) *sourcemap.SourceOrigin {
	origin := &sourcemap.SourceOrigin{Origin: sourcemap.Origin{File: o.File, Line: o.Line, Precision: o.Precision},
		SourceSHA256: o.SourceSHA256}
	if o.HasEndLine {
		origin.EndLine = &o.EndLine
	}
	if o.HasChars {
		origin.Characters = o.Characters[:]
	}
	if o.HasBytes {
		origin.ByteOffsets = o.ByteOffsets[:]
	}
	return origin
}

func (res *Result) groups() ([]sourcemap.Group, error) {
	byID := make(map[string]*WordRecord, len(res.Words))
	for _, word := range res.Words {
		if word == nil {
			return nil, errors.New("runtime error: invalid memory address or nil pointer dereference")
		}
		byID[word.ID] = word
	}
	groups := make([]sourcemap.Group, len(res.LogicalWords))
	for index, logical := range res.LogicalWords {
		chain := make([]sourcemap.Fragment, len(logical.WordIDs))
		for at, id := range logical.WordIDs {
			word, ok := byID[id]
			if !ok {
				return nil, stagefail.Failure{Message: `key not found: "id"`, Lookup: true}
			}
			chain[at] = groupFragment(word)
		}
		group, err := sourcemap.Record(chain, []sourcemap.SourceOrigin{*sourceOrigin(logical.Origin)})
		if err != nil {
			return nil, err
		}
		groups[index] = group
	}
	return groups, nil
}

func groupFragment(word *WordRecord) sourcemap.Fragment {
	boxes := make([][4]any, len(word.Boxes))
	for index, box := range word.Boxes {
		boxes[index] = [4]any{box[0], box[1], box[2], box[3]}
	}
	return sourcemap.Fragment{ID: word.ID, Page: word.Page, Text: word.Text, Boxes: boxes,
		Baseline: [2]any{word.Baseline[0], word.Baseline[1]}}
}

func (res *Result) index(groups []sourcemap.Group) *sourcemap.SourceIndex {
	starts := make(map[string]sourcemap.Group, len(groups))
	members := map[string]bool{}
	if res.SchemaVersion == Schema || res.SchemaVersion == "source-map-1.2" {
		for _, group := range groups {
			starts[group.Fragments[0].ID] = group
			for _, fragment := range group.Fragments {
				members[fragment.ID] = true
			}
		}
	}
	index := &sourcemap.SourceIndex{}
	for _, word := range res.Words {
		if group, ok := starts[word.ID]; ok {
			for _, origin := range group.Origins {
				index.Add(group.ID, origin.Origin)
			}
			continue
		}
		if members[word.ID] {
			continue
		}
		for _, origin := range word.Origins {
			index.Add(word.ID, sourceOrigin(origin).Origin)
		}
	}
	return index
}
