package paperdoc

import (
	"path"
	"regexp"
	"strings"
)

// Known icons (decision 111, amendment 2026-11-14): a small included file whose name is a standard icon
// says what the icon says, so its text alternative is that word, with provenance inferred like a chess
// diagram's position (decision 163). A class's ORCID mark beside an author's name is the common case
// (aastex, lipics, beamer templates), and Elsevier's cas templates print an envelope and a globe before an
// author's e-mail and web address. An image the source or the author describes keeps its description.
const iconSP = 16 * 65_536

var knownIcons = []struct {
	name *regexp.Regexp
	alt  string
}{
	{regexp.MustCompile(`(?i)\Aorcid([-_]?id)?(_icon|[-_]logo)?\z`), "ORCID iD"},
	{regexp.MustCompile(`\Acas-email\z`), "Email"},
	{regexp.MustCompile(`\Acas-url\z`), "URL"},
}

// InferIconAlt names the document's undescribed small icons by their file names; it returns how many it named.
func InferIconAlt(nodes map[string]*Node) int {
	named := 0
	for _, node := range nodes {
		for _, image := range spansOfType(node.Content, "image") {
			if image.ExternalLink != nil || hasImageAlternative(image) || !within(image, iconSP) {
				continue
			}
			if alt := iconAlt(image); alt != "" {
				image.Alt, image.AltProvenance = new(alt), new(Inferred)
				named++
			}
		}
	}
	return named
}

// Icon reports whether the span is a picture as small as a letter, which stands in its line like one.
func Icon(span *Span) bool {
	return span != nil && span.Type == "image" && within(span, iconSP)
}

// iconAlt is the word a known icon's file name stands for, or "" for any other image (a drawn one has
// no file name of its own).
func iconAlt(image *Span) string {
	source := textOf(image.Source)
	if source == "" || drawn(image) {
		return ""
	}
	base := strings.TrimSuffix(path.Base(source), path.Ext(source))
	for _, icon := range knownIcons {
		if icon.name.MatchString(base) {
			return icon.alt
		}
	}
	return ""
}
