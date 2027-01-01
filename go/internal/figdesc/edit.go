package figdesc

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
)

// fileHeader opens a sidecar relatex creates.
const fileHeader = `# Figure descriptions (text alternatives) for relatex: one [figs.NAME] entry per figure, NAME
# being its file in figs/ without the extension. See "Figure descriptions" in the relatex guide.
# provenance: "author" (your own text; the default when absent), "model" (a draft nobody has
# reviewed yet), "reviewed" (a draft a person accepted), "sampled" (a draft AI judges accepted,
# closed after a clean sample the author checked). relatex never changes an author,
# reviewed or sampled entry; edit the alt text freely, then accept it with: relatex alt accept NAME`

// PutDraft writes a model draft for entry.Key: a new entry, or the replacement of an earlier
// draft. An entry the author wrote or reviewed is never replaced.
func (s *Sidecar) PutDraft(entry Entry) error {
	if existing, ok := s.Entries[entry.Key]; ok && existing.Provenance != Model {
		return fmt.Errorf("figure %s has an entry by the author (%s); it is kept", entry.Key, existing.Provenance)
	}
	if !HasText(entry.Alt) {
		return fmt.Errorf("figure %s needs visible alt text", entry.Key)
	}
	entry.Provenance = Model
	rendered := renderEntry(entry)
	if table := s.table(figuresTable, entry.Key); table != nil {
		s.replace(table.start, fieldsEnd(table), rendered)
	} else {
		s.appendLines(rendered)
	}
	return s.reparse()
}

// Accept marks a model draft reviewed on date: its text becomes the author's. An entry that is
// already the author's or reviewed is left as it is (accepted reports false).
func (s *Sidecar) Accept(key, date string) (accepted bool, err error) {
	entry, ok := s.Entries[key]
	if !ok {
		return false, fmt.Errorf("no entry for figure %s in %s", key, FileName)
	}
	if entry.Provenance != Model {
		return false, nil
	}
	if !HasText(entry.Alt) {
		return false, fmt.Errorf("figure %s has no alt text to accept", key)
	}
	return true, s.mark(key, Reviewed, date)
}

// mark sets key's provenance and its review date: the provenance line is replaced (or added after
// the entry's settings) by the provenance and the date, and an earlier review date goes. The comments
// behind both stay.
func (s *Sidecar) mark(key, provenance, date string) error {
	table := s.table(figuresTable, key)
	line, has := table.fields["provenance"]
	if !has {
		end := fieldsEnd(table)
		line = field{start: end, end: end}
	}
	reviewed := []string{"reviewed = " + quoteString(date)}
	if existing, has := table.fields["reviewed"]; has {
		reviewed = existing.annotate(reviewed)
		// An earlier review date goes; the new one follows the provenance line.
		s.replace(existing.start, existing.end, nil)
		if existing.start < line.start {
			shift := existing.end - existing.start
			line.start, line.end = line.start-shift, line.end-shift
		}
	}
	s.replace(line.start, line.end, append(line.annotate([]string{"provenance = " + quoteString(provenance)}), reviewed...))
	return s.reparse()
}

func invisible(text string) bool {
	return strings.TrimSpace(text) != "" && !HasText(text)
}

// Set writes the text of one field of key's entry, alt, long (decision 110) or details (decision
// 125), keeping the rest of the entry, its comments and its provenance (a model draft stays a draft
// until accepted); an empty text removes a long description or details. A figure without an entry
// gets one by the author. Details need a short description (long) beside them.
func (s *Sidecar) Set(key, field, text string) error {
	if !slices.Contains([]string{"alt", "long", "details"}, field) {
		return fmt.Errorf("an entry's text is alt, long or details, not %s", field)
	}
	if invisible(text) {
		return fmt.Errorf("figure %s needs visible text in %s or an empty string to clear it", key, field)
	}
	text = Normalize(text)
	if err := s.checkSet(key, field, text); err != nil {
		return err
	}
	table := s.table(figuresTable, key)
	switch {
	case table == nil && text == "":
		return nil
	case table == nil:
		entry := Entry{Key: key, Provenance: Author}
		if field == "alt" {
			entry.Alt = text
		} else {
			entry.Long = text // details are refused above without an entry
		}
		s.appendLines(renderEntry(entry))
	default:
		return s.setField(table, field, text)
	}
	return s.reparse()
}

