package paperdoc

import "maps"

// pageTotalReference is the page total's own reference: the number it prints, linked to its node, for a document
// whose text does not reference it.
func pageTotalReference(target *targetIn, id string) *Span {
	return &Span{Type: "reference", Text: new(target.number), Label: new(target.label), Target: &id}
}

// hasReferenceLabel reports whether a node's content (its table cells too) references label.
func hasReferenceLabel(nodes map[string]*Node, label string) bool {
	for _, node := range nodes {
		for _, span := range deepSpans(node.Content) {
			if span.Type == "reference" && span.Label != nil && *span.Label == label {
				return true
			}
		}
	}
	return false
}

// TitleFallbackKey is the metadata key naming a page whose document types no title: {text, source}, the
// source one of declared, pdf, heading and main_file.
const TitleFallbackKey = "title_fallback"

// TitleFallback is that name and its source, "" and "" when there is none.
func (d *Document) TitleFallback() (text, source string) {
	if d == nil || d.Metadata == nil {
		return "", ""
	}
	record, _ := d.Metadata.Extra[TitleFallbackKey].(map[string]any)
	text, _ = record["text"].(string)
	source, _ = record["source"].(string)
	return text, source
}

// Metadata records the availability of source metadata and its optional page-total node.
type Metadata struct {
	Status, SourcePageTotal *string
	// PDFTitle is the ordinary PDF's non-generic document title when the
	// document types no title, and "" otherwise; the page and EPUB name
	// themselves from it.
	PDFTitle string
	Extra    map[string]any
}

func pageMetadata(pageTotal *string) *Metadata {
	if pageTotal == nil {
		return &Metadata{Status: new("unavailable")}
	}
	return &Metadata{Status: new("partial"), SourcePageTotal: clonePtr(pageTotal)}
}

func (m *Metadata) record() map[string]any {
	record := map[string]any{}
	set(record, "status", m.Status)
	set(record, "source_page_total", m.SourcePageTotal)
	if m.PDFTitle != "" {
		record["pdf_title"] = m.PDFTitle
	}
	return withExtra(record, m.Extra)
}

func (m *Metadata) ownsPageTotal(id string) bool {
	if m == nil {
		return false
	}
	clone := *m
	clone.PDFTitle = ""
	clone.Extra = maps.Clone(m.Extra)
	delete(clone.Extra, TitleFallbackKey)
	dropInferred(clone.Extra)
	record := clone.record()
	return len(record) == 2 && record["status"] == "partial" && record["source_page_total"] == id
}

func (b *builder) buildDocumentPageTotals() {
	for _, target := range b.reading.targets {
		if target.kind == nil || *target.kind != "document_page_total" {
			continue
		}
		id := b.targetID(target)
		referenced := hasReferenceLabel(b.nodes, target.label)
		node := b.store(id, "document_page_total", []string{}, "document-page-total:TotPages")
		node.Count, node.Anchor, node.PDFSHA256, node.SourceLabel = clonePtr(target.count), clonePtr(target.anchor), clonePtr(target.pdfSHA), new(target.label)
		if !referenced {
			node.Content = []*Span{pageTotalReference(target, id)}
		}
		root := b.node(b.uid("main", int64(0)))
		root.Children = append(root.Children, id)
		b.pageTotal = &id
	}
}
