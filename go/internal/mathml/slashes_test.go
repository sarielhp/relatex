package mathml

import (
	"slices"
	"testing"
)

const slashMo = `<mo lspace="0.278em" rspace="0">` + solidus + `</mo>`

func row(content string) string { return `<math>` + content + `</math>` }

func TestJoinSlashes(t *testing.T) {
	inBox := `<mrow><mpadded depth="1.9pt" height="6.9pt" width="0.000000pt"><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt">` +
		`<mrow><mo lspace="0" rspace="0">` + solidus + `</mo></mrow></mpadded></mpadded>`
	for name, test := range map[string]struct{ source, want string }{
		"a sign without a negated character": {slashMo + `<mo lspace="0" rspace="0.278em">≪</mo>`, `<mo lspace="0.278em" rspace="0.278em">≪` + solidus + `</mo>`},
		"the bar of mid":                     {slashMo + `<mo lspace="0" rspace="0.278em" stretchy="false">|</mo>`, `<mo lspace="0.278em" rspace="0.278em" stretchy="false">∤</mo>`},
		"set apart":                          {slashMo + `<mo lspace="0.278em" rspace="0">∃</mo>`, `<mo lspace="0.278em" rspace="0">∄</mo>`},
		"a letter": {
			`<mo lspace="0.278em" rspace="0.278em">` + solidus + `</mo><mi>𝑥</mi>`,
			`<mspace width="0.278em"/><mi>𝑥` + solidus + `</mi>`,
		},
		"a letter moved under the slash": {
			`<mo lspace="0" rspace="0.278em">` + solidus + `</mo><mspace width="-0.167em"/><mspace width="-0.167em"/><mi>𝐷</mi>`,
			`<mi>𝐷` + solidus + `</mi>`,
		},
		"scripts":   {slashMo + `<msub><mo lspace="0" rspace="0.278em">⪯</mo><mi>𝑥</mi></msub>`, `<msub><mo lspace="0.278em" rspace="0.278em">⪯` + solidus + `</mo><mi>𝑥</mi></msub>`},
		"centernot": {inBox + `<mi>⇒</mi></mrow>`, `<mrow><mi>⇏</mi></mrow>`},
		"breqn": {
			`<mrow><mi>` + solidus + `</mi><mo>=</mo></mrow>`,
			`<mrow><mo lspace="0" rspace="0">≠</mo></mrow>`,
		},
		"two in one row": {
			slashMo + `<mo lspace="0" rspace="0.278em">≪</mo><mi>𝑏</mi>` + slashMo + `<mo lspace="0" rspace="0.278em">⊥</mo>`,
			`<mo lspace="0.278em" rspace="0.278em">≪` + solidus + `</mo><mi>𝑏</mi><mo lspace="0.278em" rspace="0.278em">⊥` + solidus + `</mo>`,
		},
		"nothing after it":      {`<mi>𝑎</mi>` + slashMo, `<mi>𝑎</mi>` + slashMo},
		"a wide space after it": {slashMo + `<mspace width="1em"/><mi>𝑎</mi>`, slashMo + `<mspace width="1em"/><mi>𝑎</mi>`},
		"a fraction after it":   {slashMo + `<mfrac><mi>𝑎</mi><mi>𝑏</mi></mfrac>`, slashMo + `<mfrac><mi>𝑎</mi><mi>𝑏</mi></mfrac>`},
		"a word after it":       {slashMo + `<mi>sin</mi>`, slashMo + `<mi>sin</mi>`},
		"a division":            {`<mi>𝑎</mi><mo>/</mo><mi>𝑏</mi><mo>≪</mo>`, `<mi>𝑎</mi><mo>/</mo><mi>𝑏</mi><mo>≪</mo>`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := joinSlashes(row(test.source)); got != row(test.want) {
				t.Fatalf("got  %s\nwant %s", got, row(test.want))
			}
		})
	}
}

// slashedBox is what \slashed sets: the slash in a raised box, and the sign moved back over it.
func slashedBox(slash, width, back, sign, own string) string {
	return `<mpadded depth="1.5pt" height="8.4pt" voffset="0.968582pt" width="` + width + `"><mrow><mpadded depth="0pt" height="0pt" lspace="1.014962pt" width="0pt"><mrow>` + slash +
		`</mrow></mpadded></mrow></mpadded><mpadded depth="0.000000pt" height="6.9pt" width="0.000000pt"><mrow><mpadded depth="0pt" height="0pt" lspace="` + back + `" width="0pt">` +
		`<mpadded depth="0.000000pt" height="6.9pt" width="` + own + `"><mrow>` + sign + `</mrow></mpadded></mpadded></mrow></mpadded>`
}

