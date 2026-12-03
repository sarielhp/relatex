package authorhints

import (
	"errors"
	"regexp"
	"strings"
)

var hexSHA = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// SampledPrefix marks, in a colour-caption hint's text, an attestation closed as reviewed by AI and
// sampled by the author (decision 202): "sampled:SHA". A plain SHA is the author's own attestation
// (decision 188).
const SampledPrefix = "sampled:"

// Kinds of a colour-caption attestation in hints.json's object form.
const (
	KindAuthor  = "author"
	KindSampled = "sampled"
)

// colourValue is a hints.json colour_captions entry as a hint's text: the string form (the author's
// attestation, the sha) as it is; the object form {"sha256", "kind", "judges", "sample"} as the sha
// for kind author and "sampled:SHA" for kind sampled, which names its judges and sample.
func colourValue(key string, value any) (string, error) {
	if text, ok := value.(string); ok {
		return text, nil
	}
	entry, ok := value.(map[string]any)
	if !ok {
		return "", errors.New("relatex/hints.json colour caption " + key + " is neither a sha nor an object")
	}
	sha, _ := entry["sha256"].(string)
	if !hexSHA.MatchString(sha) {
		return "", errors.New("relatex/hints.json colour caption " + key + ": sha256 is the caption's sha256 in hex")
	}
	kind, _ := entry["kind"].(string)
	switch kind {
	case KindAuthor:
		return sha, nil
	case KindSampled:
		judges, _ := entry["judges"].(string)
		sample, _ := entry["sample"].(string)
		if strings.TrimSpace(judges) == "" || strings.TrimSpace(sample) == "" {
			return "", errors.New("relatex/hints.json colour caption " + key + ": a sampled attestation names its judges and its sample")
		}
		return SampledPrefix + sha, nil
	}
	return "", errors.New("relatex/hints.json colour caption " + key + ": kind is author or sampled")
}

// ColourAttestation splits a colour-caption hint's text into the sha it binds and whether it was
// closed as reviewed by AI and sampled by the author.
func ColourAttestation(text string) (sha string, sampled bool) {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, SampledPrefix); ok {
		return strings.TrimSpace(rest), true
	}
	return text, false
}
