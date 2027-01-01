package a11ylint

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Paper is what the lint reads: the source files, the sidecar and, when there is one, the last
// conversion's figures.
type Paper struct {
	hints   *authorhints.Hints // of the author, once the lint has read them
	Root    string
	Files   []*File
	Sidecar *figdesc.Sidecar
	// Directory is the paper's source directory, where relatex/hints.json holds author hints (decision
	// 122); "" when the caller does not give it.
	Directory string
	// Drawings are the last conversion's figures that no \includegraphics names (TikZ and other
	// drawings), by their sidecar names, with whether something describes them.
	Drawings []Drawing
	// Complex are the last conversion's figures that look complex (decision 110), with whether a
	// long description reached the export.
	Complex []ComplexFigure
	// Included are the last conversion's figures included from a file, with where TeX included them
	// (decision 115); nil without a conversion that recorded it.
	Included []IncludedFigure
	// SourceMap is the last conversion's line-to-page map (the bundle's source_map), for Crops;
	// nil without a conversion that recorded it.
	SourceMap map[string]any
	// TypedSourceMap is the typed source map; when set it takes precedence over SourceMap.
	TypedSourceMap *sourcemap.Map
	// QEDKeys are the figure keys of images the last conversion's QED symbols show: marks named "End of
	// proof" by the export (decision 176), no figures to describe.
	QEDKeys map[string]bool
	// Export is the open structural items of the export's accessibility.json (decision 184), nil
	// without one.
	Export         *Export
	images         map[string]exportImage // conversion image span ID to its published identity
	epsKeys        map[graphicPlace]string
	speechDocument *paperdoc.Document // only for conversions carrying author speech hints
}

// WithExportFile reads the export's accessibility.json, when path holds one, and places its open
// items with the conversion's document (WithConversion's) and source map.
func (paper Paper) WithExportFile(path string, document map[string]any) Paper {
	value, err := ojson.ReadFile(path)
	if err != nil {
		return paper
	}
	report, ok := ojson.Plain(value).(map[string]any)
	if !ok {
		return paper
	}
	paper = paper.WithExport(report, document)
	if paper.Export != nil {
		paper.Export.Stale = paper.exportStale(path)
	}
	return paper
}

// WithExport reads an accessibility report: its structural gaps, placed from the item's own file and
// line when the product wrote them, else by looking its node up in the document and the source map.
func (paper Paper) WithExport(report, document map[string]any) Paper {
	var doc *paperdoc.Document
	if document != nil {
		doc = paperdoc.FromMap(document)
	}
	return paper.withExport(decodeExportReport(report), doc, gaplocate.New(document, paper.SourceMap))
}

// A change in any input can change a table header or a graphics search path.
func (paper Paper) sourcesMatchExport() bool {
	for _, file := range paper.Files {
		digest, _ := paper.sourceDigest(file.Path)
		if digest != fmt.Sprintf("%x", sha256.Sum256([]byte(file.Source))) {
			return false
		}
	}
	return len(paper.Files) > 0
}

func (paper Paper) sourceDigest(path string) (string, bool) {
	if paper.TypedSourceMap != nil {
		digest, ok := paper.TypedSourceMap.SourceFiles[path]
		return digest, ok
	}
	value, ok := mapOf(paper.SourceMap["source_files"])[path]
	return strOf(value), ok
}

func (paper Paper) hintsMatchExport(data []byte) bool {
	digest, recorded := paper.sourceDigest(authorhints.FileName)
	if data == nil {
		return !recorded
	}
	return digest == fmt.Sprintf("%x", sha256.Sum256(data))
}

func mapOf(v any) map[string]any { m, _ := v.(map[string]any); return m }
func sliceOf(v any) []any        { s, _ := v.([]any); return s }
func strOf(v any) string         { s, _ := v.(string); return s }
func intOf(v any) int64          { n, _ := v.(int64); return n }

func decodeExportReport(report map[string]any) *ExportReport {
	parsed := &ExportReport{Claimed: report["claim"] != nil}
	for _, value := range sliceOf(report["open_items"]) {
		item := mapOf(value)
		parsed.OpenItems = append(parsed.OpenItems, ExportOpenItem{
			ID:    strOf(item["id"]),
			Count: intOf(item["count"]),
		})
	}
	for _, value := range sliceOf(report["structural"]) {
		row := mapOf(value)
		entry := ExportStructuralRow{
			Check:  strOf(row["check"]),
			Status: strOf(row["status"]),
			Count:  intOf(row["count"]),
		}
		for _, raw := range sliceOf(row["items"]) {
			entry.Items = append(entry.Items, decodeExportItem(mapOf(raw)))
		}
		for _, raw := range sliceOf(row["attested"]) {
			entry.Attested = append(entry.Attested, decodeExportItem(mapOf(raw)))
		}
		parsed.Structural = append(parsed.Structural, entry)
	}
	return parsed
}

