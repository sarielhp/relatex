package accessibility

import (
	"errors"
	"fmt"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/gaplocate"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Structural is the report's structural list: one row {"criterion", "check", "status", "count",
// "items"} per check axe cannot make. htmlRoot is the HTML export, read for its <html lang> and
// its figure originals. accessible is an accessibility conversion (decision 112), whose page alone opens with
// the skip link and the banner's status notice (landmarkItems). A document the checks cannot read is returned
// as the error: phase 0 never fails a conversion over a measurement.
func Structural(root string, document, sourceMap map[string]any, htmlRoot string, accessible bool) ([]any, error) {
	rowsTyped, failure := StructuralFromRecord(root, document, sourceMap, htmlRoot, accessible)
	if failure != nil {
		return nil, failure
	}
	return recordsOf(rowsTyped, structuralRowMap), nil
}

// StructuralFromRecord measures a decoded document and returns typed findings in check order.
func StructuralFromRecord(root string, document, sourceMap map[string]any, htmlRoot string, accessible bool) (_ []StructuralRow, err error) {
	defer recoverMeasurement(&err)
	w, failure := newWalkFromMap(document, sourceMap)
	if failure != nil {
		return nil, failure
	}
	w.root = root
	w.accessible = accessible
	return structuralRows(w, htmlRoot)
}

// Structural measurement failures are diagnostics, including refusals from figure and table readers.
func recoverMeasurement(err *error) {
	if recovered := recover(); recovered != nil {
		*err = fmt.Errorf("%v", recovered)
	}
}

func newWalkFromMap(document, sourceMap map[string]any) (*walk, error) {
	rawNodesVal, hasNodes := document["nodes"]
	if !hasNodes {
		return nil, errors.New(`key not found: "nodes"`)
	}
	_, ok := rawNodesVal.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected an object, got %T", rawNodesVal)
	}
	rawOrder, hasOrder := document["block_order"]
	if !hasOrder {
		return nil, errors.New(`key not found: "block_order"`)
	}
	if _, isList := rawOrder.([]any); !isList {
		return nil, fmt.Errorf("expected an array, got %T", rawOrder)
	}
	doc := paperdoc.FromMap(document)
	w := newWalkTyped(doc, nil, gaplocate.New(document, sourceMap))
	w.input = documentRecord{data: document, landmarks: doc}
	return w, nil
}

// Report is accessibility.json: the targets, the claim, axe-core's result (absent when it was not
// measured), the structural rows and the open items both raise. status is "measured",
// "unmeasured" (axe failed) or "unverified" (no browser). The claim is made only when it is
// mechanically true (decision 080 item 5): axe-core measured both themes and found nothing, and
// every structural check passed (an unreviewed draft is a gap of its own); else it is null.
func Report(status, reason string, axe map[string]any, structural []any) (_ map[string]any, err error) {
	defer stagefail.Recover(&err)
	measured, err := AxeFromRecord(axe)
	if err != nil {
		return nil, err
	}
	rows, err := decodeStructural(structural)
	if err != nil {
		return nil, err
	}
	report := buildReport(status, reason, measured, rows)
	// These rows were supplied as JSON. Preserve all their fields, including absent items and extension fields.
	return report.record(snapshot(structural)), nil
}

// Record encodes the report's exported fields in the accessibility.json schema.
func (r ReportDoc) Record() map[string]any {
	return r.record(recordsOf(r.Structural, structuralRowMap))
}

func (r ReportDoc) record(rows []any) map[string]any {
	result := map[string]any{"schema_version": r.SchemaVersion, "status": r.Status, "target": r.Target, "legal_bar": r.LegalBar,
		"claim": optStr(r.Claim), "structural": rows, "open_items": recordsOf(r.OpenItems, openItemMap)}
	if r.Axe != nil {
		result["axe"] = r.Axe.Record()
	}
	putText(result, "reason", r.Reason)
	return result
}

// Nodes counts violating elements in a browser record, including additional themes.
func Nodes(axe map[string]any) (int64, error) {
	measured, err := AxeFromRecord(axe)
	if err != nil {
		return 0, err
	}
	return NodesTyped(measured)
}

func decodeStructural(rows []any) ([]StructuralRow, error) {
	result := make([]StructuralRow, len(rows))
	for index, value := range rows {
		row, ok := value.(map[string]any)
		if !ok {
			return nil, objectFailure(value)
		}
		count, _ := canonjson.AsNumber(row["count"])
		result[index] = StructuralRow{
			Criterion: str(row["criterion"]),
			Check:     str(row["check"]),
			Status:    str(row["status"]),
			Count:     int64(count),
		}
	}
	return result, nil
}

func openItemMap(item OpenItem) map[string]any {
	if item.Source == "axe" {
		return map[string]any{"source": "axe", "id": item.ID, "count": item.Count, "themes": stringsRecord(item.Themes)}
	}
	return map[string]any{"source": "structural", "id": item.ID, "criterion": item.Criterion, "count": item.Count}
}