func TestJoinOverprinted(t *testing.T) {
	plain := `<mo lspace="0" rspace="0">/</mo>`
	for name, test := range map[string]struct{ source, want string }{
		"wide":          {slashedBox(plain, "8.279100pt", "-8.279100pt", `<mi>𝐷</mi>`, "8.279100pt"), `<mi>𝐷` + solidus + `</mi>`},
		"narrow":        {slashedBox(plain, "4.981335pt", "-4.075005pt", `<mi>𝑙</mi>`, "3.168690pt"), `<mi>𝑙` + solidus + `</mi>`},
		"with \\not":    {slashedBox(`<mo lspace="0" rspace="0">`+solidus+`</mo>`, "5.8pt", "-5.8pt", `<mi>𝑓</mi>`, "5.8pt"), `<mi>𝑓` + solidus + `</mi>`},
		"beside it":     {slashedBox(plain, "8.2pt", "-1pt", `<mi>𝐷</mi>`, "8.2pt"), slashedBox(plain, "8.2pt", "-1pt", `<mi>𝐷</mi>`, "8.2pt")},
		"over two":      {slashedBox(plain, "8.2pt", "-8.2pt", `<mi>𝐷</mi><mi>𝑎</mi>`, "8.2pt"), slashedBox(plain, "8.2pt", "-8.2pt", `<mi>𝐷</mi><mi>𝑎</mi>`, "8.2pt")},
		"another token": {slashedBox(`<mo>+</mo>`, "8.2pt", "-8.2pt", `<mi>𝐷</mi>`, "8.2pt"), slashedBox(`<mo>+</mo>`, "8.2pt", "-8.2pt", `<mi>𝐷</mi>`, "8.2pt")},
	} {
		t.Run(name, func(t *testing.T) {
			if got := joinSlashes(row(test.source)); got != row(test.want) {
				t.Fatalf("got  %s\nwant %s", got, row(test.want))
			}
		})
	}
}

func TestStrikeMoved(t *testing.T) {
	back := `<mspace width="-0.167em"/><mspace width="-0.167em"/>`
	source := `<mo>+</mo><mo lspace="0.222em" rspace="0">/</mo>` + back + `<msub><mi>𝐸</mi><mi>𝑇</mi></msub>`
	want := `<mo>+</mo><mspace width="0.222em"/><msub><mi>𝐸` + solidus + `</mi><mi>𝑇</mi></msub>`
	if got, found := StrikeMoved(row(source), []SlashSide{SlashOnNext}); got != row(want) || !found {
		t.Fatalf("got  %s %t\nwant %s", got, found, row(want))
	}
	apart := row(`<mi>𝑎</mi><mo>/</mo><mi>𝑏</mi>`)
	if got, found := StrikeMoved(apart, []SlashSide{SlashOnNext}); got != apart || found {
		t.Fatalf("%s %t", got, found)
	}
	// A slash that only tightens a fraction stays, and so does every one when the page has another number of them.
	tight := `<mo>=</mo><mi>𝑎</mi><mo>/</mo><mspace width="-0.167em"/><mi>𝑏</mi>`
	if got, found := StrikeMoved(row(source+tight), []SlashSide{SlashOnNext, SlashBeside}); got != row(want+tight) || !found {
		t.Fatalf("got  %s %t\nwant %s", got, found, row(want+tight))
	}
	if got, found := StrikeMoved(row(source+tight), []SlashSide{SlashOnNext}); got != row(source+tight) || found {
		t.Fatalf("%s %t", got, found)
	}
	// TeX ships the superscript before the subscript, MathML writes it after.
	scripts := `<msubsup><mi>𝑥</mi><mrow><mo>/</mo><mspace width="-0.1em"/><mi>𝑏</mi></mrow><mrow><mo>/</mo>` + back + `<mi>𝐸</mi></mrow></msubsup>`
	want = `<msubsup><mi>𝑥</mi><mrow><mo>/</mo><mspace width="-0.1em"/><mi>𝑏</mi></mrow><mrow><mi>𝐸` + solidus + `</mi></mrow></msubsup>`
	if got, _ := StrikeMoved(row(scripts), []SlashSide{SlashOnNext, SlashBeside}); got != row(want) {
		t.Fatalf("got  %s\nwant %s", got, row(want))
	}
	// The sign first (E\!\!/), and boxes without width (\rlap{/}D, D\llap{/}).
	for source, side := range map[string]SlashSide{
		`<mi>𝐷</mi>` + back + `<mo lspace="0" rspace="0">/</mo>`: SlashOnPrevious,
		noWidthBox("0pt") + `<mi>𝐷</mi>`:                         SlashOnNext,
		`<mi>𝐷</mi>` + noWidthBox("-4.98pt"):                     SlashOnPrevious,
	} {
		if got, found := StrikeMoved(row(source+`<mi>𝑚</mi>`), []SlashSide{side}); got != row(`<mi>𝐷`+solidus+`</mi><mi>𝑚</mi>`) || !found {
			t.Fatalf("%s: %s %t", source, got, found)
		}
	}
	// The slash has the width of a sign in a box without width: without it the next letter would lie on the sign.
	kept := row(`<mpadded width="0pt"><mi>𝐷</mi></mpadded><mspace width="-0.1em"/><mo>/</mo><mi>𝑚</mi>`)
	if got, found := StrikeMoved(kept, []SlashSide{SlashOnPrevious}); got != kept || found {
		t.Fatalf("%s %t", got, found)
	}
}