func decodeExportItem(item map[string]any) ExportStructuralItem {
	var colours []string
	for _, colour := range sliceOf(item["colours"]) {
		colours = append(colours, strOf(colour))
	}
	return ExportStructuralItem{
		ID:          strOf(item["id"]),
		Block:       strOf(item["block"]),
		Problem:     strOf(item["problem"]),
		Cells:       int(intOf(item["cells"])),
		Colours:     colours,
		SHA:         strOf(item["sha256"]),
		Attestation: strOf(item["attestation"]),
		File:        strOf(item["file"]),
		Line:        int(intOf(item["line"])),
		Caption:     strOf(item["caption"]),
		Text:        strOf(item["text"]),
		Float:       strOf(item["float"]),
		Label:       strOf(item["label"]),
		Number:      strOf(item["number"]),
		Table:       int(intOf(item["table"])),
		Of:          int(intOf(item["of"])),
		Head:        strOf(item["head"]),
	}
}

func resolveCropSourceMap(paper Paper) (sm *sourcemap.Map, err error) {
	defer stagefail.Recover(&err)
	if paper.TypedSourceMap != nil {
		return paper.TypedSourceMap, nil
	}
	if len(paper.SourceMap) == 0 {
		return nil, nil
	}
	decoded, err := decodeCropSourceMap(paper.SourceMap)
	if err != nil {
		panic(err)
	}
	return decoded, nil
}

func requireCropValue[T any](value any, want string) T {
	typed, ok := value.(T)
	if !ok {
		stagefail.Fail("expected %s, got %T", want, value)
	}
	return typed
}

func fetchCropKey[T any](m map[string]any, key, want string) T {
	value, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return requireCropValue[T](value, want)
}

// decodeCropSourceMap decodes the map's selected words (logical words in place of fragments)
// and page sizes into the typed sourcemap.Map used by Crops.
func decodeCropSourceMap(m map[string]any) (*sourcemap.Map, error) {
	selected, err := sourcemap.Selection(m)
	if err != nil {
		return nil, err
	}
	words := make([]sourcemap.Word, len(selected))
	for index, word := range selected {
		words[index] = decodeCropWord(word)
	}
	pages, err := sourcemap.DecodePages(fetchCropKey[[]any](m, "pages", "an array"))
	if err != nil {
		return nil, err
	}
	return &sourcemap.Map{Pages: pages, Words: words}, nil
}

func decodeCropWord(word map[string]any) sourcemap.Word {
	rawBoxes := fetchCropKey[[]any](word, "boxes", "an array")
	boxes := make([][]float64, len(rawBoxes))
	for index, value := range rawBoxes {
		values := requireCropValue[[]any](value, "an array")
		box := make([]float64, len(values))
		for at, coord := range values {
			number, ok := canonjson.AsNumber(coord)
			if !ok {
				number = math.NaN()
			}
			box[at] = number
		}
		boxes[index] = box
	}
	rawOrigins := fetchCropKey[[]any](word, "origins", "an array")
	origins := make([]sourcemap.Origin, len(rawOrigins))
	for index, value := range rawOrigins {
		origin := requireCropValue[map[string]any](value, "an object")
		parsed := sourcemap.Origin{
			File: fetchCropKey[string](origin, "file", "a string"),
			Line: fetchCropKey[int64](origin, "line", "an integer"),
		}
		if endVal, ok := origin["end_line"]; ok {
			end := requireCropValue[int64](endVal, "an integer")
			parsed.EndLine = &end
		}
		origins[index] = parsed
	}
	return sourcemap.Word{Page: fetchCropKey[int64](word, "page", "an integer"), Boxes: boxes, Origins: origins}
}

func parseAuthorHints(sources []authorhints.Source, data, schemaBytes []byte) (*authorhints.Hints, error) {
	value, err := canonjson.Decode(strings.NewReader(string(schemaBytes)))
	if err != nil {
		return nil, err
	}
	return authorhints.Parse(sources, data, requireCropValue[map[string]any](value, "an object"))
}

func panelReason(grid any) string {
	var raw map[string]any
	switch typed := grid.(type) {
	case *paperdoc.Grid:
		if typed != nil {
			raw = typed.Map()
		}
	case map[string]any:
		raw = typed
	}
	model, err := tablemodel.DecodeGrid(raw)
	if err != nil {
		panic(err)
	}
	return tablemodel.PanelReason(model)
}
