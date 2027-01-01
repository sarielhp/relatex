// Package synchronize is the Go port of the 05-synchronize stage (decision 066): the source
// map built from TeX's own glyph map (Relatex::GlyphSourceMap, GlyphMap, SourceAlignment,
// MathPlacement). Every typeset word gets its page boxes from TeX, the source lines TeX
// recorded, and characters placed by aligning the word with the source text.
package synchronize

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/mathtokens"
	"github.com/sarielhp/relatex/internal/omap"
)

const (
	boundary = 1
	lineEnd  = 4
	unknown  = 8
)

var spPerBP = 65_536.0 / geometry.SPToBP(65_536)

// CoordinateSpec describes the coordinate system of the glyph map.
type CoordinateSpec struct {
	Unit   string
	Origin string
	Source string
}

// DefaultCoordinates is GlyphMap::COORDINATES.
var DefaultCoordinates = CoordinateSpec{
	Unit:   "bp",
	Origin: "top-left",
	Source: "TeX shipout glyph map (decision 066)",
}

// PageSize holds a page's number and dimensions in bp.
type PageSize struct {
	Number int64
	Width  float64
	Height float64
}

type glyph struct {
	index                                  int
	text                                   string
	x, y, w, h, d                          int64
	tag, before, after, atag, formula, flg int64
	matrix                                 []float64
}

func (g *glyph) box() [4]float64 {
	a, b, c, e := 1.0, 0.0, 0.0, 1.0
	if g.matrix != nil {
		a, b, c, e = g.matrix[0], g.matrix[1], g.matrix[2], g.matrix[3]
	}
	x, y := float64(g.x), float64(g.y)
	depth := float64(-g.d)
	offsets := [4][2]float64{{0, depth}, {float64(g.w), depth}, {0, float64(g.h)}, {float64(g.w), float64(g.h)}}
	xs, ys := make([]float64, 4), make([]float64, 4)
	for index, offset := range offsets {
		dx, dy := offset[0], offset[1]
		xs[index] = x + float64(a*dx) + float64(c*dy)
		ys[index] = y - (float64(b*dx) + float64(e*dy))
	}
	return [4]float64{scaled(minimum(xs)), scaled(minimum(ys)), scaled(maximum(xs)), scaled(maximum(ys))}
}

func scaled(value float64) float64 { return roundDigits(value/spPerBP, 4) }

func roundDigits(number float64, digits int) float64 {
	if number == 0 || math.IsInf(number, 0) || math.IsNaN(number) {
		return number
	}
	_, binexp := math.Frexp(number)
	limitOver := binexp/3 - 1
	if binexp > 0 {
		limitOver = binexp / 4
	}
	if digits >= 17-limitOver {
		return number
	}
	limitUnder := binexp / 4
	if binexp > 0 {
		limitUnder = binexp/3 + 1
	}
	if digits < -limitUnder {
		return 0
	}
	scale := math.Pow(10, float64(digits))
	f := math.Round(number * scale)
	if scale != 1.0 {
		if number > 0 && (f+0.5)/scale <= number {
			f++
		} else if number < 0 && (f-0.5)/scale >= number {
			f--
		}
	}
	return f / scale
}

func minimum(values []float64) float64 {
	result := values[0]
	for _, value := range values[1:] {
		if value < result {
			result = value
		}
	}
	return result
}

func maximum(values []float64) float64 {
	result := values[0]
	for _, value := range values[1:] {
		if value > result {
			result = value
		}
	}
	return result
}

type word struct {
	id       string
	page     int64
	glyphs   []*glyph
	attached int64
}

func (w *word) text() string {
	var builder strings.Builder
	for _, g := range w.glyphs {
		builder.WriteString(g.text)
	}
	return builder.String()
}

func (w *word) tag() int64    { return w.glyphs[0].tag }
func (w *word) before() int64 { return w.glyphs[0].before }

func (w *word) after() int64 {
	result := w.glyphs[0].after
	for _, g := range w.glyphs[1:] {
		result = max(result, g.after)
	}
	return result
}

func (w *word) afterTag() int64 {
	best := w.glyphs[0]
	for _, g := range w.glyphs[1:] {
		if g.after > best.after {
			best = g
		}
	}
	return best.atag
}

func (w *word) formula() int64 {
	for _, g := range w.glyphs {
		if g.formula > 0 {
			return g.formula
		}
	}
	return 0
}

func (w *word) unknown() bool {
	for _, g := range w.glyphs {
		if g.flg&unknown != 0 {
			return true
		}
	}
	return false
}

func (w *word) lineEnd() bool { return w.glyphs[len(w.glyphs)-1].flg&lineEnd != 0 }

func (w *word) baseline() [2]float64 {
	return [2]float64{scaled(float64(w.glyphs[0].x)), scaled(float64(w.glyphs[0].y))}
}

func (w *word) box() [4]float64 {
	boxes := make([][4]float64, len(w.glyphs))
	for index, g := range w.glyphs {
		boxes[index] = g.box()
	}
	pick := func(at int, choose func([]float64) float64) float64 {
		values := make([]float64, len(boxes))
		for index, box := range boxes {
			values[index] = box[at]
		}
		return choose(values)
	}
	return [4]float64{pick(0, minimum), pick(1, minimum), pick(2, maximum), pick(3, maximum)}
}

