package figdesc

import (
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Apply carries the sidecar's descriptions into the document.
func Apply(root string, document map[string]any, sidecar *Sidecar) Summary {
	summary, alts := ComputeApplications(Figures(root, document), sidecar)
	if len(alts) > 0 {
		rawAlts := make(map[string]map[string]any, len(alts))
		for id, f := range alts {
			rawAlts[id] = appliedToMap(f)
		}
		setAlts(fieldAs[map[string]any](document, "nodes", "an object"), rawAlts, 0)
	}
	return summary
}

func appliedToMap(f AppliedFields) map[string]any {
	if f.Decorative {
		return map[string]any{"decorative": true, "alt_provenance": f.Provenance}
	}
	m := map[string]any{"alt": f.Alt, "alt_provenance": f.Provenance}
	if f.Long != "" {
		m["long_description"] = f.Long
		if f.Details != "" {
			m[DetailsField] = f.Details
		}
	}
	return m
}

func setAlts(value any, alts map[string]map[string]any, depth int) {
	if depth > 200 {
		return
	}
	switch typed := value.(type) {
	case map[string]any:
		if typed["type"] == "image" {
			if fields, ok := alts[ojson.ToS(typed["id"])]; ok {
				for _, name := range describedFields {
					delete(typed, name)
				}
				maps.Copy(typed, fields)
			}
		}
		for _, child := range typed {
			setAlts(child, alts, depth+1)
		}
	case []any:
		for _, child := range typed {
			setAlts(child, alts, depth+1)
		}
	}
}

// FromSource tells whether an image span's description came from the source.
func FromSource(span map[string]any) bool {
	return span["alt_provenance"] == Source
}

// displayed is the figure's picture as the page shows it, with its MIME type.
func (f *Figure) displayed() ([]byte, string) {
	return figures.Displayed(f.rawDoc, f.rawSpan)
}

// Image is the figure's picture for a describer: the original when it has one, else the displayed file.
func (f *Figure) Image(document map[string]any) ([]byte, string) {
	asset := lookupAsset(document, f.rawSpan)
	if asset["schema_version"] == mediamodel.MediaVersion {
		media := mediamodel.NewMediaAsset(asset)
		if original, hasOrig := fieldAs[map[string]any](asset, "representations", "an object")["original"].(map[string]any); hasOrig {
			return media.Bytes(original), fieldAs[string](original, "mime_type", "a string")
		}
	}
	return figures.Displayed(document, f.rawSpan)
}

// Figures are the document's figure files in reading order.
func Figures(root string, document map[string]any) []*Figure {
	displayed, _ := figures.Plan(root, document)
	rawNodes := fieldAs[map[string]any](document, "nodes", "an object")
	order := decodeOrder(document)
	nodes := decodeDocNodes(rawNodes)
	reader := newTypedContextReader(nodes, order)
	byFile := map[string]*Figure{}
	listed := []*Figure{}
	for _, id := range order {
		key := ojson.ToS(id)
		node, ok := rawNodes[key].(map[string]any)
		if !ok {
			panic(stagefail.Failure{Message: "key not found: " + ojson.InspectString(key), Lookup: true})
		}
		readFigureNode(root, document, displayed, reader, id, node, byFile, &listed)
	}
	nameFigures(listed)
	return listed
}

// readFigureNode records the figures the image spans of one block node show.
func readFigureNode(root string, document map[string]any, displayed map[string]string, reader *contextReader, id string, node map[string]any, byFile map[string]*Figure, listed *[]*Figure) {
	for _, span := range inline.Flat(root, fieldAs[[]any](node, "content", "an array"), true) {
		if spanType, hasType := span["type"]; !hasType {
			stagefail.LookupFail("type")
		} else if spanType != "image" {
			continue
		}
		if _, linked := span["external_link"]; linked {
			continue
		}
		meta := decodeImageSpanMeta(span)
		digest, _ := figures.Identity(document, span)
		file := displayed[digest]
		figure, seen := byFile[file]
		if !seen {
			figure = &Figure{
				File:    file,
				SHA256:  originalDigest(document, span, digest),
				hasSpan: true,
				meta:    meta,
				rawSpan: span,
				rawDoc:  document,
			}
			figure.Page, figure.Box, figure.PageBox = figurePageFromMeta(meta.Placement)
			figure.Turns = quarterTurnsFromMeta(meta.Placement)
			figure.Caption, figure.Citations = reader.describe(id)
			figure.Panel = reader.panel(id, meta.ID)
			figure.Context = clip(strings.Join(figure.Citations, "\n\n"))
			byFile[file] = figure
			*listed = append(*listed, figure)
		}
		figure.IDs = append(figure.IDs, meta.ID)
		for _, float := range reader.floats(id) {
			if !slices.Contains(figure.Floats, float) {
				figure.Floats = append(figure.Floats, float)
			}
		}
		if meta.HasSourceFile {
			figure.Places = append(figure.Places, Place{File: meta.SourceFile, Line: int(meta.SourceLine), Described: meta.described(), Provenance: meta.AltProvenance})
		}
	}
}

func decodeOrder(document map[string]any) []string {
	raw := fieldAs[[]any](document, "block_order", "an array")
	order := make([]string, len(raw))
	for i, value := range raw {
		order[i] = ojson.ToS(value)
	}
	return order
}

func decodeDocNodes(rawNodes map[string]any) map[string]DocNode {
	nodes := make(map[string]DocNode, len(rawNodes))
	for id, value := range rawNodes {
		nodes[id] = decodeDocNode(value)
	}
	return nodes
}

func decodeDocNode(value any) DocNode {
	raw, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	kind, _ := raw["type"].(string)
	dn := DocNode{Type: kind}
	decodeDocChildren(raw, &dn)
	decodeDocContent(raw, &dn)
	if tex, hasTex := raw["tex"].(map[string]any); hasTex {
		dn.TexText, _ = tex["text"].(string)
		dn.TexStatus, _ = tex["status"].(string)
	}
	return dn
}

func decodeDocChildren(raw map[string]any, dn *DocNode) {
	rawChildren, hasChildren := raw["children"].([]any)
	if !hasChildren {
		return
	}
	for _, child := range rawChildren {
		if name, isStr := child.(string); isStr {
			dn.Children = append(dn.Children, name)
		}
	}
}

func decodeDocContent(raw map[string]any, dn *DocNode) {
	rawContent, hasContent := raw["content"].([]any)
	if !hasContent {
		return
	}
	dn.Content = make([]DocSpan, len(rawContent))
	for i, item := range rawContent {
		itemMap, isObj := item.(map[string]any)
		if !isObj {
			stagefail.Fail("expected an object, got %T", item)
		}
		dn.Content[i] = decodeDocSpan(itemMap)
	}
}

func decodeDocSpan(span map[string]any) DocSpan {
	kind, _ := span["type"].(string)
	ds := DocSpan{Type: kind}
	ds.Text, _ = span["text"].(string)
	ds.Target, _ = span["target"].(string)
	if kind == "math" {
		ds.MathNode = ojson.ToS(span["node"])
	}
	if kind == "image" {
		meta := decodeImageSpanMeta(span)
		ds.Image = &meta
	}
	return ds
}

func decodeImageSpanMeta(span map[string]any) ImageSpanMeta {
	meta := ImageSpanMeta{
		ID:         ojson.ToS(span["id"]),
		Decorative: span["decorative"] == true,
	}
	meta.Asset, _ = span["asset"].(string)
	meta.Source, meta.HasSource = span["source"].(string)
	if _, has := span["source"]; has {
		meta.HasSource = true
	}
	meta.SourceFile, meta.HasSourceFile = span["source_file"].(string)
	meta.SourceLine, _ = span["source_line"].(int64)
	_, meta.ExternalLink = span["external_link"]
	meta.Alt, _ = span["alt"].(string)
	meta.AltProvenance, _ = span["alt_provenance"].(string)
	meta.LongDescription, _ = span["long_description"].(string)
	meta.Details, _ = span[DetailsField].(string)
	if placement, ok := span["placement"].(map[string]any); ok {
		meta.Placement = decodePlacementMeta(placement)
	}
	return meta
}

func figurePage(span map[string]any) (page int, box []float64, pageBox string) {
	return figurePageFromMeta(decodeImageSpanMeta(span).Placement)
}

func quarterTurns(span map[string]any) int {
	return quarterTurnsFromMeta(decodeImageSpanMeta(span).Placement)
}

func decodePlacementMeta(placement map[string]any) *PlacementMeta {
	pm := &PlacementMeta{Page: 1}
	if number, ok := canonjson.AsNumber(placement["page"]); ok && number >= 1 {
		pm.Page = int(number)
	}
	pm.PageBox, _ = placement["pagebox"].(string)
	viewport, source := listOf(placement["viewport_bp"]), listOf(placement["source_box_bp"])
	if len(viewport) == 4 && len(source) == 4 {
		pm.ViewportBP, pm.SourceBoxBP = geometry.Box(viewport), geometry.Box(source)
	}
	for _, value := range listOf(placement["operations"]) {
		operation, _ := value.(map[string]any)
		if operation["kind"] != "rotate" {
			continue
		}
		cosine, isCosine := canonjson.AsNumber(operation["cos"])
		sine, isSine := canonjson.AsNumber(operation["sin"])
		if !isCosine || !isSine {
			pm.BadRotate = true
			break
		}
		pm.Rotations = append(pm.Rotations, [2]float64{cosine, sine})
	}
	return pm
}

func originalDigest(document, span map[string]any, displayed string) string {
	asset := lookupAsset(document, span)
	if asset["schema_version"] != mediamodel.MediaVersion {
		return displayed
	}
	original, ok := fieldAs[map[string]any](asset, "representations", "an object")["original"].(map[string]any)
	if !ok {
		return displayed
	}
	if sha, ok := original["sha256"].(string); ok && sha != "" {
		return sha
	}
	return displayed
}

func lookupAsset(document, span map[string]any) map[string]any {
	items := fieldAs[map[string]any](fieldAs[map[string]any](document, "assets", "an object"), "items", "an object")
	assetVal := items[fieldAs[string](span, "asset", "a string")]
	asset, ok := assetVal.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", assetVal)
	}
	return asset
}

func listOf(value any) []any {
	if value == nil {
		return []any{}
	}
	if list, ok := value.([]any); ok {
		return list
	}
	if m, ok := value.(map[string]any); ok && len(m) == 0 {
		return []any{}
	}
	stagefail.Fail("expected an array, got %T", value)
	return nil
}

func fieldAs[T any](m map[string]any, key, expected string) T {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	out, ok := v.(T)
	if !ok {
		stagefail.Fail("expected %s, got %T", expected, v)
	}
	return out
}
