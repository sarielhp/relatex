package mathexport

// suite: unit

import (
	"strings"
	"testing"
)

func TestTheWordsOfAFormulaKeepTheirFace(t *testing.T) {
	for face, want := range map[string]string{
		"serif m n":       `<mtext class='words-serif'>`,
		"serif bx it":     `<mtext class='bold italic words-serif'>`,
		"sans-serif m sl": `<mtext class='italic words-sans'>`,
		"serif m sc":      `<mtext class='smallcaps words-serif'>`,
		"monospace m n":   `<mtext class='words-mono'>`,
		"unknown b n":     `<mtext class='bold'>`,
		"unknown m ui":    `<mtext>`,
		"broken":          `<mtext>`,
	} {
		root := ParseRaw(`<math><mtext data-relatex-face="` + face + `">if</mtext></math>`)
		applyVariant(root, "", false)
		if got := root.String(); !strings.Contains(got, want) || strings.Contains(got, "data-relatex") {
			t.Errorf("%s: %s", face, got)
		}
	}
}

func TestAClassOfTheWordsIsGivenOnce(t *testing.T) {
	root := ParseRaw(`<math><mtext class="italic" data-relatex-face="serif m it">if</mtext></math>`)
	applyVariant(root, "", false)
	if got := root.String(); !strings.Contains(got, `class='italic words-serif'`) {
		t.Error(got)
	}
}

func TestWordsInTwoFacesStayApart(t *testing.T) {
	joined := func(face string) string {
		root := ParseRaw(`<math><mpadded width="60pt" height="8pt" depth="0pt"><mrow>` + pinnedAt + `0pt"><mtext data-relatex-face="serif m it">other</mtext></mpadded>` +
			pinnedAt + `24pt"><mtext data-relatex-face="` + face + `">wise</mtext></mpadded></mrow></mpadded></math>`)
		applyVariant(root, "", false)
		cleanSpeech(root)
		return root.String()
	}
	if got := joined("serif m it"); !strings.Contains(got, "otherwise") {
		t.Errorf("one face: %s", got)
	}
	if got := joined("serif m n"); strings.Contains(got, "otherwise") {
		t.Errorf("two faces: %s", got)
	}
}

func TestTheEmbeddedFormulaHasNoFace(t *testing.T) {
	if got := Embedded(`<math><mtext data-relatex-face="serif m it">if</mtext></math>`); strings.Contains(got, "data-relatex") {
		t.Error(got)
	}
}

// No text font has the letters of the mathematical alphabets: the browser would take them from any font it finds.
func TestALetterOfAnAlphabetKeepsTheFontOfTheFormula(t *testing.T) {
	for _, face := range []string{"serif bx n", "serif bx it", "serif m sc", "sans-serif bx n", "monospace m n"} {
		for _, text := range []string{"𝐱", "𝒗", "𝟏", "𝛂", "𝖲", "𝟯 ", "𝚃", "ℝ"} {
			root := ParseRaw(`<math><mtext data-relatex-face="` + face + `">` + text + `</mtext></math>`)
			applyVariant(root, "", false)
			if got := root.String(); !strings.Contains(got, "<mtext>"+text+"</mtext>") {
				t.Errorf("%s: %s", face, got)
			}
		}
	}
}

// --typst-layout stopped at the attribute, and shows the face.
func TestTypstLayoutShowsTheFaceOfWords(t *testing.T) {
	for source, want := range map[string]string{
		`<mtext data-relatex-face="serif m it">it holds</mtext>`:                  `italic("it holds")`,
		`<mtext data-relatex-face="serif bx it" class="bold italic">both</mtext>`: `bold(italic("both"))`,
		`<mtext data-relatex-face="sans-serif bx n" class="bold sans">no</mtext>`: `bold(sans(upright("no")))`,
		`<mtext data-relatex-face="monospace m n" class="mono">baz</mtext>`:       `mono(upright("baz"))`,
		`<mtext data-relatex-face="serif bx n">𝐱</mtext>`:                         `bold(upright(x))`,
		`<mtext data-relatex-face="serif m n">if</mtext>`:                         `upright("if")`,
		`<mtext>if</mtext>`: `upright("if")`,
	} {
		if got := NewTypst().Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + source + `</math>`); got != want {
			t.Errorf("%s: %s, want %s", source, got, want)
		}
	}
}
