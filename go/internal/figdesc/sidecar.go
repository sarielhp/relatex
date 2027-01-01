// Package figdesc is the document model's figure descriptions (decisions 086, 096, 102): the
// sidecar file relatex/alt.toml beside the paper, the figure files of the export it describes (with
// their caption and citing text), and how its descriptions enter document.json with their
// provenance. The author tool (alttext), the linter, the tagged PDF and the conversion read them
// here. relatex never replaces an entry the author wrote or reviewed.
package figdesc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
)

// FileName is the sidecar, relative to the paper directory (decision 124).
const FileName = authordir.Alt

// Provenances of an entry: the author's own text (the default when an entry names none), a
// model draft nobody has reviewed, and a model draft a person accepted.
const (
	Author   = "author"
	Model    = "model"
	Reviewed = "reviewed"
	// Sampled is a model draft two AI judges accepted and the author closed by a bulk accept after
	// a clean random sample of its review round (decision 202): reviewed by AI, sampled by the
	// author, never the author's own review.
	Sampled = "sampled"
	// Source is the provenance of a description the LaTeX source gives (decision 096), which no
	// sidecar entry or model draft replaces.
	Source = "source"
	// SourceMacro is the provenance of a description the source gives with relatex's own
	// \relatexalt (decision 125, amendment 2): the author's or a reviewed sidecar entry replaces it,
	// a model draft does not.
	SourceMacro = "source_macro"
	// Inferred is the provenance of a description relatex derives from what the source draws (a
	// chess diagram's position, decision 163), replaced like SourceMacro; and of a decorative mark
	// relatex inferred (decision 111).
	Inferred = "inferred"
)

// figuresTable is the table that holds one entry per figure: [figs.NAME].
const figuresTable = "figs"

// entryKeys are the settings of a figure entry; approvalKeys those of [approval] and [approval.math].
var (
	entryKeys    = []string{"alt", "long", "details", "decorative", "provenance", "model", "sha256", "view", "prompt", "drafted", "rested_on", "reviewed", "judges", "sample", "covers"}
	approvalKeys = []string{"upload", "approved", "command"}
)

// legacyMathCommand is the command the previous build recorded in [approval] for math uploads;
// such an approval counts only for math, never as figure consent.
const legacyMathCommand = "math draft"

// Entry is one figure's description.
type Entry struct {
	Key  string // the figure's name: its file in figs/ without the extension
	Alt  string
	Long string // the short description (aria-describedby; decisions 110, 125)
	// Details are the optional longer description (decision 125), shown on demand in HTML and EPUB
	// only; an entry with details has a short description.
	Details    string
	Decorative bool // the figure is decoration: alt="" and skipped by screen readers
	Provenance string
	Model      string // the drafting model's name, for a draft
	SHA256     string // the figure the text describes
	View       string // "whole" records that a bare hash described the default whole view
	Prompt     string // the prompt version a draft was made with
	Drafted    string // dates, YYYY-MM-DD
	Reviewed   string
	// RestedOn is what a draft was made from (decision 123): ipe, trace, bitmap or image; empty in
	// a draft from before it was recorded.
	RestedOn string
	// Judges and Sample name, for a sampled entry (decision 202), the AI judges that accepted the
	// draft and the review sample that closed it.
	Judges string
	Sample string
	// Covers tells that the text describes all the pictures of the figure the picture stands in (decision 256).
	Covers bool
}

// Approval is the author's recorded consent to send one purpose's content off the machine:
// figures in [approval], formulas in [approval.math].
type Approval struct {
	Upload   bool
	Approved string
	Command  string
}

// Sidecar is a read sidecar: its entries and the parsed file, kept so an edit changes only the
// lines it must and the author's comments and order survive.
type Sidecar struct {
	Path         string
	Entries      map[string]*Entry
	Approval     Approval
	MathApproval Approval
	doc          *document
	base         *string // the file's content as read or last saved, "" for no file; nil when it was not read from one
}

// Read reads the sidecar at path; a missing file is an empty sidecar.
func Read(path string) (*Sidecar, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Sidecar{Path: path, Entries: map[string]*Entry{}, doc: &document{}, base: new(string)}, nil
	}
	if err != nil {
		return nil, err
	}
	text := string(data)
	sidecar, err := Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	sidecar.Path, sidecar.base = path, &text
	return sidecar, nil
}

// Exists tells whether the sidecar file is on disk.
func (s *Sidecar) Exists() bool {
	_, err := os.Stat(s.Path)
	return err == nil
}

// Parse reads a sidecar's text.
func Parse(text string) (*Sidecar, error) {
	doc, err := parseTOML(text)
	if err != nil {
		return nil, err
	}
	sidecar := &Sidecar{Entries: map[string]*Entry{}, doc: doc}
	for _, table := range doc.sections {
		switch {
		case len(table.path) == 1 && table.path[0] == "approval":
			err = sidecar.readApprovalTable(table)
		case len(table.path) == 2 && table.path[0] == "approval" && table.path[1] == "math":
			err = readApproval(table, &sidecar.MathApproval, "[approval.math]")
		case len(table.path) == 2 && table.path[0] == figuresTable:
			err = sidecar.readEntry(table)
		default:
			err = lineError(table.start, "unknown table ["+displayPath(table.path)+"]; entries are [figs.NAME]")
		}
		if err != nil {
			return nil, err
		}
	}
	return sidecar, nil
}

