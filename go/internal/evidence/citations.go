package evidence

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/omap"
)

var citationSources = []string{"natbib-command-hooks", "latex-command-hooks", "biblatex-command-hooks"}

var bibliographyLabel = regexp.MustCompile(`\A(?:[1-9][0-9]*[a-z]?\.?|\p{L}[\p{L}0-9+.'’-]*(?: [\p{L}0-9+.'’-]*[0-9][\p{L}0-9+.'’-]*)?|\p{L}[^\\{}$^_~#%]*(?:[0-9]{4}[a-z]?|,))\z`)

var (
	labelNoops       = regexp.MustCompile(`\\(?:protect|unskip|ignorespaces|penalty\s*\\@M)\s*`)
	labelGaps        = regexp.MustCompile(`\\ |\\kern\s*3pt\s*`)
	labelRuns        = regexp.MustCompile(` {2,}`)
	numberedLabel    = regexp.MustCompile(`\A[1-9][0-9]*\.\z`)
	unbalancedKey    = regexp.MustCompile(`[\\{}]`)
	bracedKey        = regexp.MustCompile(`\A\{(.*)\}\z`)
	superscriptLabel = regexp.MustCompile(`\$\^(?:\{([^${}\\]*)\}|([^${}\\]))\$`)
)

// LookupError signals a missing citation/owner/key lookup (wrapped as "Invalid citation evidence: ...").
type LookupError struct {
	Message string
}

func (e LookupError) Error() string { return e.Message }

// CitationEvent is one typed citation or bibliography diagnostic event.
type CitationEvent struct {
	Code            string
	Kind            string
	Source          string
	Seq             int64
	Citation        int64
	CitationLink    int64
	HasCitationLink bool
	Bibliography    int64
	Entry           int64
	Owner           int64
	First           int64
	Last            int64
	Page            int64
	Key             string
	Keys            string
	Requested       string
	Number          string
	Printed         RawPrinted
	ValidationError string
}

// FlowItem is one typed item inside a flow_candidate record.
type FlowItem struct {
	HasCitation          bool
	Citation             int64
	HasCitationLink      bool
	CitationLink         int64
	HasBibliographyEntry bool
	BibliographyEntry    int64
}

// FlowOwner is a typed flow_candidate record.
type FlowOwner struct {
	Owner int64
	Seq   int64
	Items []FlowItem
}

// FlowOccurrence is a typed flow_occurrence record.
type FlowOccurrence struct {
	Owner int64
	First int64
	Last  int64
	Page  int64
}

// CitationStreamInput holds all typed inputs required by BuildCitationReport.
type CitationStreamInput struct {
	CitationsEnabled bool
	Events           []CitationEvent
	Owners           []FlowOwner
	Occurrences      []FlowOccurrence
}

// CitationDiagnostic is one diagnostic emitted during citation verification.
type CitationDiagnostic struct {
	Code  string
	Entry int64
}

// CitationWarning is one warning emitted during citation verification.
type CitationWarning struct {
	Code         string
	Key          string
	Entry        int64
	Shadowed     int64
	Citation     int64
	CitationLink int64
	Recorded     string
	Bibliography string
}

// RetainedRange is one retained range of a citation call or bibliography entry.
type RetainedRange struct {
	Owner           int64
	First           int64
	Last            int64
	Page            int64
	CitationLink    int64
	HasCitationLink bool
}

// CitationCallResult is one retained citation call in the citation report.
type CitationCallResult struct {
	ID      int64
	Keys    []string
	Targets []int64
	Ranges  []RetainedRange
}

// BibliographyEntryResult is one retained bibliography entry in the citation report.
type BibliographyEntryResult struct {
	ID     int64
	Key    string
	Number string
	Ranges []RetainedRange
}

// CitationLinkResult is one retained citation link in the citation report.
type CitationLinkResult struct {
	ID       int64
	Citation int64
	Key      string
	Number   string
	Entry    int64
}

// CitationReportResult is the typed output of BuildCitationReport.
type CitationReportResult struct {
	Status                    string
	Unavailable               bool
	Qualified                 bool
	Scope                     string
	ExecutedCalls             int64
	RetainedCalls             int64
	UnretainedCalls           int64
	HyperlinkExecutions       int64
	BibliographyEntries       int64
	RetainedEntries           int64
	RetainedCitationSlots     int64
	RetainedBibliographySlots int64
	Calls                     []CitationCallResult
	Entries                   []BibliographyEntryResult
	Links                     []CitationLinkResult
	DiscardedCalls            []int64
	Diagnostics               []CitationDiagnostic
	Warnings                  []CitationWarning
}

