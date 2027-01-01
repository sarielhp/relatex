package pageverify

import (
	_ "embed" // for the script
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// What is printed of formulas and has no formula of the page: nothing printed may be left without a word.

const formulaGone = "formula"

// otherwise is why a formula that is on the page was not compared.
const otherwise = "the page shows it otherwise than as math that is read"

//go:embed present.js
var present string

// PresentExpression is the JavaScript expression that gives those of the document's formulas that the page
// shows in any form, as a JSON array of their ids.
func PresentExpression(numbers map[string]int) (string, error) {
	// A document without formulas gives an empty list, not null.
	ids, err := json.Marshal(slices.AppendSeq([]string{}, slices.Values(slices.Sorted(maps.Keys(numbers)))))
	if err != nil {
		return "", fmt.Errorf("write the formulas' ids: %w", err)
	}
	// The script begins after its comment.
	_, body, _ := strings.Cut(present, "(ids")
	script := strings.TrimSuffix(strings.TrimSpace("(ids"+body), ";")
	return "JSON.stringify((" + script + ")(" + string(ids) + "))", nil
}

// ReadPresent reads what PresentExpression gave.
func ReadPresent(text string) (map[string]bool, error) {
	var ids []string
	if err := json.Unmarshal([]byte(text), &ids); err != nil {
		return nil, fmt.Errorf("read the formulas that are on the page: %w", err)
	}
	found := map[string]bool{}
	for _, id := range ids {
		found[id] = true
	}
	return found, nil
}

// absentFormulas are the printed formulas of the document that the page does not read as math, by their numbers
// in the glyph records: a finding for one that is not on the page in any form, else it is not compared. A
// formula that the document holds twice is on the page when either element is.
func absentFormulas(printed map[int]*PrintedFormula, drawn []DrawnFormula, numbers map[string]int, onPage map[string]bool) ([]Finding, []Skipped) {
	read, seen := map[int]bool{}, map[int]bool{}
	for _, formula := range drawn {
		if number, ok := numbers[formula.ID]; ok {
			read[number] = true
		}
	}
	first := map[int]string{}
	for _, id := range slices.Sorted(maps.Keys(numbers)) {
		number := numbers[id]
		if _, ok := first[number]; !ok {
			first[number] = id
		}
		seen[number] = seen[number] || onPage[id]
	}
	var found []Finding
	var skipped []Skipped
	for _, number := range slices.Sorted(maps.Keys(first)) {
		if read[number] {
			continue
		}
		one, ok := goneFinding(printed[number], number, first[number], "is missing")
		switch {
		case !ok:
		case seen[number]:
			skipped = append(skipped, Skipped{first[number], otherwise})
		default:
			found = append(found, one)
		}
	}
	return found, skipped
}

// goneFinding tells that a formula with printed signs is not to be seen; false when nothing of it is printed.
func goneFinding(own *PrintedFormula, number int, id, fate string) (Finding, bool) {
	text := printedText(own)
	if text == "" {
		return Finding{}, false
	}
	text = "«" + text + "»"
	return Finding{Part: partFormula, Page: own.Glyphs[0].Page, Formula: number, ID: id, Kind: formulaGone,
		Text: text + " is printed, on the page the formula " + fate, Printed: text, OnPage: "the formula " + fate, InPrint: own.spot()}, true
}

// printedText is the first signs a formula shows in print, "" when it shows none.
func printedText(own *PrintedFormula) string {
	if own == nil {
		return ""
	}
	signs, _ := namedSigns(printedSigns(own.Glyphs))
	return strings.Join(chars(signs[:min(len(signs), 20)]), " ")
}

// showsNothing is whether a formula of the page paints no sign and no line.
func showsNothing(shown DrawnFormula) bool {
	return len(shown.Signs) == 0 && len(shown.Lines) == 0
}

// Unplaced are printed signs that the records give to a formula that no formula of the document is, and that no
// formula of the page holds as its part: nothing was compared with them.
type Unplaced struct {
	Formula int    `json:"formula"`
	Page    int    `json:"page"`
	Signs   string `json:"signs"`
}

func unplaced(printed map[int]*PrintedFormula, numbers map[string]int, joined map[int]bool) []Unplaced {
	claimed := map[int]bool{}
	for _, number := range numbers {
		claimed[number] = true
	}
	found := []Unplaced{}
	for _, number := range slices.Sorted(maps.Keys(printed)) {
		if text := printedText(printed[number]); text != "" && !claimed[number] && !joined[number] {
			found = append(found, Unplaced{number, printed[number].Glyphs[0].Page, text})
		}
	}
	return found
}