type glyphMap struct {
	sha256 string
	pages  []glyphPage
	words  []*word
}

type glyphPage struct {
	number        int64
	glyphs        []*glyph
	width, height float64
}

type rawGlyphTable struct {
	Text    []string `json:"text"`
	Font    []int64  `json:"font"`
	Char    []int64  `json:"char"`
	DX      []int64  `json:"dx"`
	DY      []int64  `json:"dy"`
	EX      []int64  `json:"ex"`
	Tag     []int64  `json:"tag"`
	Before  []int64  `json:"before"`
	After   []int64  `json:"after"`
	ATag    []int64  `json:"atag"`
	Formula []int64  `json:"formula"`
	Flags   []int64  `json:"flags"`
}

type rawFontEntry struct {
	Name string `json:"name"`
}

type rawGlyphPage struct {
	Page     *int64          `json:"page"`
	Width    json.RawMessage `json:"width"`
	Height   json.RawMessage `json:"height"`
	Glyphs   json.RawMessage `json:"glyphs"`
	Metrics  json.RawMessage `json:"metrics"`
	Matrices json.RawMessage `json:"matrices"`
	Fonts    json.RawMessage `json:"fonts"`
}

func readGlyphMap(path string) (*glyphMap, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, failError("Missing glyph map")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := &glyphMap{sha256: command.FileDigest(path)}
	reader := bufio.NewReader(bytes.NewReader(data))
	for number := int64(1); ; number++ {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			page, parseErr := parsePage(line, number)
			if parseErr != nil {
				return nil, parseErr
			}
			m.pages = append(m.pages, page)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	for _, page := range m.pages {
		m.words = append(m.words, page.words()...)
	}
	return m, nil
}

func parsePage(line []byte, number int64) (glyphPage, error) {
	var raw rawGlyphPage
	if err := json.Unmarshal(line, &raw); err != nil {
		return glyphPage{}, failErrorf("Invalid glyph map: %v", err)
	}
	if raw.Page == nil || *raw.Page != number {
		return glyphPage{}, failError("Glyph map pages out of order")
	}
	table, err := parseGlyphTable(raw.Glyphs, number)
	if err != nil {
		return glyphPage{}, err
	}
	width, err := parseJSONFloat(raw.Width, "width")
	if err != nil {
		return glyphPage{}, failErrorf("Invalid glyph map page %d: %v", number, err)
	}
	height, err := parseJSONFloat(raw.Height, "height")
	if err != nil {
		return glyphPage{}, failErrorf("Invalid glyph map page %d: %v", number, err)
	}
	metrics, err := decodeMapOrEmpty[[]int64](raw.Metrics, "metrics")
	if err != nil {
		return glyphPage{}, failErrorf("Invalid glyph map page %d: %v", number, err)
	}
	matrices, err := decodeMapOrEmpty[[]float64](raw.Matrices, "matrices")
	if err != nil {
		return glyphPage{}, failErrorf("Invalid glyph map page %d: %v", number, err)
	}
	fonts, err := decodeMapOrEmpty[rawFontEntry](raw.Fonts, "fonts")
	if err != nil {
		return glyphPage{}, failErrorf("Invalid glyph map page %d: %v", number, err)
	}
	return buildGlyphPage(number, width, height, table, metrics, matrices, fonts)
}

func parseGlyphTable(raw json.RawMessage, number int64) (rawGlyphTable, error) {
	if len(raw) == 0 {
		return rawGlyphTable{}, failErrorf("Invalid glyph map page %d: key not found: \"glyphs\"", number)
	}
	var table rawGlyphTable
	if err := json.Unmarshal(raw, &table); err != nil {
		return rawGlyphTable{}, failErrorf("Invalid glyph map page %d: %v", number, err)
	}
	if table.Text == nil || table.Font == nil || table.Char == nil || table.DX == nil || table.DY == nil ||
		table.EX == nil || table.Tag == nil || table.Before == nil || table.After == nil ||
		table.ATag == nil || table.Formula == nil || table.Flags == nil {
		return rawGlyphTable{}, failErrorf("Invalid glyph map page %d: missing glyph column", number)
	}
	size := len(table.Text)
	lengths := []int{len(table.Font), len(table.Char), len(table.DX), len(table.DY), len(table.EX),
		len(table.Tag), len(table.Before), len(table.After), len(table.ATag), len(table.Formula), len(table.Flags)}
	for _, n := range lengths {
		if n != size {
			return rawGlyphTable{}, failError("Glyph map columns differ in length")
		}
	}
	return table, nil
}

func buildGlyphPage(number int64, width, height float64, table rawGlyphTable, metrics map[string][]int64, matrices map[string][]float64, fonts map[string]rawFontEntry) (glyphPage, error) {
	page := glyphPage{number: number, width: scaled(width), height: scaled(height)}
	x, y := int64(0), int64(0)
	for index := range table.Text {
		x += table.DX[index]
		y += table.DY[index]
		g, err := buildGlyph(table, metrics, matrices, fonts, index, x, y)
		if err != nil {
			return glyphPage{}, failErrorf("Invalid glyph map page %d: %v", number, err)
		}
		page.glyphs = append(page.glyphs, g)
	}
	return page, nil
}

func buildGlyph(table rawGlyphTable, metrics map[string][]int64, matrices map[string][]float64, fonts map[string]rawFontEntry, index int, x, y int64) (*glyph, error) {
	fontKey := strconv.FormatInt(table.Font[index], 10)
	key := fontKey + ":" + strconv.FormatInt(table.Char[index], 10)
	metric, ok := metrics[key]
	if !ok {
		return nil, fmt.Errorf("key not found: %q", key)
	}
	if len(metric) < 3 {
		return nil, fmt.Errorf("metric %q too short", key)
	}
	w, h, d := metric[0], metric[1], metric[2]
	if expansion := table.EX[index]; expansion != 0 {
		w = int64(math.Round(float64(w) * (1 + (float64(expansion) / 1_000_000.0))))
	}
	g := &glyph{
		index: index, text: table.Text[index], x: x, y: y, w: w, h: h, d: d,
		tag: table.Tag[index], before: table.Before[index], after: table.After[index],
		atag: table.ATag[index], formula: table.Formula[index], flg: table.Flags[index],
	}
	if g.formula > 0 {
		fontEntry, hasFont := fonts[fontKey]
		if !hasFont {
			return nil, fmt.Errorf("expected font object for %q", fontKey)
		}
		g.text = mathtokens.Decode(fontEntry.Name, int(table.Char[index]), g.text)
	}
	if entries, hasMat := matrices[strconv.Itoa(index+1)]; hasMat {
		if len(entries) < 4 {
			return nil, fmt.Errorf("matrix %d too short", index+1)
		}
		g.matrix = append([]float64(nil), entries[:4]...)
	}
	return g, nil
}

func parseJSONFloat(raw json.RawMessage, name string) (float64, error) {
	if len(raw) == 0 {
		return 0, fmt.Errorf("key not found: %q", name)
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, err
	}
	return value, nil
}

func decodeMapOrEmpty[V any](raw json.RawMessage, name string) (map[string]V, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("key not found: %q", name)
	}
	if bytes.Equal(trimmed, []byte("[]")) {
		return map[string]V{}, nil
	}
	var out map[string]V
	if err := json.Unmarshal(trimmed, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("expected an object for %q", name)
	}
	return out, nil
}

