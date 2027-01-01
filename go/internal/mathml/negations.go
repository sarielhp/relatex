package mathml

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// solidus is the slash \not strikes through the relation after it.
const solidus = "\u0338"

// negatedRelation is \not and its relation as two operators without space between them: the
// slash has no width in its font, so TeX prints it on the relation. The relation may carry scripts; the
// box of \cong has no lspace there.
var negatedRelation = regexp.MustCompile(
	`<mo( lspace="[^"]*")? rspace="0">` + solidus + `</mo>(<msub>|<msup>|<msubsup>)?<mo(?: lspace="0"| (rspace="0\.278em"))((?: [a-z]+="[^"]*")*)>([^<>&]+|&lt;|&gt;)</mo>`)

// struckRelation is the kernel's \notin where the fonts have no ∉ of their own, and the negations of MnSymbol (\c@ncel): a
// slash and a relation set on one spot, in a box as wide as the relation.
var struckRelation = regexp.MustCompile(`(<mspace width="0\.278em"/>)?` +
	`<mpadded depth="[0-9.]+pt" height="[0-9.]+pt" width="([0-9.]+)pt"><mrow>` +
	`<mpadded depth="0pt" height="0pt" lspace="[0-9.]+pt" voffset="0\.000000pt" width="0pt">` +
	`<mrow>(?:<mstyle displaystyle="(?:true|false)" scriptlevel="[0-2]">)?(?:<mspace width="0\.056em"/>)?<mo lspace="0" rspace="0">/</mo>(?:</mstyle>)?</mrow></mpadded>` +
	`<mpadded depth="0pt" height="0pt" lspace="0\.000000pt" voffset="0\.000000pt" width="0pt">` +
	`<mpadded depth="[0-9.]+pt" height="[0-9.]+pt" width="([0-9.]+)pt">` +
	`<mpadded depth="0pt" height="0pt" lspace="0\.000000pt" voffset="0\.000000pt" width="0pt">` +
	`<mrow>(?:<mstyle displaystyle="(?:true|false)" scriptlevel="[0-2]">)?<mo lspace="0" rspace="0">([^<>&]+|&lt;|&gt;)</mo>(?:</mstyle>)?</mrow></mpadded></mpadded></mpadded></mrow></mpadded>` +
	`(<mspace width="0\.278em"/>)?`)

// CollapseNegations writes a relation TeX struck through with a slash as the one negated relation
// it prints (≢, ∉), so that a listener hears "not a member of" and not "slash, member of". After \not only a
// relation that Unicode has in its negated form is joined here; joinSlashes joins the others.
func CollapseNegations(source string) string {
	if strings.Contains(source, solidus) {
		source = replaceSubmatches(negatedRelation, source, func(part []string) string {
			relation, after := html.UnescapeString(part[5]), part[4]
			if part[3] != "" {
				after = " " + part[3] + after
			}
			negated := norm.NFC.String(relation + solidus)
			if utf8.RuneCountInString(relation) != 1 || utf8.RuneCountInString(negated) != 1 {
				return part[0]
			}
			return part[2] + "<mo" + part[1] + after + ">" + negated + "</mo>"
		})
	}
	if !strings.Contains(source, ">/</mo>") {
		return source
	}
	return replaceSubmatches(struckRelation, source, func(part []string) string {
		relation := html.UnescapeString(part[4])
		if part[2] != part[3] || utf8.RuneCountInString(relation) != 1 {
			return part[0]
		}
		return `<mo lspace="` + relationSpace(part[1]) + `" rspace="` + relationSpace(part[5]) + `">` + Struck(relation) + `</mo>`
	})
}

// relationSpace is the space TeX set beside the struck box, which belongs to its relation.
func relationSpace(space string) string {
	if space == "" {
		return "0"
	}
	return "0.278em"
}

func replaceSubmatches(pattern *regexp.Regexp, source string, replace func([]string) string) string {
	return pattern.ReplaceAllStringFunc(source, func(match string) string {
		return replace(pattern.FindStringSubmatch(match))
	})
}
