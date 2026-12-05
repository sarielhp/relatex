package accessibility

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/wcag"
)

// colourCaptionLimit bounds the caption text an item carries; it is generous enough that the
// author reads every colour phrase before attesting (the review page shows this text).
const colourCaptionLimit = 2000

// colourItems (WCAG 1.4.1, use of colour): a float caption that names colours ("the red line",
// "shown in blue") points the reader to a legend colour alone may carry. Whether a word, marker or
// pattern also carries it is not mechanically decidable (plan accessibility §7.2.4): each such
// caption is an open item for the author, with the colours it names. The author may attest a
// caption that already says it with more than colour (decision 188): relatex/hints.json keeps
// "colour_captions": {key: sha256 of the caption's text}, in the document as colour_captions. A
// caption whose float a key names and whose text hashes to the key's value is attested: listed in
// attested, never a gap. An edited caption no longer matches, so it is a gap again (its item says
// the attestation is voided); the check itself is unchanged and nothing is ever attested here.
func colourItems(document *paperdoc.Document, w *walk) (gaps, attested []Item) {
	gaps, attested = []Item{}, []Item{}
	attestations := colourAttestations(document)
	texts := map[string]string{}
	for _, id := range document.BlockOrder {
		if !slices.Contains(w.ancestors(id), "float_caption") {
			continue
		}
		text := blockText(w.nodes[id])
		names := wcag.ColourNames(text)
		if len(names) == 0 {
			continue
		}
		float := w.places.FloatOf(id)
		if _, seen := texts[float]; !seen {
			texts[float] = captionText(document, w, float)
		}
		item := Item{
			Kind:    ItemColour,
			Block:   id,
			Colours: names,
			Text:    clip(text, colourCaptionLimit),
			SHA256:  CaptionSHA(texts[float]),
			Place:   w.places.Caption(id),
		}
		key, state := attestation(attestations, w.places.FloatKeys(float), texts[float])
		switch state {
		case attestedState, sampledState:
			item.Key, item.AttestedBy = key, authorhints.KindAuthor
			if state == sampledState {
				item.AttestedBy = authorhints.KindSampled
			}
			attested = append(attested, item)
		case voidedState:
			item.Key, item.Attestation = key, "voided: the caption changed since it was attested"
			gaps = append(gaps, item)
		default:
			gaps = append(gaps, item)
		}
	}
	return gaps, attested
}

const (
	noAttestation = iota
	attestedState
	sampledState
	voidedState
)

// attestation finds the author's attestation for a float among its keys: the key that holds and the
// state, attested when its sha is the caption's, voided when a key names the float with another.
func attestation(attestations map[string]string, keys []string, text string) (string, int) {
	voided := ""
	sum := CaptionSHA(text)
	for _, key := range keys {
		value, ok := attestations[key]
		switch {
		case !ok:
		case strings.EqualFold(sha(value), sum) && sampled(value):
			return key, sampledState
		case strings.EqualFold(sha(value), sum):
			return key, attestedState
		case voided == "":
			voided = key
		}
	}
	if voided != "" {
		return voided, voidedState
	}
	return "", noAttestation
}

// CaptionSHA is the sha256 (lower-case hex) of a float caption's text as the document holds it:
// the texts of its blocks, one per line. The author's attestation binds to it, as lint.toml binds an
// accepted item to the sha of the suggestion.
func CaptionSHA(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// captionText is the text of a float's caption: its blocks with text, one per line.
func captionText(document *paperdoc.Document, w *walk, float string) string {
	lines := []string{}
	for _, id := range document.BlockOrder {
		if !slices.Contains(w.ancestors(id), "float_caption") || w.places.FloatOf(id) != float {
			continue
		}
		if text := blockText(w.nodes[id]); text != "" {
			lines = append(lines, text)
		}
	}
	return strings.Join(lines, "\n")
}

// blockText is the text of a block's text and reference spans.
func blockText(node *paperdoc.Node) string {
	if node == nil {
		return ""
	}
	var text strings.Builder
	for _, span := range node.Content {
		if span != nil && (span.Type == "text" || span.Type == "reference") {
			text.WriteString(spanText(span.Text))
		}
	}
	return strings.TrimSpace(text.String())
}

// sha is the sha an attestation binds; sampled tells whether it was closed as reviewed by AI and
// sampled by the author (decision 202).
func sha(value string) string {
	text, _ := authorhints.ColourAttestation(value)
	return text
}

func sampled(value string) bool {
	_, isSampled := authorhints.ColourAttestation(value)
	return isSampled
}
