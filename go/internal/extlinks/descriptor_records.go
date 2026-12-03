package extlinks

import (
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

type nativeDescriptor struct {
	id                   string
	href, text, mathNode any
	loc                  locationRecord
	isMath               bool
}

func (d nativeDescriptor) record() map[string]any {
	if d.isMath {
		return map[string]any{"id": d.id, "href": copyDescriptorValue(d.href), "text": d.text, "math_node": copyDescriptorValue(d.mathNode)}
	}
	record := d.loc.record(false)
	record["id"], record["href"], record["text"], record["start"] = d.id, copyDescriptorValue(d.href), copyDescriptorValue(d.text), int64(0)
	return record
}

// NativeDescriptors is the front matter compatibility adapter for executed link uses.
func NativeDescriptors(root string, document map[string]any, presentation bool) []map[string]any {
	records, err := readNativeDescriptors(root, document, presentation)
	if err != nil {
		panic(err)
	}
	return descriptorRecords(records)
}

func readNativeDescriptors(root string, document map[string]any, presentation bool) (_ []nativeDescriptor, err error) {
	defer recoverRecord(&err)
	graph, ok := document["external_links"].(map[string]any)
	result := []nativeDescriptor{}
	if !ok {
		return result, nil
	}
	for _, entry := range readLocations(root, document, presentation) {
		span := requireObj(entry.value)
		_, linked := span[Field]
		if linked {
			result = append(result, describeNative(document, graph, entry, span))
		}
	}
	return result, nil
}

func descriptorRecords(records []nativeDescriptor) []map[string]any {
	result := make([]map[string]any, len(records))
	for i, record := range records {
		result[i] = record.record()
	}
	return result
}

func describeNative(document, graph map[string]any, loc locationRecord, span map[string]any) nativeDescriptor {
	id := getField(span, Field)
	href := getField(requireObj(fetchKey(getObj(graph, "items"), id)), "href")
	digest, err := canonjson.Digest(map[string]any{"link": id, "location": loc.record(true)})
	if err != nil {
		stagefail.Fail("%v", err)
	}
	d := nativeDescriptor{id: "n-" + digest, href: href, loc: loc, text: ""}
	switch span["type"] {
	case "math":
		d.mathNode = getField(span, "node")
		node := requireObj(fetchKey(getObj(document, "nodes"), d.mathNode))
		d.text, d.isMath = MathText(getStr(node, "mathml")), true
	case "image":
	default:
		d.text = getField(span, "text")
	}
	return d
}

// Descriptors is the HTML compatibility adapter for source and executed links, in that order.
func Descriptors(root string, document map[string]any, presentation bool) []map[string]any {
	records, err := ReadDescriptors(root, document, presentation)
	if err != nil {
		panic(err)
	}
	return records
}

// ReadDescriptors returns the descriptor records used by an output and any schema refusal.
func ReadDescriptors(root string, document map[string]any, presentation bool) (_ []map[string]any, err error) {
	defer recoverRecord(&err)
	result := []map[string]any{}
	if front, ok := document["frontmatter"].(map[string]any); ok {
		listed, _ := front["links"].([]any)
		for _, link := range listed {
			result = append(result, copyDescriptorRecord(requireObj(link)))
		}
	}
	native, err := readNativeDescriptors(root, document, presentation)
	if err != nil {
		return nil, err
	}
	for _, record := range native {
		result = append(result, record.record())
	}
	return result, nil
}

// AnchoredRecords retains math and image anchors and text links with nonblank text (decision 135).
func AnchoredRecords(document map[string]any, descriptors []map[string]any) (_ []map[string]any, err error) {
	defer recoverRecord(&err)
	result := []map[string]any{}
	for _, link := range descriptors {
		if _, inBlock := link["block"]; inBlock && Resolve(document, link)["type"] == "text" && BlankText(ojson.ToS(link["text"])) {
			continue
		}
		result = append(result, link)
	}
	return result, nil
}

func copyDescriptorRecord(record map[string]any) map[string]any {
	record = maps.Clone(record)
	for key, value := range record {
		record[key] = copyDescriptorValue(value)
	}
	return record
}

func copyDescriptorValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return copyDescriptorRecord(v)
	case []any:
		items := slices.Clone(v)
		for i := range items {
			items[i] = copyDescriptorValue(items[i])
		}
		return items
	}
	return value
}
