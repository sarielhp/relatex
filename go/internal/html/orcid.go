package html

import (
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// linkedImage puts a linked image (only the ORCID logo is one) inside its link: one span per
// reading span, holding the link, holding the logo. The link is named "ORCID iD <iD>" (or
// "ORCID"), so the logo itself is decorative (alt="").
func (p *Paper) linkedImage(image string, span *paperdoc.Span) string {
	if span.ExternalLink == nil {
		return image
	}
	hrefText := p.externalHref(span)
	id := ""
	for _, link := range p.imageExternalLinks(span) {
		id = toS(fetch(link, "id"))
	}
	if id == "" {
		fail("Linked image has no external link descriptor")
	}
	return "<span data-kind=\"linked\" data-external-link-id=\"" + htmlkit.Escape(*span.ExternalLink) +
		"\"><a data-external-link=\"" + id + "\" href=\"" + htmlkit.Escape(hrefText) + "\" rel=\"noopener noreferrer\" aria-label=\"" +
		htmlkit.Escape(links.OrcidName(hrefText)) + "\">" + image + "</a></span>"
}
