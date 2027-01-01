package mathml

import "regexp"

var printedFaces = regexp.MustCompile(` ` + PrintedFace + `=("[^"]*"|'[^']*')`)

// Rewrite gives a formula of the collector the form the document exports: what TeX sets in several
// parts becomes the one character or element it prints, and what prints nothing goes. A formula in
// this form stays as it is. Whoever compares a collector's formula with the document's rewrites it
// with this function first.
func Rewrite(source string) string {
	return cleaned(sizeBinomials(statedSpaces(ordinaryBrackets(spaceBeforeAccents(joinSlashes(CollapseNegations(joinScripted(CollapseRoots(JoinLimitArrows(joined(unboxRelations(source))))))))))), LetterIdentifiers)
}

// RewriteAsBefore is the form the document exported before 2026-12-22, with roots, struck
// relations and \models with a script in parts and without the typeface of its words: the author's stored approvals name the formulas by it.
func RewriteAsBefore(source string) string {
	return cleaned(joined(printedFaces.ReplaceAllString(source, "")), bareLetterIdentifiers)
}

func joined(source string) string { return CollapseJoinedRelations(CollapseHbar(source)) }

func cleaned(source string, letters func(string) string) string {
	return DropEmptyRows(CollapseOpenQuotes(UnescapeTextQuotes(letters(DropBraceFill(source)))))
}
