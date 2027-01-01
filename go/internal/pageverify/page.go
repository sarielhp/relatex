package pageverify

import (
	_ "embed" // for the script
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// The page's side of the comparison, and which printed formula each formula of the page is (product.rb).

//go:embed drawn_formulas.js
var inventory string

//go:embed linear.js
var linear string

// Expression is the JavaScript expression that gives the formulas of a page as the browser paints them, each
// with its wording in one line, as a JSON string.
func Expression() string {
	trimmed := func(script string) string { return strings.TrimSuffix(strings.TrimSpace(script), ";") }
	return "JSON.stringify((() => {\nconst found = " + trimmed(inventory) + ";\nconst words = " + trimmed(linear) +
		";\nfound.forEach(formula => { formula.words = words(document.getElementById(formula.id)); });\nreturn found;\n})())"
}

// DrawnLine is a line the browser paints, in CSS pixels.
type DrawnLine struct {
	Kind   string  `json:"kind"`
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// DrawnSign is a sign the browser paints: its ink, its baseline, its size and its style.
type DrawnSign struct {
	Text  string  `json:"text"`
	Left  float64 `json:"left"`
	Right float64 `json:"right"`
	// Start and End are the sides of its box, with the room the font gives it; Left and Right are those of its ink.
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Top     float64 `json:"top"`
	Bottom  float64 `json:"bottom"`
	Line    float64 `json:"line"`
	Size    float64 `json:"size"`
	Bold    bool    `json:"bold"`
	Slanted bool    `json:"slanted"`
	Caps    bool    `json:"caps"`
	Family  string  `json:"family"`
	// Label: it is part of the number beside a display.
	Label bool `json:"label"`
	// Cell: it is the first sign of a cell of a table.
	Cell bool `json:"cell"`
	// Attached is "over" or "under" for a sign set over or under a part.
	Attached string `json:"attached"`
	Grown    bool   `json:"grown"`
	Wide     bool   `json:"wide"`
	// Bar: the sign is a line, painted in Box.
	Bar bool       `json:"bar"`
	Box *DrawnLine `json:"box"`
}

// DrawnFormula is one formula of the page.
type DrawnFormula struct {
	ID      string      `json:"id"`
	Display bool        `json:"display"`
	Aligned bool        `json:"aligned"`
	Text    string      `json:"text"`
	Words   string      `json:"words"`
	Signs   []DrawnSign `json:"signs"`
	Lines   []DrawnLine `json:"lines"`
	// Marks are the marks of notes that the page sets beside the formula; print may have them in it.
	Marks []string `json:"marks"`
	// View is the box that cuts the formula off, nil without one; Column the right edge of the text.
	View   *View    `json:"view"`
	Column *float64 `json:"column"`
}

// ReadDrawn reads what Script returned.
func ReadDrawn(text string) ([]DrawnFormula, error) {
	var found []DrawnFormula
	if err := json.Unmarshal([]byte(text), &found); err != nil {
		return nil, fmt.Errorf("read the formulas of the page: %w", err)
	}
	return found, nil
}

// Sources is what is read from document.json of the formulas, by the formula's id: the number each has in the
// glyph records, and its TeX source to name it by. Nothing else of the document is read.
type Sources struct {
	Numbers map[string]int
	TeX     map[string]string
}

// ReadSources reads Sources from document.json.
func ReadSources(document io.Reader) (Sources, error) {
	var file struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.NewDecoder(document).Decode(&file); err != nil {
		return Sources{}, fmt.Errorf("read document.json: %w", err)
	}
	payload := []byte(file.Payload)
	if len(payload) > 0 && payload[0] == '"' {
		var text string
		if err := json.Unmarshal(payload, &text); err != nil {
			return Sources{}, fmt.Errorf("read document.json: %w", err)
		}
		payload = []byte(text)
	}
	var model struct {
		Document struct {
			Nodes map[string]struct {
				ID         string          `json:"id"`
				Type       string          `json:"type"`
				Provenance json.RawMessage `json:"provenance"`
				FormulaTeX struct {
					Text string `json:"text"`
				} `json:"formula_tex"`
			} `json:"nodes"`
		} `json:"document"`
	}
	if err := json.Unmarshal(payload, &model); err != nil {
		return Sources{}, fmt.Errorf("read document.json: %w", err)
	}
	found := Sources{map[string]int{}, map[string]string{}}
	for _, node := range model.Document.Nodes {
		var provenance struct {
			Formula *int `json:"formula"`
		}
		if node.Type != "math" || json.Unmarshal(node.Provenance, &provenance) != nil || provenance.Formula == nil {
			continue
		}
		found.Numbers[node.ID] = *provenance.Formula
		if node.FormulaTeX.Text != "" {
			found.TeX[node.ID] = node.FormulaTeX.Text
		}
	}
	return found, nil
}
