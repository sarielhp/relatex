package core

import (
	"slices"

	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Counters is the numbering service (decision 204): the equation numbering, a numbering series per kind of numbered
// element (created on first use, in that order), the counters a section restarts, and the section being written,
// which section-relative series print as their prefix. Headings are its only writer of the section (EnterSection).
type Counters struct {
	equations *numbering.Series
	series    map[string]*numbering.Series
	order     []string             // series kinds in creation order
	sectioned []string             // counters a section restarts, in first-use order
	section   *string              // the printed number of the top-level section being written
	top       *numbering.Component // its top-level numeral, a lone V read as roman after IV
}

func newCounters() *Counters {
	counters := &Counters{}
	counters.Reset()
	return counters
}

// Reset starts a pass: equations numbered "(1)", no series, no restarted counters, no section.
func (c *Counters) Reset() {
	c.equations = numbering.NewSeries("(%s)")
	c.series = map[string]*numbering.Series{}
	c.order = nil
	c.sectioned = nil
	c.section, c.top = nil, nil
}

// Equations is the equation numbering.
func (c *Counters) Equations() *numbering.Series { return c.equations }

// SeriesFor is the kind's numbering series, created in the current section when the kind has none yet.
func (c *Counters) SeriesFor(kind string) *numbering.Series {
	if found, ok := c.series[kind]; ok {
		return found
	}
	created := numbering.NewSeries("%s")
	created.SetSection(c.section)
	created.RomanSection = c.SectionIsRoman()
	c.series[kind] = created
	c.order = append(c.order, kind)
	return created
}

// ResetBySection records that a section restarts the counter, and is the Typst line registering it.
func (c *Counters) ResetBySection(counter string) string {
	if !slices.Contains(c.sectioned, counter) {
		c.sectioned = append(c.sectioned, counter)
	}
	return "#ltd-reset.update(a => a + (" + counter + ",))"
}

// KeepOverSections takes the counter from those a section restarts (\counterwithout), and is the Typst line for it; "" where it is none.
func (c *Counters) KeepOverSections(counter string) string {
	at := slices.Index(c.sectioned, counter)
	if at < 0 {
		return ""
	}
	c.sectioned[at] = "" // the document has restarted one, and needs the list of them
	return "#ltd-reset.update(a => a.filter(c => c != " + counter + "))"
}

// Sectioned reports whether any counter restarts with a section.
func (c *Counters) Sectioned() bool { return len(c.sectioned) > 0 }

// EnterSection starts a top-level section printed as number: section-relative series take it as their prefix. A
// lone V, X, L or C after a roman section reads as roman.
func (c *Counters) EnterSection(number *string) {
	c.section = number
	c.top = c.resolveTop(number)
	roman := c.SectionIsRoman()
	c.equations.SetSection(number)
	c.equations.RomanSection = roman
	for _, kind := range c.order {
		c.series[kind].SetSection(number)
		c.series[kind].RomanSection = roman
	}
}

func (c *Counters) resolveTop(printed *string) *numbering.Component {
	if printed == nil {
		return nil
	}
	components, ok := numbering.ParseNumber(numbering.TrailingDot.ReplaceAllString(*printed, ""))
	if !ok {
		return nil
	}
	first := numbering.RomanContinued(components, c.top)[0]
	return &first
}

// Section is the printed number of the top-level section being written, nil outside one.
func (c *Counters) Section() *string { return c.section }

// Top is the top-level numeral of the section being written, nil outside a numbered one.
func (c *Counters) Top() *numbering.Component { return c.top }

// SectionIsRoman reports whether the section being written is numbered in roman numerals.
func (c *Counters) SectionIsRoman() bool { return c.top != nil && c.top.Kind == numbering.Roman }

// SectionPrefixMatches reports whether a theorem head's section prefix names the section being written: its printed
// number, or the numeral of its top-level section. Outside any numbered section nothing matches.
func (c *Counters) SectionPrefixMatches(prefix string) bool {
	if c.top == nil {
		return false
	}
	return prefix == text.PtrText(c.section) || prefix == c.top.Value.String()
}
