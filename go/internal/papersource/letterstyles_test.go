package papersource

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestFontLetterStyle(t *testing.T) {
	for want, fonts := range map[mathml.LetterStyle][]string{
		{}:                                     {"cmr10", "cmmi10", "ptmr8t", "txmi1", "LMRoman10-Regular", "rm-lmr12", "zplmr7m", "NewComputerModernMath-Book-13"},
		{Bold: true}:                           {"cmbx10", "ptmb8t", "ptmb7t", "zplmb7t", "txb", "ntx-Bold-tlf-ot1", "LMRoman10-Bold", "ec-lmbx10", "NewComputerModern10-Bold"},
		{Bold: true, Italic: true}:             {"cmmib10", "txbmi1", "ntxbmi7", "lmmib10"},
		{Alphabet: "script"}:                   {"cmsy10", "eusm10", "rsfs10", "BOONDOX-r-cal", "ntxsy7", "MnSymbolS10"},
		{Alphabet: "script", Italic: true}:     {"pzcmi7t"},
		{Alphabet: "script", Bold: true}:       {"cmbsy10", "eusb10"},
		{Alphabet: "double-struck"}:            {"msbm10", "bbold12", "fplmbb", "dsrom10", "pxsyb", "ntxsym"},
		{Alphabet: "fraktur"}:                  {"eufm10"},
		{Alphabet: "sans-serif"}:               {"cmss10", "phvr8t", "ec-lmss10", "LMSans10-Regular"},
		{Alphabet: "sans-serif", Italic: true}: {"LMSans10-Oblique", "phvro8t"},
		{Alphabet: "sans-serif", Bold: true}:   {"cmssbx10", "phvb8t", "LMSans10-Bold"},
		{Alphabet: "monospace"}:                {"cmtt10", "pcrr8t", "LMMono10-Regular"},
	} {
		for _, font := range fonts {
			if got := fontLetterStyle(font); got != want {
				t.Errorf("%s: %+v, want %+v", font, got, want)
			}
		}
	}
	for _, font := range []string{"txi", "t1xi", "rtxi", "pxsl", "p1xi", "ec-qtmri", "mdputri7t", "jkpmit8t", "rm-mlmri12", "rm-lmro10", "eoti10", "LinLibertineTI-tlf-t1", "cmti10", "ptmri7t"} {
		if got := fontLetterStyle(font); got != (mathml.LetterStyle{Italic: true}) {
			t.Errorf("%s: %+v is not italic", font, got)
		}
	}
	for _, font := range []string{"txr", "t1xr", "ec-qtmr", "mdputr7t", "jkpmn8t", "rm-mlmr12", "txsc", "LinLibertineT-tlf-t1"} {
		if fontLetterStyle(font).Italic {
			t.Errorf("%s is no italic font", font)
		}
	}

	if !fontLetterStyle("LMRomanSlant12-Regular").Italic {
		t.Error("the slanted font of Latin Modern is not slanted (papers6/0598)")
	}
	if got := letterStyle("msbm10", fontLetterStyle("msbm10"), "κ"); !got.Plain() {
		t.Errorf("the ϰ of msbm: %+v", got)
	}
	variant, greek := slotStyle("txmia", mathml.LetterStyle{}, "v", 51), slotStyle("txmia", mathml.LetterStyle{}, "α", 11)
	if bold := slotStyle("txbmia", fontLetterStyle("txbmia"), "v", 51); !variant.Italic || !variant.Plain() || !greek.Plain() || greek.Italic || !bold.Italic || !bold.Bold {
		t.Errorf("\\varv %+v, \\alphaup %+v, bold %+v", variant, greek, bold)
	}
}

func TestRoundhandFonts(t *testing.T) {
	for fonts, want := range map[string]bool{
		"rsfs10 rsfso7 BOONDOX-r-cal BOONDOX-b-calo BOONDOXUprScr-Regular stix-mathscr stix2-mathscr-bold futsy fncsy fourier-mcl md-chr7y mdbchb7y zptmcm7y": true,
		"cmsy10 cmbsy7 eusm10 eusb10 txsys pzcmi7t dutchcal-r zplmr7y rESSTIX13 stix-mathcal lmsy10 BOONDOX-r-frak BOONDOX-r-ds":                              false,
	} {
		for font := range strings.FieldsSeq(fonts) {
			style := fontLetterStyle(font)
			if got := roundhandFont.MatchString(font); got != want || want && style.Alphabet != "script" {
				t.Errorf("%s: roundhand %v, %+v", font, got, style)
			}
		}
	}
	if !fontLetterStyle("BOONDOX-b-cal").Bold || fontLetterStyle("BOONDOX-r-cal").Bold {
		t.Error("the bold one of Boondox")
	}
}

