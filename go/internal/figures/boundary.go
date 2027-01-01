package figures

import (
	"encoding/base64"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Occurrences is PaperImages.occurrences: the images of the reading order, rich cells in
// display order, QED marks' images included.
func Occurrences(root string, document map[string]any) []map[string]any {
	nodes, order := docNodesAndOrder(document)
	images := []map[string]any{}
	for _, id := range order {
		for _, span := range inline.Flat(root, nodeContent(nodes, id), true) {
			if spanType, ok := span["type"]; !ok {
				stagefail.LookupFail("type")
			} else if spanType == "image" {
				images = append(images, span)
			}
			// The image an author's QED mark shows (decision 176).
			if mark, ok := span["image"].(map[string]any); ok && span["type"] == "symbol" {
				images = append(images, mark)
			}
		}
	}
	return images
}

// SymbolImages are the images the document's symbols show: the author's QED marks (decision 176).
func SymbolImages(root string, document map[string]any) []map[string]any {
	nodes, order := docNodesAndOrder(document)
	marks := []map[string]any{}
	for _, id := range order {
		for _, span := range inline.Flat(root, nodeContent(nodes, id), true) {
			if mark, ok := span["image"].(map[string]any); ok && span["type"] == "symbol" {
				marks = append(marks, mark)
			}
		}
	}
	return marks
}

// Stems is PaperImages.stems: every figure of the document named in reading order, the state
// each output starts from.
func Stems(root string, document map[string]any) *Names {
	names := New()
	for _, span := range Occurrences(root, document) {
		names.Stem(strVal(span, "asset"), span)
	}
	return names
}

// Stem is the stem every file of a figure shares, assigned once per asset.
func (n *Names) Stem(asset string, span map[string]any) string {
	origin, _ := span["source"].(string)
	return n.StemOf(asset, origin)
}

// SourceStem is the figure's name as the author wrote it.
func SourceStem(span map[string]any) (string, bool) {
	origin, ok := span["source"].(string)
	if !ok {
		return "", false
	}
	return SourceStemOf(origin)
}

// Identity is PaperImages.identity: the content and extension of the form the HTML
// shows for an occurrence. No bytes are decoded.
func Identity(document, span map[string]any) (string, string) {
	asset := lookupAsset(document, span)
	placement, _ := span["placement"].(map[string]any)
	item := mediamodel.ValidatedAsset(asset).Representation("html", placement)
	mimeType := strVal(item, "mime_type")
	extension, ok := mediamodel.Extensions[mimeType]
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + rubyInspect(mimeType), Lookup: true})
	}
	return strVal(item, "sha256"), extension
}

// Plan is PaperImages.plan: the name of every figure file, keyed by the content it holds.
func Plan(root string, document map[string]any) (displayed, originals map[string]string) {
	occ := append(Occurrences(root, document), NoticeImages(document)...)
	spans := make([]SpanPlan, len(occ))
	for i, span := range occ {
		digest, extension := Identity(document, span)
		origin, _ := span["source"].(string)
		spans[i] = SpanPlan{
			Asset:     strVal(span, "asset"),
			Source:    origin,
			Digest:    digest,
			Extension: extension,
		}
	}
	return PlanTyped(spans, Originals(document))
}

// Originals is PaperImages.originals_of: each figure's original, in ascending identity order.
func Originals(document map[string]any) []Original {
	items, ok := mapVal(document, "assets")["items"].(map[string]any)
	if !ok {
		return nil
	}
	sha := make([]string, 0, len(items))
	for key := range items {
		sha = append(sha, key)
	}
	sort.Strings(sha)
	sources := []Original{}
	for _, key := range sha {
		asset, isObj := items[key].(map[string]any)
		if !isObj {
			stagefail.Fail("expected an object, got %T", items[key])
		}
		if asset["schema_version"] != mediamodel.MediaVersion {
			continue
		}
		item := mediamodel.NewMediaAsset(asset).Representation("original", nil)
		mimeType := strVal(item, "mime_type")
		extension, hasExt := mediamodel.Extensions[mimeType]
		if !hasExt {
			panic(stagefail.Failure{Message: "key not found: " + rubyInspect(mimeType), Lookup: true})
		}
		sources = append(sources, Original{Asset: key, Digest: strVal(item, "sha256"), Extension: extension})
	}
	return sources
}