type bibTarget struct {
	entry   int64
	number  string
	counter string
}

type citationSlot struct {
	owner, slot int64
	page        int64
	identity    int64
	link        int64
	hasLink     bool
	linked      bool
}

type citationEvidence struct {
	in          CitationStreamInput
	diagnostics []CitationDiagnostic
	warnings    []CitationWarning
	groups      *omap.Map[string, []CitationEvent]
	owners      map[int64]FlowOwner
	calls       *omap.Map[int64, CitationEvent]
	callEnds    *omap.Map[int64, CitationEvent]
	keys        *omap.Map[int64, []string]
	entries     *omap.Map[int64, CitationEvent]
	byKey       map[string]bibTarget
	numbers     map[int64]string
	links       *omap.Map[int64, CitationEvent]
}

// BuildCitationReport validates citation and bibliography events on typed inputs.
func BuildCitationReport(in CitationStreamInput) (CitationReportResult, error) {
	c := &citationEvidence{
		in:          in,
		diagnostics: []CitationDiagnostic{},
		warnings:    []CitationWarning{},
		groups:      omap.New[string, []CitationEvent](),
		owners:      map[int64]FlowOwner{},
	}
	for _, row := range in.Events {
		if row.Code == "bibliography_anchor" || row.Code == "citation_link" {
			row.Number = printedLabel(row.Number)
		}
		rows, _ := c.groups.Get(row.Code)
		c.groups.Set(row.Code, append(rows, row))
	}
	for _, code := range c.groups.Keys() {
		if strings.HasPrefix(code, "unsupported_") {
			return CitationReportResult{}, failError("Unsupported citation observation")
		}
	}
	for _, owner := range in.Owners {
		c.owners[owner.Owner] = owner
	}
	return c.report()
}

func (c *citationEvidence) report() (CitationReportResult, error) {
	if !c.in.CitationsEnabled {
		if c.metadataPresent() {
			return CitationReportResult{}, failError("Citation metadata without external citation protocol")
		}
		return CitationReportResult{Status: "unavailable", Unavailable: true}, nil
	}
	if err := c.validateRecords(); err != nil {
		return CitationReportResult{}, err
	}
	lifecycles := [][3]string{
		{"citation_call", "citation_end", "citation"},
		{"citation_link", "citation_link_end", "citation_link"},
		{"bibliography_begin", "bibliography_end", "bibliography"},
		{"bibliography_entry", "bibliography_entry_end", "entry"},
	}
	for _, lc := range lifecycles {
		if err := c.validateLifecycle(lc[0], lc[1], lc[2]); err != nil {
			return CitationReportResult{}, err
		}
	}
	result, err := c.verify()
	if err != nil {
		return CitationReportResult{}, err
	}
	result.Status = "unresolved"
	if len(c.diagnostics) == 0 {
		result.Status = "verified"
	}
	result.Diagnostics = c.diagnostics
	result.Warnings = c.warnings
	return result, nil
}

func (c *citationEvidence) metadataPresent() bool {
	if c.groups.Len() > 0 {
		return true
	}
	for _, owner := range c.owners {
		for _, item := range owner.Items {
			if item.HasCitation || item.HasCitationLink || item.HasBibliographyEntry {
				return true
			}
		}
	}
	return false
}

func (c *citationEvidence) validateRecords() error {
	var firstErr error
	c.groups.Each(func(_ string, rows []CitationEvent) {
		if firstErr != nil {
			return
		}
		for _, row := range rows {
			if row.ValidationError != "" {
				firstErr = errors.New(row.ValidationError)
				return
			}
		}
	})
	return firstErr
}