func structuralRowMap(row StructuralRow) map[string]any {
	items := recordsOf(row.Items, itemMap)
	if items == nil {
		items = []any{}
	}
	m := map[string]any{"criterion": row.Criterion, "check": row.Check, "status": row.Status, "count": row.Count, "items": items}
	if len(row.Headers) > 0 {
		headers := make(map[string]any, len(row.Headers))
		for key, count := range row.Headers {
			headers[key] = count
		}
		m["headers"] = headers
	}
	putText(m, "source", row.Source)
	if row.HasDecorative {
		m["decorative"] = row.Decorative
		if row.Inferred > 0 {
			m["inferred"] = row.Inferred
		}
	}
	if row.Sampled > 0 {
		m["sampled"] = row.Sampled
	}
	if len(row.Attested) > 0 {
		m["attested"] = recordsOf(row.Attested, itemMap)
	}
	return m
}

func itemMap(item Item) any {
	record := map[string]any{}
	switch item.Kind {
	case ItemUnspecified:
		return nil
	case ItemContrast:
		return item.Contrast.Record()
	case ItemLanguage:
		record["problem"] = item.Problem
		switch item.Problem {
		case "undeclared":
			record["tag"] = item.Tag
		case "unknown":
			record["name"] = item.Name
		default:
			record["problem"], record["page"], record["document"] = "page_language", item.Page, item.Document
		}
	case ItemPart:
		record["id"], record["text"] = optStr(item.ID), item.Text
	case ItemImage:
		record["id"] = optStr(item.ID)
	case ItemDraft:
		record["id"], record["alt"] = optStr(item.ID), item.Alt
	case ItemFormula:
		record["id"] = item.IDString
	case ItemTable:
		record["id"], record["cells"] = optStr(item.ID), item.Cells
		putText(record, "head", item.Text)
		applyPlace(record, item.Place)
	case ItemHeading:
		record["id"], record["level"], record["previous"] = item.IDString, item.Level, item.Previous
	case ItemTitle:
		record["problem"] = item.Problem
		putText(record, "title", item.Text)
	case ItemTextImage:
		record["id"], record["kind"] = optStr(item.ID), item.ImageKind
		putText(record, "message", item.Text)
		if item.HasWords {
			record["words"] = item.Words
		}
	case ItemLandmark:
		record["landmark"] = item.Landmark
		putText(record, "missing", item.Missing)
	case ItemStyle:
		record["rule"] = item.Rule
	case ItemColour:
		record["block"], record["colours"] = item.Block, stringsRecord(item.Colours)
		record["text"], record["sha256"] = item.Text, item.SHA256
		applyPlace(record, item.Place)
		putText(record, "key", item.Key)
		putText(record, "attestation", item.Attestation)
		putText(record, "kind", item.AttestedBy)
	}
	return record
}

func putText(record map[string]any, key, value string) {
	if value != "" {
		record[key] = value
	}
}

func applyPlace(item map[string]any, place gaplocate.Place) {
	if place.File != "" {
		item["file"], item["line"] = place.File, int64(place.Line)
	}
	putText(item, "float", place.Float)
	putText(item, "number", place.Number)
	putText(item, "label", place.Label)
	if place.Index > 0 {
		item["table"], item["of"] = int64(place.Index), int64(place.Of)
	}
	putText(item, "caption", clip(place.Caption, colourCaptionLimit))
}

func optStr(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func str(value any) string {
	text, _ := value.(string)
	return text
}

func colourAttestations(doc *paperdoc.Document) map[string]string {
	if doc == nil {
		return nil
	}
	raw, _ := doc.Extra["colour_captions"].(map[string]any)
	if len(raw) == 0 {
		return nil
	}
	result := make(map[string]string, len(raw))
	for key, value := range raw {
		if text, ok := value.(string); ok {
			result[key] = text
		}
	}
	return result
}

func docLanguage(doc *paperdoc.Document) (tag, source, name string) {
	if doc == nil || doc.Language == nil {
		return "", "", ""
	}
	return str(doc.Language["tag"]), str(doc.Language["source"]), str(doc.Language["name"])
}

func gridLayout(grid *paperdoc.Grid) bool {
	return grid != nil && grid.Extra["layout"] == true
}

// documentRecord retains the original JSON shape for the figure and table schema readers.
type documentRecord struct {
	data      map[string]any
	landmarks *paperdoc.Document
}

// Typed callers can supply wire fields through Document.Extra. Bibliography reads the published
// projection, just as it does for callers that supplied the original record.
func (w *walk) landmarkDocument() *paperdoc.Document {
	if w.input.landmarks != nil {
		return w.input.landmarks
	}
	return paperdoc.FromMap(w.documentMap())
}

func (w *walk) documentMap() map[string]any {
	if w.input.data == nil && w.document != nil {
		w.input.data = w.document.Map()
	}
	return w.input.data
}

func tableHeaderSource(grid *paperdoc.Grid, w *walk) string {
	nodes, _ := w.documentMap()["nodes"].(map[string]any)
	return tablemodel.HeaderSourceFromRecord(w.root, grid.Map(), nodes)
}

func tablePresumedLayout(grid *paperdoc.Grid) (bool, error) {
	model, err := tablemodel.DecodeGrid(grid.Map())
	if err != nil {
		return false, fmt.Errorf("%w", err)
	}
	return tablemodel.PresumedLayout(model), nil
}

func figurePlan(w *walk) map[string]string {
	displayed, _ := figures.Plan(w.root, w.documentMap())
	return displayed
}

func figureIdentity(w *walk, span *paperdoc.Span) string {
	digest, _ := figures.Identity(w.documentMap(), span.Map())
	return digest
}
