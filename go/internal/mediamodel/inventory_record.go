package mediamodel

// Inventory holds the asset status and the JSON descriptors keyed by their digest.
type Inventory struct {
	Status string
	Items  map[string]map[string]any
	// Raw preserves an imported inventory's original representation.
	Raw map[string]any
}

// Map encodes the inventory for the document.
func (i *Inventory) Map() map[string]any {
	if i.Raw != nil {
		return i.Raw
	}
	out := map[string]any{"status": i.Status}
	if i.Items != nil {
		items := make(map[string]any, len(i.Items))
		for digest, item := range i.Items {
			items[digest] = item
		}
		out["items"] = items
	}
	return out
}
