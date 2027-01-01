package frontmatter

import (
	"slices"
	"unicode"
)

// italicRunIn is whether the authors role prints italic text among roman text (IEEEtran's
// "Ann Lee, \emph{Univ. A}, Bob Ray, \emph{Univ. B}", papers6/1147): an affiliation run into the names, which the
// comma-cut reading would type as authors.
func (s printing) italicRunIn(fact RoleFact, owners map[int64][]FlowItem) bool {
	for _, span := range fact.Spans {
		items := owners[span.Owner]
		stage := 0
		for slot := max(span.First, 1); slot <= span.Last && slot <= int64(len(items)); slot++ {
			item := items[slot-1]
			if item.Type != "text" || !unicode.IsLetter([]rune(item.Text + " ")[0]) {
				continue
			}
			switch italic := s.italic[item.Style]; {
			case !italic && stage == 0, italic && stage == 1:
				stage++
			case !italic && stage == 2:
				return true
			}
		}
	}
	return false
}

// facedAuthors are the profiles that set the authors of one value side by side, each name in italics over its address in the upright
// face: \twoauthors of ICASSP's spconf (papers3/0559).
var facedAuthors = map[string]bool{"spconf": true}

// byFace parts such a block: each name in italics opens the next author's entry, and the upright lines under it are the author's address.
// The paragraph around the block holds all of it, the marks too, but runs the end of one author's lines into the next name: it is cut where
// the face changes, at a name that a row of the block prints alone. Any other block stays as it is.
func (s printing) byFace(authors, addresses []roleSpan, owners map[int64][]FlowItem) (names, under []roleSpan) {
	if len(authors) == 0 || len(addresses) > 0 || slices.ContainsFunc(authors, func(span roleSpan) bool { return span.inst != 1 }) {
		return authors, addresses
	}
	around := authors[len(authors)-1].owner
	var rows []string
	for _, span := range authors {
		if span.owner != around {
			rows = append(rows, compact(withoutMarkText(span.text)))
		}
	}
	inst := int64(0)
	for _, span := range authors {
		if span.owner != around {
			continue
		}
		for _, run := range s.faceRuns(span, owners[around]) {
			switch name := run.italic && slices.Contains(rows, compact(withoutMarkText(run.text))); {
			case name:
				inst++
				run.inst = inst
				names = append(names, run.roleSpan)
			case inst == 0:
				return authors, addresses
			default:
				run.inst = inst
				under = append(under, run.roleSpan)
			}
		}
	}
	if len(names) < 2 || len(under) == 0 {
		return authors, addresses
	}
	return names, under
}

// faceRun is a part of a line in one face.
type faceRun struct {
	roleSpan
	italic bool
}

// faceRuns are the parts of a line in italics and upright; what is no letter goes with the letters before it.
func (s printing) faceRuns(line roleSpan, items []FlowItem) []faceRun {
	var runs []faceRun
	lettered := false
	for slot := max(line.first, 1); slot <= line.last && slot <= int64(len(items)); slot++ {
		item := items[slot-1]
		letter := item.Type == "text" && unicode.IsLetter([]rune(item.Text + " ")[0])
		if len(runs) == 0 || letter && lettered && s.italic[item.Style] != runs[len(runs)-1].italic {
			part := line
			part.first = slot
			runs = append(runs, faceRun{roleSpan: part})
			lettered = false
		}
		run := &runs[len(runs)-1]
		run.last = slot
		if letter {
			run.italic, lettered = s.italic[item.Style], true
		}
	}
	for at := range runs {
		runs[at].text = spanText(items, runs[at].first, runs[at].last, s, true)
	}
	return runs
}
