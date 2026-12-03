package extlinks

import "github.com/sarielhp/relatex/internal/links"

// IsOrcidImage reports whether a linked image span is the ORCID logo: the shared logo file,
// at most logo-sized, inside a link to ORCID.
func IsOrcidImage(spanType, source, href string, widthSP, heightSP int64) bool {
	return spanType == "image" && source == links.OrcidSource &&
		links.OrcidLogo(href, widthSP, heightSP, 0)
}