// IdentityMedia returns the content digest and extension of the form HTML shows for an occurrence
// in a typed media inventory. No bytes are decoded.
func IdentityMedia(inv *mediamodel.Inventory, assetID string, placement map[string]any) (string, string) {
	asset := lookupInventoryAsset(inv, assetID)
	rep := mediamodel.ValidatedAsset(asset).RepresentationFor("html", placement)
	extension, ok := mediamodel.Extensions[rep.MIMEType]
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + rubyInspect(rep.MIMEType), Lookup: true})
	}
	return rep.SHA256, extension
}

// DisplayedMedia returns the bytes and MIME type HTML shows for an occurrence in a typed media inventory.
func DisplayedMedia(inv *mediamodel.Inventory, assetID string, placement map[string]any) ([]byte, string) {
	return displayedFromAsset(lookupInventoryAsset(inv, assetID), placement)
}

func displayedFromAsset(asset, placement map[string]any) ([]byte, string) {
	if asset["schema_version"] == "media-1" {
		media := mediamodel.ValidatedAsset(asset)
		rep := media.RepresentationFor("html", placement)
		return media.BytesTyped(rep), rep.MIMEType
	}
	mediamodel.ValidatePNGDescriptor(asset)
	bytes, err := base64.StdEncoding.Strict().DecodeString(strings.TrimPrefix(strVal(asset, "data_uri"), "data:image/png;base64,"))
	if err != nil {
		panic(err)
	}
	return bytes, "image/png"
}

func lookupInventoryAsset(inv *mediamodel.Inventory, assetID string) map[string]any {
	if inv == nil {
		stagefail.LookupFail("assets")
	}
	if !inv.HasItems() {
		stagefail.LookupFail("items")
	}
	asset, ok := inv.Item(assetID)
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + rubyInspect(assetID), Lookup: true})
	}
	return asset
}

// Displayed is PaperImages.displayed: the bytes and MIME type the HTML shows.
func Displayed(document, span map[string]any) ([]byte, string) {
	asset := lookupAsset(document, span)
	placement, _ := span["placement"].(map[string]any)
	return displayedFromAsset(asset, placement)
}

// CaseTwins are the author files of the document whose figure names differ only in case.
func CaseTwins(root string, document map[string]any) []Twin {
	occ := Occurrences(root, document)
	refs := make([]SpanRef, len(occ))
	for i, span := range occ {
		origin, _ := span["source"].(string)
		asset, _ := span["asset"].(string)
		refs[i] = SpanRef{Asset: asset, Source: origin}
	}
	return CaseTwinsTyped(refs)
}

func docNodesAndOrder(document map[string]any) (map[string]any, []any) {
	return mapVal(document, "nodes"), listVal(document, "block_order")
}

func nodeContent(nodes map[string]any, id any) []any {
	key := ojson.ToS(id)
	node, ok := nodes[key].(map[string]any)
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + ojson.InspectString(key), Lookup: true})
	}
	return listVal(node, "content")
}

func lookupAsset(document, span map[string]any) map[string]any {
	items := mapVal(mapVal(document, "assets"), "items")
	assetKey := strVal(span, "asset")
	asset, ok := items[assetKey].(map[string]any)
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + rubyInspect(assetKey), Lookup: true})
	}
	return asset
}

func lookupKey(m map[string]any, key string) any {
	raw, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return raw
}

func mapVal(m map[string]any, key string) map[string]any {
	raw := lookupKey(m, key)
	if obj, ok := raw.(map[string]any); ok {
		return obj
	}
	stagefail.Fail("expected an object, got %T", raw)
	return nil
}

func listVal(m map[string]any, key string) []any {
	raw := lookupKey(m, key)
	if list, ok := raw.([]any); ok {
		return list
	}
	stagefail.Fail("expected an array, got %T", raw)
	return nil
}

func strVal(m map[string]any, key string) string {
	raw := lookupKey(m, key)
	if text, ok := raw.(string); ok {
		return text
	}
	stagefail.Fail("expected a string, got %T", raw)
	return ""
}

func rubyInspect(text string) string {
	encoded, err := canonjson.Marshal(text)
	if err != nil {
		return text
	}
	return string(encoded)
}
