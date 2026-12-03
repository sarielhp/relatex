package pdfpaint

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
)

// Destination is a named PDF /XYZ point in the unrotated page's top-left coordinates in bp.
type Destination struct {
	Page int
	X, Y float64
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
	raw, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	document, _ := raw.(map[string]any)
	inventory, _ := document["qpdf"].([]any)
	if len(inventory) != 2 {
		return nil
	}
	objects, _ := inventory[1].(map[string]any)
	pages, _ := document["pages"].([]any)
	return destinationObjects(objects).named(pages, names)
}

type destinationObjects map[string]any

func (o destinationObjects) resolve(value any) any {
	ref, _ := value.(string)
	entry, _ := o["obj:"+ref].(map[string]any)
	if entry != nil {
		return entry["value"]
	}
	return value
}

func (o destinationObjects) dict(value any) map[string]any {
	dict, _ := o.resolve(value).(map[string]any)
	return dict
}

func (o destinationObjects) named(pages []any, names map[string]bool) map[string]Destination {
	pageNumbers := make(map[any]int, len(pages))
	for index, raw := range pages {
		row, _ := raw.(map[string]any)
		if ref, ok := row["object"].(string); ok {
			pageNumbers[ref] = index + 1
		}
	}
	trailer, _ := o["trailer"].(map[string]any)
	catalog := o.dict(o.dict(trailer["value"])["/Root"])
	tree := o.dict(catalog["/Names"])["/Dests"]
	found := map[string]any{}
	o.collectNames(tree, names, found, 0)
	result := map[string]Destination{}
	for name, value := range found {
		if dest, ok := o.point(value, pageNumbers); ok {
			result[name] = dest
		}
	}
	return result
}

func (o destinationObjects) collectNames(node any, wanted map[string]bool, found map[string]any, depth int) {
	if depth > 32 {
		return
	}
	dict := o.dict(node)
	items, _ := o.resolve(dict["/Names"]).([]any)
	for index := 0; index+1 < len(items); index += 2 {
		key, _ := items[index].(string)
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
	kids, _ := o.resolve(dict["/Kids"]).([]any)
	for _, child := range kids {
		o.collectNames(child, wanted, found, depth+1)
	}
}

func (o destinationObjects) point(value any, pages map[any]int) (Destination, bool) {
	if dict := o.dict(value); dict != nil {
		value = dict["/D"]
	}
	point, _ := o.resolve(value).([]any)
	if len(point) != 5 || point[1] != "/XYZ" {
		return Destination{}, false
	}
	ref, _ := point[0].(string)
	page := pages[ref]
	if page == 0 {
		return Destination{}, false
	}
	box := o.mediaBox(ref)
	if len(box) != 4 {
		return Destination{}, false
	}
	x, hasX := canonjson.AsNumber(point[2])
	y, hasY := canonjson.AsNumber(point[3])
	left, hasLeft := canonjson.AsNumber(box[0])
	top, hasTop := canonjson.AsNumber(box[3])
	return Destination{Page: page, X: x - left, Y: top - y}, hasX && hasY && hasLeft && hasTop
}

func (o destinationObjects) mediaBox(ref string) []any {
	seen := map[string]bool{}
	for ref != "" && !seen[ref] {
		seen[ref] = true
		page := o.dict(ref)
		if value := page["/MediaBox"]; value != nil {
			box, _ := o.resolve(value).([]any)
			return box
		}
		ref, _ = page["/Parent"].(string)
	}
	return nil
}
