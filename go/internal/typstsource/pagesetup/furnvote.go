package pagesetup

import "strings"

// The recorded rows of the pages whose head and foot were not read in the layout: they tell no place, but they tell
// whether what a class prints is what LaTeX printed on its other pages.

// furnUnplaced is the band of a page's recorded row that is a number alone and was not found in the layout (a figure's
// labels stand beside it, papers/0209).
const furnUnplaced = "unplaced"

// furnUnplacedRow is the line of a page whose one recorded row is a number that the layout does not show at an edge.
func furnUnplacedRow(edges furnEdges) []furnLine {
	if edges.head+edges.foot > 0 || len(edges.rows) != 1 || !bareDigitRun(furnCompact(edges.rows[0])) {
		return nil
	}
	return []furnLine{{segments: []furnSegment{{words: []string{furnCompact(edges.rows[0])}, folio: -1}}}}
}

// furnUnplacedFolios counts the page's unplaced rows that are its folio.
func furnUnplacedFolios(bands map[string][]furnLine) int {
	count := 0
	for _, line := range bands[furnUnplaced] {
		if line.segments[0].folio >= 0 {
			count++
		}
	}
	return count
}

// heldToRecord is the pattern with every line's words that most of the class's recorded pages do not print taken out,
// its folio kept. The layout part read has a long document's first pages only, and a head that names the chapter or
// section is the same on all of those: books/0001 printed "3. DISPLAYED EQUATIONS" on every even page.
func (p furnPattern) heldToRecord(record furnRecord) furnPattern {
	for _, class := range []string{"odd", "even"} {
		pages := record.classPages(class, p.offset)
		for band, lines := range p.byClass[class] {
			held := []furnLine{}
			for _, line := range lines {
				if !line.recordedOn(pages) {
					line = furnFolioSegments(line)
				}
				if len(line.segments) > 0 {
					held = append(held, line)
				}
			}
			p.byClass[class][band] = held
		}
	}
	return p
}

// classPages is the compacted text of the recorded pages of a class, front matter left out as furnCollectClass does.
// It is in lower case: the layout has small capitals as capitals.
func (record furnRecord) classPages(class string, offset int) []string {
	pages := []string{}
	for page, rows := range record {
		if page > 1 && page+offset >= 1 && furnClassOf(page-1) == class {
			pages = append(pages, strings.ToLower(furnCompact(strings.Join(rows, ""))))
		}
	}
	return pages
}

// recordedOn reports that at least half of the pages print every word of the line but its folio and page total.
func (line furnLine) recordedOn(pages []string) bool {
	carrying := 0
	for _, page := range pages {
		if line.recordedIn(page) {
			carrying++
		}
	}
	return carrying*2 >= len(pages)
}

// recordedIn reports a page that prints the line's words. A word with scripts or a logo is not compared: its marks
// and the order of its scripts are the writer's own (furnscripts.go).
func (line furnLine) recordedIn(page string) bool {
	for _, segment := range line.segments {
		for index, word := range segment.words {
			if index == segment.folio || index == segment.furnTotalIndex() {
				word = ""
				if index == segment.counted-1 {
					word = segment.lead
				}
			}
			if !strings.ContainsFunc(word, furnMark) && !strings.Contains(page, strings.ToLower(furnCompact(word))) {
				return false
			}
		}
	}
	return true
}
