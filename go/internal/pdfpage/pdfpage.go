// Package pdfpage reads the page records of a PDF through qpdf's JSON.
package pdfpage

import (
	"errors"
	"os/exec"
	"regexp"
	"strconv"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/overload"
)

// Reference is an indirect reference as qpdf writes it.
var Reference = regexp.MustCompile(`\A\d+ \d+ R\z`)

// Boxes are the names of a page's boxes in the file by TeX's.
var Boxes = map[string]string{"mediabox": "MediaBox", "cropbox": "CropBox", "bleedbox": "BleedBox", "trimbox": "TrimBox",
	"artbox": "ArtBox"}

// JSON is qpdf's JSON on stdout. qpdf exits 3 (warnings repaired, JSON written) for
// PDFs whose included figures duplicate a dictionary key; that output is as good as exit
// 0's, as the checker's PdfLinks reads it.
func JSON(tool, pdf string) ([]byte, bool) {
	cmd := overload.Command(tool, "--json=2", "--json-stream-data=none", pdf)
	cmd.Env = command.Environment(nil)
	out, err := cmd.Output()
	if err == nil {
		return out, true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 3 && len(out) > 0 {
		return out, true
	}
	return nil, false
}

// Objects are the objects of the file by their names in the JSON, "obj:3 0 R".
func Objects(document map[string]any) (map[string]any, error) {
	parts, _ := document["qpdf"].([]any)
	if len(parts) < 2 {
		return nil, errors.New("qpdf JSON: no objects")
	}
	objects, _ := parts[1].(map[string]any)
	if objects == nil {
		return nil, errors.New("qpdf JSON: objects are not an object")
	}
	return objects, nil
}

// Dict is a value as a dictionary, nil for another one.
func Dict(value any) map[string]any {
	dict, _ := value.(map[string]any)
	return dict
}

// Array is a value as an array, nil for another one.
func Array(value any) []any {
	list, _ := value.([]any)
	return list
}

// Number is a value as a number, 0 for another one.
func Number(value any) float64 {
	switch number := value.(type) {
	case float64:
		return number
	case string:
		parsed, _ := strconv.ParseFloat(number, 64)
		return parsed
	}
	return 0
}

// Inherited is an entry of a page, from its parents where it has none itself.
func Inherited(page map[string]any, key string, deref func(any) any) any {
	for node := page; node != nil; {
		if value := deref(node[key]); value != nil {
			return value
		}
		node = Dict(deref(node["/Parent"]))
	}
	return nil
}

// Rect is an array of four numbers, false for another one.
func Rect(values []any, deref func(any) any) ([4]float64, bool) {
	if len(values) != 4 {
		return [4]float64{}, false
	}
	var rect [4]float64
	for index, value := range values {
		rect[index] = Number(deref(value))
	}
	return rect, true
}
