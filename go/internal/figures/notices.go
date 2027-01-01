package figures

// NoticeImages are the pictures the document's page decorations print (decision 016, amendment 3), in the order of the
// decorations: each with its asset, its placement and its source file, as an image span carries them. They stand
// outside the reading order, so Occurrences does not list them; Plan names their files after the body's.
func NoticeImages(document map[string]any) []map[string]any {
	rows, _ := document["page_decorations"].([]any)
	if front, ok := document["frontmatter"].(map[string]any); ok {
		rows, _ = front["decorations"].([]any)
	}
	found := []map[string]any{}
	for _, value := range rows {
		row, _ := value.(map[string]any)
		images, _ := row["images"].([]any)
		for _, value := range images {
			if image, ok := value.(map[string]any); ok {
				found = append(found, image)
			}
		}
	}
	return found
}
