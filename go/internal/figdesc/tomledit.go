package figdesc

import (
	"slices"
	"strings"
)

// The line edits behind the author's TOML files: each changes only the lines it must, so comments,
// order and line ends survive. After an edit the document must be parsed again.

// table is the section with this header path, or nil.
func (d *document) table(path ...string) *section {
	for _, table := range d.sections {
		if slices.Equal(table.path, path) {
			return table
		}
	}
	return nil
}

// fieldsEnd is the line after a section's last setting: the comments and blank lines after it
// stay with whatever follows.
func fieldsEnd(table *section) int {
	end := table.start + 1
	for _, value := range table.fields {
		end = max(end, value.end)
	}
	return end
}

// replace puts lines in place of the lines [start, end).
func (d *document) replace(start, end int, lines []string) {
	d.lines = slices.Concat(d.lines[:start:start], lines, d.lines[end:])
}

// setField puts line in place of a setting, or after the table's settings when it has none; no
// line removes the setting. The comment behind the old value stays.
func (d *document) setField(table *section, field string, line []string) {
	existing, has := table.fields[field]
	if has {
		d.replace(existing.start, existing.end, existing.annotate(line))
		return
	}
	end := fieldsEnd(table)
	d.replace(end, end, line)
}

// annotate is line with the comment behind the old value; without a line the comment stands alone.
func (f field) annotate(line []string) []string {
	note := strings.TrimSpace(f.comment)
	switch {
	case note == "":
		return line
	case len(line) == 0:
		return []string{note}
	}
	line = slices.Clone(line)
	line[len(line)-1] += strings.TrimRight(f.comment, " \t")
	return line
}

// appendLines adds lines at the end of the file, after header when the file is empty.
func (d *document) appendLines(lines []string, header string) {
	existing := d.lines
	for len(existing) > 0 && strings.TrimSpace(existing[len(existing)-1]) == "" {
		existing = existing[:len(existing)-1]
	}
	if len(existing) == 0 {
		existing = strings.Split(header, "\n")
	}
	d.lines = slices.Concat(existing, []string{""}, lines, []string{""})
}

// bytes is the document's text, with the line ends the author's file had (decision 129).
func (d *document) bytes() []byte {
	text := strings.Join(d.lines, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if d.crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return []byte(text)
}

// TableFile edits another author file written in the sidecar's TOML subset. A table is named by its
// place in the file.
type TableFile struct {
	header string
	doc    *document
}

// OpenTables parses text for editing; header is the comment that opens a file relatex creates.
func OpenTables(text, header string) (*TableFile, error) {
	doc, err := parseTOML(text)
	if err != nil {
		return nil, err
	}
	return &TableFile{header: header, doc: doc}, nil
}

// Set writes one string setting of table index.
func (f *TableFile) Set(index int, key, value string) error {
	f.doc.setField(f.doc.sections[index], key, []string{key + " = " + quoteString(value)})
	return f.reparse()
}

// Unset removes one setting of table index.
func (f *TableFile) Unset(index int, key string) error {
	f.doc.setField(f.doc.sections[index], key, nil)
	return f.reparse()
}

// Rename gives table index another header; the comment behind the old one stays.
func (f *TableFile) Rename(index int, path ...string) error {
	table := f.doc.sections[index]
	f.doc.replace(table.start, table.start+1, []string{TOMLHeader(path...) + strings.TrimRight(table.comment, " \t")})
	return f.reparse()
}

// Remove takes table index and its settings out of the file.
func (f *TableFile) Remove(index int) error {
	table := f.doc.sections[index]
	end := fieldsEnd(table)
	if end < len(f.doc.lines) && strings.TrimSpace(f.doc.lines[end]) == "" {
		end++
	}
	f.doc.replace(table.start, end, nil)
	return f.reparse()
}

// Insert puts a new table's lines before table index, above the comment that leads it, or at the end
// of the file when index is the number of tables.
func (f *TableFile) Insert(index int, lines []string) error {
	if index >= len(f.doc.sections) {
		f.doc.appendLines(lines, f.header)
		return f.reparse()
	}
	start := f.doc.sections[index].start
	above := start
	for above > 0 && strings.HasPrefix(strings.TrimSpace(f.doc.lines[above-1]), "#") {
		above--
	}
	if above == 0 { // the file's own header comment
		above = start
	}
	f.doc.replace(above, above, append(slices.Clone(lines), ""))
	return f.reparse()
}

// Bytes is the edited text.
func (f *TableFile) Bytes() []byte { return f.doc.bytes() }

// reparse reads the edited lines again, so the next edit finds its tables.
func (f *TableFile) reparse() error {
	doc, err := parseTOML(strings.Join(f.doc.lines, "\n"))
	if err != nil {
		return err
	}
	doc.crlf = f.doc.crlf
	f.doc = doc
	return nil
}