// setField updates a single string setting, keeping unrelated lines in place.
func (s *Sidecar) setField(table *section, field, text string) error {
	var line []string
	if text != "" {
		line = []string{field + " = " + quoteString(text)}
	}
	s.doc.setField(table, field, line)
	return s.reparse()
}

// SetTexts sets several texts of key's entry (alt, long, details) with Set, in an order that never
// leaves details without the short description they extend: details go first when they are
// removed and last when they are written.
func (s *Sidecar) SetTexts(key string, texts map[string]string) error {
	order := []string{"alt", "long", "details"}
	if details, has := texts["details"]; has && Normalize(details) == "" {
		order = []string{"details", "alt", "long"}
	}
	for _, field := range order {
		text, has := texts[field]
		if !has {
			continue
		}
		if err := s.Set(key, field, text); err != nil {
			return err
		}
	}
	return nil
}

// Cover makes the text of key's entry that of the whole figure its picture stands in (decision 256).
func (s *Sidecar) Cover(key string) error {
	table := s.table(figuresTable, key)
	if table == nil {
		return fmt.Errorf("no entry for figure %s in %s", key, FileName)
	}
	return s.setField(table, "covers", CoversFigure)
}

// checkSet refuses a Set that would leave details without the short description they extend.
func (s *Sidecar) checkSet(key, field, text string) error {
	entry := s.Entries[key]
	switch {
	case field == "details" && text != "" && (entry == nil || Normalize(entry.Long) == ""):
		return fmt.Errorf("figure %s has no short description (long); details extend it, so write long first", key)
	case field == "long" && text == "" && entry != nil && Normalize(entry.Details) != "":
		return fmt.Errorf("figure %s has details, which extend its short description; remove them first (details \"\")", key)
	}
	return nil
}

// RecordApproval writes the [approval] table: the author's consent to send figures off the machine.
func (s *Sidecar) RecordApproval(approval Approval) error {
	return s.recordApproval([]string{"approval"},
		"# You approved sending this paper's figures to the drafting command's service.", approval)
}

// RecordMathApproval writes the [approval.math] table: the author's consent to send formulas off
// the machine, kept apart from the figure approval in [approval].
func (s *Sidecar) RecordMathApproval(approval Approval) error {
	return s.recordApproval([]string{"approval", "math"},
		"# You approved sending this paper's formulas to the math drafting endpoint.", approval)
}

// recordApproval writes one approval table, keeping a legacy math [approval] as [approval.math]
// when a figure approval takes the [approval] table.
func (s *Sidecar) recordApproval(path []string, comment string, approval Approval) error {
	if legacy := s.table("approval"); legacy != nil && isLegacyMathApproval(legacy) && s.table("approval", "math") == nil {
		s.replace(legacy.start, legacy.start+1, []string{"[approval.math]"})
		if err := s.reparse(); err != nil {
			return err
		}
	}
	lines := []string{"[" + displayPath(path) + "]", comment,
		"upload = " + strconv.FormatBool(approval.Upload), "approved = " + quoteString(approval.Approved),
		"command = " + quoteString(approval.Command)}
	if table := s.table(path...); table != nil {
		s.replace(table.start, fieldsEnd(table), lines)
	} else if len(s.doc.sections) > 0 {
		s.replace(s.doc.sections[0].start, s.doc.sections[0].start, append(lines, ""))
	} else {
		s.appendLines(lines)
	}
	return s.reparse()
}

// isLegacyMathApproval reports whether table is the previous build's [approval] for math uploads.
func isLegacyMathApproval(table *section) bool {
	value, has := table.fields["command"]
	if !has {
		return false
	}
	command, ok := value.value.(string)
	return ok && command == legacyMathCommand
}

