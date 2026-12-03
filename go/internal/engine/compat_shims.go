package engine

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// compatibilityShims are the layer's options in the order the wrapper passes them.
var compatibilityShims = []string{"pdftex", "xetex", "fontspec", "t1text", "inputenc", "textmap", "microtype", "hyperref", "fontawesome", "psfig", "ltexpprt"}

// pdfPrimitives are the pdfTeX names the pdftex shim defines.
var pdfPrimitives = strings.Fields(`pdfoutput pdfpagewidth pdfpageheight pdfminorversion pdfcompresslevel
	pdfobjcompresslevel pdfinfo pdfcatalog pdfpageattr pdfpagesattr pdfpageresources pdfadjustspacing pdfprotrudechars
	pdfmapfile pdfmapline pdfsuppresswarningpagegroup pdfstrcmp pdffilesize pdfliteral pdfsavepos pdflastxpos pdflastypos
	pdfelapsedtime pdfresettimer pdfshellescape pdfpkresolution pdfdraftmode pdfinclusionerrorlevel pdfinclusioncopyfonts
	pdfimageresolution pdfdecimaldigits pdfhorigin pdfvorigin pdfximage pdfrefximage pdflastximage pdfxform pdfrefxform
	pdflastxform pdfannot pdfdest pdfobj pdfrefobj pdflastobj pdfuniformdeviate pdfnormaldeviate pdfrandomseed
	pdfsetrandomseed pdfsave pdfrestore pdfsetmatrix pdfcolorstack pdfstartlink pdfendlink pdfoutline pdfnames pdftrailer
	pdfpkmode pdfprimitive pdfcreationdate pdfpxdimen pdfoptionpdfminorversion pdfoptionpdfinclusionerrorlevel`)

// fontCommands are fontspec's commands the fontspec shim stands in for.
var fontCommands = []string{"setmainfont", "setsansfont", "setmonofont", "newfontfamily", "defaultfontfeatures"}

var (
	// xetexPrimitive is an XeTeX primitive other than the two that identify the engine.
	xetexPrimitive = regexp.MustCompile(`\AXeTeX[a-z]+\z`)
	// packageRefusals are packages that refuse LuaTeX, with the shim that satisfies them.
	packageRefusals = []struct {
		shim    string
		pattern *regexp.Regexp
	}{
		{"pdftex", regexp.MustCompile(`Package xypdf Error: pdfTeX version[^\n]*`)},
		{"xetex", regexp.MustCompile(`this package currently works only with XeTeX[^\n]*`)},
		// An 8-bit input encoding: the builds re-encode the source to UTF-8 (decision 143, legacyinput.go).
		{"inputenc", regexp.MustCompile(`Package inputenc Error: inputenc is not designed for xetex or luatex[^\n]*`)},
		// microtype's pdfTeX-only features: switched off with a warning (decision 143).
		{"microtype", regexp.MustCompile(`Package microtype Error: The (?:spacing|kerning) feature only works with pdftex[^\n]*`)},
		// hyperref's DVI driver options (dvipdfmx, dvips, hypertex): dropped from its options (decision 143,
		// amendment 1).
		{"hyperref", regexp.MustCompile("Package hyperref Error: Wrong DVI mode driver option `[a-z]+'")},
		// fontawesome5's [pro] option: its commercial Pro fonts are not in TeX Live; Free stands in.
		{"fontawesome", regexp.MustCompile(`! Font \\TU/fontawesomepro/[^\n]*`)},
		// LaTeX 2.09 packages TeX Live no longer has: psfig (epsfig's \psfig) and ltexpprt (the SIAM proceedings
		// option) are taken as loaded (decision 194).
		{"psfig", regexp.MustCompile("LaTeX Error: File `psfig\\.sty' not found[^\n]*")},
		{"ltexpprt", regexp.MustCompile("LaTeX Error: File `ltexpprt\\.sty' not found[^\n]*")},
	}
)

// tuFallback is NFSS's substitution of an 8-bit text family with no TU shapes (times' ptm, txfonts' txr)
// by Latin Modern regular: a warning in a pass that compiles (decision 082, amendment 1). Its groups: the warning
// as the cause, the family, and the family NFSS used instead when the warning's next line names it.
var tuFallback = regexp.MustCompile("(Font shape `TU/([A-Za-z0-9]+)/[^']*' undefined)(?:\\s*\\(Font\\)\\s+using `TU/([A-Za-z0-9]+)/)?")

// unmappedCharacter is a typed character LuaTeX passed unmapped to an 8-bit font (a TFM name, not an
// OpenType one in brackets or with features), which pdfLaTeX's inputenc mapped (decision 143).
var unmappedCharacter = regexp.MustCompile(`(?m)^Missing character: There is no .+? \(U\+([0-9A-F]{4,6})\) in font [a-z0-9-]+!$`)

// warningRequests are the shims a first pass's warnings ask for, whether or not it compiled: t1text for a
// text family that fell back to Latin Modern, textmap for a typed character an 8-bit font got unmapped.
func warningRequests(log string) []CompatRequest {
	requests := []CompatRequest{}
	for _, match := range tuFallback.FindAllStringSubmatch(log, -1) {
		// A shape a TU family lacks, set from another shape of that family (beamer's TU/lmss/m/up as TU/lmss/m/n,
		// slides/0013), is no 8-bit family: the family has TU shapes, and T1 would change the fonts the build prints.
		if match[2] != "lmr" && match[2] != match[3] {
			requests = append(requests, CompatRequest{Shim: "t1text", Cause: match[1]})
			break
		}
	}
	if cause := unmappedNonASCII(log); cause != "" {
		requests = append(requests, CompatRequest{Shim: "textmap", Cause: cause})
	}
	return requests
}

// unmappedNonASCII is the first missing character beyond ASCII in an 8-bit font, else "". U+FFFD is
// LuaTeX's stand-in for bytes that are not UTF-8, which no mapping can print.
func unmappedNonASCII(log string) string {
	for _, match := range unmappedCharacter.FindAllStringSubmatch(log, -1) {
		if code, err := strconv.ParseUint(match[1], 16, 32); err == nil && code >= 0x80 && code != 0xFFFD {
			return match[0]
		}
	}
	return ""
}

func shimForName(name string) string {
	switch {
	case slices.Contains(pdfPrimitives, name):
		return "pdftex"
	case xetexPrimitive.MatchString(name) && name != "XeTeXrevision" && name != "XeTeXversion":
		return "xetex"
	case slices.Contains(fontCommands, name):
		return "fontspec"
	}
	return ""
}
