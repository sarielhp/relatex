package typstsource

import "github.com/sarielhp/relatex/internal/geometry"

// panelRowChunks splits one model panel row into Typst rows at the recorded
// widths, instead of squeezing every panel of the row into a single Typst row.
//
// A paragraph holding several images is not always one LaTeX row: stacked
// subfigures (papers6/0741's five \linewidth panels, papers/0164's three
// height=7cm panels) and wrapped rows (papers6/1281's six 0.3\textwidth
// subfloats, three to a LaTeX line) land in the model as one paragraph, and
// fitWidths then scaled each panel to a fraction of its printed width
// (486pt panels at 92.72pt, ratio 0.19) to force the row into the Typst text
// width. LaTeX set those panels in rows of the recorded width, so the Typst
// rows are those rows: panels pack greedily while the row fits the recorded
// reference width.
//
// The split only fires when the whole row is wider than 1.25 times the
// reference: a genuine LaTeX row (two 0.52\textwidth panels in
// papers4/1001, overfull by a few percent) keeps its row and its small fit
// to the Typst text width, as LaTeX's matching row structure requires.
func panelRowChunks(widths []float64, ref float64) [][]int {
	total := panelGutterPt * float64(max(len(widths)-1, 0))
	for _, width := range widths {
		total += width
	}
	all := make([]int, len(widths))
	for index := range widths {
		all[index] = index
	}
	if len(widths) < 2 || ref <= 0 || total <= 1.25*ref {
		return [][]int{all}
	}
	chunks := [][]int{}
	current := []int{}
	currentWidth := 0.0
	for index, width := range widths {
		added := width
		if len(current) > 0 {
			added += panelGutterPt
		}
		if len(current) > 0 && currentWidth+added > ref {
			chunks = append(chunks, current)
			current, currentWidth, added = nil, 0, width
		}
		current = append(current, index)
		currentWidth += added
	}
	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks
}

// recordedRefWidth is the widest width any image in the document is recorded
// at, at least the container a panel row packs into. It is a deliberately
// weak reference: it can only keep a row whole (the old fitted row), never
// split one wrongly. The row's own container is not trusted alone because
// it can be mis-measured: papers6/0721's Figure 7 is set across both columns
// (three 0.3\textwidth panels) but the page setup, and the caption-head scan
// of the first layout part (floatwidth.go), take it for a column float, and a
// column reference stacked its three panels past the margin (overflow).
func (e *exporter) recordedRefWidth(container float64) float64 {
	if e.widestImg == 0 && e.document != nil {
		for _, node := range e.document.Nodes {
			for _, span := range node.Content {
				if span != nil && span.Type == "image" && span.WidthSP != nil {
					e.widestImg = max(e.widestImg, rubyRound(geometry.SPToBP(float64(*span.WidthSP))))
				}
			}
		}
		e.widestImg = max(e.widestImg, 1)
	}
	return max(container, e.widestImg)
}
