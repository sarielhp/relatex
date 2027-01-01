package formulatex

import (
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// linesOf are the lines of a table with so many columns: the | and \hline of an array.
func linesOf(table *xmltree.Node, columns int) mathml.TableLines {
	return mathml.TableLinesOf(table.Attrs["rowlines"], table.Attrs["columnlines"], table.Attrs["frame"], len(table.Elements()), columns)
}

// linedColumns puts the upright lines of a table between its column letters.
func linedColumns(table *xmltree.Node, letters string) string {
	written := append([]string{""}, strings.Split(letters, "")...)
	for _, line := range linesOf(table, len(letters)).Down {
		written[line] += "|"
	}
	return strings.Join(written, "")
}

// linedRows joins the rows of a table with \hline where a line runs between two.
func linedRows(table *xmltree.Node, rows []string) string {
	written := append(append([]string{}, rows...), "")
	for _, line := range linesOf(table, 1).Across {
		written[line] = strings.TrimSpace("\\hline " + written[line])
	}
	body := strings.Join(written[:len(rows)], " \\\\ ")
	if last := written[len(rows)]; last != "" {
		body += " \\\\ " + last
	}
	return body
}
