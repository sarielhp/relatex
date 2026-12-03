package bundle

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

type bundlePayload struct {
	document, layout, sourceMap field[object]
	losses                      field[[]any]
	capabilities                field[object]
}

func payloadFromRecord(m object) bundlePayload {
	return bundlePayload{document: readField[object](m, "document"), layout: readField[object](m, "layout"),
		sourceMap: readField[object](m, "source_map"), losses: readField[[]any](m, "losses"),
		capabilities: readField[object](m, "capabilities")}
}

func (p bundlePayload) defaults() bundlePayload {
	p.document.requireValue()
	if !p.losses.present {
		p.losses.set([]any{})
	}
	if !p.capabilities.present {
		p.capabilities.set(object{})
	}
	return p
}

type payloadPart struct {
	key   string
	value any
}

func (p bundlePayload) parts() [5]payloadPart {
	return [5]payloadPart{{"document", p.document.raw}, {"layout", p.layout.raw}, {"source_map", p.sourceMap.raw},
		{"losses", p.losses.raw}, {"capabilities", p.capabilities.raw}}
}

func (p bundlePayload) record() object {
	m := make(object, 5)
	for _, part := range p.parts() {
		m[part.key] = part.value
	}
	return m
}

func (p bundlePayload) envelope() []byte {
	parts := p.parts()
	slices.SortFunc(parts[:], func(a, b payloadPart) int { return cmp.Compare(a.key, b.key) })
	hashes := make(map[string]string, len(parts))
	envelope := []byte(`{"payload":{`)
	for index, part := range parts {
		if index > 0 {
			envelope = append(envelope, ',')
		}
		envelope = append(envelope, marshal(part.key)...)
		envelope = append(envelope, ':')
		data := marshal(part.value)
		hashes[part.key] = hexSum(data)
		envelope = append(envelope, data...)
	}
	envelope = append(envelope, `},"schema_version":`...)
	envelope = append(envelope, marshal(Version)...)
	envelope = append(envelope, `,"sha256":`...)
	envelope = append(envelope, marshal(canonjson.StringMap(hashes))...)
	return append(envelope, '}')
}

func decodePayload(resourceRoot string, data []byte, directory string) bundlePayload {
	value, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		panic(bundleError{err})
	}
	root := asMap(value)
	version := fetch(root, "schema_version")
	if version == "paper-0.1" || version == "paper-0.2" {
		paperdoc.Validate(root, resourceRoot)
		return payloadFromRecord(object{"document": root}).defaults()
	}
	if version != Version && !slices.Contains(inlineVersions, version) {
		fail("Unsupported bundle schema version")
	}
	record, hashes := fetchMap(root, "payload"), fetchMap(root, "sha256")
	if !sameKeys(record, Fields) || !sameKeys(hashes, Fields) {
		fail("Bundle payload fields differ")
	}
	p := payloadFromRecord(record)
	for _, part := range p.parts() {
		if hexSum(marshal(part.value)) != fetch(hashes, part.key) {
			fail("Bundle content hash differs: %s", part.key)
		}
	}
	paperdoc.Validate(p.document.required(), resourceRoot)
	if layout, _ := p.layout.typed(); layout != nil {
		if version != Version {
			p.layout.set(asMap(expandLayout(layout)))
			return p
		}
		p.layout.set(attachLayout(layoutFromRecord(layout), directory).record())
	}
	return p
}

type storageReceipt struct {
	sha256               string
	bytes, expandedBytes int64
}

func (s storageReceipt) record() object {
	return object{"sha256": s.sha256, "bytes": s.bytes, "expanded_bytes": s.expandedBytes}
}
