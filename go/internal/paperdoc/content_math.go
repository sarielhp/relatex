package paperdoc

func (b *builder) buildMathReferences(spans []*spanIn, seen map[any]bool) []*Span {
	content := []*Span{}
	for _, span := range spans {
		if seen[span.reference] {
			continue
		}
		seen[span.reference] = true
		built := b.buildSpan(span)
		if built.Type != "reference" {
			continue
		}
		if span.mathTextBox != nil {
			built.Extra = map[string]any{"mtext": *span.mathTextBox}
		}
		content = append(content, built)
	}
	return content
}
