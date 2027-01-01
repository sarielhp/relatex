package paperdoc

func (b *builder) buildSpan(span *spanIn) *Span {
	result := b.buildUnstyledSpan(span)
	if span.hasStyle {
		validateStyleTyped(span.style)
		result.Style = span.style.clone()
	}
	if result.Type != "rule" {
		result.Color = clonePtr(span.color)
	}
	result.Lang = clonePtr(span.lang)
	if result.Type == "text" || result.Type == "math" {
		result.Decoration = clonePtr(span.decoration)
	}
	if result.Type == "text" {
		result.GlyphName, result.Script, result.LineBreak = clonePtr(span.glyphName), clonePtr(span.script), span.lineBreak
	}
	if b.citations != nil {
		result.Citation, result.CitationLink, result.BibliographyEntry = clonePtr(span.citation), clonePtr(span.citationLink), clonePtr(span.entry)
	}
	if span.externalLink != nil {
		result.ExternalLink = new(b.uid("external_link", *span.externalLink))
	}
	return result
}

func (b *builder) buildUnstyledSpan(span *spanIn) *Span {
	switch span.kind {
	case "text":
		return &Span{Type: "text", Text: new(normalizedText(textOf(span.text)))}
	case "table_grid":
		return b.buildGrid(span)
	case "image":
		return b.buildImage(span)
	case "symbol":
		return b.buildSymbol(span)
	case "rule":
		return span.rule.clone()
	case "math":
		if span.display {
			b.displayed[span.occurrence] = true
		}
		math := &Span{Type: "math", Node: new(b.uid("math", span.occurrence))}
		if span.link != nil {
			math.LinkLabel, math.LinkTarget = clonePtr(span.link.target), new(b.referenceTarget(textOf(span.link.target), span.link.resolved))
		}
		math.Use = clonePtr(span.use)
		return math
	case "reference":
		if span.resolved.unresolved() {
			return &Span{Type: "text", Text: clonePtr(span.text)}
		}
		made := &Span{Type: "reference", Text: clonePtr(span.text), Label: clonePtr(span.target), Target: new(b.referenceTarget(textOf(span.target), span.resolved)), Use: clonePtr(span.use)}
		if span.page != nil {
			made.Extra = map[string]any{"page": *span.page}
		}
		return made
	case "note_reference":
		return &Span{Type: "note_reference", Text: clonePtr(span.text), Target: new(b.uid("note", *span.note)),
			Callsite: new(b.uid("callsite", span.id))}
	}
	fail("Unsupported paper inline content")
	return nil
}
