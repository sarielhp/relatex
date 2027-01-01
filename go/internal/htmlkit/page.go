package htmlkit

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/langtag"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The reading page's names that the page writer (html), its check (browser) and the EPUB share:
// captions, image descriptions and sources, and font families (decision 102).

// CaptionTagsNode are the elements of a float's captions: figcaption for the first caption that is the
// float's first or last child, where HTML allows one; div (class figcaption) for a caption between
// the float's other blocks, kept in place so the reading order holds. The figure names its first
// caption with aria-labelledby either way.
func CaptionTagsNode(float *paperdoc.Node, nodes map[string]*paperdoc.Node) map[string]string {
	tags := map[string]string{}
	if float == nil {
		return tags
	}
	kept := false
	for index, child := range float.Children {
		node := nodes[child]
		if node == nil || node.Type != "float_caption" {
			continue
		}
		if !kept && (index == 0 || index == len(float.Children)-1) {
			kept = true
			tags[child] = "figcaption"
			continue
		}
		tags[child] = "div"
	}
	return tags
}

// LongDescriptionSpan is an image's long description (decision 096), false when it has none.
func LongDescriptionSpan(span *paperdoc.Span) (string, bool) {
	if span == nil || span.LongDescription == nil {
		return "", false
	}
	return *span.LongDescription, figdesc.HasText(*span.LongDescription)
}

// DescriptionIDSpan is the id of the element that holds an image's long description's text, which the
// image names with aria-describedby.
func DescriptionIDSpan(span *paperdoc.Span) string {
	return spanID(span) + "-description"
}

// DetailsIDSpan is the id of the disclosure (<details>) that shows an image's long description on
// demand, which the image names with aria-details (decision 110).
func DetailsIDSpan(span *paperdoc.Span) string {
	return spanID(span) + "-details"
}

func spanID(span *paperdoc.Span) string {
	if span == nil || span.ID == nil {
		failLookup("id")
	}
	return *span.ID
}

// LongDescriptionSummary is the disclosure's visible label (decision 110).
const LongDescriptionSummary = "Description of the figure"

// LongDescriptionHTMLSpan is an image's long description as the WAI pattern for complex images has it
// (decision 110): a disclosure after the block that holds the image, closed until the reader opens
// it, its text the element aria-describedby names. The label is English, and says so on a page in
// another language. Position counts the disclosures after this block, starting at one.
func LongDescriptionHTMLSpan(doc *paperdoc.Document, span *paperdoc.Span, long string, position, total int) string {
	lang := ""
	if !strings.HasPrefix(DocumentLanguageOf(doc), "en") {
		lang = " lang=\"en\""
	}
	order := ""
	if total > 1 {
		order = " (" + strconv.Itoa(position) + " of " + strconv.Itoa(total) + ")"
	}
	summary := figureSummary(span, "-summary", lang, LongDescriptionSummary+order)
	return `<details id="` + Escape(DetailsIDSpan(span)) + `" data-kind="long-description" class="long-description">` +
		summary + `<p id="` + Escape(DescriptionIDSpan(span)) + `">` + Escape(long) + "</p>" +
		moreHTMLSpan(span, lang, order) + "</details>"
}

// Keep the visible words first and use the image's own accessible name to identify
// each control. The description itself remains separate from both control names.
func figureSummary(span *paperdoc.Span, suffix, lang, label string) string {
	image := Escape(spanID(span))
	id := image + suffix
	return `<summary` + lang + ` id="` + id + `" aria-labelledby="` + id + " " + image + `">` + label + "</summary>"
}

// MoreSummary is the visible label of a figure's details (decision 125).
const MoreSummary = "More about this figure"

// moreHTMLSpan is a figure's details (decision 125), "" when it has none: a disclosure of its own inside
// the description's, after the short text, so the image's aria-details names both and its
// aria-describedby still names the short text only.
func moreHTMLSpan(span *paperdoc.Span, lang, order string) string {
	if span == nil || span.DescriptionDetails == nil || !figdesc.HasText(*span.DescriptionDetails) {
		return ""
	}
	return `<details class="figure-details">` + figureSummary(span, "-more", lang, MoreSummary+order) +
		"<p>" + Escape(*span.DescriptionDetails) + "</p></details>"
}

// FigurePathSpan is ImageSourceSpan for a plan already built for the document.
func FigurePathSpan(displayed map[string]string, doc *paperdoc.Document, span *paperdoc.Span) string {
	digest, _ := figures.IdentityMedia(doc.AssetsInventory(), *span.Asset, span.Placement)
	relative, named := displayed[digest]
	if !named {
		fail("Figure has no exported file: %s", digest)
	}
	return relative
}

