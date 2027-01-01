package mathml

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// rootIndex is the start of a root as TeX builds it without unicode-math (plain's \root n\of x,
// LaTeX's \sqrt[n]{x}): a space forward, the index in scriptscript size in a raised box, a space back,
// then the box holding the radical. The index and the radical's box follow the two halves.
var (
	rootIndex = regexp.MustCompile(`<mspace width="([0-9.]+)em"/>` +
		`<mpadded depth="0\.000000pt" height="[0-9.]+pt" voffset="([0-9.]+)pt" width="[0-9.]+pt">` +
		`<mpadded depth="[0-9.]+pt" height="[0-9.]+pt" width="[0-9.]+pt">` +
		`<mpadded depth="0pt" height="0pt" lspace="0\.000000pt" voffset="0\.000000pt" width="0pt">` +
		`<mrow><mstyle displaystyle="false" scriptlevel="2">`)
	rootRadical = regexp.MustCompile(`^</mrow></mpadded></mpadded></mpadded><mspace width="-([0-9.]+)em"/>` +
		`<mpadded depth="([0-9.]+)pt" height="([0-9.]+)pt" width="[0-9.]+pt">` +
		`<mpadded depth="0pt" height="0pt" lspace="0\.000000pt" voffset="0\.000000pt" width="0pt">` +
		`<mrow>(<mstyle displaystyle="(?:true|false)" scriptlevel="[0-2]">)?<msqrt>`)
)

// rootRaises is how far TeX raises the index, as a part of the radical box's height less its depth,
// by the spaces before and after the index: the kernel's 5 mu and 10 mu, and txfonts' 6 mu and 9 mu.
var rootRaises = map[[2]string]float64{{"0.278", "0.556"}: 0.6, {"0.333", "0.500"}: 0.68}

// rootTolerance is the rounding of the three printed lengths, in points.
const rootTolerance = 0.0001

// CollapseRoots writes a root that TeX set as an index box beside a square root as the <mroot> it
// is, so that it reads "cube root of x" and not "3, square root of x". The construction proves
// itself: its two spaces are TeX's own, and the index is raised by exactly the part of the height
// less the depth of the radical after it that goes with them. Anything else beside a square root stays as it is.
func CollapseRoots(source string) string {
	for from := 0; ; {
		head := rootIndex.FindStringSubmatchIndex(source[from:])
		if head == nil {
			return source
		}
		start := from + head[0]
		root, end, ok := rootAt(source, from+head[1], source[from+head[2]:from+head[3]], source[from+head[4]:from+head[5]])
		if ok {
			source = source[:start] + root + source[end:]
		}
		from = start + 1
	}
}

// rootAt reads the root whose index begins at index: its <mroot> and where the construction ends.
func rootAt(source string, index int, forward, raise string) (string, int, bool) {
	indexEnd, next, ok := contentEnd(source, index)
	if !ok {
		return "", 0, false
	}
	radical := rootRadical.FindStringSubmatch(source[next:])
	if radical == nil || !raisedByRoot(rootRaises[[2]string{forward, radical[1]}], raise, radical[2], radical[3]) {
		return "", 0, false
	}
	radicand := next + len(radical[0])
	radicandEnd, after, ok := contentEnd(source, radicand)
	if !ok {
		return "", 0, false
	}
	style, closing := radical[4], ""
	if style != "" {
		closing = "</mstyle>"
	}
	rest := closing + "</mrow></mpadded></mpadded>"
	if !strings.HasPrefix(source[after:], rest) {
		return "", 0, false
	}
	return style + "<mroot>" + oneChild(source[radicand:radicandEnd]) + oneChild(source[index:indexEnd]) + "</mroot>" + closing,
		after + len(rest), true
}

func raisedByRoot(part float64, raise, depth, height string) bool {
	if part == 0 {
		return false
	}
	lengths := [3]float64{}
	for at, text := range []string{raise, depth, height} {
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return false
		}
		lengths[at] = value
	}
	return math.Abs(lengths[0]-float64(part*(lengths[2]-lengths[1]))) <= rootTolerance
}

// contentEnd finds where the content of the element whose content begins at from ends, and the
// byte after the element's closing tag.
func contentEnd(source string, from int) (end, after int, ok bool) {
	depth := 0
	for at := from; ; {
		open := strings.IndexByte(source[at:], '<')
		if open < 0 {
			return 0, 0, false
		}
		tag, valid := readScanTag(source, at+open)
		if !valid {
			return 0, 0, false
		}
		at = tag.end
		switch {
		case tag.closing && depth == 0:
			return tag.start, tag.end, true
		case tag.closing:
			depth--
		case !tag.selfClosed:
			depth++
		}
	}
}

// oneChild is content as the one argument of a MathML element that takes a fixed number of them.
func oneChild(content string) string {
	if tag, ok := readScanTag(content, 0); ok && !tag.closing {
		if tag.selfClosed && tag.end == len(content) {
			return content
		}
		if _, after, closed := contentEnd(content, tag.end); !tag.selfClosed && closed && after == len(content) {
			return content
		}
	}
	return "<mrow>" + content + "</mrow>"
}
