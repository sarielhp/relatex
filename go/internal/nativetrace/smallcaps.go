package nativetrace

import "strings"

// SmallCapsFont reports whether a PDF font's name (subset prefix "ABCDEF+" aside) names a small-caps font, whose lowercase characters print as
// capitals: "SC", "Caps" or "smcp" in it (NimbusRomNo9L-ReguSC, LMRomanCaps10), CM's "csc" (cmcsc10) or a name ending in "sc" (txfonts'
// rtxsc, rtxbsc).
func SmallCapsFont(name string) bool {
	if _, after, found := strings.Cut(name, "+"); found {
		name = after
	}
	lower := strings.TrimRight(strings.ToLower(name), "0123456789")
	return strings.Contains(name, "SC") || strings.Contains(name, "Caps") || strings.Contains(lower, "smcp") ||
		strings.Contains(lower, "csc") || strings.HasSuffix(lower, "sc")
}
