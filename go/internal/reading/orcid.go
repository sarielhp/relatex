package reading

import "github.com/sarielhp/relatex/internal/links"

// orcidLink: a picture inside a link to ORCID (\orcidlink's logo) keeps its link while the
// reading decides, from the picture's region on the page, whether it is the logo.
func orcidLink(item *FlowItem, link *ExternalLink) bool {
	return item.Type == "graphic" && links.OrcidLogo(link.Href, 1, 1, 0)
}

// orcidSpan: the rendered picture of an ORCID link is the ORCID logo when it is logo-sized;
// the span keeps the link, and the export shows the shared logo inside it instead of a crop of
// the PDF. A larger picture is an ordinary rendered picture, its link dropped.
func (e *Evidence) orcidSpan(span *Span, item *FlowItem) {
	if !item.HasExternalLink {
		return
	}
	link := e.externalLinks[asInt(item.ExternalLinkRaw)]
	width := asInt(span.RegionSP[2]) - asInt(span.RegionSP[0])
	height := asInt(span.RegionSP[3]) - asInt(span.RegionSP[1])
	if links.OrcidLogo(link.Href, width, height, 0) {
		span.ExternalLink, span.HasExternalLink = item.ExternalLinkRaw, true
		return
	}
	e.dropExternalLink(link, "link around a graphic or another link")
}
