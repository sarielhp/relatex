package htmlkit

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// UndescribedAttribute marks on the page an image whose alt is a placeholder: nobody described
// it (decision 086) and it is not decorative (decision 111). The EPUB keys its evidence on the
// same flag, never on the alt text.
const UndescribedAttribute = "data-undescribed"

// UndescribedImage is the alternative of an image nobody described outside a captioned float.
const UndescribedImage = "Undescribed image"

// UndescribedSpan is whether an image has no text alternative of its own: no author, sidecar or hint
// description and not decorative. The page's alt is then a placeholder, not an alternative.
func UndescribedSpan(span *paperdoc.Span) bool {
	if span == nil {
		return true
	}
	if span.Decorative != nil && *span.Decorative {
		return false
	}
	return span.Alt == nil || !figdesc.HasText(*span.Alt)
}

// ImageAltSpan is an image's text alternative: the description the paper's relatex/alt.toml gave it
// (decision 086), else the label its float's caption is typeset with, else UndescribedImage.
func ImageAltSpan(span *paperdoc.Span, captionLabel string) string {
	if span != nil && span.Alt != nil && figdesc.HasText(*span.Alt) {
		return *span.Alt
	}
	if label := strings.TrimSpace(captionLabel); label != "" {
		return label
	}
	return UndescribedImage
}

// captionLabelPattern is the label a caption begins with: a float's label word and the number or
// letter LaTeX sets ("Figure 3", "Fig. 2", "Table 12", "TABLE I"). Any other opening words are
// caption text, never a label: the image then keeps UndescribedImage.
var captionLabelPattern = regexp.MustCompile(`^((?i:Figure|Fig\.?|Table|Tab\.|Algorithm|Alg\.|Listing|Scheme|Chart|Plate|Box|Exhibit)\s*` +
	`(?:[0-9]+[A-Za-z]?(?:\.[0-9]+)*|[IVXLCDM]+|[A-Z](?:\.[0-9]+)*))([\s.:]|$)`)

// CaptionLabelNode is the label a float's caption is typeset with, read from the caption node: the
// words and number at its start ("Figure 3", "Fig. 2", "Table 12"), or "" when it has none. Where the collector saw
// the caption print its head (the caption semantics' printed_head, the caption-head switch of collector step 7) the
// label is that head when it opens with a letter ("Figure 3", "Abbildung 3", "Figure 3a"; nothing for a sub-label
// "(a)" or a head observed empty), a trailing separator aside; the caption's text is read only without it
// (captionLabelPattern, the frozen legacy reading).
func CaptionLabelNode(caption *paperdoc.Node, nodes map[string]*paperdoc.Node) string {
	if caption == nil {
		return ""
	}
	if caption.Semantics != nil && caption.Semantics.PrintedHead != nil {
		label := strings.TrimRight(strings.Join(strings.Fields(*caption.Semantics.PrintedHead), " "), ".:")
		if first, _ := utf8.DecodeRuneInString(label); !unicode.IsLetter(first) {
			return ""
		}
		return label
	}
	var text strings.Builder
	for _, child := range caption.Children {
		block := nodes[child]
		if block == nil {
			continue
		}
		for _, span := range block.Content {
			if span != nil && span.Type == "text" && span.Text != nil {
				text.WriteString(*span.Text)
			}
		}
	}
	match := captionLabelPattern.FindStringSubmatch(strings.TrimSpace(text.String()))
	if match == nil {
		return ""
	}
	return strings.Join(strings.Fields(match[1]), " ")
}
