package accessibility

import (
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/htmlkit"
)

// ReportDoc is the typed form of accessibility.json.
type ReportDoc struct {
	SchemaVersion string
	Status        string
	Target        string
	LegalBar      string
	Claim         *string
	Reason        string
	Axe           *AxeResult
	Structural    []StructuralRow
	OpenItems     []OpenItem
}

// OpenItem is one open accessibility finding from axe-core or a structural check.
type OpenItem struct {
	Source    string
	ID        string
	Criterion string
	Count     int64
	Themes    []string
}

// StructuralRow is one row of accessibility.json's structural list.
type StructuralRow struct {
	Criterion     string
	Check         string
	Status        string
	Count         int64
	Items         []Item
	Headers       map[string]int64
	Source        string
	HasDecorative bool
	Decorative    int64
	Inferred      int64
	Attested      []Item
	// Sampled counts, on image_drafts_reviewed, the drafts closed as reviewed by AI and sampled by the
	// author (decision 202): no gap, but never counted as the author's own review.
	Sampled int64
}

// ItemKind identifies the JSON shape of a structural item.
type ItemKind int

// These kinds select the JSON fields emitted for each structural finding.
const (
	ItemUnspecified ItemKind = iota
	ItemLanguage
	ItemPart
	ItemImage
	ItemDraft
	ItemFormula
	ItemTable
	ItemHeading
	ItemTitle
	ItemTextImage
	ItemLandmark
	ItemStyle
	ItemColour
	ItemContrast
)

// Item is one typed finding in a structural row.
type Item struct {
	Kind        ItemKind
	Contrast    htmlkit.ContrastGap
	ID          *string
	IDString    string
	Problem     string
	Tag         string
	Name        string
	Page        string
	Document    string
	Text        string
	Alt         string
	Cells       int64
	Level       int64
	Previous    int64
	ImageKind   string
	Words       int64
	HasWords    bool
	Landmark    string
	Missing     string
	Rule        string
	Block       string
	Colours     []string
	SHA256      string
	Key         string
	Attestation string
	// AttestedBy is an attested caption's kind: author (decision 188) or sampled (reviewed by AI,
	// sampled by the author; decision 202).
	AttestedBy string
	Place      gaplocate.Place
}

// copyID detaches an item's optional span ID from the measured document.
func copyID(id *string) *string {
	if id == nil {
		return nil
	}
	return new(*id)
}