func (s *Sidecar) readEntry(table *section) error {
	entry := &Entry{Key: table.path[1], Provenance: Author}
	targets := map[string]*string{"alt": &entry.Alt, "long": &entry.Long, "details": &entry.Details, "provenance": &entry.Provenance, "model": &entry.Model,
		"sha256": &entry.SHA256, "view": &entry.View, "prompt": &entry.Prompt, "drafted": &entry.Drafted, "rested_on": &entry.RestedOn, "reviewed": &entry.Reviewed,
		"judges": &entry.Judges, "sample": &entry.Sample}
	for _, key := range table.order {
		value := table.fields[key]
		if key == "decorative" {
			flag, ok := value.value.(bool)
			if !ok {
				return lineError(value.start, "decorative must be true or false")
			}
			entry.Decorative = flag
			continue
		}
		if key == "covers" {
			if value.value != CoversFigure {
				return lineError(value.start, `covers must be "figure"`)
			}
			entry.Covers = true
			continue
		}
		target, known := targets[key]
		if !known {
			return lineError(value.start, "unknown key "+quoteString(key)+"; an entry takes "+strings.Join(entryKeys, ", "))
		}
		text, isString := value.value.(string)
		if !isString {
			return lineError(value.start, quoteString(key)+" must be a string")
		}
		*target = text
	}
	if err := checkEntry(entry, table); err != nil {
		return err
	}
	s.Entries[entry.Key] = entry
	return nil
}

// checkEntry checks what an entry's keys say together: a known provenance, and details only beside
// the short description they extend (decision 125).
func checkEntry(entry *Entry, table *section) error {
	if !slices.Contains([]string{Author, Model, Reviewed, Sampled}, entry.Provenance) {
		return lineError(table.fields["provenance"].start, `provenance is "author", "model", "reviewed" or "sampled"`)
	}
	if Normalize(entry.Details) != "" && Normalize(entry.Long) == "" {
		return lineError(table.fields["details"].start, "details extend the short description: an entry with details also has long")
	}
	if entry.Covers && entry.Decorative {
		return lineError(table.fields["covers"].start, "an entry that covers its figure describes it; mark the pictures decorative one by one")
	}
	return nil
}

// readApprovalTable reads [approval]: a legacy math approval moves to MathApproval, never figures.
func (s *Sidecar) readApprovalTable(table *section) error {
	var approval Approval
	if err := readApproval(table, &approval, "[approval]"); err != nil {
		return err
	}
	if approval.Command == legacyMathCommand {
		if s.table("approval", "math") == nil {
			s.MathApproval = approval
		}
		return nil
	}
	s.Approval = approval
	return nil
}

// readApproval reads one approval table's keys into target; name is the table in errors.
func readApproval(table *section, target *Approval, name string) error {
	for _, key := range table.order {
		value := table.fields[key]
		switch key {
		case "upload":
			flag, ok := value.value.(bool)
			if !ok {
				return lineError(value.start, "upload must be true or false")
			}
			target.Upload = flag
		case "approved", "command":
			text, ok := value.value.(string)
			if !ok {
				return lineError(value.start, quoteString(key)+" must be a string")
			}
			if key == "approved" {
				target.Approved = text
			} else {
				target.Command = text
			}
		default:
			return lineError(value.start, "unknown key "+quoteString(key)+"; "+name+" takes "+strings.Join(approvalKeys, ", "))
		}
	}
	return nil
}

// Keys are the entries' names, sorted.
func (s *Sidecar) Keys() []string {
	keys := make([]string, 0, len(s.Entries))
	for key := range s.Entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Matches checks the recorded view as well as its bytes. Older model drafts
// used the same bare hash for a crop and a whole first page.
func (e *Entry) Matches(identity string) bool {
	return e.SHA256 == identity && (strings.Contains(identity, "#") || e.View == "whole" || e.Provenance == Author)
}

// LegacyCropDrafts excludes bare hashes when the entry's known placement is
// another view or it cannot be identified among the views of those bytes.
func (s *Sidecar) LegacyCropDrafts(figures []*Figure) map[string]string {
	otherViews, current := map[string]bool{}, map[string]string{}
	for _, figure := range figures {
		current[figure.Key] = figure.Identity()
		if current[figure.Key] != figure.SHA256 {
			otherViews[figure.SHA256] = true
		}
	}
	ambiguous := map[string]string{}
	for key, entry := range s.Entries {
		if otherViews[entry.SHA256] && current[key] != entry.SHA256 {
			ambiguous[key] = entry.SHA256
		}
	}
	return ambiguous
}

// BySHA is an entry with drafted or reviewed text for the figure identity (its SHA-256, page and
// box and rotation, decision 123) other than key. A renamed figure with the same view reuses
// the draft without another request.
func (s *Sidecar) BySHA(identity, key string, ambiguous map[string]string) *Entry {
	for _, name := range s.Keys() {
		entry := s.Entries[name]
		if name != key && (entry.View == "whole" || ambiguous[name] != identity) && entry.Matches(identity) && HasText(entry.Alt) && entry.Provenance != Author {
			return entry
		}
	}
	return nil
}
