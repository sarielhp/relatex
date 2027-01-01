package mathexport

// suite: unit

import (
	"strings"
	"testing"
)

const pinnedAt = `<mpadded width="0pt" height="0pt" depth="0pt" voffset="0pt" lspace="`

func TestTheSpaceAfterAPieceIsItsOwn(t *testing.T) {
	for piece, want := range map[string]string{
		`<mtext>if a</mtext>`: `<mtext style='padding-inline-end:0.250em'>`,
		`<mspace mathbackground="#000000" width="2em" height="2pt" depth="0pt"/>`: "",
		`<mrow><mi>a</mi></mrow>`: `<mrow style='padding-inline-end:0.250em'>`,
	} {
		root := ParseRaw(`<math><mrow>` + pinnedAt + `3pt" data-relatex-space="0.250em">` + piece + `</mpadded></mrow></math>`)
		applyVariant(root, "", false)
		got := root.String()
		if strings.Contains(got, printedSpace) || !strings.Contains(got, want) || want == "" && strings.Contains(got, spaceStyle) {
			t.Errorf("%s: %s", piece, got)
		}
	}
}

func TestPiecesWithASpaceBetweenThemAreTwoWords(t *testing.T) {
	joined := func(space string) string {
		root := ParseRaw(`<math><mpadded width="60pt" height="8pt" depth="0pt"><mrow>` + pinnedAt + `0pt"` + space + `><mtext>other</mtext></mpadded>` +
			pinnedAt + `24pt" data-relatex-space="0.250em"><mtext>wise</mtext></mpadded></mrow></mpadded></math>`)
		joinTextRuns(root.Elements()[0].Elements()[0])
		return root.String()
	}
	if got := joined(""); !strings.Contains(got, "otherwise") || strings.Count(got, printedSpace) != 1 {
		t.Errorf("a word a kern split: %s", got)
	}
	if got := joined(` data-relatex-space="0.250em"`); strings.Contains(got, "otherwise") {
		t.Errorf("two words: %s", got)
	}
}

func TestTheMarksAreNotInTheTaggedPDF(t *testing.T) {
	if got := Embedded(`<math>` + pinnedAt + `3pt" data-relatex-space="0.250em"><mtext>if</mtext></mpadded></math>`); strings.Contains(got, "data-relatex") {
		t.Error(got)
	}
}
