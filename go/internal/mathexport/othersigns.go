package mathexport

import (
	_ "embed"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Latin Modern Math lacks signs that papers use: ★, ⫫, ⇢, the small script letters. The page's rules name STIX Two Math for them, which a
// reader may not have: then a browser drew nothing at all (books/0003, ⩓). So a page with such a sign brings that font too (decision 257).

// SignsFile is that font's file name in fonts/ beside the page: the original file, linked.
const SignsFile = "STIXTwoMath-Regular.otf"

const signsFamily = "STIX Two Math"

// otherSigns are the characters of STIX Two Math that neither Latin Modern Math nor the accent font has, in ranges
// (tools/build_other_signs).
//
//go:embed other_signs.txt
var otherSignsList string

var otherSigns = readRanges(otherSignsList)

var markup = regexp.MustCompile(`<[^>]*>`)

// readRanges reads lines of one code, or of a first and a last one, in hexadecimal.
func readRanges(list string) [][2]rune {
	var ranges [][2]rune
	for line := range strings.Lines(list) {
		first, last, isRange := strings.Cut(strings.TrimSpace(line), "-")
		if !isRange {
			last = first
		}
		from, err := strconv.ParseInt(first, 16, 32)
		upto, lastErr := strconv.ParseInt(last, 16, 32)
		if err != nil || lastErr != nil {
			fail("Broken table of signs: %q", line)
		}
		ranges = append(ranges, [2]rune{rune(from), rune(upto)})
	}
	return ranges
}

func isOtherSign(sign rune) bool {
	if sign < utf8.RuneSelf {
		return false
	}
	for _, known := range otherSigns {
		if sign >= known[0] && sign <= known[1] {
			return true
		}
	}
	return false
}

// OtherSignsUsed tells whether a formula of the document has a sign that only STIX Two Math has.
func OtherSignsUsed(document map[string]any) bool {
	nodes, _ := document["nodes"].(map[string]any)
	for _, value := range nodes {
		node, _ := value.(map[string]any)
		if source, ok := node["mathml"].(string); ok && node["type"] == "math" && strings.ContainsFunc(source, isOtherSign) &&
			strings.ContainsFunc(markup.ReplaceAllString(source, ""), isOtherSign) {
			return true
		}
	}
	return false
}

func otherSignsCSS() string {
	return "/* STIX Two Math, Copyright 2001-2021 The STIX Fonts Project Authors, SIL Open Font License 1.1: https://openfontlicense.org */\n" +
		fontFace(signsFamily, SignsFile)
}

func otherSignsFont(root string) []byte {
	data, err := os.ReadFile(filepath.Join(root, "lib", "relatex", "fonts", "math-signs", SignsFile))
	if err != nil {
		fail("%v", err)
	}
	return data
}
