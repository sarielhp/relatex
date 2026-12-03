package reading

import (
	"regexp"
	"strings"
)

// markNumber is a label number that is no count: the symbol or asterisks a class prints as a mark.
var markNumber = regexp.MustCompile(`\A[^0-9A-Za-z]+\z|\A\\hbox`)

// markerDiagnostic is the diagnostic of a label with no numbered element. One TeX set on no element (target_entity 0)
// that is a class's front-matter mark or sits at an anchor of its own counter (\newconstant's
// \refstepcounter{constant}\label{..}) and whose printed number was observed also carries that exact printed text
// ("marker"): its uses print it, and the declaration names it. Any other label stays an unresolved owner.
func markerDiagnostic(name any, label *LabelRecord) *Diagnostic {
	row := &Diagnostic{Code: "unresolved_label_owner", Label: name}
	entity, _ := numberOf(label.TargetEntity)
	if text, ok := label.Printed.Number(); ok && entity <= 0 && (frontMatterMark(label) || customCounterLabel(label) || steppedEquationLabel(label)) {
		row.Marker = text
		row.HasMarker = true
		row.FrontMark = frontMatterMark(label)
	}
	return row
}

// frontMatterMark: a label a class sets on an author's affiliation or a title note
// (ifacconf's \address[First] and \thanks[footnoteinfo]; arXiv hunt 1703.04901, 2211.05696,
// 2511.19231) names the mark the class prints ("*", "**", a star), not a numbered element: it
// has no target, and the uses that print the mark are not references to a block. An affiliation
// counter's label always is; a footnote counter's is when its number is a symbol, not the
// footnote's own count.
func frontMatterMark(label *LabelRecord) bool {
	anchor := label.Anchor
	if strings.HasPrefix(anchor, "address.") {
		return true
	}
	number := stripSpace(label.Number)
	return footnoteAnchor.MatchString(anchor) && number != "" && markNumber.MatchString(number)
}

// steppedEquationLabel: a \label after a bare \refstepcounter{equation} (a macro that steps the counter and labels,
// at the head of a proof) sits at an equation anchor but on no equation: TeX set it on no element (target_entity 0),
// and its uses print the counter's number.
func steppedEquationLabel(label *LabelRecord) bool {
	return label.Counter == "equation" && strings.HasPrefix(label.Anchor, "equation.")
}
