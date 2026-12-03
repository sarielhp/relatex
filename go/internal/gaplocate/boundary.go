package gaplocate

// New reads the document's node tree; sourceMap may be nil.
func New(document, sourceMap map[string]any) *Locator {
	return NewTyped(decodeDocument(document), decodeSourceWords(sourceMap))
}

// Grid is the grid of the table_grid span with that id, nil when the document has none.
func (l *Locator) Grid(id string) map[string]any {
	grid, _ := l.GridValue(id).(map[string]any)
	return grid
}

func decodeDocument(m map[string]any) *Document {
	if m == nil {
		return nil
	}
	rawNodes, _ := m["nodes"].(map[string]any)
	nodes := make(map[string]*Node, len(rawNodes))
	for id, value := range rawNodes {
		raw, _ := value.(map[string]any)
		rawChildren, _ := raw["children"].([]any)
		children := make([]string, 0, len(rawChildren))
		for _, child := range rawChildren {
			if name, ok := child.(string); ok {
				children = append(children, name)
			}
		}
		typ, _ := raw["type"].(string)
		rawContent, _ := raw["content"].([]any)
		nodes[id] = &Node{
			Type:     typ,
			Children: children,
			Content:  decodeSpans(rawContent),
		}
	}
	rawLabels, _ := m["labels"].(map[string]any)
	labels := make(map[string]string, len(rawLabels))
	for name, value := range rawLabels {
		labelMap, _ := value.(map[string]any)
		if target, ok := labelMap["target"].(string); ok {
			labels[name] = target
		}
	}
	return &Document{Nodes: nodes, Labels: labels}
}

func decodeSpans(values []any) []Span {
	if len(values) == 0 {
		return nil
	}
	spans := make([]Span, len(values))
	for index, value := range values {
		raw, _ := value.(map[string]any)
		typ, _ := raw["type"].(string)
		id, _ := raw["id"].(string)
		text, _ := raw["text"].(string)
		srcFile, _ := raw["source_file"].(string)
		srcLine, _ := raw["source_line"].(int64)
		span := Span{
			Type:       typ,
			ID:         id,
			Text:       text,
			SourceFile: srcFile,
			SourceLine: int(srcLine),
		}
		if span.Type == "table_grid" {
			grid, _ := raw["grid"].(map[string]any)
			span.Grid = grid
			rawCells, _ := grid["cells"].([]any)
			if len(rawCells) > 0 {
				span.Cells = make([][]Span, len(rawCells))
				for at, cell := range rawCells {
					cellMap, _ := cell.(map[string]any)
					cellContent, _ := cellMap["content"].([]any)
					span.Cells[at] = decodeSpans(cellContent)
				}
			}
		}
		spans[index] = span
	}
	return spans
}

// decodeSourceWords decodes a source map's words into gaplocate.Word rows.
func decodeSourceWords(m map[string]any) []Word {
	if m == nil {
		return nil
	}
	rawWords, _ := m["words"].([]any)
	words := make([]Word, len(rawWords))
	for index, value := range rawWords {
		word, _ := value.(map[string]any)
		rawOrigins, _ := word["origins"].([]any)
		file, line := firstOrigin(rawOrigins)
		text, _ := word["text"].(string)
		words[index] = Word{Text: text, File: file, Line: line}
	}
	return words
}

func firstOrigin(rawOrigins []any) (string, int) {
	for _, entry := range rawOrigins {
		origin, _ := entry.(map[string]any)
		file, _ := origin["file"].(string)
		line, _ := origin["line"].(int64)
		if file != "" && int(line) > 0 {
			return file, int(line)
		}
	}
	return "", 0
}
