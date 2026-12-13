package papersource

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// coveredShare is the share of a page's area one image must cover for the page to be an included page.
const coveredShare = 0.9

// glyphPage is one page of the glyph map as the included-PDF rule reads it: the page size, what
// TeX typeset on it and the boxes of the images TeX placed.
type glyphPage struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Glyphs struct {
		Text []string `json:"text"`
	} `json:"glyphs"`
	Pictures []json.RawMessage `json:"pictures"`
	Rasters  []json.RawMessage `json:"rasters"`
	Images   [][]float64       `json:"images"`
}

// holdsIncludedPage is whether the page typeset nothing of its own and one image covers it.
func (p glyphPage) holdsIncludedPage() bool {
	if len(p.Glyphs.Text) > 0 || len(p.Pictures) > 0 || len(p.Rasters) > 0 || p.Width <= 0 || p.Height <= 0 {
		return false
	}
	for _, box := range p.Images {
		if len(box) != 4 {
			continue
		}
		width := min(box[2], p.Width) - max(box[0], 0)
		height := min(box[3], p.Height) - max(box[1], 0)
		if width > 0 && height > 0 && width*height >= coveredShare*p.Width*p.Height {
			return true
		}
	}
	return false
}

// onlyIncludedPages reads a glyph map and reports whether it has pages and every one holds an
// included page and no glyph TeX typeset (decision 203).
func onlyIncludedPages(r io.Reader) (bool, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1<<24), 1<<28)
	pages := 0
	for scanner.Scan() {
		var page glyphPage
		if err := json.Unmarshal(scanner.Bytes(), &page); err != nil {
			return false, fmt.Errorf("glyph map page: %w", err)
		}
		if !page.holdsIncludedPage() {
			return false, nil
		}
		pages++
	}
	return pages > 0 && scanner.Err() == nil, scanner.Err()
}

// includesPDF is whether the collector recorded a PDF file placed by the document.
func includesPDF(records []map[string]any) bool {
	for _, record := range records {
		name, _ := record["filename"].(string)
		if record["kind"] == "diagnostic" && strings.HasSuffix(strings.ToLower(name), ".pdf") {
			return true
		}
	}
	return false
}

// refuseIncludedPDFOnly stops a document none of whose pages TeX typeset from the source: every
// shipped page is an included PDF page (decision 203, diagnostic input.included_pdf_only).
func (s *Source) refuseIncludedPDFOnly(records []map[string]any) error {
	name := s.streamPath + ".glyphs.jsonl"
	if _, inventoried := s.manifest[name]; !inventoried || !includesPDF(records) {
		return nil
	}
	path, err := s.artifactPath(name)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	only, err := onlyIncludedPages(file)
	if err != nil || !only {
		return err
	}
	return failuref("input.included_pdf_only: Not a LaTeX paper: every page is an included PDF; nothing was typeset from the source")
}
