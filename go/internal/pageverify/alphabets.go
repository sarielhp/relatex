package pageverify

import (
	"regexp"
	"slices"
	"sync"
)

// The alphabet a font of TeX prints, by its name (alphabets.rb).
var (
	letterFonts = []struct {
		pattern  *regexp.Regexp
		alphabet Alphabet
	}{
		{regexp.MustCompile(`(?i)^(?:eufm|eufb|yfrak|ygoth|yswab|.*frak)`), Fraktur},
		{regexp.MustCompile(`(?i)^(?:msbm|bbm|bbold|fplmbb|.*blackboard|dsrom|dsss|.*-bb\b|.*mathbb|txmib|pxmib|zplmia|ntxmia|zplb?sym|ntxsym|(?:n?tx|px)b?sy[mb])`), Blackboard},
		{regexp.MustCompile(`(?i)^(?:rsfs|eus|BOONDOX|zptmcm\d+y|MnSymbolS|.*-cal|.*mathcal|.*mathscr|z?pzc|.*scr\b)`), Script},
	}
	symbolFonts = regexp.MustCompile(`(?i)^(?:cmsy|cmbsy|lmsy|lmbsy|zplsy|ntxb?sy|txsy|pxsy|zplmr7y|zplmb7y|fncsy|futsy|.*mathsymbols)`)
	italicFonts = regexp.MustCompile(`(?i)^(?:ec(?:ti|sl|bi|bl|it)\d|cmmi|lmmi|cmti|cmbxti|cmsl|cmitt|zplmi|txmi|rtxmi|ntxmi|newtxmi|pplri|ptmri|.*mathit|zplmr7m|ntxbmi|nxlmi\d*$|f(?:nc|ut)mii|ae(?:bx)?ti|LMRomanSlant|zptmcm(?:\d+|r)m|mdbch.*7m|[tp]xbmi|pxmi|.*mathitalic|.*(?:italic|oblique|slanted|-it\b))`)
	boldFonts   = regexp.MustCompile(`(?i)^(?:ec(?:bx|rb|bi|bl|sx)\d|cmb|cmssbx|cmmib|lmmib|lmbx|lmb\d|ec-lmb|zplmb|pplb|ptmb|ntxb|rm-lmbx|.*bold|.*demi|.*-bx|.*black|.*Bol-|mdbchb|zptmcmb|[tp]xb|t1xb|rtxb|eu[frs]b)`)
	notBold     = regexp.MustCompile(`(?i)^(?:bbold|.*blackboard-?bold$)`)
	sansFonts   = regexp.MustCompile(`(?i)^(?:ecs[sxi]\d|cmss|lmss|ec-lmss|LMSans|phv|.*sans|.*helvet)`)
	capsFonts   = regexp.MustCompile(`(?i)^(?:cmcsc|lmcsc|lmtcs|eccc|ecsc|.*(?:romancaps|smallcaps|-sc\b|smcp))`)
	monoFonts   = regexp.MustCompile(`(?i)^(?:ec(?:tt|it|st)\d|cmtt|cmitt|lmtt|lmtk|lmtl|lmtcs|LMMono|pcr|(?:\w+-)?zi4|t1xb?tt|n?txb?tt|fvm|.*mono|.*typewriter|.*courier)`)
)

// Families whose names say the shape in one letter after the weight: ptmbi8t is a bold italic, ptmrc8t has small capitals.
var (
	berryFamily = `(?i)^(?:ptm|ppl|pnc|pbk|pcr|phv|pag|bch|put|fut|mdbch)`
	berryItalic = regexp.MustCompile(berryFamily + `[a-z]c?[io]c?\d`)
	berryBold   = regexp.MustCompile(berryFamily + `b[cio]*\d`)
	berryCaps   = regexp.MustCompile(berryFamily + `[a-z][io]?c[io]?\d`)
	// The text fonts of txfonts and pxfonts: t1xbi, txsl, t1xsssl, p1xsc.
	txItalic = regexp.MustCompile(`(?i)^(?:[tp]1x|[tp]x)b?(?:ss)?(?:i|sl)\d*$`)
	txSans   = regexp.MustCompile(`(?i)^(?:[tp]1x|[tp]x)b?ss(?:sl|sc)?\d*$`)
	txCaps   = regexp.MustCompile(`(?i)^(?:[tp]1x|[tp]x)b?(?:ss)?sc\d*$`)
	// Latin Modern has a font for each encoding (ec-lmri10), and MLModern the same names (mlmmi12).
	latinModern = regexp.MustCompile(`^(?:[a-z0-9]+-)?m?lm([a-z]+\d+)$`)
	lmItalic    = regexp.MustCompile(`^lm(?:[a-z]*[io]|mib)\d`)
	lmBold      = regexp.MustCompile(`^lm(?:ss)?(?:b|tk)`)
)

var fontAlphabets sync.Map

func alphabetOfFont(name string) Alphabet {
	if known, ok := fontAlphabets.Load(name); ok {
		if alphabet, read := known.(Alphabet); read {
			return alphabet
		}
	}
	found := readFontName(name)
	fontAlphabets.Store(name, found)
	return found
}

func readFontName(name string) Alphabet {
	name = latinModern.ReplaceAllString(name, "lm$1")
	var found Alphabet
	for _, letters := range letterFonts {
		if letters.pattern.MatchString(name) {
			found = letters.alphabet
			break
		}
	}
	if found == 0 && symbolFonts.MatchString(name) {
		found = Script
	}
	if found == 0 && matchesOne(name, italicFonts, berryItalic, txItalic, lmItalic) {
		found = Italic
	}
	if matchesOne(name, boldFonts, berryBold, lmBold) && !notBold.MatchString(name) {
		found |= Bold
	}
	if matchesOne(name, sansFonts, txSans) {
		found |= Sans
	}
	if monoFonts.MatchString(name) {
		found |= Mono
	}
	if matchesOne(name, capsFonts, berryCaps, txCaps) {
		found |= Caps
	}
	return found
}

func matchesOne(name string, patterns ...*regexp.Regexp) bool {
	return slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return pattern.MatchString(name) })
}
