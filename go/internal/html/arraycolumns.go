package html

import "strconv"

// arrayColumnCSS sets the space beside the columns of an array or a matrix to TeX's \arraycolsep, 5 pt whatever the size of the text is: half an
// em at 10 pt, 0.42 at 12 pt. A browser has 0.4 em (papers3/0595). A formula that records other distances states them in
// its cells. Lines set over each other are tables of one column: those that print has right beside their neighbours (\substack, gathered) have no room on
// either side (mathml.ArrayRow.Close), any other the 0.4em a browser leaves.
func arrayColumnCSS(base int64) string {
	const columnSep = 5 << 16
	if base <= 0 {
		return ""
	}
	share := strconv.FormatFloat(float64(columnSep)/float64(base), 'f', 3, 64)
	return "mtable:not([class]):not([columnspacing]) > mtr > mtd:not(:only-child) { padding-inline: " + share + "em; }\n"
}
