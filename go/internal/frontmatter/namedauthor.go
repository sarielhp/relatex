package frontmatter

import (
	"regexp"
	"strings"
)

// printedOfAuthor is what amsart prints before the value of an \address or \email that says whose it is, in capitals or not:
// "(Ada Lee) North University", "Email address, Ada Lee: ada@x.org".
var printedOfAuthor = regexp.MustCompile(`\A(?:\((.+)\)|[^,:]*,\s*(.+?)\s*:)\s*\z`)

// ofNamedAuthors gives an address or e-mail whose author is printed before it to that author: TeX numbers it by the \author before it.
func ofNamedAuthors(spans map[string][]roleSpan, owners map[int64][]FlowItem) {
	names := map[string]int64{}
	for _, span := range spans["authors"] {
		for _, name := range splitNames(span.text) { // amsart prints the AND before the next author
			names[nameKey(strings.ToLower(name.name))] = span.inst
		}
	}
	for _, role := range []string{"address", "curraddr", "email"} {
		named := map[int64]int64{} // the author named in a paragraph
		for at, span := range spans[role] {
			found := printedOfAuthor.FindStringSubmatch(squeeze(spacedText(owners[span.owner], 1, span.first-1)))
			if found != nil {
				if inst, ok := names[nameKey(strings.ToLower(found[1]+found[2]))]; ok {
					named[span.owner] = inst
				}
			}
			if inst, ok := named[span.owner]; ok {
				spans[role][at].inst = inst
			}
		}
	}
}
