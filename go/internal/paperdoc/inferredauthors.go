package paperdoc

// InferredAuthorsKey is the metadata key of the names under the title of a document that declares no authors (decision 248).
const InferredAuthorsKey = "inferred_authors"

// SetInferredAuthors records them in the document's metadata.
func (d *Document) SetInferredAuthors(names []string) {
	if d.Metadata == nil {
		d.Metadata = &Metadata{Status: new("unavailable")}
	}
	if d.Metadata.Extra == nil {
		d.Metadata.Extra = map[string]any{}
	}
	record := make([]any, len(names))
	for at, name := range names {
		record[at] = name
	}
	d.Metadata.Extra[InferredAuthorsKey] = record
}

// InferredAuthors are those names.
func (d *Document) InferredAuthors() []string {
	if d == nil || d.Metadata == nil {
		return nil
	}
	record, _ := d.Metadata.Extra[InferredAuthorsKey].([]any)
	var names []string
	for _, value := range record {
		if name, ok := value.(string); ok {
			names = append(names, name)
		}
	}
	return names
}

// dropInferred takes the records of what a document only shows out of its metadata.
func dropInferred(metadata map[string]any) {
	delete(metadata, InferredHeadingsKey)
	delete(metadata, InferredAuthorsKey)
}
