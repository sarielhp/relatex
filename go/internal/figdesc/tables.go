package figdesc

import "strings"

// Table is one table of a file in the sidecar's TOML subset, for another author file written the
// same way (relatex/judge.toml, decision 202): its header path, the line of its header (1-based) and
// its string settings in file order.
type Table struct {
	Path   []string
	Line   int
	Keys   []string
	Values map[string]string
}

// ReadTables reads text in the sidecar's TOML subset whose settings are all strings; a boolean or a
// malformed line is an error naming the line.
func ReadTables(text string) ([]Table, error) {
	doc, err := parseTOML(text)
	if err != nil {
		return nil, err
	}
	tables := make([]Table, 0, len(doc.sections))
	for _, section := range doc.sections {
		table := Table{Path: section.path, Line: section.start + 1, Keys: section.order, Values: map[string]string{}}
		for _, key := range section.order {
			value, ok := section.fields[key].value.(string)
			if !ok {
				return nil, lineError(section.fields[key].start, quoteString(key)+" must be a string")
			}
			table.Values[key] = value
		}
		tables = append(tables, table)
	}
	return tables, nil
}

// TOMLString is text as a TOML basic string; TOMLHeader is a table header for path, as the sidecar
// writes them.
func TOMLString(text string) string { return quoteString(text) }

// TOMLHeader is the header line of the table at path, its parts bare when they can be.
func TOMLHeader(path ...string) string { return "[" + displayPath(path) + "]" }

// LineError is an error naming a 1-based line, as the sidecar's reader reports one.
func LineError(line int, message string) error { return lineError(line-1, strings.TrimSpace(message)) }
