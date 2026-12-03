package pdfpaint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paintmodel"
)

// ToolSeries is the release series of the helper of PDFTablePaint and PDFRichTablePaint (decision
// 129, D7 amendment: any 1.28.x on every platform; a patch release keeps the structured text and
// SVG forms, a new series needs verification).
const ToolSeries = "mutool version 1.28."

// SupportedVersion reports whether line, the first line of `mutool -v`, names a release of
// ToolSeries ("mutool version 1.28.5").
func SupportedVersion(line string) bool {
	patch, found := strings.CutPrefix(line, ToolSeries)
	if !found || patch == "" {
		return false
	}
	_, err := strconv.ParseUint(patch, 10, 16)
	return err == nil
}

// tool is the helper itself: RELATEX_MUTOOL, else mutool on PATH (/usr/bin/mutool on Linux, the
// mupdf.com build on Windows); "" when there is none.
func tool() string { return command.Resolve("mutool") }

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func executable(path string) bool { return path != "" && command.IsExecutable(path) }

// TableEntry is one document table queued for PDF paint verification.
type TableEntry struct {
	ID          string
	Rich        bool
	Page        int64
	GridSHA256  string
	Color       string
	Inks        *paintmodel.Inks
	Fragments   []NativeFragment
	root        string
	classicGrid map[string]any
}

// ClassicTableProof is one verified table in a classic table paint proof.
type ClassicTableProof struct {
	ID          string
	Page        int64
	Rules       int64
	Glyphs      int64
	Color       string
	GridSHA256  string
	TraceSHA256 string
}

// RichTableProof is one verified table in a rich table paint proof.
type RichTableProof struct {
	ID         string
	Color      string
	GridSHA256 string
	Fragments  []PageFragment
}

// PageFragment records the geometry verified for a table on one PDF page.
// A mixed document can have classic fragments in its rich table proof.
type PageFragment struct {
	Page        int64
	TraceSHA256 string
	Classic     ClassicMatch
	Rich        *FragmentMatch
}

// MarshalJSON encodes the page fragment using its flat wire record.
func (f PageFragment) MarshalJSON() ([]byte, error) {
	return json.Marshal(f.record())
}

// Check the wire lengths before encoding/json can pad or truncate a fixed array.
type fragmentCoordinates struct {
	Origin        json.RawMessage `json:"origin_bp"`
	GlyphBindings []struct {
		PDF struct{ Baseline []any }
	} `json:"glyph_bindings"`
	RuleBindings []struct {
		PDF struct{ Rect []any }
	} `json:"rule_bindings"`
}

func (c fragmentCoordinates) validate() error {
	if c.Origin != nil {
		var origin []any
		if err := json.Unmarshal(c.Origin, &origin); err != nil {
			return err
		}
		if _, err := geometry.ReadNumbers(origin, 2); err != nil {
			return fmt.Errorf("origin_bp: %w", err)
		}
	}
	for i, binding := range c.GlyphBindings {
		if _, err := geometry.ReadNumbers(binding.PDF.Baseline, 2); err != nil {
			return fmt.Errorf("glyph_bindings[%d].pdf.baseline: %w", i, err)
		}
	}
	for i, binding := range c.RuleBindings {
		if _, err := geometry.ReadNumbers(binding.PDF.Rect, 4); err != nil {
			return fmt.Errorf("rule_bindings[%d].pdf.rect: %w", i, err)
		}
	}
	return nil
}

