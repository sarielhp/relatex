package pdfpaint

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
)

// Destination is a named PDF /XYZ point in the unrotated page's top-left coordinates in bp.
type Destination struct {
	Page int
	X, Y float64
}

type qpdfDocumentJSON struct {
	Pages []qpdfPageEntry   `json:"pages"`
	QPDF  []json.RawMessage `json:"qpdf"`
}

type qpdfPageEntry struct {
	Object string `json:"object"`
}

type qpdfObjectEntry struct {
	Value json.RawMessage `json:"value"`
}

type qpdfTrailerValue struct {
	Root string `json:"/Root"`
}

type qpdfCatalogValue struct {
	Names struct {
		Dests json.RawMessage `json:"/Dests"`
	} `json:"/Names"`
}

type qpdfNameTreeNode struct {
	Names json.RawMessage `json:"/Names"`
	Kids  json.RawMessage `json:"/Kids"`
}

type qpdfDestDict struct {
	D json.RawMessage `json:"/D"`
}

type qpdfPageDict struct {
	MediaBox json.RawMessage `json:"/MediaBox"`
	Parent   string          `json:"/Parent"`
}

// NamedDestinations reads the requested hyperref names from the PDF name tree. Names with
// multiple definitions, missing coordinates, or unknown page boxes are left out.
func NamedDestinations(pdf string, names map[string]bool) map[string]Destination {
	tool := command.Resolve("qpdf")
	if tool == "" || len(names) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, tool, "--json=2", "--json-key=pages", "--json-key=qpdf", "--json-stream-data=none", pdf).Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 3) {
		return nil
	}
	var doc qpdfDocumentJSON
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.QPDF) != 2 {
		return nil
	}
	var objects map[string]json.RawMessage
	if err := json.Unmarshal(doc.QPDF[1], &objects); err != nil {
		return nil
	}
	return destinationObjects(objects).named(doc.Pages, names)
}

type destinationObjects map[string]json.RawMessage

func (o destinationObjects) resolve(raw json.RawMessage) json.RawMessage {
	var ref string
	if err := json.Unmarshal(raw, &ref); err != nil {
		return raw
	}
	rawEntry, ok := o["obj:"+ref]
	if !ok {
		return raw
	}
	var entry qpdfObjectEntry
	if err := json.Unmarshal(rawEntry, &entry); err != nil {
		return raw
	}
	return entry.Value
}

func (o destinationObjects) decodeRef(ref string, dst any) bool {
	if ref == "" {
		return false
	}
	rawEntry, ok := o["obj:"+ref]
	if !ok {
		return false
	}
	var entry qpdfObjectEntry
	if err := json.Unmarshal(rawEntry, &entry); err != nil || len(entry.Value) == 0 {
		return false
	}
	return json.Unmarshal(entry.Value, dst) == nil
}

func (o destinationObjects) decode(raw json.RawMessage, dst any) bool {
	resolved := o.resolve(raw)
	if len(resolved) == 0 {
		return false
	}
	return json.Unmarshal(resolved, dst) == nil
}

func (o destinationObjects) named(pages []qpdfPageEntry, names map[string]bool) map[string]Destination {
	pageNumbers := make(map[string]int, len(pages))
	for index, row := range pages {
		if row.Object != "" {
			pageNumbers[row.Object] = index + 1
		}
	}
	var trailerEntry qpdfObjectEntry
	if err := json.Unmarshal(o["trailer"], &trailerEntry); err != nil {
		return map[string]Destination{}
	}
	var trailer qpdfTrailerValue
	if err := json.Unmarshal(trailerEntry.Value, &trailer); err != nil {
		return map[string]Destination{}
	}
	var catalog qpdfCatalogValue
	if !o.decodeRef(trailer.Root, &catalog) {
		return map[string]Destination{}
	}
	found := map[string]json.RawMessage{}
	o.collectNames(catalog.Names.Dests, names, found, 0)
	result := map[string]Destination{}
	for name, value := range found {
		if dest, ok := o.point(value, pageNumbers); ok {
			result[name] = dest
		}
	}
	return result
}

func (o destinationObjects) collectNames(node json.RawMessage, wanted map[string]bool, found map[string]json.RawMessage, depth int) {
	if depth > 32 {
		return
	}
	var tree qpdfNameTreeNode
	if !o.decode(node, &tree) {
		return
	}
	var items []json.RawMessage
	if o.decode(tree.Names, &items) {
		for index := 0; index+1 < len(items); index += 2 {
			var key string
			if err := json.Unmarshal(items[index], &key); err != nil {
				continue
			}
			name, unicode := strings.CutPrefix(key, "u:")
			if !unicode || !wanted[name] {
				continue
			}
			value := items[index+1]
			if _, duplicate := found[name]; duplicate {
				value = nil
			}
			found[name] = value
		}
	}
	var kids []json.RawMessage
	if o.decode(tree.Kids, &kids) {
		for _, child := range kids {
			o.collectNames(child, wanted, found, depth+1)
		}
	}
}

func (o destinationObjects) point(value json.RawMessage, pages map[string]int) (Destination, bool) {
	var dict qpdfDestDict
	if o.decode(value, &dict) && len(dict.D) > 0 {
		value = dict.D
	}
	var point []json.RawMessage
	if !o.decode(value, &point) || len(point) != 5 {
		return Destination{}, false
	}
	var mode string
	if err := json.Unmarshal(point[1], &mode); err != nil || mode != "/XYZ" {
		return Destination{}, false
	}
	var ref string
	if err := json.Unmarshal(point[0], &ref); err != nil {
		return Destination{}, false
	}
	page := pages[ref]
	if page == 0 {
		return Destination{}, false
	}
	box := o.mediaBox(ref)
	if len(box) != 4 {
		return Destination{}, false
	}
	x, hasX := parseJSONNumber(point[2])
	y, hasY := parseJSONNumber(point[3])
	left, hasLeft := parseJSONNumber(box[0])
	top, hasTop := parseJSONNumber(box[3])
	return Destination{Page: page, X: x - left, Y: top - y}, hasX && hasY && hasLeft && hasTop
}

func (o destinationObjects) mediaBox(ref string) []json.RawMessage {
	seen := map[string]bool{}
	for ref != "" && !seen[ref] {
		seen[ref] = true
		var page qpdfPageDict
		if !o.decodeRef(ref, &page) {
			return nil
		}
		if len(page.MediaBox) > 0 && string(page.MediaBox) != "null" {
			var box []json.RawMessage
			if o.decode(page.MediaBox, &box) {
				return box
			}
			return nil
		}
		ref = page.Parent
	}
	return nil
}

func parseJSONNumber(raw json.RawMessage) (float64, bool) {
	var num json.Number
	if err := json.Unmarshal(raw, &num); err != nil || num == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(string(num), 64)
	return value, err == nil
}
