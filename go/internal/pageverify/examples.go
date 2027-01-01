package pageverify

// The findings to look at: a few of each issue, with their places in print and on the page.

// Spot is a place: in the PDF in bp from the top left of a Page, on the web page in CSS pixels with Page 0.
type Spot struct {
	Page   int     `json:"page,omitempty"`
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// spot is the box of the formula's signs on the page it begins on.
func (f *PrintedFormula) spot() *Spot {
	first := f.Glyphs[0]
	found := Spot{first.Page, first.Left, first.Top, first.Right, first.Bottom}
	for _, one := range f.Glyphs {
		if one.Page == first.Page {
			found.Left, found.Right = min(found.Left, one.Left), max(found.Right, one.Right)
			found.Top, found.Bottom = min(found.Top, one.Top), max(found.Bottom, one.Bottom)
		}
	}
	return &found
}

// Shown is an issue with the findings of it to look at.
type Shown struct {
	Issue    Issue
	Examples []Finding
}

// Examples gives each issue its examples, of different signs where there are some: harmful for a harmful issue,
// mild for another.
func Examples(found []Finding, harmful, mild int) []Shown {
	issues, _ := Issues(found)
	shown := make([]Shown, len(issues))
	for index := range issues {
		count := mild
		if issues[index].Harmful {
			count = harmful
		}
		shown[index] = Shown{issues[index], issues[index].examples(count)}
	}
	return shown
}

// Where names the place of a finding for a reader.
func (f Finding) Where() string { return f.where() }