// noWidthBox is \rlap{/} or \llap{/} as the collector writes it.
func noWidthBox(at string) string {
	return `<mpadded width="0.000000pt"><mrow><mpadded depth="0pt" height="0pt" lspace="` + at + `" width="0pt"><mtext>/</mtext></mpadded></mrow></mpadded>`
}

func TestStrikeOverlaid(t *testing.T) {
	for name, test := range map[string]struct {
		source, want string
		found        bool
	}{
		"a relation":      {`<munder><mi mathvariant="normal">⊧</mi></munder>`, `<mo lspace="0" rspace="0">⊧` + solidus + `</mo>`, true},
		"a letter":        {`<munder><mi>𝑥</mi></munder>`, `<mi>𝑥` + solidus + `</mi>`, true},
		"a colour":        {`<munder><mi mathcolor="#ff0000" mathvariant="normal">≪</mi></munder>`, `<mo lspace="0" rspace="0" mathcolor="#ff0000">≪` + solidus + `</mo>`, true},
		"over nothing":    {`<munder><mrow/></munder>`, `<mo lspace="0" rspace="0">` + solidus + `</mo>`, true},
		"over two signs":  {`<munder><mrow><mi>𝑥</mi><mi>𝑦</mi></mrow></munder>`, `<munder><mrow><mi>𝑥</mi><mi>𝑦</mi></mrow></munder>`, true},
		"a whole element": {`<munder><mo>→</mo><mi>𝑥</mi></munder>`, `<munder><mo>→</mo><mi>𝑥</mi></munder>`, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got, found := StrikeOverlaid(row(test.source)); got != row(test.want) || found != test.found {
				t.Fatalf("got  %s %t\nwant %s", got, found, row(test.want))
			}
		})
	}
}

func TestReadSlashes(t *testing.T) {
	struck, alone, err := ReadSlashes(row(slashMo + `<mo lspace="0" rspace="0.278em">≡</mo><mo>≪</mo><mi>𝑎</mi>` + slashMo))
	if err != nil || !slices.Equal(struck, []string{"≢"}) || alone != 1 {
		t.Fatalf("struck %q, alone %d, %v", struck, alone, err)
	}
}

func TestStruckSigns(t *testing.T) {
	for text, want := range map[string][]string{"≢": {"≡"}, "≪" + solidus: {"≪"}, "∤": {"∣", "|"}, "⊭": {"⊨"}, "≪": nil, solidus: nil, "/": nil, "é": nil} {
		if got := StruckSigns(text); !slices.Equal(got, want) {
			t.Errorf("StruckSigns(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestCarryInksOfStruckSigns(t *testing.T) {
	red := func(sign string) string { return `<mo mathcolor="#ff0000">` + sign + `</mo>` }
	from := InkTokens(ParsePaper(ns(`<math><mi>𝑎</mi>` + red(solidus) + red("|") + `<mi>𝑏</mi></math>`)))
	inks, complete := CarryInks(from, InkTokens(ParsePaper(ns(`<math><mi>𝑎</mi><mo>∤</mo><mi>𝑏</mi></math>`))))
	if !complete || len(inks) != 3 || inks[1].Color != "#ff0000" || inks[2].Color != InkBlack {
		t.Fatalf("%v %t", inks, complete)
	}
}
