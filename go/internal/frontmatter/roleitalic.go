package frontmatter

import "unicode"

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
