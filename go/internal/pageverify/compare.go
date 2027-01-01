package pageverify

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// The comparison of the two sides, formula by formula (page_print.rb).

// Finding is one thing the page shows otherwise than print.
type Finding struct {
	// Page is the printed page the formula begins on.
	Page    int    `json:"page"`
	Formula int    `json:"formula"`
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	// Shown is the start of the formula as the page words it.
	Shown string `json:"shown"`
	// Words is the formula in one line of text written from the page's elements, to name it by.
	Words string `json:"words,omitempty"`
	// Printed and OnPage are the two halves of Text, for programs: what is printed, and what the page shows.
	Printed string `json:"printed"`
	OnPage  string `json:"on_page"`
	// TeX is the formula's source where the document has it; the command fills it in.
	TeX string `json:"tex,omitempty"`
	// Part is what was compared: "formula" or "text".
	Part string `json:"part"`
	// WordCount is how many words a finding of a run of words is of.
	WordCount int `json:"word_count,omitempty"`
	// InPrint is the place to look at in the PDF, and OnWeb that on the web page when ID names no element of it.
	InPrint *Spot `json:"in_print,omitempty"`
	OnWeb   *Spot `json:"on_web,omitempty"`
	// word and state group the letters of one word that differ in the same way (words.go).
	word, state string
}

// fault is a finding of a rule about the formula it looks at.
type fault struct {
	kind, text  string
	word, state string
}

// Skipped is a formula of the page that could not be compared, and why. It is no finding: nothing is known of it.
type Skipped struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Comparison is what comparing the formulas of the two sides gave.
type Comparison struct {
	Findings []Finding
	Skipped  []Skipped
	Unplaced []Unplaced
}

// outcome is what comparing one formula gave: joined are the numbers of the printed formulas taken as its parts.
type outcome struct {
	found  []Finding
	reason string
	joined []int
}

// Why a formula is skipped.
const (
	noNumber = "the document gives it no number in the glyph records"
	noGlyphs = "the glyph records give it no glyph"
)

// Compare is the findings of the page's formulas, the formulas that could not be compared and the printed signs
// that no formula could be given. numbers maps the id of a formula to its number in the glyph records; onPage
// are those of them that the page shows in any form. The formulas are compared in parallel and
// reported in the page's order.
func Compare(printed map[int]*PrintedFormula, drawn []DrawnFormula, numbers map[string]int, onPage map[string]bool) Comparison {
	joinedPrint := partsOfPrint(printed, numbers)
	found := make([]outcome, len(drawn))
	next := make(chan int)
	var group sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		group.Go(func() {
			for index := range next {
				found[index] = guarded(func() outcome {
					return compareFormula(joinedPrint, drawn[index], numbers)
				})
			}
		})
	}
	for index := range drawn {
		next <- index
	}
	close(next)
	group.Wait()
	all, skipped := []Finding{}, []Skipped{}
	joined := map[int]bool{}
	for index, own := range found {
		all = append(all, own.found...)
		if own.reason != "" {
			skipped = append(skipped, Skipped{drawn[index].ID, own.reason})
		}
		for _, number := range own.joined {
			joined[number] = true
		}
	}
	gone, unread := absentFormulas(printed, drawn, numbers, onPage)
	all = append(append(all, gone...), displayFindings(joinedPrint, drawn, numbers)...)
	return Comparison{all, append(skipped, unread...), unplaced(printed, numbers, joined)}
}

// guarded makes a panic in the comparison of one formula the reason why it was not compared.
func guarded(compare func() outcome) (own outcome) {
	defer func() {
		if recovered := recover(); recovered != nil {
			own = outcome{reason: fmt.Sprintf("internal error: %v", recovered)}
		}
	}()
	return compare()
}

// compareFormula gives the findings of one formula, or why it has none to give.
func compareFormula(inPrint formulaParts, shown DrawnFormula, numbers map[string]int) outcome {
	formula, ok := numbers[shown.ID]
	if !ok {
		return outcome{reason: noNumber}
	}
	if own := inPrint.printed[formula]; own == nil || len(own.Glyphs) == 0 {
		return outcome{reason: noGlyphs}
	}
	if showsNothing(shown) {
		if one, ok := goneFinding(inPrint.printed[formula], formula, shown.ID, "shows nothing"); ok {
			return outcome{found: []Finding{one}}
		}
	}
	own, joined := inPrint.whole(formula, shown)
	text := []rune(shown.Text)
	var found []Finding
	for _, wrong := range formulaFaults(own, shown) {
		printed, onPage := halves(wrong.kind, wrong.text)
		found = append(found, Finding{Part: partFormula, Printed: printed, OnPage: onPage, Page: own.Glyphs[0].Page, Formula: formula,
			ID: shown.ID, Kind: wrong.kind, Text: wrong.text, Shown: string(text[:min(len(text), 60)]), Words: shown.Words,
			InPrint: own.spot(), word: wrong.word, state: wrong.state})
	}
	return outcome{found: found, joined: joined}
}

// drawnParts are the records of one formula of the page apart: the number of a display, the lines that are
// signs, and the other signs.
type drawnParts struct{ labels, bars, signs []DrawnSign }

func partsOfPage(shown DrawnFormula) drawnParts {
	var found drawnParts
	for _, sign := range shown.Signs {
		if sign.Label {
			found.labels = append(found.labels, sign)
			continue
		}
		if sign.Bar {
			found.bars = append(found.bars, sign)
			continue
		}
		found.signs = append(found.signs, sign)
	}
	return found
}

