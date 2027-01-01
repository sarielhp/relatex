package tablemodel

// groupProvenance is the origin of a picture that is silent because one text describes its whole figure (decision 256).
const groupProvenance = "group"

// Grouped tells whether an inline span is a picture that is silent for the text of its whole figure.
func Grouped(kind, provenance string) bool { return kind == "image" && provenance == groupProvenance }

// describedTogether tells whether the grid arranges the pictures of a figure with one text for them all: most of its written cells hold
// pictures, and one of them is silent for that text. Its cells are not to be walked through: the text names the rows and columns.
func describedTogether(grid *Grid) bool {
	silent, balance := false, 0
	for _, cell := range grid.Cells {
		switch panelCell(cell.Content) {
		case panelEmpty:
			continue
		case panelText:
			balance--
		default:
			balance++
		}
		for _, span := range cell.Content {
			silent = silent || span.Grouped
		}
	}
	return silent && balance > 0
}
