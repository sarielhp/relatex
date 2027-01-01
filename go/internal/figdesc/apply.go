package figdesc

import (
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/fold"
)

// Summary is what applying the sidecar to a document found.
type Summary struct {
	Source    int      // figures the LaTeX source describes (decision 096), \relatexalt with no entry replacing it
	Author    int      // figures described by the author's own text
	Reviewed  int      // by drafts a person accepted
	Sampled   int      // by drafts AI judges accepted and a clean author sample closed (decision 202)
	Drafts    []string // figures described by drafts nobody has reviewed (their names)
	Stale     []string // entries written for other bytes than the figure has now
	Unmatched []string // entries that name no figure of the document
	Applied   int      // image spans given a description
}

// AppliedFields are the description fields applied to an image span from a sidecar entry.
type AppliedFields struct {
	Alt        string
	Provenance string
	Long       string
	Details    string
	Decorative bool
}

// ComputeApplications resolves sidecar entries onto figures and returns the summary and per-span updates.
func ComputeApplications(figs []*Figure, sidecar *Sidecar) (Summary, map[string]AppliedFields) {
	summary := Summary{}
	alts := map[string]AppliedFields{}
	// Resolve each placement separately but count each key once per
	// category. Two uses can have a source alt on just one of them.
	matched, source := map[string]bool{}, map[string]bool{}
	applied, obsolete := map[string]bool{}, map[string]bool{}
	for _, figure := range figs {
		key := figure.Key
		matched[key] = true
		entry := sidecar.Entries[key]
		fields, ok, stale := figure.entryFields(entry)
		if stale && !obsolete[key] {
			summary.Stale = append(summary.Stale, key)
			obsolete[key] = true
		}
		if !ok {
			if figure.FromSource() || figure.FromMacro() {
				source[key] = true
			}
			continue
		}
		if !applied[key] {
			summary.countEntry(key, entry.Provenance)
			applied[key] = true
		}
		for _, id := range figure.IDs {
			alts[id] = fields
		}
	}
	sidecar.applyWholes(figs, alts, &summary)
	for _, key := range sidecar.Keys() {
		if !matched[key] {
			summary.Unmatched = append(summary.Unmatched, key)
		}
	}
	summary.Source = len(source)
	summary.Applied = len(alts)
	return summary, alts
}

// applyWholes applies the entries that cover whole figures, and counts them in the summary.
func (s *Sidecar) applyWholes(figs []*Figure, alts map[string]AppliedFields, summary *Summary) {
	// The text of a whole figure is the only one in it, whatever its pictures are called elsewhere.
	for _, key := range s.Keys() {
		entry := s.Entries[key]
		if !entry.Covers {
			continue
		}
		described, stale := s.applyWhole(entry, figs, alts)
		if stale {
			summary.Stale = append(summary.Stale, key)
		}
		if described {
			summary.countEntry(key, entry.Provenance)
		}
	}
}

func (f *Figure) prefersSource(entry *Entry) bool {
	return f.FromSource() || f.FromMacro() && (entry == nil || entry.Provenance == Model || entry.Provenance == Sampled)
}

// ReviewText selects the current sidecar text when it would be applied,
// otherwise the exported text. An obsolete entry is reported separately.
func (f *Figure) ReviewText(entry *Entry) (fields AppliedFields, fromSidecar, stale bool) {
	fields, fromSidecar, stale = f.entryFields(entry)
	if fromSidecar || stale {
		return fields, true, stale
	}
	// A partial entry contributes no export text, but its recorded view
	// still binds an import. Keep protected source readings in effect.
	if entry != nil && entry.SHA256 != "" && !f.FromSource() && !f.FromMacro() && !f.InferredDecoration() && !entry.Matches(f.Identity()) {
		return AppliedFields{}, true, true
	}
	// A deleted or cleared sidecar entry can still be in the last export.
	// Never send that withdrawn text to a reviewer.
	switch f.Provenance() {
	case Author, Model, Reviewed, Sampled:
		return AppliedFields{}, false, false
	}
	return AppliedFields{Alt: f.Alt(), Long: f.Long(), Details: f.Details(),
		Provenance: f.Provenance(), Decorative: f.meta.Decorative}, false, false
}

func (summary *Summary) countEntry(key, provenance string) {
	switch provenance {
	case Model:
		summary.Drafts = append(summary.Drafts, key)
	case Reviewed:
		summary.Reviewed++
	case Sampled:
		summary.Sampled++
	default:
		summary.Author++
	}
}

