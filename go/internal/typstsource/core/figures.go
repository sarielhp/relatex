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
}

// Reset forgets every kind's style (a pass starts).
func (f *FigureStyles) Reset() { f.styles = nil }

// Style records the kind's supplement and separator when it is the kind's first float, and is the figure's own
// supplement argument when a later float of the kind prints another word (an algorithm float among the figures);
// otherwise "".
func (f *FigureStyles) Style(kind, supplement, separator string) string {
	index := slices.IndexFunc(f.styles, func(style figureStyle) bool { return style.kind == kind })
	if index < 0 {
		f.styles = append(f.styles, figureStyle{kind, supplement, separator + " "})
		return ""
	}
	if f.styles[index].supplement == supplement {
		return ""
	}
	return ", supplement: [" + text.Escape(supplement) + "]"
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
