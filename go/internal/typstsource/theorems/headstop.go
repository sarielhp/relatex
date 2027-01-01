package theorems

import (
	"cmp"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// printedStop is the punctuation a printed head ends with: amsthm sets a full stop, other styles a colon
// ("Exercise 0.2.1:") or nothing ("Theorem 1").
func printedStop(head string) string {
	for _, stop := range []string{".", ":"} {
		if strings.HasSuffix(head, stop) {
			return stop
		}
	}
	return ""
}

// stopArgument is the argument name of ltd-theorem's head for a stop, with the comma before it: a full stop is written
// too, as a single theorem may differ from the others of its kind.
func stopArgument(name, stop string) string {
	switch {
	case stop == "":
		return ", " + name + ": none"
	case stop == "." && name == "ends":
		return ""
	}
	return ", " + name + ": [" + stop + "]"
}

func theoremDefinition(ctx *core.Ctx, current *helper) string {
	current.defined = true
	// The body style is the identity: the recorded spans carry their own italic/upright shape,
	// so the theorem sets exactly the contrast LaTeX printed (and an \emph inside an italic
	// theorem stays upright, with no nested #emph to flip it back).
	style := ", body-style: it => it"
	numbering, ok := theoremsOf(ctx).kindNumbering[current.kind]
	if !ok {
		numbering = `"1"`
	}
	return "#let " + current.name + " = ltd-theorem(" + strtext.TypstString(current.kind) + ", [" + cmp.Or(current.formulaSource, strtext.Escape(current.supplement)) + "], " +
		"numbering: " + numbering + style + stopArgument("ends", current.ends) + ")"
}
