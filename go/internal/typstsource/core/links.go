package core

// ExternalHref is the target the document records for the external link with the id, "" for none. The records are
// read once from the typed document when first asked.
func (c *Ctx) ExternalHref(link string) string {
	if c.hrefs == nil {
		c.hrefs = c.Doc.Document.ExternalLinkHrefs()
	}
	return c.hrefs[link]
}
