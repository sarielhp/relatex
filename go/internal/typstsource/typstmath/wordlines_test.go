package typstmath

import "testing"

// The lines of a \parbox in a formula stand under each other; what has no words is laid out as before.
func TestLinesOfWordsStandUnderEachOther(t *testing.T) {
	words := func(lspace, voffset, text string) string { return placed(lspace, voffset, "<mtext>"+text+"</mtext>") }
	convertMathml(t, plainStack("150", words("0", "6", "first ")+words("30", "6", "line")+words("0", "-8", "second line")),
		`mat(delim: #none, align: #left, "first line"; "second line")`)
	convertMathml(t, plainStack("150", words("0", "6", "first line")+words("9", "-8", "centred")),
		`mat(delim: #none, align: #center, "first line"; "centred")`)
	// Words in columns stay an alignment.
	convertMathml(t, plainStack("150", words("0", "6", "yes")+words("60", "6", "no")+words("0", "-8", "in")+words("60", "-8", "out")),
		"\"yes\" & \"no\" \\\n  \"in\" & \"out\"")
	convertMathml(t, plainStack("150", words("0", "0", "one ")+words("30", "0", "line")), `"one line"`)
}
