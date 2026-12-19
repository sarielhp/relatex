package typstheadings

import (
	"math/big"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
)

func TestReferenceToRomanFiveIsRoman(t *testing.T) {
	four, five := "IV", "V"
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Counters.EnterSection(&four)
	ctx.Counters.EnterSection(&five) // a lone V after IV is roman
	if got := romanLetter(ctx, numbering.Component{Value: numbering.Value{Number: big.NewInt(22), Valid: true}, Kind: numbering.Upper}, "V"); got.Kind != numbering.Roman {
		t.Errorf("kind = %v, want roman", got.Kind)
	}
}

// A section at heading level 2 (llncs) with a subsection reference prints its own numeral only
// (papers2/0273: 0.2 for 2).
func TestHeadingReferenceUsesTheLevelsOwnCounterParts(t *testing.T) {
	dot := "."
	state := &headingState{headingFormats: map[headingKey]headingFormat{
		{level: 2, segment: "arabic"}: {parts: []formatPart{{kind: numbering.Arabic}}},
		{level: 3, segment: "arabic"}: {parts: []formatPart{{kind: numbering.Arabic, separator: &dot}, {kind: numbering.Arabic}}},
	}}
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Headings = state
	got := HeadingReferences(ctx)
	for _, want := range []string{
		`n.len() == 2 and segment == "arabic" { numbering("1", n.at(1)) }`,
		`n.len() == 3 and segment == "arabic" { numbering("1", n.at(1)) + "." + numbering("1", n.at(2)) }`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

// REVTeX's "II 1" below a numbered top level starts at the top-level counter (papers2/0355).
func TestShortNumberBelowATopLevelStartsAtTheTop(t *testing.T) {
	space := " "
	state := &headingState{headingFormats: map[headingKey]headingFormat{
		{level: 3, segment: "roman"}: {rooted: true, parts: []formatPart{{kind: numbering.Roman, separator: &space}, {kind: numbering.Arabic}}},
	}}
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Headings = state
	want := `numbering("I", n.at(0)) + " " + numbering("1", n.at(2))`
	if got := HeadingReferences(ctx); !strings.Contains(got, want) {
		t.Errorf("missing %q in %s", want, got)
	}
}
