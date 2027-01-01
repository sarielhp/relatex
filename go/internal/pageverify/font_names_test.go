package pageverify

import "testing"

// Names of fonts in the stored papers whose alphabet was not read from them (papers5/1345, papers5/1370).
func TestAlphabetsOfFontNames(t *testing.T) {
	for name, want := range map[string]Alphabet{
		"ec-lmri10": Italic, "rm-lmri12": Italic, "ts1-lmri10": Italic, "ec-lmro10": Italic, "lmmi10": Italic, "lmmib10": Bold | Italic,
		"ec-lmbxi10": Bold | Italic, "ec-lmbx12": Bold, "ec-lmssbx10": Bold | Sans, "ec-lmsso10": Italic | Sans, "rm-lmss8": Sans, "ec-lmr10": 0,
		"ygoth": Fraktur, "cmssbx10": Bold | Sans, "rm-lmtcsc10": Mono | Caps,
		"rm-lmcsc10": Caps, "ec-lmcsco10": Caps | Italic, "ec-lmtti10": Italic | Mono, "ec-lmtk10": Bold | Mono, "ec-lmtt10": Mono, "lmsy10": Script,
		"mlmmi12": Italic, "mlmsy8": Script, "rm-mlmr12": 0, "ec-mlmbx12": Bold, "ec-mlmtt10": Mono, "mlmex10": 0, "lmex10": 0,
		"LMRomanSlant10-Regular": Italic, "LMRomanSlant10-Bold": Bold | Italic,
		"ptmr8t": 0, "ptmri8t": Italic, "ptmro8t": Italic, "ptmbi8t": Bold | Italic, "ptmb8t": Bold, "ptmrc8t": Caps, "ptmbc8t": Bold | Caps,
		"pncri8t": Italic, "pncb8t": Bold, "pcrro8t": Italic | Mono, "t1-zi4r-0": Mono, "t1xtt": Mono, "fvmr8t": Mono, "phvbo8t": Bold | Italic | Sans, "phvr8t": Sans, "futr8t": 0, "mdbchri8t": Italic,
		"t1xi": Italic, "t1xbi": Bold | Italic, "txsl": Italic, "t1xsssl": Italic | Sans, "t1xbss": Bold | Sans, "t1xsc": Caps, "t1xr": 0, "txr": 0,
		"fncmii": Italic, "fncmi": 0, "futmii": Italic, "fncsy": Script, "zplsym": Blackboard, "zplsy": Script, "ntxbmi7": Bold | Italic, "nxlmi7": Italic, "aeti10": Italic, "aer10": 0,
		"PazoMathBlackboardBold": Blackboard, "fplmbb": Blackboard, "PazoMath-Bold": Bold, "PazoMath-Italic": Italic, "bbold10": Blackboard,
	} {
		if got := readFontName(name); got != want {
			t.Errorf("%s is %s, want %s", name, alphabetName(got), alphabetName(want))
		}
	}
}

// The wide accents of mathptmx are half an em wide over one letter, no wider than a narrow one (papers5/1373).
func TestFontsOfWideAccents(t *testing.T) {
	for name, want := range map[string]bool{"zptmcm7v": true, "zptmcmrv": true, "msbm10": true, "cmex10": true, "zptmcm7t": false, "txr": false} {
		if widened.MatchString(name) != want {
			t.Errorf("%s holds wide accents: %v", name, !want)
		}
	}
}

// The font of yhmath: its large brackets are named by Mac Roman letters (papers2/0344).
func TestTheLargeBracketsOfYhmath(t *testing.T) {
	for _, row := range []struct {
		font, text string
		place      int
		want       string
	}{{"yhcmex10", "Ñ", 0x84, "("}, {"yhcmex10", "é", 0x8e, ")"}, {"yhcmex10", "¶", 0xa6, "{"}, {"yhcmex10", "»", 0xc8, "√"}, {"yhcmex10", "“", 0xd2, "“"}, {"yhcmex10", "(", 0, "("}, {"cmex10", "Ñ", 0x84, "Ñ"}} {
		if got := painted(row.text, row.font, row.place); got != row.want {
			t.Errorf("%s at %d of %s: %q, want %q", row.text, row.place, row.font, got, row.want)
		}
	}
}
