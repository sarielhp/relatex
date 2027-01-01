package core

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// FigureStyles is the figure-style service (decision 204): the supplement and caption separator each kind of
// figure prints, set by its first float. The preamble writes them as show rules (Lines); floats ask for a kind's
// style as they write it (Style).
type FigureStyles struct {
	styles []figureStyle
}

type figureStyle struct {
	kind, supplement, separator string
	// open: only figures without a caption text came so far, whose heads end without a sign; the next one says what the kind has.
	open bool
}

// Reset forgets every kind's style (a pass starts).
func (f *FigureStyles) Reset() { f.styles = nil }

// Style records the kind's supplement and separator when it is the kind's first float. For a float that prints
// others it gives the figure's own arguments: another word (an algorithm float among the figures), and another end of
// the caption's head ("Figure 1.1" over no text, where the others have "Figure 1.4:"; books/0003). bare says that no text
// follows the head.
func (f *FigureStyles) Style(kind, supplement, separator string, bare bool) (options, captionOption string) {
	separator += " "
	open := bare && separator == " "
	index := slices.IndexFunc(f.styles, func(style figureStyle) bool { return style.kind == kind })
	if index < 0 {
		f.styles = append(f.styles, figureStyle{kind, supplement, separator, open})
		index = len(f.styles) - 1
	}
	style := &f.styles[index]
	if style.open && !open {
		style.separator, style.open = separator, false
	}
	if style.supplement != supplement {
		options = ", supplement: [" + text.Escape(supplement) + "]"
	}
	if style.open || style.separator != separator {
		captionOption = "separator: [" + text.Escape(separator) + "]"
	}
	return options, captionOption
}

// Lines is the preamble's show rules: each kind's supplement and caption separator, in the order the kinds came.
func (f *FigureStyles) Lines() []string {
	lines := []string{}
	for _, style := range f.styles {
		lines = append(lines, fmt.Sprintf("#show figure.where(kind: %s): set figure(supplement: [%s])", style.kind, text.Escape(style.supplement)),
			fmt.Sprintf("#show figure.where(kind: %s): set figure.caption(separator: [%s])", style.kind, text.Escape(style.separator)))
	}
	return lines
}