func cssIdentifier(name string) bool {
	rest := strings.TrimPrefix(name, "-")
	if rest == "" || !(rest[0] == '_' || isASCIILetter(rest[0])) {
		return false
	}
	for index := 1; index < len(rest); index++ {
		c := rest[index]
		if !(isASCIILetter(c) || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func isASCIILetter(c byte) bool { return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') }

// FontFamilyStyle is SourceFonts.font_family: linked file first, then named families, then the
// generic class, written as browsers serialize a computed font-family.
func FontFamilyStyle(doc *paperdoc.Document, style *paperdoc.Style) string {
	if doc == nil || style == nil {
		return ""
	}
	font, err := fontmodel.FamilyForStyle(map[string]any{"fonts": doc.Extra["fonts"]}, style.Map())
	if err != nil {
		panic(err)
	}
	if font == nil {
		return ""
	}
	parts := make([]string, 0, len(font.Names)+1)
	for _, name := range font.Names {
		if cssIdentifier(name) && !slices.Contains(genericFamilies, strings.ToLower(name)) {
			parts = append(parts, name)
		} else {
			parts = append(parts, `"`+strings.NewReplacer(`"`, "", `\`, "").Replace(name)+`"`)
		}
	}
	return strings.Join(append(parts, font.Generic), ", ")
}

// cssIdentifier and genericFamilies are SourceFonts::IDENTIFIER and GENERIC (FORMATS is
// htmlkit's).
var (
	genericFamilies = []string{"serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "math", "emoji",
		"fangsong", "inherit", "initial", "unset", "default"}
)

// DocumentLanguageOf is the page's lang: the document's language tag (decision 080), English for a
// document from before the field existed.
func DocumentLanguageOf(doc *paperdoc.Document) string {
	if doc != nil {
		if tag, ok := doc.Language["tag"].(string); ok {
			return tag
		}
	}
	return langtag.Default
}

// EnglishOf is whether the page writes the English words: the document's language tag says English,
// or says no language (decision 111, the bibliography run's name).
func EnglishOf(doc *paperdoc.Document) bool {
	tag := strings.ToLower(DocumentLanguageOf(doc))
	return tag == "" || strings.HasPrefix(tag, "en")
}

// FallbackTitle is the placeholder <title> emitted when a document has no typed frontmatter title.
const FallbackTitle = "Reading copy"

// EPUBFallbackTitle is the placeholder dc:title emitted when an EPUB package has no title.
const EPUBFallbackTitle = "Untitled document"

// IsPlaceholderTitle reports whether title is empty, whitespace-only, has no visible text, or is
// one of relatex's generic fallback titles (which do not describe the document's topic or purpose
// for WCAG 2.4.2).
func IsPlaceholderTitle(title string) bool {
	normalized := strings.Join(strings.Fields(title), " ")
	return !figdesc.HasText(normalized) || normalized == FallbackTitle || normalized == EPUBFallbackTitle
}

// HasRealTitle reports whether title is descriptive for WCAG 2.4.2: it must contain visible text
// and not be a generic fallback, unless the document's own typed frontmatter explicitly records
// that exact visible title.
func HasRealTitle(doc *paperdoc.Document, title string) bool {
	normalized := strings.Join(strings.Fields(title), " ")
	if !figdesc.HasText(normalized) {
		return false
	}
	// A first heading or a file's name stands in for a title the document does not have.
	if text, source := doc.TitleFallback(); (source == "heading" || source == "main_file") &&
		normalized == strings.Join(strings.Fields(text), " ") {
		return false
	}
	if !IsPlaceholderTitle(normalized) {
		return true
	}
	if doc == nil {
		return false
	}
	front, ok := doc.FrontmatterRecord()
	if !ok {
		return false
	}
	raw, _ := front["title"].(string)
	return strings.Join(strings.Fields(raw), " ") == normalized
}

// WCAGClaim is the only conformance the accessibility report states and the EPUB package claims
// (decision 080 item 5).
const WCAGClaim = "WCAG 2.2 Level AA"

// DiagnosticNotice is the page's status notice while no conformance is claimed (decision 196, item 12): the
// page is a diagnostic reading copy, says no claim is made, and points to the report that says why.
const DiagnosticNotice = `<p role="status">Diagnostic reading copy. Full conversion verification is incomplete. ` +
	`No WCAG conformance is claimed; accessibility.html says why.</p>`

// ClaimedNotice replaces DiagnosticNotice once accessibility.json makes the WCAGClaim: the notice and the
// claim are one decision, so a page never carries both.
const ClaimedNotice = `<p role="status">Reading copy. Measured against ` + WCAGClaim + `; accessibility.html has the report. ` +
	`Fidelity to the PDF is not claimed.</p>`

// ApplyClaimNotice is the page with its notice following the claim: DiagnosticNotice becomes ClaimedNotice
// when the report claims, and stays otherwise.
func ApplyClaimNotice(page string, claimed bool) string {
	if !claimed {
		return page
	}
	return strings.Replace(page, DiagnosticNotice, ClaimedNotice, 1)
}
