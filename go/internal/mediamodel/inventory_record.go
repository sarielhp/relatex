package mediamodel

import (
	"maps"
	"slices"
)

// Inventory holds the asset status and the JSON descriptors keyed by their digest.
type Inventory struct {
	Status string
	Items  map[string]map[string]any
	// Raw preserves an imported inventory's original representation.
	Raw map[string]any
}

// Map encodes the inventory for the document.
func (i *Inventory) Map() map[string]any {
	if i == nil {
		return nil
	}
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

// Item returns the descriptor for id from the inventory's items map.
func (i *Inventory) Item(id string) (map[string]any, bool) {
	if i == nil {
		return nil, false
	}
	if i.Raw != nil {
		items, ok := i.Raw["items"].(map[string]any)
		if !ok {
			return nil, false
		}
		item, ok := items[id].(map[string]any)
		return item, ok
	}
	if i.Items == nil {
		return nil, false
	}
	item, ok := i.Items[id]
	return item, ok
}

// Lookup validates and returns the MediaAsset for id, or (nil, false) when absent.
func (i *Inventory) Lookup(id string) (*MediaAsset, bool) {
	item, ok := i.Item(id)
	if !ok || item == nil {
		return nil, false
	}
	return NewMediaAsset(item), true
}

// HasItems reports whether the inventory carries an items object (even if empty).
func (i *Inventory) HasItems() bool {
	if i == nil {
		return false
	}
	if i.Raw != nil {
		items, ok := i.Raw["items"].(map[string]any)
		return ok && items != nil
	}
	return i.Items != nil
}

// AssetIDs returns the sorted asset digests in the inventory.
func (i *Inventory) AssetIDs() []string {
	if i == nil {
		return []string{}
	}
	if i.Raw != nil {
		items, ok := i.Raw["items"].(map[string]any)
		if !ok {
			return []string{}
		}
		return slices.Sorted(maps.Keys(items))
	}
	if i.Items == nil {
		return []string{}
	}
	return slices.Sorted(maps.Keys(i.Items))
}

// ItemCount returns the number of entries in the inventory's items map.
func (i *Inventory) ItemCount() int {
	if i == nil {
		return 0
	}
	if i.Raw != nil {
		items, ok := i.Raw["items"].(map[string]any)
		if !ok {
			return 0
		}
		return len(items)
	}
	return len(i.Items)
}

// Clone returns a deep copy of the inventory for ownership isolation.
func (i *Inventory) Clone() *Inventory {
	if i == nil {
		return nil
	}
	out := &Inventory{Status: i.Status}
	if i.Items != nil {
		out.Items = make(map[string]map[string]any, len(i.Items))
		for id, item := range i.Items {
			out.Items[id] = cloneMapAny(item)
		}
	}
	if i.Raw != nil {
		out.Raw = cloneMapAny(i.Raw)
	}
	return out
}

func cloneMapAny(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValueAny(v)
	}
	return out
}

func cloneValueAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneMapAny(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneValueAny(item)
		}
		return out
	default:
		return v
	}
}
