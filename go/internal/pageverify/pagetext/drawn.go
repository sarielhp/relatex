package pagetext

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

//go:embed drawn_text.js
var inventory string

// Width is the width of window the page is judged at.
const Width = 1000

// Word is a word of the page as the browser paints it: the parts of the page it stands in, and whether it cannot
// be seen.
type Word struct {
	Text    string   `json:"text"`
	In      []string `json:"in"`
	Hidden  bool     `json:"hidden"`
	Covered bool     `json:"covered"`
	// Initial is the large first letter of the word that the page draws beside the lines.
	Initial string `json:"initial"`
	// Where it stands on the page, and the size of its letters, in pixels.
	Left  float64 `json:"left"`
	Top   float64 `json:"top"`
	Width float64 `json:"width"`
	Size  float64 `json:"size"`
	// Number is its place among the words of the page, Block that of its block among the Blocks.
	Number int `json:"number"`
	Block  int `json:"block"`
}

// Page is what drawn_text.js gives of a page.
type Page struct {
	Words  []Word   `json:"words"`
	Beyond []Beyond `json:"beyond"`
	Blocks []Block  `json:"blocks"`
	// Beside are the blocks the page draws beside each other, each by the number of a word of its first line.
	Beside [][2]int `json:"beside"`
	// Formulas are the ids of the page's formulas.
	Formulas []string       `json:"formulas"`
	Pictures []ShownPicture `json:"pictures"`
	// FootPictures are the pictures of the copyright notices after the text (footpictures.go).
	FootPictures []ShownPicture `json:"footPictures"`
	// Diagonals is how many slanted lines the page draws.
	Diagonals int         `json:"diagonals"`
	Links     []ShownLink `json:"links"`
}

// Expression is the JavaScript expression that gives the Page as a JSON string; numbers are the formulas the
// print has, by their ids on the page.
func Expression(numbers map[string]int) (string, error) {
	ids := make([]string, 0, len(numbers))
	for id := range numbers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	given, err := json.Marshal(ids)
	if err != nil {
		return "", fmt.Errorf("name the formulas of the page: %w", err)
	}
	script := strings.TrimSuffix(strings.TrimSpace(inventory), ";")
	return "JSON.stringify((" + script + ")(new Set(" + string(given) + ")))", nil
}

// ReadDrawn reads the Page from what Expression gives.
func ReadDrawn(text string) (Page, error) {
	var page Page
	if err := json.Unmarshal([]byte(text), &page); err != nil {
		return Page{}, fmt.Errorf("read the words of the page: %w", err)
	}
	return page, nil
}