// UnmarshalJSON reads the flat evidence record. Only a rich match has an origin.
func (f *PageFragment) UnmarshalJSON(data []byte) error {
	var header struct {
		fragmentCoordinates
		Page        int64  `json:"page"`
		TraceSHA256 string `json:"trace_sha256"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return err
	}
	if err := header.validate(); err != nil {
		return err
	}
	fragment := PageFragment{Page: header.Page, TraceSHA256: header.TraceSHA256}
	var match any = &fragment.Classic
	if header.Origin != nil {
		fragment.Rich = new(FragmentMatch)
		match = fragment.Rich
	}
	if err := json.Unmarshal(data, match); err != nil {
		return err
	}
	*f = fragment
	return nil
}

func captureTablesTyped(pdf string, list []TableEntry) (*TableProof, string, error) {
	pdf, _ = filepath.Abs(pdf)
	if len(list) == 0 {
		return nil, "", nil
	}
	for _, table := range list {
		if table.Rich {
			return captureRich(pdf, list)
		}
	}
	pages := []int64{}
	for _, table := range list {
		if !slices.Contains(pages, table.Page) {
			pages = append(pages, table.Page)
		}
	}
	if len(pages) != len(list) {
		fail("Ambiguous PDF ownership: multiple tables on one page")
	}
	if !executable(tool()) {
		fail("PDF paint helper unavailable")
	}
	directory := filepath.Join(command.Scratch("table-paint-"), "evidence")
	if exists(directory) {
		fail("PDF paint output must be new")
	}
	mkdir(directory)
	pdfHash, helperHash := command.FileDigest(pdf), command.FileDigest(tool())
	verifyTool(directory)
	captured := make([]ClassicTableProof, 0, len(list))
	for index, table := range list {
		entry, err := captureClassic(pdf, directory, table, index)
		if err != nil {
			return nil, "", err
		}
		captured = append(captured, entry)
	}
	if command.FileDigest(pdf) != pdfHash || command.FileDigest(tool()) != helperHash {
		fail("PDF paint source or helper changed")
	}
	proof := &TableProof{PDFSHA256: pdfHash, HelperSHA256: helperHash, Classic: captured}
	if err := writeTableProof(directory, proof); err != nil {
		return nil, "", err
	}
	return proof, directory, nil
}

func stageOK(stage stageResult) bool {
	return stage.hasExit && stage.exit == 0 && !stage.timeout
}

func verifyTool(directory string) {
	log := filepath.Join(directory, "helper-version.log")
	stage := runCommandAndReceipt([]string{tool(), "-v"}, directory, log, filepath.Join(directory, "helper-version-stage.json"), 5*time.Second)
	data, _ := os.ReadFile(log)
	if !stageOK(stage) || !SupportedVersion(stripText(string(data))) {
		fail("Unsupported PDF paint helper version")
	}
}

func captureClassic(pdf, directory string, table TableEntry, index int) (ClassicTableProof, error) {
	path := filepath.Join(directory, fmt.Sprintf("table-%d.xml", index+1))
	stage := runCommandAndReceipt(
		command.MutoolDrawCommand(tool(), "-F", "trace", "-o", path, filepath.Base(pdf), strconv.FormatInt(table.Page, 10)),
		filepath.Dir(pdf), filepath.Join(directory, fmt.Sprintf("table-%d.log", index+1)),
		filepath.Join(directory, fmt.Sprintf("table-%d-stage.json", index+1)), 30*time.Second)
	if !stageOK(stage) {
		fail("PDF paint extraction failed")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	found, err := table.verifyClassic(data)
	if err != nil {
		return ClassicTableProof{}, err
	}
	writeClassicMatchJSON(filepath.Join(directory, fmt.Sprintf("table-%d-geometry.json", index+1)), found)
	return ClassicTableProof{
		ID:          table.ID,
		Page:        table.Page,
		Rules:       found.Rules,
		Glyphs:      found.Glyphs,
		Color:       paintmodel.Color,
		GridSHA256:  table.GridSHA256,
		TraceSHA256: command.FileDigest(path),
	}, nil
}

// captureRich is PDFRichTablePaint#capture: a versioned multipage paint proof.
func captureRich(pdf string, list []TableEntry) (*TableProof, string, error) {
	if !executable(tool()) {
		fail("PDF table paint helper unavailable")
	}
	directory := filepath.Join(command.Scratch("rich-table-paint-"), "evidence")
	if exists(directory) {
		fail("PDF table paint output must be new")
	}
	mkdir(directory)
	sourceHash, helperHash := command.FileDigest(pdf), command.FileDigest(tool())
	runRich([]string{tool(), "-v"}, directory, "version", directory, 5*time.Second)
	if data, _ := os.ReadFile(filepath.Join(directory, "version.log")); !SupportedVersion(stripText(string(data))) {
		fail("Unsupported PDF paint helper version")
	}
	products := map[string][]PageFragment{}
	records, fonts, err := captureFonts(pdf, nativeGlyphs(list), filepath.Join(directory, "font-encoding"))
	if err != nil {
		return nil, "", err
	}
	inks := tableInks(list)
	for _, page := range paintPages(list) {
		if err := capturePage(pdf, directory, page, list, fonts, inks, products); err != nil {
			return nil, "", err
		}
	}
	if sourceHash != command.FileDigest(pdf) || helperHash != command.FileDigest(tool()) {
		fail("PDF table paint source/helper changed")
	}
	captured := make([]RichTableProof, 0, len(list))
	for _, table := range list {
		captured = append(captured, RichTableProof{
			ID:         table.ID,
			Color:      table.Color,
			GridSHA256: table.GridSHA256,
			Fragments:  products[table.ID],
		})
	}
	proof := &TableProof{PDFSHA256: sourceHash, HelperSHA256: helperHash, Rich: captured, FontBindings: records}
	if err := writeTableProof(directory, proof); err != nil {
		return nil, "", err
	}
	return proof, directory, nil
}

// capturePage traces one page and records the fragments of every table it carries.
func capturePage(pdf, directory string, page int64, list []TableEntry, fonts paintmodel.FontProof, inks map[string]*paintmodel.Inks, products map[string][]PageFragment) error {
	path := filepath.Join(directory, fmt.Sprintf("page-%d.xml", page))
	runRich(command.MutoolDrawCommand(tool(), "-F", "trace", "-o", path, filepath.Base(pdf), strconv.FormatInt(page, 10)),
		directory, fmt.Sprintf("page-%d", page), filepath.Dir(pdf), 60*time.Second)
	data, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	trace := command.FileDigest(path)
	if fragments := richFragments(list, page); len(fragments) > 0 {
		geometry, err := newRichGeometry(fragments, newInventory(data, page), fonts, inks)
		if err != nil {
			return err
		}
		found := geometry.verify()
		for _, entry := range fragments {
			match := found[entry.id]
			products[entry.id] = append(products[entry.id], PageFragment{Page: page, TraceSHA256: trace, Rich: &match})
		}
	}
	for _, table := range list {
		if table.Rich || table.Page != page {
			continue
		}
		found, err := table.verifyClassic(data)
		if err != nil {
			return err
		}
		products[table.ID] = append(products[table.ID], PageFragment{Page: page, TraceSHA256: trace, Classic: *found})
	}
	return nil
}

// tableInks is each table's inks, by id (paintmodel.GridInk).
func tableInks(list []TableEntry) map[string]*paintmodel.Inks {
	inks := make(map[string]*paintmodel.Inks, len(list))
	for _, table := range list {
		inks[table.ID] = table.Inks
	}
	return inks
}

func runRich(arguments []string, directory, name, workdir string, timeout time.Duration) {
	runTool(arguments, directory, name, workdir, timeout, "Rich table paint extraction failed")
}

// runTool runs one extraction helper with its log and stage receipt in directory; a failed
// run is the failure message.
func runTool(arguments []string, directory, name, workdir string, timeout time.Duration, failure string) {
	log := filepath.Join(directory, name+".log")
	stage := runCommandAndReceipt(arguments, workdir, log, filepath.Join(directory, name+"-stage.json"), timeout)
	if !stageOK(stage) && !recoveredStage(stage, log) {
		fail("%s", failure)
	}
}

// recoveredStage: mutool exited 1 only because MuPDF drew the pages past content it could not read
// (command.Recovered; papers3/0786's shading), which paints no text or table glyph.
func recoveredStage(stage stageResult, log string) bool {
	if !stage.hasExit || stage.exit != 1 || stage.timeout {
		return false
	}
	data, err := os.ReadFile(log)
	if err != nil {
		return false
	}
	_, recovered := command.Recovered(data)
	return recovered
}

func nativeGlyphs(list []TableEntry) []paintmodel.NativeGlyphInput {
	result := []paintmodel.NativeGlyphInput{}
	for _, table := range list {
		for _, fragment := range table.Fragments {
			result = append(result, fragment.Glyphs...)
		}
	}
	return result
}

func paintPages(list []TableEntry) []int64 {
	pages := []int64{}
	for _, table := range list {
		if table.Rich {
			for _, fragment := range table.Fragments {
				pages = append(pages, fragment.Page)
			}
		} else {
			pages = append(pages, table.Page)
		}
	}
	slices.Sort(pages)
	return slices.Compact(pages)
}

func richFragments(list []TableEntry, page int64) []richFragmentEntry {
	result := []richFragmentEntry{}
	for _, table := range list {
		if !table.Rich {
			continue
		}
		for _, fragment := range table.Fragments {
			if fragment.Page == page {
				result = append(result, richFragmentEntry{id: table.ID, fragment: fragment})
				break
			}
		}
	}
	return result
}

func (table TableEntry) verifyClassic(data []byte) (*ClassicMatch, error) {
	grid, err := readClassicGrid(table.root, table.classicGrid)
	if err != nil {
		return nil, err
	}
	return newClassicGeometry(*grid, table.Page).verify(data), nil
}
