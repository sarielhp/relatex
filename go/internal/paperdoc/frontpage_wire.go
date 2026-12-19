package paperdoc

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Raw fields kept by the document decoder still take precedence at the JSON boundary.
func hasFrontpageWireOverrides(doc *Document) bool {
	if hasAnyField(doc.Extra, "identity", "nodes", "block_order", "frontmatter", "page_decorations", "page_geometry", "page_numbers", "role_layout", "external_links") ||
		hasAnyField(doc.Identity.Extra, "input_sha256") {
		return true
	}
	for _, node := range doc.Nodes {
		if node == nil {
			continue
		}
		if hasAnyField(node.Extra, "id", "type", "content", "mathml", "role_mark") || hasFrontpageSpanOverrides(node.Content) {
			return true
		}
	}
	return false
}

func hasFrontpageSpanOverrides(content []*Span) bool {
	for _, span := range content {
		if span == nil {
			continue
		}
		if hasAnyField(span.Extra, "type", "text", "node", "grid", "external_link", "citation_link") ||
			span.Type == "table_grid" && hasFrontpageGridOverrides(span.Grid) {
			return true
		}
	}
	return false
}

func hasFrontpageGridOverrides(grid *Grid) bool {
	if grid == nil {
		return false
	}
	if hasAnyField(grid.Extra, "schema_version", "cells") {
		return true
	}
	for _, cell := range grid.Cells {
		if cell != nil && (hasAnyField(cell.Extra, "id", "content") || hasFrontpageSpanOverrides(cell.Content)) {
			return true
		}
	}
	return false
}

func hasAnyField(record map[string]any, names ...string) bool {
	for _, name := range names {
		if _, ok := record[name]; ok {
			return true
		}
	}
	return false
}

func checkFrontpageNativeHrefDoc(doc *Document, id string) error {
	if doc != nil && doc.ExternalLinks != nil {
		if doc.ExternalLinks.Items == nil {
			return frontpageObjectError(nil)
		}
		if _, present := doc.ExternalLinks.Items[id]; !present {
			return frontpageRecordKey(id)
		}
		return nil
	}
	return checkFrontpageNativeHref(rawExternalLinks(doc), id)
}

func checkFrontpageNativeHref(graph map[string]any, id string) error {
	rawItems, present := graph["items"]
	if !present {
		return frontpageLookup("items")
	}
	items, ok := rawItems.(map[string]any)
	if !ok {
		return frontpageObjectError(rawItems)
	}
	raw, present := items[id]
	if !present {
		return frontpageRecordKey(id)
	}
	item, ok := raw.(map[string]any)
	if !ok {
		return frontpageObjectError(raw)
	}
	if _, present := item["href"]; !present {
		return frontpageLookup("href")
	}
	return nil
}

func frontpageObjectError(value any) error {
	return stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", value)}
}

func frontpageRecordKey(key string) error {
	lookup := frontpage.LookupError{Key: key}
	return stagefail.Failure{Message: lookup.Error(), Lookup: true}
}
