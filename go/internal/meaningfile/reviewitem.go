package meaningfile

// CoveredClass marks the part of a review formula its meaning covers.
const CoveredClass = "covered"

// Review states of a formula part.
const (
	ReviewDraft = "draft" // has suggestions that wait for the author's decision
	ReviewStale = "stale" // no suggestion can be used: no such formula, or none fits it
	ReviewDone  = "done"  // decided by the author
)

// ReviewPart is one ambiguous part of a formula as the author reviews it: one question, with every
// suggestion the sidecar has for it. Package mathdraft makes it from the entries and the document, package
// alttext shows it on the review page.
type ReviewPart struct {
	State, Label  string
	Exported      bool   // a draft of it is in the export now
	Kind          string // the candidate pattern the part matches, "" when none
	Uses          int    // how many times the formula occurs in the document
	Anchor        string // the id of the formula's first occurrence in the page
	Formula, Part string // MathML of the formula with the part marked, and of the part alone
	FormulaText   string // the formula and the part as plain text
	PartText      string
	Spoken        string // the part read aloud as it is written
	Place         string // which of several equal parts of the formula it is, "" when it is the only one
	Suggestions   []ReviewSuggestion
	Choices       []ReviewChoice // the other meanings a correction can give it
}

// ReviewSuggestion is one meaning suggested for the part.
type ReviewSuggestion struct {
	Entry         Entry
	Shown         string // Entry.Shown, for the import
	Meaning       string // in plain words
	Label         string // what the export does with it, or what the author decided
	Fits          bool   // the export could write it on the part
	Before, After string // the evidence's sentence around the quote
}

// ReviewChoice is a concept a correction can choose for the part, with what it would then mean.
type ReviewChoice struct {
	Concept, Meaning string
	Likely           bool // usual for a part written like this
}
