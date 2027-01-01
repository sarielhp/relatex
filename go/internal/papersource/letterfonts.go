package papersource

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The style a font gives the letters of a formula, by TeX's name of the font: the file names of the classic fonts (cmbx10, eusm10,
// and Karl Berry's scheme, ptmb8t: Times, bold), and the names of OpenType fonts, which say it in words. A font of
// neither kind is a plain one.

// alphabetFonts are the fonts whose letters are one of the mathematical alphabets, the first match counts. Symbol fonts
// have calligraphic capitals (cmsy) or blackboard ones (msbm).
var alphabetFonts = []struct {
	alphabet string
	names    *regexp.Regexp
}{
	{"fraktur", regexp.MustCompile(`^(?:euf[mb]|ygoth|yfrak|yswab|esstix1[56]|zplmfr)|mathfrak|fraktur|boondox.*-fra`)},
	{"double-struck", regexp.MustCompile(`^(?:msbm|dsrom|dsss|bbm|bbold|fplmbb|fourier-bb|esstix14|[tp]xsyb|ntxsym|zplsym|ntxsyb)|mathbb|boondox.*-(?:ds|bb)`)},
	{"script", regexp.MustCompile(`^(?:(?:rm-)?(?:cm|lm|mlm)b?sy\d|cmbrsy|eus[mb]|rsfs|z?pzc|esstix1[123]|[tp]xb?sy\d|(?:ntx|nxl|npx)b?sy\d*$|zplb?sy\d*$|fut?sy|mnsymbols)` +
		`|7y\d*$|mathcal|mathscr|dutchcal|boondox.*-cal|boondoxuprscr|^fncsy|^fourier-mcl|calligra|chancery|script`)},
	{"monospace", regexp.MustCompile(`mono|typewriter|courier|inconsol|zi4|^(?:cm|ec|cs|lm|(?:ec|rm|t1|ts1)-lm|t1?x|p1?x|t1x|rtx)[a-z]?tt|^cmsltt|^cmitt|^pcr|^cmvtt`)},
	{"sans-serif", regexp.MustCompile(`sans|biolinum|akkurat|helvet|arial|roboto|\blato|montserrat|raleway|carlito|calibri|verdana|^(?:cmbr|ebm|ebbx|ebso|hfbr)` +
		`|^(?:cmss|cmssbx|ecss|ecsx|ecsi|csss|lmss|(?:ec|rm|t1|ts1)-m?lmss|t1xss|txss|rtxss|ntxsf|zsf|phv|pag|pfr|fvs|fvm|mathsf)|mathsf`)},
}

// roundhandFont are the fonts whose script capitals are roundhand ones, of the shapes of \mathscr: Ralph Smith's (rsfs, and rsfso, which leans
// less), Boondox and STIX, the symbol fonts of Fourier and Math Design, and mathptmx's, a virtual font with rsfs's capitals. The capitals of
// cmsy, eusm, the other Times and Palatino fonts, Zapf Chancery and Dutch Calligraphic are calligraphic.
var roundhandFont = regexp.MustCompile(`(?i)^rsfs|^boondox(?:-[rb]-calo?$|uprscr)|^stix2?-mathscr|^futb?sy$|^fncsy$|^fourier-mcl$|^md[a-z-]*7y$|^zptmcm7y$`)

var (
	boldFont = regexp.MustCompile(`bold|demi|heavy|black|libbol|^(?:boondox|dutchcal)-b` +
		`|^(?:cmbx|cmb\d|cmmib|cmbsy|cmssbx|ebbx|hfbrbx|ecb|ecsx|eufb|eusb|eurb|bbmb|mtmib|futmiib|futb)` +
		`|^(?:ec|rm|t1|ts1|qx|cs)-m?lm(?:b|ssbx|ssbo|ssdc)|^m?lm(?:mib|bsy)` +
		`|^(?:t1x|p1x|tx|px|rtx|rpx)b|^(?:ntx|nxl|npx|zpl)(?:m?b|bmi|bsy)|^md(?:bch|put|ugm|pus|gmp)b` +
		`|^[pfubnz][a-z]{2}[bd][a-z]{0,4}\d`)
	italicFont = regexp.MustCompile(`^(?:cmti|cmsl|cmbxti|ecti|ecsl)\d|^(?:ec|rm|t1|ts1|qx|cs)-lmr(?:i|o)\d|italic|oblique|slant|mib|bmi|^cmssi|^cmbxti|^ecbi|^ecs[io]|ss(?:o|bo|i|ximi)|^(?:ec|rm|t1)-lmbxi|xbi|^[pfubnz][a-z]{3}[a-z]?[io]\d|sfmi|^f(?:nc|ut)mii` +
		`|^r?[tp]1?xb?(?:i|sl)$|^(?:ec|rm|t1|ts1|qx|cs)-q[a-z]{2}[rb]i|^(?:rm|ec|t1)-m?lm(?:ri|ro|bo|bxo)\d|^md[a-z]{3}[rb][io]\d|^jkp[a-z]+(?:it|sl)\d|^(?:cc|eo)(?:ti|sl)\d|^linlibertinet[bz]*i-`)
)

// fontLetterStyle is the style of the letters of a font.
func fontLetterStyle(name string) mathml.LetterStyle {
	name = strings.ToLower(name)
	style := mathml.LetterStyle{Bold: boldFont.MatchString(name), Italic: italicFont.MatchString(name)}
	for _, font := range alphabetFonts {
		if font.names.MatchString(name) {
			style.Alphabet = font.alphabet
			break
		}
	}
	// Blackboard letters are drawn bold: "bbold" says nothing else, and Unicode has no bolder ones.
	style.Bold = style.Bold && style.Alphabet != "double-struck"
	return style
}

// signFont is a font of signs with blackboard capitals; its other letters (ϰ) are plain ones.
var signFont = regexp.MustCompile(`^(?:msbm|[tp]xsyb|ntxsyb)`)

// variantLetters are the slots of txfonts' extra letters with \varg, \vary, \varv and \varw, which are italic (papers6/0360); its Greek
// letters are upright ones.
const firstVariant, lastVariant = 49, 52

var variantFont = regexp.MustCompile(`^txb?mia`)

// slotStyle is the style of the character in a slot of a font.
func slotStyle(font string, style mathml.LetterStyle, text string, slot int64) mathml.LetterStyle {
	style = letterStyle(font, style, text)
	if slot >= firstVariant && slot <= lastVariant && variantFont.MatchString(strings.ToLower(font)) {
		style.Italic = true
	}
	return style
}

// letterStyle is the style of a character of a font.
func letterStyle(font string, style mathml.LetterStyle, text string) mathml.LetterStyle {
	if style.Alphabet == "double-struck" && len(text) > 1 && signFont.MatchString(strings.ToLower(font)) {
		return mathml.LetterStyle{}
	}
	return style
}
