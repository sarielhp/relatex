package paperdoc

// InferredHeadingsKey is the metadata key of the lines set by hand that are taken as headings (decision 247): [{block, level}].
const InferredHeadingsKey = "inferred_headings"

// InferredHeading is a paragraph that is a heading for the eye, and its level: 1 for a section's.
type InferredHeading struct {
	Block string
	Level int
}

// SetInferredHeadings records them in the document's metadata.
func (d *Document) SetInferredHeadings(headings []InferredHeading) {
	if d.Metadata == nil {
		d.Metadata = &Metadata{Status: new("unavailable")}
	}
	if d.Metadata.Extra == nil {
		d.Metadata.Extra = map[string]any{}
	}
	record := make([]any, len(headings))
	for at, heading := range headings {
		record[at] = map[string]any{"block": heading.Block, "level": int64(heading.Level)}
	}
	d.Metadata.Extra[InferredHeadingsKey] = record
}

// InferredHeadingLevels are the levels of those lines by their blocks.
func (d *Document) InferredHeadingLevels() map[string]int {
	if d == nil || d.Metadata == nil {
		return nil
	}
	record, _ := d.Metadata.Extra[InferredHeadingsKey].([]any)
	levels := make(map[string]int, len(record))
	for _, value := range record {
		heading, _ := value.(map[string]any)
		block, _ := heading["block"].(string)
		switch level := heading["level"].(type) {
		case int64:
			levels[block] = int(level)
		case float64:
			levels[block] = int(level)
		}
	}
	return levels
}