func (f *Figure) entryFields(entry *Entry) (AppliedFields, bool, bool) {
	if entry == nil || entry.Covers != f.whole || f.prefersSource(entry) {
		return AppliedFields{}, false, false
	}
	text := Normalize(entry.Alt)
	if text == "" && !entry.Decorative {
		return AppliedFields{}, false, false
	}
	stale := entry.SHA256 != "" && !entry.Matches(f.Identity())
	if entry.Provenance == Model && (stale || text == "") {
		return AppliedFields{}, false, stale
	}
	if entry.Decorative {
		return AppliedFields{Decorative: true, Provenance: Author}, true, stale
	}
	fields := AppliedFields{Alt: text, Provenance: entry.Provenance}
	if long := Normalize(entry.Long); long != "" {
		fields.Long = long
		if details := Normalize(entry.Details); details != "" {
			fields.Details = details
		}
	}
	return fields, true, stale
}

// UsesSourceText reports whether a review should show the converted source
// text as read-only. A current author override can replace a macro or an
// inferred description even before the next conversion.
func (f *Figure) UsesSourceText(entry *Entry) bool {
	if !f.FromSource() && !f.FromMacro() && !f.InferredDecoration() {
		return false
	}
	_, fromFile, _ := f.ReviewText(entry)
	return !fromFile
}

// FromSource tells whether the source describes the figure (decision 096).
func (f *Figure) FromSource() bool {
	return f.hasSpan && f.meta.AltProvenance == Source
}

// FromMacro tells whether the figure's description is its \relatexalt in the source (decision 125,
// amendment 2), or the text relatex derives from what the source draws (decision 163).
func (f *Figure) FromMacro() bool {
	return f.hasSpan && (f.meta.AltProvenance == SourceMacro || f.Derived())
}

// Derived tells whether the figure's text alternative is one relatex derives from what the source
// draws (decision 163), provenance Inferred; a decorative mark relatex inferred is not.
func (f *Figure) Derived() bool {
	return f.hasSpan && f.meta.AltProvenance == Inferred && !f.meta.Decorative
}

// InferredDecoration identifies a mark the converter treats as ornamental.
// A sidecar entry may still give it meaning (decision 111).
func (f *Figure) InferredDecoration() bool {
	return f.hasSpan && f.meta.AltProvenance == Inferred && f.meta.Decorative
}

// Included tells whether the source names the figure's file (\includegraphics).
func (f *Figure) Included() bool {
	return f.hasSpan && f.meta.HasSource
}

// Rendered tells whether the figure is a picture the source draws (TikZ) that the conversion
// rendered from the PDF and included as rendered/SHA.pdf, not a file of the author's.
func (f *Figure) Rendered() bool {
	return strings.HasPrefix(f.Source(), "rendered/")
}

// Described tells whether the document gives the figure a description or marks it decorative.
func (f *Figure) Described() bool {
	return f.meta.described()
}

func (m ImageSpanMeta) described() bool {
	return Normalize(m.Alt) != "" || m.Decorative
}

// Provenance is who described the figure, "" when nothing describes it.
func (f *Figure) Provenance() string {
	if !f.hasSpan || !f.Described() {
		return ""
	}
	return f.meta.AltProvenance
}

// HasText checks for a base character without stripping direction markers,
// joiners or variation selectors from a real description.
func HasText(text string) bool {
	for _, r := range text {
		switch r {
		case '\u115f', '\u1160', '\u2800', '\u3164', '\uffa0': // Hangul fillers and Braille blank
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return true
		}
	}
	return false
}

// Normalize returns a one-line alternative, empty if it contains no text.
func Normalize(text string) string {
	if !HasText(text) {
		return ""
	}
	return strings.TrimSpace(fold.SqueezeASCIISpace(text, " "))
}

// describedFields are the fields a description sets on an image span.
var describedFields = []string{"alt", "alt_provenance", "long_description", DetailsField, "decorative"}

// DetailsField is the image span's optional longer description (decision 125).
const DetailsField = "description_details"

// Details is the longer description the figure's image span holds (decision 125), "" when none.
func (f *Figure) Details() string { return f.meta.Details }

// Source is the file the LaTeX source includes for the figure, "" for a drawing.
func (f *Figure) Source() string { return f.meta.Source }

// Long is the long description the figure's image span holds (decision 110), "" when it holds none.
func (f *Figure) Long() string { return f.meta.LongDescription }

// Alt is the text alternative the figure's image span holds, "" when it holds none.
func (f *Figure) Alt() string { return f.meta.Alt }