// The parts of a page a finding is of.
const (
	partFormula = "formula"
	partText    = "text"
)

// TextFinding is a finding about the words of the page, on the printed page, 0 when it is of none.
func TextFinding(kind, text string, page int) Finding {
	printed, onPage := halves(kind, text)
	return Finding{Part: partText, Kind: kind, Text: text, Printed: printed, OnPage: onPage, Page: page}
}

// halves parts the text of a finding into what is printed and what the page shows.
func halves(kind, text string) (printed, onPage string) {
	if before, after, ok := strings.Cut(text, ", on the page "); ok {
		return before, after
	}
	switch kind {
	case "lost":
		return text, "nothing"
	case "added":
		return "nothing", text
	}
	return text, ""
}

// formulaFaults is what is wrong with one formula.
func formulaFaults(own *PrintedFormula, shown DrawnFormula) []fault {
	parts := partsOfPage(shown)
	printed, unnamedCount := namedSigns(printedSigns(own.Glyphs))
	over, printed := macrons(printed)
	glyphs, drawn := macrons(drawnSigns(parts.signs))
	numbered, printed := numberApart(printed, parts.labels)
	pairs, lost, added := pairSigns(printed, drawn)
	added = withoutNumber(added, own)
	// What the page has more than print is in the picture before the printed signs.
	if own.Picture && len(added) > len(printed) {
		added = nil
	}
	lost = withoutMarks(spokenBeside(lost, parts.labels), shown.Marks)
	pieces, added := arrowPieces(added, pairs)
	// A glyph the records cannot name may be any sign that is no letter.
	if unnamedCount > 0 {
		added = lettersOnly(added)
	}
	lines := printedLines(own)
	found := append(missing(lost, added), pieces...)
	found = append(found, placeFindings(pairs, shown.Display, lines)...)
	found = append(found, accentFindings(pairs)...)
	found = append(found, columnFindings(pairs)...)
	found = append(found, distanceFindings(pairs)...)
	found = append(found, gapFindings(pairs, setting{shown.Display, shown.Aligned, lines})...)
	found = append(found, overlapFindings(pairs)...)
	found = append(found, delimiterFindings(pairs)...)
	if !noRoomBeside(shown.Column, parts.signs, parts.labels) {
		found = append(found, numberFindings(own, numbered, parts.labels, pairs, drawnUnit(parts.signs))...)
	}
	found = append(found, lineFindings(lines, drawnLines(shown, parts), pairs, over, glyphs)...)
	return append(found, cutFindings(shown)...)
}

// namedSigns is the signs the records have a name for, and how many they have none for.
func namedSigns(signs []*Sign) (named []*Sign, without int) {
	for _, sign := range signs {
		if sign.Char == nameless {
			without++
			continue
		}
		named = append(named, sign)
	}
	return named, without
}

func macrons(signs []*Sign) (bars, others []*Sign) {
	for _, sign := range signs {
		if sign.Char == "¯" {
			bars = append(bars, sign)
			continue
		}
		others = append(others, sign)
	}
	return bars, others
}

func lettersOnly(signs []*Sign) []*Sign {
	var found []*Sign
	for _, sign := range signs {
		if sign.letter() {
			found = append(found, sign)
		}
	}
	return found
}

func missing(lost, added []*Sign) []fault {
	var found []fault
	for _, own := range []struct {
		kind, where string
		signs       []*Sign
	}{{"lost", "printed and not on the page", lost}, {"added", "on the page and not printed", added}} {
		if len(own.signs) == 0 {
			continue
		}
		verb := "are"
		if len(own.signs) == 1 {
			verb = "is"
		}
		text := strings.Join(chars(own.signs[:min(len(own.signs), 20)]), " ")
		found = append(found, fault{kind: own.kind, text: "«" + text + "» " + verb + " " + own.where})
	}
	return found
}

// printedLines are the printed lines in ems.
func printedLines(own *PrintedFormula) []Line {
	em := printedUnit(own.Glyphs)
	found := make([]Line, len(own.Lines))
	for index, line := range own.Lines {
		found[index] = Line{line.Left / em, line.Top / em, line.Right / em, line.Bottom / em, line.Row}
	}
	return found
}

func drawnLines(shown DrawnFormula, parts drawnParts) []Line {
	em := drawnUnit(parts.signs)
	var found []Line
	add := func(box DrawnLine) {
		found = append(found, Line{box.Left / em, box.Top / em, box.Right / em, box.Bottom / em, 0})
	}
	for _, line := range shown.Lines {
		add(line)
	}
	for _, bar := range parts.bars {
		if bar.Box != nil {
			add(*bar.Box)
		}
	}
	return found
}

func isNumber(r rune) bool { return unicode.IsNumber(r) }

// distinct is the faults once each in their wording, in their order.
func distinct(found []fault) []fault {
	seen := map[[2]string]bool{}
	var kept []fault
	for _, own := range found {
		if said := [2]string{own.kind, own.text}; !seen[said] {
			seen[said] = true
			kept = append(kept, own)
		}
	}
	return kept
}

func round(value float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(value*scale) / scale
}

// number writes a number with at least one place after the point, as the prototype writes it.
func number(value float64) string {
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}
