package paperdoc

// PanelRef is one subfigure panel of a float (semantics.panels): its
// 1-based subfigure number, the node id of the first block of its
// subcaption and the ids of its image spans, the images the collector
// saw in that subfigure.
type PanelRef struct {
	Sub     int64
	Caption string
	Images  []string
}

// PanelRefsFromMap decodes a semantics.panels JSON array. It skips
// elements that are not maps, that have sub < 1 or an empty caption,
// and keeps only string image ids. It returns nil when nothing survives.
func PanelRefsFromMap(value any) []PanelRef {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	var refs []PanelRef
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		sub, _ := m["sub"].(int64)
		caption, _ := m["caption"].(string)
		if sub < 1 || caption == "" {
			continue
		}
		ref := PanelRef{Sub: sub, Caption: caption}
		if images, ok := m["images"].([]any); ok {
			for _, image := range images {
				if id, ok := image.(string); ok {
					ref.Images = append(ref.Images, id)
				}
			}
		}
		refs = append(refs, ref)
	}
	return refs
}

// PanelRefsMap encodes refs as a semantics.panels JSON array. It returns
// nil for no refs, and each object always emits "images".
func PanelRefsMap(refs []PanelRef) []any {
	if len(refs) == 0 {
		return nil
	}
	result := make([]any, 0, len(refs))
	for _, ref := range refs {
		images := make([]any, 0, len(ref.Images))
		for _, id := range ref.Images {
			images = append(images, id)
		}
		result = append(result, map[string]any{
			"sub":     ref.Sub,
			"caption": ref.Caption,
			"images":  images,
		})
	}
	return result
}

// clonePanelRefs returns a deep copy of refs, or nil for nil.
func clonePanelRefs(refs []PanelRef) []PanelRef {
	if refs == nil {
		return nil
	}
	result := make([]PanelRef, len(refs))
	for index, ref := range refs {
		result[index] = PanelRef{Sub: ref.Sub, Caption: ref.Caption}
		if ref.Images != nil {
			result[index].Images = make([]string, len(ref.Images))
			copy(result[index].Images, ref.Images)
		}
	}
	return result
}
