package pdfpage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
)

// WholePaper is a picture's PDF whose page, drawn by another program, is not cut to a paper smaller than its crop box.
func WholePaper(data []byte, page int) []byte {
	if wide := Widened(data, page, "cropbox"); wide != nil {
		return wide
	}
	return data
}

// Widened is the PDF with a media box of the page that holds the page's other box, nil when it does so already or cannot be read.
func Widened(data []byte, page int, pagebox string) []byte {
	tool := command.Resolve("qpdf")
	if tool == "" {
		return nil
	}
	directory := command.Scratch("media-box-")
	path := func(name string) string { return filepath.Join(directory, name) }
	run := func(arguments ...string) bool {
		log := filepath.Join(directory, "qpdf.log")
		stage := command.Run(append([]string{tool}, arguments...), directory, log, 60*time.Second, nil)
		exit, ended := canonjson.AsNumber(stage["exit"])
		return ended && (exit == 0 || exit == 3)
	}
	if os.WriteFile(path("source.pdf"), data, 0o644) != nil {
		return nil
	}
	// qpdf drops the update of an object that stands in a stream of objects.
	if !run("--object-streams=disable", "source.pdf", "plain.pdf") {
		return nil
	}
	document, read := JSON(tool, path("plain.pdf"))
	if !read {
		return nil
	}
	patch := mediaBoxPatch(document, page, pagebox)
	if patch == nil || os.WriteFile(path("patch.json"), patch, 0o644) != nil || !run("plain.pdf", "--update-from-json=patch.json", "wide.pdf") {
		return nil
	}
	result, err := os.ReadFile(path("wide.pdf"))
	if err != nil {
		return nil
	}
	return result
}

// mediaBoxPatch is the change of the page's record for qpdf, nil when there is nothing to change.
func mediaBoxPatch(data []byte, number int, pagebox string) []byte {
	var document map[string]any
	if json.Unmarshal(data, &document) != nil {
		return nil
	}
	objects, err := Objects(document)
	if err != nil {
		return nil
	}
	deref := func(value any) any {
		if ref, isRef := value.(string); isRef && Reference.MatchString(ref) {
			return Dict(objects["obj:"+ref])["value"]
		}
		return value
	}
	for _, raw := range Array(document["pages"]) {
		if int(Number(Dict(raw)["pageposfrom1"])) != number {
			continue
		}
		ref, _ := Dict(raw)["object"].(string)
		page := Dict(deref(ref))
		media, hasMedia := Rect(Array(Inherited(page, "/MediaBox", deref)), deref)
		box, hasBox := Rect(Array(Inherited(page, "/"+Boxes[pagebox], deref)), deref)
		// The corners of a box may be written in any order.
		media[0], media[1], media[2], media[3] = min(media[0], media[2]), min(media[1], media[3]), max(media[0], media[2]), max(media[1], media[3])
		wide := [4]float64{min(media[0], box[0], box[2]), min(media[1], box[1], box[3]), max(media[2], box[0], box[2]), max(media[3], box[1], box[3])}
		if !hasMedia || !hasBox || wide == media {
			return nil
		}
		page["/MediaBox"] = slices.Clone(wide[:])
		header := map[string]any{"jsonversion": 2, "pushedinheritedpageresources": false, "calledgetallpages": false}
		patch, err := json.Marshal(map[string]any{"qpdf": []any{header, map[string]any{"obj:" + ref: map[string]any{"value": page}}}})
		if err != nil {
			return nil
		}
		return patch
	}
	return nil
}
