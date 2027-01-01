package mathml

import "regexp"

var bareBracket = regexp.MustCompile(`<mo>([()\[\]{}|])</mo>`)

// ordinaryBrackets states that a bracket which is no fence to TeX has no room beside it and its own height: the first sign of \mathrm (D) is an
// ordinary letter, and a reader gives a bracket that says nothing the room and the height of a fence (papers3/0790).
func ordinaryBrackets(source string) string {
	return bareBracket.ReplaceAllString(source, `<mo lspace="0" rspace="0" stretchy="false">$1</mo>`)
}
