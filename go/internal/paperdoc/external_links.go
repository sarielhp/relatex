package paperdoc

import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// readStoredExternalLinks decodes document["external_links"] into a typed *extlinks.Graph when it
// has the canonical {"schema_version", "items"} shape whose re-encoding matches raw exactly.
// Otherwise it leaves raw in Extra for byte-identical round-tripping and deferred refusals.
func readStoredExternalLinks(f *fields) *extlinks.Graph {
	raw, ok := f.rest["external_links"].(map[string]any)
	if !ok {
		return nil
	}
	if raw == nil {
		delete(f.rest, "external_links")
		return nil
	}
	if graph, valid := extlinks.GraphFromCanonical(raw); valid && reflect.DeepEqual(raw, graph.Record()) {
		delete(f.rest, "external_links")
		return graph
	}
	return nil
}

func rawExternalLinks(doc *Document) map[string]any {
	if doc == nil {
		return nil
	}
	raw, _ := doc.Extra["external_links"].(map[string]any)
	return raw
}

// HasExternalLinks reports whether the document carries an external_links object (typed or raw in Extra).
func (doc *Document) HasExternalLinks() bool {
	if doc == nil {
		return false
	}
	return doc.ExternalLinks != nil || rawExternalLinks(doc) != nil
}

// ExternalLinkHrefs maps each recorded external link id to its target href (typed graph fast path,
// with fallback for legacy/noncanonical records stored in Extra, including "links" rows and uri/url).
func (doc *Document) ExternalLinkHrefs() map[string]string {
	if doc == nil {
		return map[string]string{}
	}
	if doc.ExternalLinks != nil {
		return doc.ExternalLinks.Hrefs()
	}
	return rawExternalLinkHrefs(rawExternalLinks(doc))
}

func rawExternalLinkHrefs(links map[string]any) map[string]string {
	hrefs := map[string]string{}
	if links == nil {
		return hrefs
	}
	rows, _ := links["links"].([]any)
	for _, value := range rows {
		row, ok := value.(map[string]any)
		if !ok {
			fail("expected an object, got %T", value)
		}
		if target := rawLinkTarget(row); target != "" {
			hrefs[jsonStringOf(row["id"])] = target
		}
	}
	if items, ok := links["items"].(map[string]any); ok {
		for id, row := range items {
			if record, isMap := row.(map[string]any); isMap {
				if target := rawLinkTarget(record); target != "" {
					hrefs[id] = target
				}
			}
		}
	}
	return hrefs
}

func rawLinkTarget(row map[string]any) string {
	for _, field := range []string{"href", "uri", "url"} {
		if value := row[field]; value != nil && value != false {
			return jsonStringOf(value)
		}
	}
	return ""
}

func jsonStringOf(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

// ExternalLinkHrefsStrict returns id -> href from the document's external links, returning a
// type error if a raw Extra record has a non-object items field or item entry.
func (doc *Document) ExternalLinkHrefsStrict() (map[string]string, error) {
	if doc == nil {
		return map[string]string{}, nil
	}
	if doc.ExternalLinks != nil {
		return doc.ExternalLinks.Hrefs(), nil
	}
	raw := rawExternalLinks(doc)
	if raw == nil {
		return map[string]string{}, nil
	}
	items, ok := raw["items"].(map[string]any)
	if !ok {
		return nil, stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", raw["items"])}
	}
	out := make(map[string]string, len(items))
	for id, val := range items {
		item, ok := val.(map[string]any)
		if !ok {
			return nil, stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", val)}
		}
		if href, ok := item["href"].(string); ok {
			out[id] = href
		}
	}
	return out, nil
}

// ExternalHrefTyped returns the address of the external link a span carries
// (its external_link key in the document's external_links items), as every output reads it.
func ExternalHrefTyped(doc *Document, span *Span) (_ any, err error) {
	defer returnFailure(&err)
	key := spanExternalLinkKey(span)
	name, _ := key.(string)
	if doc != nil && doc.ExternalLinks != nil {
		if doc.ExternalLinks.Items == nil {
			fail("key not found: \"items\"")
		}
		item, ok := doc.ExternalLinks.Items[name]
		if !ok {
			lookupFail("key not found: " + inspectKey(key))
		}
		return item.Href, nil
	}
	items, _ := rawExternalLinks(doc)["items"].(map[string]any)
	if items == nil {
		fail("key not found: \"items\"")
	}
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

func spanExternalLinkKey(span *Span) any {
	if span == nil {
		return nil
	}
	if span.ExternalLink != nil {
		return *span.ExternalLink
	}
	if raw, ok := span.Extra["external_link"]; ok {
		return raw
	}
	return nil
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