func (c *citationEvidence) validateLifecycle(opening, closing, field string) error {
	stack := []int64{}
	for _, row := range c.in.Events {
		switch row.Code {
		case opening:
			stack = append(stack, eventFieldID(row, field))
		case closing:
			if len(stack) == 0 || stack[len(stack)-1] != eventFieldID(row, field) {
				return failError("Crossed citation event lifetimes")
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		return failError("Unclosed citation event lifetime")
	}
	return nil
}

func eventFieldID(row CitationEvent, field string) int64 {
	switch field {
	case "citation":
		return row.Citation
	case "citation_link":
		return row.CitationLink
	case "bibliography":
		return row.Bibliography
	case "entry":
		return row.Entry
	}
	return 0
}

func normalizedLabel(label string) string {
	if !strings.ContainsAny(label, `~\{`) {
		return label
	}
	label = labelNoops.ReplaceAllString(strings.ReplaceAll(label, "~", " "), "")
	label = labelRuns.ReplaceAllString(labelGaps.ReplaceAllString(label, " "), " ")
	if !strings.Contains(label, `\`) {
		label = strings.NewReplacer("{", "", "}", "").Replace(label)
	}
	return label
}

func printedLabel(text string) string {
	if strings.Contains(text, `\`) || strings.Count(text, "{") != strings.Count(text, "}") {
		return text
	}
	text = superscriptLabel.ReplaceAllString(text, "$1$2")
	return strings.NewReplacer("{", "", "}", "").Replace(text)
}

func (c *citationEvidence) index(code, field string) (*omap.Map[int64, CitationEvent], error) {
	rows, _ := c.groups.Get(code)
	result := omap.New[int64, CitationEvent]()
	valid := true
	for _, row := range rows {
		id := eventFieldID(row, field)
		if id <= 0 {
			valid = false
		}
		result.Set(id, row)
	}
	if !valid || result.Len() != len(rows) {
		return nil, failError("Duplicate or invalid citation identity")
	}
	return result, nil
}

func stripKeyNotes(text string) string {
	var out strings.Builder
	for index := 0; index < len(text); index++ {
		if text[index] == '[' && index+1 < len(text) && text[index+1] == '{' {
			if end := keyNoteEnd(text, index+1); end > 0 {
				index = end
				continue
			}
		}
		out.WriteByte(text[index])
	}
	return out.String()
}

func keyNoteEnd(text string, start int) int {
	depth := 0
	for index := start; index < len(text); index++ {
		switch text[index] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				if index+1 < len(text) && text[index+1] == ']' {
					return index + 1
				}
				return 0
			}
		}
	}
	return 0
}

func citationKeys(text string) ([]string, error) {
	parts := strings.Split(stripKeyNotes(text), ",")
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		key := rubyStrip(part)
		if match := bracedKey.FindStringSubmatch(key); match != nil {
			key = match[1]
		}
		key = strings.TrimPrefix(rubyStrip(key), "*")
		if key == "" {
			continue
		}
		if unbalancedKey.MatchString(key) {
			return nil, failError("Unsupported citation key tokens")
		}
		result = append(result, key)
	}
	if len(result) == 0 {
		return nil, failError("Unsupported citation key tokens")
	}
	return result, nil
}

func rubyStrip(text string) string {
	return strings.TrimRight(strings.TrimLeft(text, " \t\n\v\f\r"), " \t\n\v\f\r\x00")
}

func (c *citationEvidence) catalogs() error {
	var err error
	if c.calls, err = c.index("citation_call", "citation"); err != nil {
		return err
	}
	sorted, err := c.index("citation_sorted", "citation")
	if err != nil {
		return err
	}
	ends, err := c.index("citation_end", "citation")
	if err != nil {
		return err
	}
	c.callEnds = ends
	if !slices.Equal(c.calls.Keys(), sorted.Keys()) || !sameSorted(c.calls.Keys(), ends.Keys()) {
		return failError("Incomplete citation lifecycle")
	}
	c.keys = omap.New[int64, []string]()
	var callErr error
	c.calls.Each(func(id int64, call CitationEvent) {
		if callErr != nil {
			return
		}
		requested, kErr := citationKeys(call.Requested)
		if kErr != nil {
			callErr = kErr
			return
		}
		order, _ := sorted.Get(id)
		resolved, rErr := citationKeys(order.Keys)
		if rErr != nil {
			callErr = rErr
			return
		}
		if !sameSorted(uniqueStrings(requested), uniqueStrings(resolved)) {
			callErr = failError("Citation cluster lost or invented keys")
			return
		}
		end, _ := ends.Get(id)
		if !(call.Seq < order.Seq && order.Seq < end.Seq) {
			callErr = failError("Invalid citation lifecycle order")
			return
		}
		c.keys.Set(id, resolved)
	})
	if callErr != nil {
		return callErr
	}
	if err := c.bibliography(); err != nil {
		return err
	}
	return c.hyperlinks()
}

func sameSorted[T int64 | string](left, right []T) bool {
	a := slices.Clone(left)
	b := slices.Clone(right)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func uniqueStrings(values []string) []string {
	result := []string{}
	for _, value := range values {
		if !slices.Contains(result, value) {
			result = append(result, value)
		}
	}
	return result
}

func fetchEvent(m *omap.Map[int64, CitationEvent], id int64) (CitationEvent, error) {
	value, ok := m.Get(id)
	if !ok {
		return CitationEvent{}, LookupError{Message: "key not found: " + itoa(id)}
	}
	return value, nil
}
