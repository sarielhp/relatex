package mathexport

import (
	"regexp"
	"slices"
	"strings"
)

var (
	decimal    = regexp.MustCompile(`\A\d[\d,\x{2009}]*\.\d+\z`)
	lastDigits = regexp.MustCompile(`\A\d{1,3}\z`)
)

// nameUncertainNumbers says a measured number as it is printed, 0.41(12) "0.41 open paren 12 close paren", where MathCAT hears "0.41 times 12":
// a decimal number and behind it, in brackets, no more digits than it has behind its point (decision 215, amendment 2026-12-28).
func nameUncertainNumbers(row *Node) bool {
	changed := false
	for !row.Has("intent") && nameUncertainNumber(row) {
		changed = true
	}
	return changed
}

// nameUncertainNumber names the first of a row that has no name.
func nameUncertainNumber(row *Node) bool {
	for at, number := range row.Elements() {
		last, digits := uncertainDigits(row.Elements()[at+1:])
		text := strings.TrimSpace(tokenString(number))
		if number.Name != "mn" || digits == nil || refersOutside(number) || !decimal.MatchString(text) {
			continue
		}
		if len(text)-strings.Index(text, ".")-1 < len(strings.TrimSpace(tokenString(digits))) {
			continue
		}
		named := wrap(row, number, last)
		nameArgument("value", []*Node{number})
		nameArgument("digits", []*Node{digits})
		named.SetAttribute("intent", "_($value,_open,_paren,$digits,_close,_paren)")
		return true
	}
	return false
}

// uncertainDigits are the digits between the round brackets that the elements begin with, and the last element of that group; nil for anything else.
func uncertainDigits(behind []*Node) (last, digits *Node) {
	group := behind
	if len(behind) > 0 && slices.Contains(speechWrappers, behind[0].Name) {
		group = flatParts(behind[0])
		if len(group) != 3 || refersOutside(behind[0]) || behind[0].Has("intent") {
			return nil, nil
		}
	}
	if len(group) < 3 || signOf(group[0]) != "(" || signOf(group[2]) != ")" || group[1].Name != "mn" || !lastDigits.MatchString(strings.TrimSpace(tokenString(group[1]))) {
		return nil, nil
	}
	if group[0] == behind[0] {
		return behind[2], group[1]
	}
	return behind[0], group[1]
}
