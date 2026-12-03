package stream

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// order is StreamExtensions::ORDER: extensions must be declared in this order.
var order = []string{"notes-0.1", "graphics-0.1", "graphics-0.2", "tables-0.1", "tables-0.2", "page-totals-0.1",
	"external-math-0.1", "text-style-0.1", "lists-0.1", "citations-0.1", "external-links-0.1", "printed-0.1", "roles-0.1"}

// externalOnly are the extensions only the external adapter may declare.
var externalOnly = []string{"external-math-0.1", "text-style-0.1", "lists-0.1", "citations-0.1", "external-links-0.1", "printed-0.1", "roles-0.1"}

// extensions returns the declared list after checking its protocol, adapter and order.
func extensions(header map[string]any) ([]any, bool) {
	declared, present := header["extensions"]
	if !present {
		return nil, true
	}
	names, ok := declared.([]any)
	if !ok || len(names) == 0 {
		return names, ok
	}
	if header["protocol"] != "0.6" || (header["adapter"] != "bridge" && header["adapter"] != "external") {
		return nil, false
	}
	if slices.Contains(names, "graphics-0.1") && slices.Contains(names, "graphics-0.2") {
		return nil, false
	}
	previous := -1
	for _, entry := range names {
		name, isString := entry.(string)
		position := slices.Index(order, name)
		if !isString || position <= previous || (header["adapter"] != "external" && slices.Contains(externalOnly, name)) {
			return nil, false
		}
		previous = position
	}
	return names, true
}

// ValidExtensions reports whether the adapter can declare the header's extensions.
func ValidExtensions(header map[string]any) bool {
	_, ok := extensions(header)
	return ok
}

// Enabled reports whether a valid header declares the named extension.
func Enabled(header map[string]any, extension string) bool {
	names, ok := extensions(header)
	return ok && slices.Contains(names, any(extension))
}

// Retained reports whether the adapter supports retained observer records.
func Retained(header map[string]any) bool {
	return header["adapter"] == "bridge" || (header["adapter"] == "external" && Enabled(header, "external-math-0.1"))
}

var typedExtensionGates = map[[2]string][2]string{
	{"role", "fact"}:              {"roles-0.1", "Role evidence without declared extension"},
	{"formula", "composition"}:    {"external-math-0.1", "External math without its retained-observer extension"},
	{"formula", "layout_only"}:    {"external-math-0.1", "External math without its retained-observer extension"},
	{"page", "total"}:             {"page-totals-0.1", "Document page evidence without declared extension"},
	{"page", "total_unsupported"}: {"page-totals-0.1", "Document page evidence without declared extension"},
}

func (s *Stream) validateAdapter(record map[string]any) {
	header := s.Header()
	kind := fmt.Sprint(fetchField(record, "kind"))
	validateNoteAdapter(header, record, kind)
	validateGraphicAdapter(header, record)
	validateExternalLinkAdapter(header, record)
	validateTableAdapter(header, record)
	validateTextStyleAdapter(header, record)
	bridge := Retained(header)
	validateMathProvenance(header, record, kind, bridge)
	if gate, ok := typedExtensionGates[[2]string{kind, fmt.Sprint(record["type"])}]; ok && !Enabled(header, gate[0]) {
		stagefail.Fail("%s", gate[1])
	}
	protocol := fmt.Sprint(fetchField(header, "protocol"))
	reading := bridge && slices.Contains([]string{"0.3", "0.4", "0.5", "0.6"}, protocol)
	if kind == "symbol_candidate" && !(bridge && slices.Contains([]string{"0.4", "0.5", "0.6"}, protocol)) {
		stagefail.Fail("Symbol event without protocol 0.4 bridge adapter")
	}
	if slices.Contains([]string{"flow_candidate", "flow_occurrence", "reference"}, kind) && !reading {
		stagefail.Fail("Reading event without protocol 0.3 bridge adapter")
	}
	validateMathBridge(record, kind, bridge, reading)
	if reading && kind == "label" {
		requireLabelFields(record, protocol)
	}
	if reading && kind == "context" && protocol == "0.6" {
		requireReadingFields(record, "parent")
	}
}

func requireReadingFields(record map[string]any, fields ...string) {
	for _, field := range fields {
		if _, ok := record[field]; !ok {
			stagefail.Fail("Missing reading adapter fields")
		}
	}
}