func (m *glyphMap) pageSizes() []PageSize {
	result := make([]PageSize, len(m.pages))
	for index, page := range m.pages {
		result[index] = PageSize{Number: page.number, Width: page.width, Height: page.height}
	}
	return result
}

func (p glyphPage) words() []*word {
	result := []*word{}
	for _, run := range sliceWhen(p.glyphs, func(left, _ *glyph) bool { return left.flg&boundary != 0 }) {
		formula := int64(0)
		for _, g := range run {
			if g.formula > 0 {
				formula = g.formula
				break
			}
		}
		for _, piece := range sliceWhen(run, func(left, right *glyph) bool { return left.formula != right.formula }) {
			if blank(piece) {
				continue
			}
			attached := int64(0)
			if piece[0].formula == 0 {
				attached = formula
			}
			result = append(result, &word{
				id: fmt.Sprintf("g%d-%d", p.number, piece[0].index), page: p.number,
				glyphs: piece, attached: attached,
			})
		}
	}
	return result
}

func blank(piece []*glyph) bool {
	for _, g := range piece {
		if stripSpace(g.text) != "" {
			return false
		}
	}
	return true
}

func sliceWhen(glyphs []*glyph, split func(left, right *glyph) bool) [][]*glyph {
	if len(glyphs) == 0 {
		return nil
	}
	result := [][]*glyph{{glyphs[0]}}
	for index := 1; index < len(glyphs); index++ {
		if split(glyphs[index-1], glyphs[index]) {
			result = append(result, []*glyph{})
		}
		result[len(result)-1] = append(result[len(result)-1], glyphs[index])
	}
	return result
}

func synctexInputs(path string) (*omap.Map[int64, string], error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, failError("Missing SyncTeX data")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var reader io.Reader = file
	if strings.HasSuffix(path, ".gz") {
		decompressed, gzipErr := gzip.NewReader(file)
		if gzipErr != nil {
			return nil, gzipErr
		}
		defer func() { _ = decompressed.Close() }()
		reader = decompressed
	}
	inputs := omap.New[int64, string]()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1<<20), 1<<30)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		rest, ok := strings.CutPrefix(line, "Input:")
		if !ok {
			continue
		}
		tag, name, _ := strings.Cut(rest, ":")
		number, convErr := strconv.ParseInt(tag, 10, 64)
		if convErr != nil {
			return nil, fmt.Errorf("invalid value for Integer(): %q", tag)
		}
		inputs.Set(number, name)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return inputs, nil
}
