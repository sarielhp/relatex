package paintmodel

import (
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

type textProof struct {
	pdfSHA256 string
	pages     jsonNumber
	inks      []string
}

// A proof can record an integer larger than int64. The document's count can be
// any JSON number, and the original equality treats 1 and 1.0 alike.
type jsonNumber struct {
	number float64
	big    canonjson.Integer
	valid  bool
}

func numberFromJSON(value any) jsonNumber {
	if big, ok := value.(canonjson.Integer); ok {
		return jsonNumber{big: big, valid: true}
	}
	number, ok := canonjson.AsNumber(value)
	return jsonNumber{number: number, valid: ok}
}

func (p jsonNumber) equal(other jsonNumber) bool {
	return p.valid && other.valid && p.big == other.big && p.number == other.number
}

// PDFMedia reports whether the document keeps a PDF original of a media asset.
func PDFMedia(document map[string]any) bool {
	assets, _ := document["assets"].(map[string]any)
	items, _ := assets["items"].(map[string]any)
	for _, value := range items {
		asset, _ := value.(map[string]any)
		representations, _ := asset["representations"].(map[string]any)
		original, _ := representations["original"].(map[string]any)
		if asset["schema_version"] == mediamodel.MediaVersion && original["mime_type"] == "application/pdf" {
			return true
		}
	}
	return false
}

// SpanColors returns the distinct fill colors of the document's text spans and formulas, sorted.
func SpanColors(document map[string]any) ([]string, error) {
	var read recordReader
	nodes := readRecord(&read, document, "nodes")
	seen := map[string]bool{}
	for _, raw := range nodes {
		node := recordValue(&read, raw)
		content, _ := node["content"].([]any)
		if read.err != nil {
			return nil, read.err
		}
		addMathColors(seen, node)
		err := inline.WalkDeep(content, func(span map[string]any) {
			if color, ok := span["color"].(string); ok && span["type"] != "rule" {
				seen[color] = true
			}
		})
		if err != nil {
			return nil, err
		}
	}
	if read.err != nil {
		return nil, read.err
	}
	list := make([]string, 0, len(seen))
	for color := range seen {
		list = append(list, color)
	}
	slices.Sort(list)
	return list, nil
}

// addMathColors adds the colours of a formula's parts; black is the text paint itself.
func addMathColors(seen map[string]bool, node map[string]any) {
	parts, _ := node["math_colors"].([]any)
	for _, value := range parts {
		part, _ := value.(map[string]any)
		if color, ok := part["color"].(string); ok && color != "#000000" {
			seen[color] = true
		}
	}
}

// ValidateText checks the native text paint proof against the document it belongs to.
func ValidateText(document map[string]any) error {
	raw := document["text_paint"]
	if !truthy(raw) {
		return nil
	}
	proof, err := decodeTextProof(raw, PDFMedia(document))
	if err != nil {
		return err
	}
	colors, err := SpanColors(document)
	if err != nil {
		return err
	}
	for _, color := range colors {
		if !slices.Contains(proof.inks, color) {
			return refusal("Text color is not painted natively: %s", color)
		}
	}
	binding, err := readTextBinding(document, proof.pdfSHA256)
	if err != nil {
		return err
	}
	return validateTextBinding(binding, proof)
}

type textBinding struct {
	totals []pageTotal
}

func readTextBinding(document map[string]any, pdfSHA256 string) (textBinding, error) {
	for _, key := range []string{"fonts", "table_paint"} {
		if other := document[key]; truthy(other) {
			var read recordReader
			sha := read.field(recordValue(&read, other), "pdf_sha256")
			if read.err != nil {
				return textBinding{}, read.err
			}
			if truthy(sha) && sha != pdfSHA256 {
				return textBinding{}, refusal("Text paint belongs to another PDF")
			}
		}
	}
	totals, err := readPageTotals(document)
	if err != nil {
		return textBinding{}, err
	}
	return textBinding{totals: totals}, nil
}

func decodeTextProof(raw any, pdfMedia bool) (textProof, error) {
	invalid := refusal("Invalid native text paint proof")
	record, ok := raw.(map[string]any)
	if !ok {
		return textProof{}, invalid
	}
	fields := textFields
	if record["schema_version"] == TextVersion {
		if record["group_profile"] != MediaGroupProfile || !pdfMedia {
			return textProof{}, refusal("Text paint media profile requires retained PDF media")
		}
		fields = append(slices.Clone(fields), "schema_version", "group_profile")
	}
	inks, err := readTextInks(record)
	if err != nil {
		return textProof{}, err
	}
	for _, key := range []string{"inks", "canvas", "backdrops"} {
		if _, present := record[key]; present {
			fields = append(slices.Clone(fields), key)
		}
	}
	if !sameKeys(record, fields) || record["status"] != "native_text_paint_verified" || record["color"] != Color ||
		!positiveCount(record["pages"]) || !positiveCount(record["glyphs"]) {
		return textProof{}, invalid
	}
	var pdfSHA256 string
	for _, key := range []string{"pdf_sha256", "helper_sha256", "trace_sha256"} {
		sha, ok := record[key].(string)
		if !ok || !isDigest(sha) {
			return textProof{}, invalid
		}
		if key == "pdf_sha256" {
			pdfSHA256 = sha
		}
	}
	return textProof{pdfSHA256: pdfSHA256, pages: numberFromJSON(record["pages"]), inks: inks}, nil
}

func positiveCount(value any) bool {
	if big, ok := value.(canonjson.Integer); ok && big == "" {
		return false
	}
	return canonjson.PositiveInt(value)
}

func readTextInks(record map[string]any) ([]string, error) {
	invalid := refusal("Invalid native text paint proof")
	if canvas, present := record["canvas"]; present {
		color, ok := canvas.(string)
		if !ok || !validCanvasColor(color) {
			return nil, invalid
		}
	}
	if backdrops, present := record["backdrops"]; present && !validRawBackdrops(backdrops) {
		return nil, invalid
	}
	raw, present := record["inks"]
	if !present {
		return nil, nil
	}
	inks, ok := decodeInks(raw)
	if !ok || !validInks(inks) {
		return nil, invalid
	}
	return inks, nil
}

func validateTextBinding(binding textBinding, proof textProof) error {
	for _, total := range binding.totals {
		if total.pdfSHA256 != proof.pdfSHA256 || !total.count.equal(proof.pages) {
			return refusal("Text paint and physical page totals differ")
		}
	}
	return nil
}

type pageTotal struct {
	pdfSHA256 string
	count     jsonNumber
	countErr  error
	digestErr error
}

func readPageTotals(document map[string]any) ([]pageTotal, error) {
	var read recordReader
	nodes := readRecord(&read, document, "nodes")
	totals := []pageTotal{}
	for _, raw := range nodes {
		node := recordValue(&read, raw)
		if node["type"] == "document_page_total" {
			sha, _ := node["pdf_sha256"].(string)
			total := pageTotal{pdfSHA256: sha, count: numberFromJSON(node["count"])}
			if _, present := node["pdf_sha256"]; !present {
				total.digestErr = missingKey("pdf_sha256")
			}
			if value, present := node["count"]; !present {
				total.countErr = missingKey("count")
			} else if !total.count.valid || total.count.big != "" {
				total.countErr = refusal("comparison of int64 with %T failed", value)
			}
			totals = append(totals, total)
		}
	}
	return totals, read.err
}

func (p pageTotal) includes(page int64) (bool, error) {
	return !(p.count.number < float64(page)), p.countErr
}
func decodeInks(value any) ([]string, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, item := range list {
		text, isString := item.(string)
		if !isString {
			return nil, false
		}
		out[i] = text
	}
	return out, true
}

func validRawBackdrops(value any) bool {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return false
	}
	backdrops := make([]Backdrop, len(list))
	for i, item := range list {
		var read recordReader
		entry := recordValue(&read, item)
		if read.err != nil || len(entry) != 3 {
			return false
		}
		ink, ok1 := entry["ink"].(string)
		fill, ok2 := entry["fill"].(string)
		text, ok3 := entry["text"].(string)
		if !ok1 || !ok2 || !ok3 {
			return false
		}
		backdrops[i] = Backdrop{Ink: ink, Fill: fill, Text: text}
	}
	return validBackdrops(backdrops)
}
