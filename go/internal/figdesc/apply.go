package figdesc

import (
	"strings"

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
	matched := map[string]bool{}
	for _, figure := range figs {
		entry := sidecar.Entries[figure.Key]
		if entry != nil {
			matched[figure.Key] = true
		}
		if figure.FromSource() || figure.FromMacro() && (entry == nil || entry.Provenance == Model || entry.Provenance == Sampled) {
			summary.Source++
			continue
		}
		fields, ok := summary.entryFields(figure, entry)
		if !ok {
			summary.Source += boolCount(figure.FromMacro())
			continue
		}
		for _, id := range figure.IDs {
			alts[id] = fields
		}
	}
	for _, key := range sidecar.Keys() {
		if !matched[key] {
			summary.Unmatched = append(summary.Unmatched, key)
		}
	}
	summary.Applied = len(alts)
	return summary, alts
}

func (summary *Summary) entryFields(figure *Figure, entry *Entry) (AppliedFields, bool) {
	if entry == nil {
		return AppliedFields{}, false
	}
	text := Normalize(entry.Alt)
	if text == "" && !entry.Decorative {
		return AppliedFields{}, false
	}
	if entry.SHA256 != "" && !entry.Matches(figure.Identity()) {
		summary.Stale = append(summary.Stale, figure.Key)
		if entry.Provenance == Model {
			return AppliedFields{}, false
		}
	}
	switch entry.Provenance {
	case Model:
		summary.Drafts = append(summary.Drafts, figure.Key)
	case Reviewed:
		summary.Reviewed++
	case Sampled:
		summary.Sampled++
	default:
		summary.Author++
	}
	if entry.Decorative && entry.Provenance != Model {
		return AppliedFields{Decorative: true, Provenance: Author}, true
	}
	if text == "" {
		return AppliedFields{}, false
	}
	fields := AppliedFields{Alt: text, Provenance: entry.Provenance}
	if long := Normalize(entry.Long); long != "" {
		fields.Long = long
		if details := Normalize(entry.Details); details != "" {
			fields.Details = details
		}
	}
	return fields, true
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

// Normalize is an alternative as one line: runs of white space as one space.
func Normalize(text string) string {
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

func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}
