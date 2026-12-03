package bundle

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

// htmlEscape is CGI.escapeHTML.
var htmlEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

// toS is Ruby's to_s on a JSON number or string.
func toS(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return string(marshal(value))
}

// difference is Ruby's a - b on JSON numbers: Integer when both are, else Float.
func difference(left, right any) any {
	a, aInt := left.(int64)
	b, bInt := right.(int64)
	if aInt && bInt {
		return a - b
	}
	x, okLeft := numberOf(left)
	y, okRight := numberOf(right)
	if !okLeft || !okRight {
		fail("undefined method '-' for %T", left)
	}
	return x - y
}

// WriteLayoutHTML is LayoutHTML.write: layout.html (the page graphics with a button per
// word), viewer.js and viewer-data.js. root is the repository root, where source_viewer.js is read.
func WriteLayoutHTML(layout, sourceMap map[string]any, directory, root string) {
	record, source := layoutFromRecord(layout), sourceFromRecord(sourceMap)
	var selections map[string]object
	if sourceMap != nil {
		selections = sourceMapValue(sourcemap.Membership(sourceMap))
	}
	var pages strings.Builder
	for _, value := range record.pages.required() {
		page := pageFromRecord(asMap(value))
		graphics := decodeSVG(page.svg.required())
		mediamodel.ValidateSVG(graphics)
		uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(graphics)
		var words strings.Builder
		for _, entry := range pageWords(page, source, selections) {
			words.WriteString(wordButton(entry.word, entry.selected.origins.requireValue(), entry.selected.id.required()))
		}
		pages.WriteString(`<section class="page" aria-label="Page ` + toS(page.number.requireValue()) + `" style="width:` +
			toS(page.width.requireValue()) + "pt;height:" + toS(page.height.requireValue()) + `pt">` +
			`<img alt="Original page graphics" src="` + uri + `"/>` + words.String() + "</section>")
	}
	html := `<!doctype html><html lang="en"><meta charset="utf-8">` +
		`<meta http-equiv="Content-Security-Policy" content="default-src &#39;none&#39;; img-src data:; ` +
		`style-src &#39;unsafe-inline&#39;; script-src &#39;self&#39;">` +
		`<title>Source synchronization</title><style>body{background:#ddd}.page{position:relative;background:white;margin:1em auto}` +
		`.page img{width:100%;height:100%}.word{position:absolute;border:0;padding:0;background:transparent;cursor:pointer}` +
		`.word:focus,.word:hover{background:#ff04;outline:1px solid blue}` +
		`.word.selected{background:#ff06;outline:1px solid #369}` +
		`#source-panel{position:sticky;top:0;background:white;z-index:1;padding:.5em}` +
		`#source-selection{white-space:pre-wrap}#source-text{max-height:14em;overflow:auto;text-align:left}</style>` +
		`<aside id="source-panel"><div id="source-selection" role="status">Select a rendered word or a source range.</div>` +
		sourceForm() + `<details><summary>Source snapshot</summary><pre id="source-text"></pre></details></aside>` + pages.String() +
		`<script src="viewer-data.js"></script><script src="viewer.js"></script></html>`
	check(os.WriteFile(filepath.Join(directory, "layout.html"), []byte(html), 0o644))
	script, err := os.ReadFile(filepath.Join(root, "lib", "relatex", "source_viewer.js"))
	check(err)
	check(os.WriteFile(filepath.Join(directory, "viewer.js"), script, 0o644))
	check(os.WriteFile(filepath.Join(directory, "viewer-data.js"), viewerData(record, source), 0o644))
}

func viewerData(layout layoutRecord, source sourceRecord) []byte {
	if source.base == nil {
		source = viewerSource(layout)
	}
	data := viewerRecord{words: sourceMapValue(sourcemap.Selection(source.base)),
		sources: source.sources, index: source.index}
	if !data.index.present {
		data.index.set(sourceMapValue(sourcemap.Index(source.base)))
	}
	return append(append([]byte("window.RelatexData="), marshal(data.record())...), ";\n"...)
}

type pageWord struct{ word, selected wordRecord }

// A source map 2 has its own positioned words. Older maps bind to the layout's words.
func pageWords(page pageRecord, source sourceRecord, selections map[string]object) []pageWord {
	result := []pageWord{}
	number := page.number.requireValue()
	if source.version.raw == sourcemap.Schema {
		for _, value := range source.words.required() {
			word := wordFromRecord(asMap(value))
			if !equalValues(word.page.requireValue(), number) {
				continue
			}
			selected := selectedWord(word, selections, word)
			result = append(result, pageWord{word, selected})
		}
		return result
	}
	for _, value := range page.words.required() {
		word := wordFromRecord(asMap(value))
		selected := selectedWord(word, selections, word.withoutOrigins())
		result = append(result, pageWord{word, selected})
	}
	return result
}

func selectedWord(word wordRecord, selections map[string]object, fallback wordRecord) wordRecord {
	if m, found := selections[word.id.required()]; found {
		return wordFromRecord(m)
	}
	return fallback
}

func sourceForm() string {
	fields := []struct{ name, label string }{{"line", "Line"}, {"column", "Column"}, {"end_line", "End line"}, {"end_column", "End column"}}
	inputs := []string{}
	for _, field := range fields {
		value := ""
		if field.name == "line" {
			value = ` value="1" required`
		}
		inputs = append(inputs, "<label>"+field.label+` <input id="source-`+field.name+`" type="number" min="1"`+value+"/></label>")
	}
	return `<form id="source-form"><label>File <select id="source-file"></select></label> ` + strings.Join(inputs, " ") +
		` <button type="submit">Find words</button></form>`
}

func wordButton(word wordRecord, origins any, selectionID string) string {
	text := htmlEscape.Replace(word.text.required())
	var buttons strings.Builder
	for _, value := range word.boxes.required() {
		box := asList(value)
		css := "left:" + toS(box[0]) + "pt;top:" + toS(box[1]) + "pt;width:" + toS(difference(box[2], box[0])) +
			"pt;height:" + toS(difference(box[3], box[1])) + "pt"
		buttons.WriteString(`<button class="word" data-word="` + htmlEscape.Replace(selectionID) + `" data-fragment="` +
			htmlEscape.Replace(word.id.required()) + `" data-origins="` + htmlEscape.Replace(string(marshal(origins))) +
			`" style="` + css + `" aria-label="` + text + `" title="` + text + `"></button>`)
	}
	return buttons.String()
}
