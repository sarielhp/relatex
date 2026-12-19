package paperdoc

import (
	"reflect"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

// readStoredAssets decodes document["assets"] into a typed *mediamodel.Inventory when it has
// the canonical {"status": string} or {"status": string, "items": map[string]map[string]any} shape
// whose re-encoding matches raw exactly. Otherwise it leaves raw in Extra for byte-identical
// round-tripping and deferred validation refusals.
func readStoredAssets(f *fields) *mediamodel.Inventory {
	raw, ok := f.rest["assets"].(map[string]any)
	if !ok {
		return nil
	}
	if raw == nil {
		delete(f.rest, "assets")
		return nil
	}
	inv, valid := canonicalInventory(raw)
	if valid && reflect.DeepEqual(raw, inv.Map()) {
		delete(f.rest, "assets")
		return inv
	}
	return nil
}

func canonicalInventory(raw map[string]any) (*mediamodel.Inventory, bool) {
	status, ok := raw["status"].(string)
	if !ok {
		return nil, false
	}
	if len(raw) == 1 {
		return &mediamodel.Inventory{Status: status}, true
	}
	if len(raw) != 2 {
		return nil, false
	}
	rawItems, ok := raw["items"].(map[string]any)
	if !ok || rawItems == nil {
		return nil, false
	}
	items := make(map[string]map[string]any, len(rawItems))
	for id, value := range rawItems {
		item, isMap := value.(map[string]any)
		if !isMap || item == nil {
			return nil, false
		}
		items[id] = cloneRecord(item)
	}
	return &mediamodel.Inventory{Status: status, Items: items}, true
}

func cloneAssets(inv *mediamodel.Inventory) *mediamodel.Inventory {
	return inv.Clone()
}

func rawAssets(doc *Document) map[string]any {
	if doc == nil {
		return nil
	}
	raw, _ := doc.Extra["assets"].(map[string]any)
	return raw
}

// HasAssets reports whether the document carries an assets object (typed or raw in Extra).
func (doc *Document) HasAssets() bool {
	return doc.AssetsInventory() != nil
}

// AssetsInventory returns the typed asset inventory, or a raw-backed wrapper when a noncanonical
// assets object was preserved in Extra. Returns nil when the document has no assets object.
func (doc *Document) AssetsInventory() *mediamodel.Inventory {
	if doc == nil {
		return nil
	}
	if doc.Assets != nil {
		return doc.Assets
	}
	if raw := rawAssets(doc); raw != nil {
		return &mediamodel.Inventory{Raw: raw}
	}
	return nil
}

// AssetsRecord returns the assets JSON object (typed or preserved raw in Extra), or nil.
func (doc *Document) AssetsRecord() map[string]any {
	return doc.AssetsInventory().Map()
}

// AssetIDs returns the sorted asset digests in the document's assets inventory.
func (doc *Document) AssetIDs() []string {
	return doc.AssetsInventory().AssetIDs()
}

// AssetItem returns the raw descriptor map for id from the document's assets inventory.
func (doc *Document) AssetItem(id string) (map[string]any, bool) {
	return doc.AssetsInventory().Item(id)
}

// LookupAsset validates and returns the MediaAsset for id, or (nil, false) when absent.
func (doc *Document) LookupAsset(id string) (*mediamodel.MediaAsset, bool) {
	return doc.AssetsInventory().Lookup(id)
}