func TestFormulaLetters(t *testing.T) {
	var page glyphMapPage
	err := json.Unmarshal([]byte(`{"page":1,"fonts":{"1":{"name":"cmmi10"},"2":{"name":"ptmb7t"},"3":{"name":"cmss10"}},
		"glyphs":{"text":["r","r","r","r","A","b"],"font":[1,2,2,2,3,1],"formula":[4,4,4,4,0,0],"picture":[0,0,1,0,0,0],"copy":[0,0,0,1,0,0]}}`), &page)
	if err != nil {
		t.Fatal(err)
	}
	letters := &formulaLetters{formulas: map[int64][]mathml.PrintedLetter{}, fonts: map[string]mathml.LetterStyle{}}
	letters.addPage(page)
	want := []mathml.PrintedLetter{{Text: "r"}, {Text: "r", Style: mathml.LetterStyle{Bold: true}}}
	if !slices.Equal(letters.formulas[4], want) || letters.words != 2 || letters.sans != 1 {
		t.Errorf("%+v", letters)
	}
}

func TestSansTextTellsNoLetters(t *testing.T) {
	for sans, want := range map[int]string{5: "sans-serif", 6: ""} {
		letters := &formulaLetters{words: 10, sans: sans, formulas: map[int64][]mathml.PrintedLetter{1: {{Text: "x", Style: mathml.LetterStyle{Alphabet: "sans-serif"}}}}}
		letters.withoutTextFont()
		if got := letters.formulas[1][0].Style.Alphabet; got != want {
			t.Errorf("%d of 10 letters: %q", sans, got)
		}
	}
}

func TestDisplayLines(t *testing.T) {
	lines := displayLines([]MathOccurrence{{ID: "a", Formula: 3}, {ID: "b", Formula: 4}, {ID: "c", Formula: 5}, {ID: "d"}}, map[string]string{"b": "a"})
	if len(lines) != 2 || !slices.Equal(lines["a"], []int64{3, 4}) || !slices.Equal(lines["c"], []int64{5}) {
		t.Errorf("%v", lines)
	}
}

func TestStyleFormulaKeepsColors(t *testing.T) {
	node := &paperdoc.Node{MathML: new(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>I</mtext><mi>𝑥</mi></math>`),
		MathColors: []mathml.Ink{{Path: "/math/mtext[1]", Color: "#ff0000"}}}
	before := *node.MathML
	if lost := styleFormula(node, []mathml.PrintedLetter{{Text: "I", Style: mathml.LetterStyle{Bold: true}}, {Text: "x"}}); len(lost) > 0 {
		t.Errorf("lost %v", lost)
	}
	if !strings.Contains(*node.MathML, "<mtext>𝐈</mtext><mi>𝑥</mi>") || node.MathMLFormer != before {
		t.Errorf("%s, former %s", *node.MathML, node.MathMLFormer)
	}
	if len(node.MathColors) != 1 || node.MathColors[0].Path != "/math/mtext[1]" || node.MathColors[0].Color != "#ff0000" {
		t.Errorf("%+v", node.MathColors)
	}
}

func TestLostStylesAreCountedByFormula(t *testing.T) {
	lost := lostStyles{}
	lost.add([]string{"b", "a", "a"}, "<math><mi>𝑎</mi></math>", "a.tex:3")
	lost.add([]string{"a", "b"}, "<math><mi>𝑏</mi></math>", "a.tex:9")
	lost.add([]string{"a"}, "<math><mi>𝑏</mi></math>", "a.tex:9")
	diags := diagnostics.New(map[string]any{"codes": map[string]any{"math.letter_style_lost": map[string]any{"level": "alert"}}}, nil, false)
	lost.declare(diags)
	entries := diags.Entries()
	if len(entries) != 2 {
		t.Fatalf("%v", entries)
	}
	message, _ := entries[1].(map[string]any)["message"].(string)
	if !strings.Contains(message, "the letters «a b» are printed in bold") || !strings.Contains(message, "in 2 formulas of the export; the first is «𝑎» (a.tex:3)") {
		t.Error(message)
	}
}
