package sourcealt

import (
	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Read collects the graphic_alternative, figure_description, figure_alt and graphic_origin records among
// rows (stream records or an inspection's diagnostics).
func Read(rows []map[string]any) *Evidence {
	typed := make([]StreamRow, 0, len(rows))
	for _, row := range rows {
		code, _ := row["code"].(string)
		if code == "" {
			continue
		}
		sr := StreamRow{Code: code}
		sr.Use, sr.HasUse = row["use"].(int64)
		sr.Figure, sr.HasFigure = row["figure"].(int64)
		sr.Sub, _ = row["sub"].(int64)
		sr.Graphic, sr.HasGraphic = row["graphic"].(int64)
		sr.Context, sr.HasContext = row["context"].(int64)
		sr.Line, sr.HasLine = row["line"].(int64)
		sr.File, sr.HasFile = row["file"].(string)
		sr.Filename, sr.HasFilename = row["filename"].(string)
		switch code {
		case "graphic_alternative", "picture_alternative":
			sr.Alt, sr.HasDrawing, sr.HasFiles, sr.HasRanks, sr.HasFEN = decodeAltRecord(row)
		case "figure_description":
			sr.FigureDesc = FigureDescRecord{
				Short:       optString(row["short"]),
				Description: optString(row["description"]),
			}
		case "figure_alt":
			sr.FigureAlt = FigureAltRecord{
				Alt:     optString(row["alt"]),
				Short:   optString(row["short"]),
				Details: optString(row["details"]),
			}
		}
		typed = append(typed, sr)
	}
	return ReadRecords(typed)
}

func decodeAltRecord(row map[string]any) (ar AltRecord, hasDrawing, hasFiles, hasRanks, hasFEN bool) {
	if alt, ok := row["alt"].(string); ok {
		ar.HasAlt, ar.Alt = true, alt
	}
	if _, has := row["actualtext"]; has {
		ar.HasActualText, ar.ActualText = true, optString(row["actualtext"])
	}
	if val, has := row["artifact"]; has {
		ar.HasArtifact, ar.Artifact = true, val == true
	}
	if fig, ok := row["figure"].(int64); ok {
		ar.HasFigure, ar.Figure = true, fig
	}
	if sub, ok := row["sub"].(int64); ok {
		ar.Sub = sub
	}
	ar.Described = optString(row["described"])
	if drawing, ok := row["drawing"].(string); ok {
		ar.Drawing, hasDrawing = drawing, true
	}
	if files, ok := row["files"].(int64); ok {
		ar.Files, hasFiles = files, true
	}
	if ranks, ok := row["ranks"].(int64); ok {
		ar.Ranks, hasRanks = ranks, true
	}
	if fen, ok := row["fen"].(string); ok {
		ar.FEN, hasFEN = fen, true
	}
	return ar, hasDrawing, hasFiles, hasRanks, hasFEN
}

func optString(value any) string {
	s, _ := value.(string)
	return s
}

// DrawingOrigin is where the source begins the picture of graphic context context.
func (e *Evidence) DrawingOrigin(context any) (Origin, bool) {
	number, ok := context.(int64)
	if !ok {
		return Origin{}, false
	}
	return e.DrawingOriginOf(number)
}

// OriginOf is where the source includes graphic use use.
func (e *Evidence) OriginOf(use any) (Origin, bool) {
	number, ok := use.(int64)
	if !ok {
		return Origin{}, false
	}
	return e.OriginFor(number)
}

// For is the description of graphic use use.
func (e *Evidence) For(use any) (Description, bool) {
	number, ok := use.(int64)
	if !ok {
		return Description{}, false
	}
	return e.ForUse(number)
}

// ForPicture is the description of the PGF picture (its graphic context number, decision 111).
func (e *Evidence) ForPicture(graphic any) (Description, bool) {
	number, ok := graphic.(int64)
	if !ok {
		return Description{}, false
	}
	return e.ForPictureID(number)
}

// SubFor is the subfigure number (1-based; 0 outside subfigures or unknown) of an image: that of the graphic use `use` (an int64 key of e.uses), else that of the PGF picture `graphic` (an int64 key of e.pictures). Both are the `any` values paperdoc keeps (spanIn.graphicUse and spanIn.rendered), which are not int64 when absent.
func (e *Evidence) SubFor(use, graphic any) int64 {
	if e == nil {
		return 0
	}
	if key, ok := use.(int64); ok {
		if record, found := e.uses[key]; found {
			return record.Sub
		}
	}
	if key, ok := graphic.(int64); ok {
		if record, found := e.pictures[key]; found {
			return record.Sub
		}
	}
	return 0
}

// Apply gives an image span the fields of its source description.
func Apply(span map[string]any, description Description) {
	span["alt_provenance"] = figdesc.Source
	if description.Macro {
		span["alt_provenance"] = figdesc.SourceMacro
	}
	if description.Inferred {
		span["alt_provenance"] = figdesc.Inferred
	}
	if description.Decorative {
		span["decorative"] = true
		return
	}
	span["alt"] = description.Alt
	if description.Long != "" {
		span["long_description"] = description.Long
		if description.Details != "" {
			span[figdesc.DetailsField] = description.Details
		}
	}
}

// ApplyHints gives every image of a figure whose \label is keyed in hints the author's text
// alternative (decision 122).
func ApplyHints(document map[string]any, hints *authorhints.Hints) int {
	if hints == nil || len(hints.Sections["alt"]) == 0 {
		return 0
	}
	root, nodes, nodeImages, labels := decodeHintDoc(document)
	assignments := ResolveHints(root, nodes, labels, hints)
	for _, a := range assignments {
		img := nodeImages[a.Ref.NodeID][a.Ref.ImageIndex]
		delete(img, "decorative")
		img["alt"], img["alt_provenance"] = a.Text, figdesc.Source
	}
	return len(assignments)
}

func decodeHintDoc(document map[string]any) (string, map[string]DocNode, map[string][]map[string]any, map[string]string) {
	rawNodesVal, hasNodes := document["nodes"]
	if !hasNodes {
		stagefail.LookupFail("nodes")
	}
	rawNodes, ok := rawNodesVal.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", rawNodesVal)
	}
	rootVal, hasRoot := document["root"]
	if !hasRoot {
		stagefail.LookupFail("root")
	}
	root, ok := rootVal.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", rootVal)
	}
	rawLabelsVal, hasLabels := document["labels"]
	if !hasLabels {
		stagefail.LookupFail("labels")
	}
	rawLabels, ok := rawLabelsVal.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", rawLabelsVal)
	}
	nodes := make(map[string]DocNode, len(rawNodes))
	nodeImages := make(map[string][]map[string]any, len(rawNodes))
	for id, value := range rawNodes {
		n, isObj := value.(map[string]any)
		if !isObj {
			stagefail.Fail("expected an object, got %T", value)
		}
		kind, _ := n["type"].(string)
		imgs := decodeHintImages(n)
		nodes[id] = DocNode{Type: kind, Children: decodeHintChildren(n), Images: len(imgs)}
		if len(imgs) > 0 {
			nodeImages[id] = imgs
		}
	}
	labels := make(map[string]string, len(rawLabels))
	for k, value := range rawLabels {
		if entry, isObj := value.(map[string]any); isObj {
			if target, hasTarget := entry["target"].(string); hasTarget {
				labels[k] = target
			}
		}
	}
	return root, nodes, nodeImages, labels
}

func decodeHintChildren(n map[string]any) []string {
	rawChildren, ok := n["children"].([]any)
	if !ok {
		return nil
	}
	var children []string
	for _, c := range rawChildren {
		if name, isStr := c.(string); isStr {
			children = append(children, name)
		}
	}
	return children
}

func decodeHintImages(n map[string]any) []map[string]any {
	content, ok := n["content"].([]any)
	if !ok {
		return nil
	}
	var imgs []map[string]any
	for _, item := range content {
		if img, isObj := item.(map[string]any); isObj && img["type"] == "image" {
			imgs = append(imgs, img)
		}
	}
	return imgs
}
