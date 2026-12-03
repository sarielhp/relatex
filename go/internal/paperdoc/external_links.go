package paperdoc

// ExternalHrefTyped returns the address of the external link a span carries
// (its external_link key in the document's external_links items), as every output reads it.
func ExternalHrefTyped(doc *Document, span *Span) (_ any, err error) {
	defer returnFailure(&err)
	var links map[string]any
	if doc != nil {
		links = doc.ExternalLinks
	}
	items, _ := links["items"].(map[string]any)
	if items == nil {
		fail("key not found: \"items\"")
	}
	var key any
	if span != nil {
		if span.ExternalLink != nil {
			key = *span.ExternalLink
		} else if raw, ok := span.Extra["external_link"]; ok {
			key = raw
		}
	}
	name, _ := key.(string)
	item, ok := items[name]
	if !ok {
		lookupFail("key not found: " + inspectKey(key))
	}
	href, has := asMap(item)["href"]
	if !has {
		lookupFail(`key not found: "href"`)
	}
	return href, nil
}

// projectedLinkUses follows document block order and the published row order of rich grids.
func (doc *Document) projectedLinkUses(root string) ([]string, error) {
	places, err := doc.frontpagePlaces(root)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, place := range places {
		if link := place.span.ExternalLink; link != nil {
			ids = append(ids, *link)
		}
	}
	return ids, nil
}
