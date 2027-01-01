package pagesetup

import "strings"

// furnWrapLeast is the least length of a row's first line, in bytes of its compacted text: a shorter common beginning
// of a row and a line tells nothing.
const furnWrapLeast = 20

// furnWrappedRows is the page's rows with every row that LaTeX broke into two lines cut in two there, and the runs of
// each: papers6/0538's notice is one box of two lines over its title page, the folio at the end of the first. A row is
// cut where a line begins with its first part and the next line is the rest of it.
func furnWrappedRows(lines [][]furnWord, rows []string, styles []furnRowRuns) ([]string, []furnRowRuns) {
	outRows, outStyles := []string{}, []furnRowRuns{}
	for index, row := range rows {
		parts := []string{row}
		if at := furnWrapAt(lines, furnCompact(row)); at > 0 {
			parts = furnCutRow(row, at)
		}
		for _, part := range parts {
			outRows = append(outRows, part)
			if index < len(styles) {
				outStyles = append(outStyles, styles[index])
			}
		}
	}
	return outRows, outStyles
}

// furnWrapAt is the length of the row's first line, 0 for a row that is not two lines of the page.
func furnWrapAt(lines [][]furnWord, row string) int {
	if len(row) <= furnWrapLeast {
		return 0
	}
	for index := range max(len(lines)-1, 0) {
		first := furnLineText(lines[index]).text
		common := 0
		for common < min(len(first), len(row)) && first[common] == row[common] {
			common++
		}
		if common >= furnWrapLeast && common < len(row) && furnLineText(lines[index+1]).text == row[common:] {
			return common
		}
	}
	return 0
}

// furnCutRow is the row cut where its compacted text is at bytes long.
func furnCutRow(row string, at int) []string {
	for index := range row {
		if len(furnCompact(row[:index])) == at && strings.TrimSpace(row[index:]) != "" {
			return []string{row[:index], row[index:]}
		}
	}
	return []string{row}
}