// Bytes is the sidecar's text, with the line ends the author's file had (decision 129).
func (s *Sidecar) Bytes() []byte { return s.doc.bytes() }

// Write saves the sidecar, replacing the file in one step so an interrupted write never leaves
// half a file. relatex/ is created on the first write there (decision 124). It refuses when someone else
// changed the file since it was read or last written.
func (s *Sidecar) Write() error {
	file := s.File()
	if err := authordir.WriteFiles([]authordir.File{file}); err != nil {
		return err
	}
	text := string(file.Data)
	s.base = &text
	return nil
}

// File is the edited sidecar, ready to write together with others.
func (s *Sidecar) File() authordir.File {
	return authordir.File{Path: s.Path, Pattern: ".relatex-alt-*.toml", Data: s.Bytes(), Base: s.base}
}

func renderEntry(entry Entry) []string {
	lines := []string{EntryHeader(entry.Key), "alt = " + quoteString(entry.Alt)}
	if entry.Long != "" {
		lines = append(lines, "long = "+quoteString(entry.Long))
	}
	if entry.Details != "" {
		lines = append(lines, "details = "+quoteString(entry.Details))
	}
	lines = append(lines, "provenance = "+quoteString(entry.Provenance))
	for _, pair := range [][2]string{{"model", entry.Model}, {"sha256", entry.SHA256}, {"view", entry.View}, {"prompt", entry.Prompt},
		{"drafted", entry.Drafted}, {"rested_on", entry.RestedOn}, {"reviewed", entry.Reviewed},
		{"judges", entry.Judges}, {"sample", entry.Sample}} {
		if pair[1] != "" {
			lines = append(lines, pair[0]+" = "+quoteString(pair[1]))
		}
	}
	if entry.Covers {
		lines = append(lines, "covers = "+quoteString(CoversFigure))
	}
	return lines
}

// table is the section with this header path, or nil.
func (s *Sidecar) table(path ...string) *section { return s.doc.table(path...) }

func (s *Sidecar) replace(start, end int, lines []string) {
	s.doc.replace(start, end, lines)
}

func (s *Sidecar) appendLines(lines []string) { s.doc.appendLines(lines, fileHeader) }

func (s *Sidecar) reparse() error {
	parsed, err := Parse(strings.Join(s.doc.lines, "\n"))
	if err != nil {
		return fmt.Errorf("relatex wrote an unreadable %s: %w", FileName, err)
	}
	parsed.Path, parsed.base = s.Path, s.base
	parsed.doc.crlf = s.doc.crlf
	*s = *parsed
	return nil
}

// MarkSampled closes a model draft after a clean review sample (decision 202): provenance sampled
// with the date, the AI judges that accepted it and the sample's id. Only a model draft is marked;
// any other entry is left as it is (marked reports false).
func (s *Sidecar) MarkSampled(key, date, judges, sample string) (marked bool, err error) {
	entry, ok := s.Entries[key]
	if !ok {
		return false, fmt.Errorf("no entry for figure %s in %s", key, FileName)
	}
	if entry.Provenance != Model {
		return false, nil
	}
	if !HasText(entry.Alt) {
		return false, fmt.Errorf("figure %s has no alt text to sample", key)
	}
	if strings.TrimSpace(judges) == "" || strings.TrimSpace(sample) == "" {
		return false, fmt.Errorf("figure %s: a sampled entry names its judges and its sample", key)
	}
	if err := s.mark(key, Sampled, date); err != nil {
		return false, err
	}
	table := s.table(figuresTable, key)
	end := fieldsEnd(table)
	s.replace(end, end, []string{"judges = " + quoteString(judges), "sample = " + quoteString(sample)})
	return true, s.reparse()
}

// EntryHeader is the TOML table header for an exported sidecar key.
func EntryHeader(key string) string {
	return "[" + displayPath([]string{figuresTable, key}) + "]"
}
