package mathml

import (
	"regexp"
	"slices"
	"strings"
)

// The collector writes the table TeX sets for \cong, a similar sign over an equals sign, as the one character it prints.
// In sizes in which TeX moved the table to the axis the character stands in the table's box (\documentclass[12pt]): the slash of
// \not did not find it there, and struck the letter before it. The box and its shift belong to the table; the character has
// its place by itself.
var boxedRelation = regexp.MustCompile(`(?:<mspace width="([0-9.]+em)"/>)?<mpadded [^<>]*><mo stretchy="false">≅</mo></mpadded>(?:<mspace width="([0-9.]+em)"/>)?`)

// unboxRelations takes such a character out of the box; the spaces beside the box become its own.
func unboxRelations(source string) string {
	if !strings.Contains(source, "≅</mo></mpadded>") {
		return source
	}
	return replaceSubmatches(boxedRelation, source, func(part []string) string {
		attributes := ""
		if part[1] != "" {
			attributes += ` lspace="` + part[1] + `"`
		}
		if part[2] != "" {
			attributes += ` rspace="` + part[2] + `"`
		}
		return "<mo" + attributes + ` stretchy="false">≅</mo>`
	})
}

// builtRelations are the characters the collector writes for a table, a stack or a run of dashes, and their negations.
var builtRelations = []string{"≅", "≇", "≐", Struck("≐"), "⇢", "⇠", Struck("⇢"), Struck("⇠")}

// silentSpaces states the spaces such a character has none of. TeX's pieces are no relation by themselves: the space beside them is an
// element of its own or on the neighbours, or there is none (a script, braces). A browser gave the character the space of its relation,
// beside the printed one (papers3/0747, papers2/0250).
func silentSpaces(row *Node) bool {
	changed := false
	for _, part := range row.Elements() {
		changed = silentSpaces(part) || changed
	}
	if row.Name != "mo" || !slices.Contains(builtRelations, row.string()) {
		return changed
	}
	for _, side := range []string{"rspace", "lspace"} {
		if row.Attr(side) == "" {
			row.setSpace(side, "0")
			changed = true
		}
	}
	return changed
}
