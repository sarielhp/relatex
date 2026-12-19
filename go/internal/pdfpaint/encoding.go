package pdfpaint

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/sarielhp/relatex/internal/command"
)

// objects is qpdf's JSON object inventory, in the order qpdf writes it. Values are decoded
// when first read: most of an inventory is image streams no font check looks at.
type objects = *inventoryObjects

type qpdfObject struct {
	Value  json.RawMessage `json:"value"`
	Stream *qpdfStream     `json:"stream"`
}

type qpdfStream struct {
	Dict json.RawMessage `json:"dict"`
	Data *string         `json:"data"`
}

type inventoryObjects struct {
	keys    []string
	raw     map[string]json.RawMessage
	decoded map[string]qpdfObject
}

// Keys are the object references in qpdf's order.
func (o *inventoryObjects) Keys() []string { return o.keys }

// Get returns the lazily decoded qpdf object.
func (o *inventoryObjects) Get(key string) (qpdfObject, bool) {
	if value, ok := o.decoded[key]; ok {
		return value, true
	}
	raw, ok := o.raw[key]
	if !ok {
		return qpdfObject{}, false
	}
	var value qpdfObject
	if err := json.Unmarshal(raw, &value); err != nil {
		fail("%v", err)
	}
	o.decoded[key] = value
	return value, true
}

// mentions reports whether the object's JSON holds text, without decoding it.
func (o *inventoryObjects) mentions(key string, text []byte) bool {
	return bytes.Contains(o.raw[key], text)
}

// fontInventoryMeta holds the digests of a captured qpdf object inventory.
type fontInventoryMeta struct {
	pdfSHA256       string
	helperSHA256    string
	inventorySHA256 string
}

// fontInventory is PDFFontEncoding#capture_inventory: the ordinary PDF's objects, decoded
// by qpdf, with the identities of the PDF, the helper and the inventory.
func fontInventory(pdf, directory string) (fontInventoryMeta, objects) {
	if _, err := os.Lstat(directory); err == nil {
		fail("Font encoding output exists")
	}
	mkdir(directory)
	tool := command.Resolve("qpdf")
	if tool == "" {
		fail("PDF font encoding helper unavailable")
	}
	source, helper := command.FileDigest(pdf), command.FileDigest(tool)
	path := filepath.Join(directory, "ordinary.json")
	stage := runCommandAndReceipt(
		[]string{tool, "--json", "--json-stream-data=inline", "--decode-level=all", "--json-key=qpdf", pdf, path},
		directory, filepath.Join(directory, "qpdf.log"), filepath.Join(directory, "stage.json"), 60*time.Second)
	if !stage.hasExit || (stage.exit != 0 && stage.exit != 3) || stage.timeout {
		fail("PDF font encoding extraction failed")
	}
	inventory := readObjects(path)
	if source != command.FileDigest(pdf) || helper != command.FileDigest(tool) {
		fail("PDF font encoding source or helper changed")
	}
	return fontInventoryMeta{pdfSHA256: source, helperSHA256: helper, inventorySHA256: command.FileDigest(path)}, inventory
}

func mkdir(directory string) {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		fail("%v", err)
	}
}

// readObjects is JSON.parse(File.read(path)).fetch('qpdf').last, keeping the objects'
// order. A byte scanner finds each value's extent; values are decoded only when read.
func readObjects(path string) objects {
	data, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	if !json.Valid(data) {
		fail("Invalid qpdf JSON")
	}
	scan := &jsonScanner{data: data}
	var last *inventoryObjects
	found := false
	scan.members(func(key string, start, end int) {
		if key != "qpdf" {
			return
		}
		found = true
		inner := &jsonScanner{data: data[start:end]}
		inner.elements(func(start, end int) {
			last = objectsOf(inner.data[start:end])
		})
	})
	if !found {
		fail("key not found: \"qpdf\"")
	}
	if last == nil {
		fail("Invalid qpdf object inventory")
	}
	return last
}

func objectsOf(data []byte) *inventoryObjects {
	result := &inventoryObjects{raw: map[string]json.RawMessage{}, decoded: map[string]qpdfObject{}}
	scan := &jsonScanner{data: data}
	scan.skipSpace()
	if scan.at >= len(data) || data[scan.at] != '{' {
		return result
	}
	scan.members(func(key string, start, end int) {
		if _, seen := result.raw[key]; !seen {
			result.keys = append(result.keys, key)
		}
		result.raw[key] = data[start:end]
	})
	return result
}

// jsonScanner walks valid JSON (checked before) by byte: the extents of an object's
// members or an array's elements, without decoding them.
type jsonScanner struct {
	data []byte
	at   int
}

func (s *jsonScanner) skipSpace() {
	for s.at < len(s.data) && (s.data[s.at] == ' ' || s.data[s.at] == '\t' || s.data[s.at] == '\n' || s.data[s.at] == '\r') {
		s.at++
	}
}

// members calls visit with each key of the object at the cursor and its value's extent.
func (s *jsonScanner) members(visit func(key string, start, end int)) {
	s.skipSpace()
	s.at++ // {
	for {
		s.skipSpace()
		if s.data[s.at] == '}' {
			s.at++
			return
		}
		if s.data[s.at] == ',' {
			s.at++
			s.skipSpace()
		}
		keyStart := s.at
		s.skipString()
		var key string
		if err := json.Unmarshal(s.data[keyStart:s.at], &key); err != nil {
			fail("%v", err)
		}
		s.skipSpace()
		s.at++ // :
		s.skipSpace()
		start := s.at
		s.skipValue()
		visit(key, start, s.at)
	}
}

// elements calls visit with each element's extent of the array at the cursor.
func (s *jsonScanner) elements(visit func(start, end int)) {
	s.skipSpace()
	s.at++ // [
	for {
		s.skipSpace()
		if s.data[s.at] == ']' {
			s.at++
			return
		}
		if s.data[s.at] == ',' {
			s.at++
			s.skipSpace()
		}
		start := s.at
		s.skipValue()
		visit(start, s.at)
	}
}

func (s *jsonScanner) skipString() {
	s.at++ // opening quote
	for {
		next := bytes.IndexAny(s.data[s.at:], "\"\\")
		s.at += next
		if s.data[s.at] == '\\' {
			s.at += 2
			continue
		}
		s.at++
		return
	}
}

func (s *jsonScanner) skipValue() {
	depth := 0
	for {
		switch s.data[s.at] {
		case '"':
			s.skipString()
		case '{', '[':
			depth++
			s.at++
		case '}', ']':
			depth--
			s.at++
		case ',', ' ', '\t', '\n', '\r', ':':
			if depth == 0 {
				return
			}
			s.at++
		default:
			s.at++
		}
		if depth == 0 && s.at < len(s.data) && !continues(s.data[s.at-1]) {
			return
		}
		if s.at >= len(s.data) {
			return
		}
	}
}

// continues reports whether a scalar may go on after this byte (a number or literal).
func continues(previous byte) bool {
	return previous != '"' && previous != '}' && previous != ']'
}
