package browser

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// The page inventories: PaperTextStyleBrowser, PaperCitationBrowser and
// PaperFrontmatterBrowser's INVENTORY.
const (
	textStylesScript = `[...document.querySelectorAll('main [data-text-style]:not([data-join-cont])')].map(e => {
  const s = getComputedStyle(e);
  return {style: JSON.parse(e.dataset.textStyle), fontWeight: s.fontWeight,
          fontStyle: s.fontStyle, fontVariantCaps: s.fontVariantCaps,
          fontSize: parseFloat(s.fontSize), fontFamily: s.fontFamily,color:s.color,
          root: parseFloat(getComputedStyle(document.documentElement).fontSize)};
})`
	citationsScript = `[...document.querySelectorAll('main [data-block]')].flatMap(block => [...block.children].flatMap(c => c.classList.contains('runin-heading') ? [...c.children] : [c]).flatMap(c => c.hasAttribute('data-join') ? [...c.children] : [c]).filter(c => !c.hasAttribute('data-join-cont')).flatMap((e,index) => {
  const identities = {};
  for (const field of ['citation','citation_link','bibliography_entry']) {
    const value = e.getAttribute('data-' + field.replaceAll('_','-'));
    if (value !== null) identities[field] = Number(value);
  }
  if (!Object.keys(identities).length) return [];
  return [{block:block.id,index,identities,tag:e.localName,href:e.getAttribute('href'),
           keys:e.dataset.citationKeys ? JSON.parse(e.dataset.citationKeys) : null,
           targets:e.dataset.citationTargets ? JSON.parse(e.dataset.citationTargets) : null}];
}))`
	frontmatterScript = `(() => {
  /* A formula's TeX annotation (decisions 100, 141) is not shown: the link's text leaves it out. */
  /* MathML lays out no white space between its elements, only inside its token elements (mi, mn, mo, mtext, ms):
     the spaces that set a link letter apart are not shown. */
  const shownText = e => { const c = e.cloneNode(true); c.querySelectorAll("annotation, annotation-xml").forEach(a => a.remove());
    const w = document.createTreeWalker(c, NodeFilter.SHOW_TEXT), unshown = [];
    while (w.nextNode()) { const p = w.currentNode.parentElement;
      if (p && p.closest("math") && !p.closest("mi, mn, mo, mtext, ms") && !w.currentNode.data.trim()) unshown.push(w.currentNode); }
    unshown.forEach(t => t.remove()); return c.textContent; };
  const visible = e => e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().height > 0 &&
    getComputedStyle(e).visibility === 'visible';
  const textStart = e => {
    const range = document.createRange();
    range.setStart(e.parentElement,0); range.setEndBefore(e);
    return [...range.toString()].length;
  };
  const authors = [...document.querySelectorAll('meta[name="author"]')].map(m => m.content);
  return {
    metadata: authors.length ? {title:document.title,authors,
      ...(document.querySelector('meta[name="description"]') ?
        {abstract:document.querySelector('meta[name="description"]').content} : {})} : null,
    decorations:[...document.querySelectorAll('main [data-page-decoration]')].map(e => ({
      id:e.id,page:Number(e.dataset.sourcePage),source:e.dataset.decorationSource,
      candidate:Number(e.dataset.candidate),glyphs:Number(e.dataset.glyphs),text:e.textContent,visible:visible(e),
      ...(e.children.length ? {runs:[...e.children].map(c => ({text:c.textContent,...(c.dataset.math ? {math:true} : {style:JSON.parse(c.dataset.textStyle)})}))} : {})})),
    links:[...document.querySelectorAll('a')].filter(e => !e.getAttribute('href').startsWith('#')).map(e => ({
      id:e.dataset.externalLink || null,href:e.getAttribute('href'),text:shownText(e).replace(/[\u2061-\u2064]/g, ''),
      ...(e.querySelector('math') ? {math_node:e.querySelector('math').id} : {
        block:e.closest('[data-block]')?.id || null,
        ...(e.closest('[data-rich-cell]') ? {cell:e.closest('[data-rich-cell]').dataset.richCell} : {}),
        span:(g => g(g, e.closest('[data-cell-content]') || e.closest('[data-block]')))((g, el) => [...el?.children || []].flatMap(c => c.hasAttribute('data-cell-block') ? g(g, c) : [c])).flatMap(c => c.classList.contains('runin-heading') ? [...c.children] : [c]).flatMap(c => c.hasAttribute('data-join') ? [...c.children] : [c]).filter(c => !c.hasAttribute('data-join-cont')).indexOf(e.parentElement),
        start:textStart(e)}),rel:e.getAttribute('rel'),visible:visible(e)}))
  };
})()`
)

// textPaintColor is PDFTextPaint::COLOR.
const textPaintColor = "rgb(0, 0, 0)"

// rubySpaceOrBOM is [\p{Space}\uFEFF].
func rubySpaceOrBOM(character rune) bool { return unicode.IsSpace(character) || character == 0xFEFF }

// styled is an expected text run style; table marks the pixel-exact table projection, whose
// runs keep their TeX pixel size while the others are relative to the reader text size.
type styled struct {
	style stylemodel.Style
	table bool
}

func expectedStyles(document paperView) []styled {
	nodes := document.nodes()
	result := []styled{}
	for _, id := range document.blocks() {
		labels, err := fontmodel.NoteLabelSpans(document.record, id)
		if err != nil {
			panic(err)
		}
		for _, span := range labels {
			result = append(result, styled{style: decodeExpectedStyle(fetchMap(span, "style"))})
		}
		for _, value := range fetchList(nodeByID(nodes, id), "content") {
			result = append(result, spanStyles(document.resourceRoot, asMap(value))...)
		}
	}
	return result
}

func decodeExpectedStyle(raw map[string]any) stylemodel.Style {
	style, ok := stylemodel.DecodeStyle(raw)
	rejectIf(!ok, "Invalid observed text font")
	return style
}

func spanStyles(root string, span map[string]any) []styled {
	if style, ok := span["style"]; ok {
		return []styled{{style: decodeExpectedStyle(asMap(style))}}
	}
	if span["type"] != "table_grid" {
		return nil
	}
	grid := fetchMap(span, "grid")
	result := []styled{}
	if grid["schema_version"] == tablemodel.Version {
		classic := readClassicGrid(root, grid) != nil
		for _, inner := range inline.Flat(root, []any{span}, true) {
			if style, ok := inner["style"]; ok {
				result = append(result, styled{style: decodeExpectedStyle(asMap(style)), table: classic})
			}
		}
		return result
	}
	for _, row := range fetchList(grid, "rows") {
		for _, cell := range asListVal(row) {
			runs, _ := asMap(cell)["runs"].([]any)
			for _, run := range runs {
				if style, ok := asMap(run)["style"]; ok {
					result = append(result, styled{style: decodeExpectedStyle(asMap(style)), table: true})
				}
			}
		}
	}
	return result
}

func verifyTextStyles(inventory *domSnapshot, document paperView) {
	expected := expectedStyles(document)
	actual, _ := inventory.textStyles.raw.([]any)
	rejectIf(len(expected) != len(actual), "Browser changed text style count")
	base := stylemodel.BaseSize(document.record)
	for index, want := range expected {
		observed := fieldsOf(actual[index])
		styleMap := stylemodel.StyleToMap(want.style)
		expectEqual(observed("style").required(), styleMap, "Browser changed observed text font identity")
		properties := checked(stylemodel.PropertiesOf(want.style))
		if !want.table {
			// Reading text is sized against the body size, at the browser root text size.
			root, _ := numberOf(observed("root").required())
			properties.FontSize = float64(want.style.SizeSP) / float64(base) * root
		}
		font, err := fontmodel.LookupFont(document.record, styleMap)
		if err != nil {
			panic(err)
		}
		if font != nil {
			properties.FontFamily = htmlkit.FontFamily(document.record, styleMap)
		}
		verifyStyleProperties(observed, properties, want.style)
	}
}

var styleKeys = []string{"fontWeight", "fontStyle", "fontVariantCaps"}

func verifyStyleProperties(observed func(string) field, properties stylemodel.CSSProperties, style stylemodel.Style) {
	expected := []any{properties.FontWeight, properties.FontStyle, properties.FontVariantCaps}
	for i, key := range styleKeys {
		if equalValues(observed(key).required(), expected[i]) {
			continue
		}
		fail("Browser changed visible text styling: %s for %s (%s)", inspectKeys([]any{observed(styleKeys[0]).raw, observed(styleKeys[1]).raw, observed(styleKeys[2]).raw}), inspectKeys(expected),
			inspectValue(toCanon(styleSummary{Family: style.Family, Series: style.Series, Shape: style.Shape})))
	}
	size, _ := numberOf(observed("fontSize").required())
	rejectIf(math.Abs(size-properties.FontSize) >= 1.0/64, "Browser changed text font size")
	if properties.FontFamily != "unknown" && !equalValues(observed("fontFamily").required(), properties.FontFamily) {
		fail("Browser changed text font family: %s for %s", toS(observed("fontFamily").raw), toS(properties.FontFamily))
	}
}

// inspectKeys is keys.zip(values).to_h.inspect for the style keys.
func inspectKeys(values []any) string {
	parts := []string{}
	for i, key := range styleKeys {
		parts = append(parts, inspectString(key)+"=>"+inspectValue(values[i]))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// verifyPlatformFonts is SourceFonts.verify_platform!: a linked font must be the face the
// browser used; named fonts may resolve to any face.
func verifyPlatformFonts(inventory *domSnapshot, document paperView) {
	if !readFontCatalog(document.fonts.raw).hasLinkedFile() {
		return
	}
	expected, err := fontmodel.PresentationSpans(document.resourceRoot, document.record)
	if err != nil {
		panic(err)
	}
	actual := inventory.platformFonts.list()
	rejectIf(len(actual) != len(expected), "Browser source-font coverage changed")
	for index, span := range expected {
		font, lookupErr := span.LookupFont(document.record)
		if lookupErr != nil {
			panic(lookupErr)
		}
		if font == nil || !truthy(font["file"]) {
			continue
		}
		verifyFaces(asListVal(actual[index]), span, fontCatalogItem{PostScriptName: font["postscript_name"]})
	}
}

func verifyFaces(faces []any, span fontmodel.PresentationSpan, font fontCatalogItem) {
	if span.TextError != nil {
		panic(span.TextError)
	}
	text := span.Text
	rejectIf(len(faces) == 0 && stripText(text) != "", "Linked font did not render")
	used := []string{}
	all := true
	for _, value := range faces {
		face := asMap(value)
		all = all && truthy(fetch(face, "isCustomFont")) && equalValues(fetch(face, "postScriptName"), font.PostScriptName)
		used = append(used, toS(face["postScriptName"])+":"+toS(face["glyphCount"]))
	}
	if !all {
		fail("Browser substituted a linked font %s in %s: %s", toS(font.PostScriptName),
			inspectString(text), strings.Join(used, " "))
	}
}

func verifyTextPaint(inventory *domSnapshot, document paperView) {
	if !truthy(document.textPaint.raw) {
		return
	}
	observed := inventory.textPaint.list()
	allowed := map[string]bool{textPaintColor: true}
	for _, hex := range must(paintmodel.SpanColors(document.record)) {
		allowed[cssRGB(hex)] = true
	}
	all := len(observed) > 0
	for _, value := range observed {
		row := asMap(value)
		all = all && allowed[toS(row["color"])] && equalValues(row["opacity"], "1")
	}
	rejectIf(!all, "Browser changed native text ink")
}

var citationFields = []string{"citation", "citation_link", "bibliography_entry"}

func verifyCitations(inventory *domSnapshot, document paperView) {
	graph, _ := document.citations.raw.(map[string]any)
	catalog := func(name string) map[any]citationRecord {
		rows := map[any]citationRecord{}
		if graph != nil {
			for _, value := range fetchList(graph, name) {
				r := fieldsOf(value)
				rows[r("id").required()] = citationRecord{r("keys"), r("targets"), r("entry"), r("blocks")}
			}
		}
		return rows
	}
	catalogs := citationCatalogs{catalog("calls"), catalog("links"), catalog("entries")}
	external := map[any]field{}
	frontmatter, _ := document.frontmatter.raw.(map[string]any)
	links, _ := frontmatter["links"].([]any)
	for _, value := range links {
		if row := asMap(value); hasKey(row, "math_node") {
			external[fetch(row, "math_node")] = readField(row, "href")
		}
	}
	expected := []any{}
	for _, id := range document.blocks() {
		for index, value := range fetchList(nodeByID(document.nodes(), id), "content") {
			span := asMap(value)
			link := external[span["node"]]
			// A linked text span holds its links as nested anchors; only math becomes the link itself.
			if hasKey(span, extlinks.Field) && span["type"] != "text" {
				link = field{"href", paperdoc.ExternalHref(document.record, span), true}
			}
			if row := expectedCitation(span, id, int64(index), catalogs, link); row != nil {
				expected = append(expected, toCanon(row))
			}
		}
	}
	expectEqual(inventory.citations.list(), expected, "Browser changed citation clusters or bibliography links")
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

type citationRecord struct{ keys, targets, entry, blocks field }
type citationCatalogs struct{ calls, links, entries map[any]citationRecord }

func expectedCitation(span map[string]any, block any, index int64, catalogs citationCatalogs, external field) *expectedCitationRow {
	fields := pickKeys(span, citationFields...)
	if len(fields) == 0 {
		return nil
	}
	var call, link *citationRecord
	if truthy(span["citation"]) {
		call = fetchCatalog(catalogs.calls, span["citation"])
	}
	if truthy(span["citation_link"]) {
		link = fetchCatalog(catalogs.links, span["citation_link"])
	}
	rejectIf(link != nil && external.name != "", "External URL overlaps an internal citation link")
	var href any
	if link != nil {
		entry := fetchCatalog(catalogs.entries, link.entry.required())
		href = "#" + toS(entry.blocks.list()[0])
	}
	if external.name != "" {
		href = external.required()
	}
	if span["type"] == "reference" {
		href = "#" + toS(fetch(span, "target"))
	}
	tag := "span"
	if href != nil {
		tag = "a"
	}
	var keys, targets any
	if call != nil {
		keys, targets = call.keys.required(), call.targets.required()
	}
	return &expectedCitationRow{Block: block, Index: index, Identities: fields, Tag: tag, Href: href, Keys: keys, Targets: targets}
}

func fetchCatalog(catalog map[any]citationRecord, id any) *citationRecord {
	row, ok := catalog[id]
	if !ok {
		lookupFail("key not found: " + inspectValue(id))
	}
	return &row
}

func verifyFrontmatter(inventory *domSnapshot, document paperView) {
	observed := asMap(inventory.frontmatter.required())
	front, _ := document.frontmatter.raw.(map[string]any)
	var metadata any
	if front != nil {
		meta := pickKeys(front, "title", "authors", "abstract")
		if rawAuthors, ok := front["authors"].([]any); ok {
			names := make([]any, 0, len(rawAuthors))
			for _, author := range rawAuthors {
				name := ""
				switch entry := author.(type) {
				case map[string]any:
					name, _ = entry["name"].(string)
				case string:
					name = entry
				}
				if normalized := strings.Join(strings.Fields(name), " "); normalized != "" {
					names = append(names, normalized)
				}
			}
			meta["authors"] = names
		}
		metadata = meta
	}
	expectEqual(fetch(observed, "metadata"), metadata, "Browser changed structured front matter")
	// The reading page shows no source page notices (decision 016, amendment 2026-11-17): the
	// retained decorations stay in the model, and none may appear in the page.
	if shown := fetchList(observed, "decorations"); len(shown) > 0 {
		fail("Browser page shows retained page decorations")
	}
	descriptors := must(extlinks.ReadDescriptors(document.resourceRoot, document.record, true))
	for _, row := range descriptors {
		must(extlinks.ReadHref(fetch(row, "href")))
	}
	// A blank text link is plain text on the page (decision 135): no anchor may show it.
	links := []any{}
	for _, row := range must(extlinks.AnchoredRecords(document.record, descriptors)) {
		links = append(links, anchoredLinkExpect{raw: row}.canon())
	}
	// Each link names its block and position; the listing order (amsart prints addresses at
	// the end) carries nothing.
	if seen, wanted := sortByID(fetchList(observed, "links")), sortByID(links); !equalValues(seen, wanted) {
		fail("Browser changed external links or admitted unsafe targets: %s", firstDifference(seen, wanted))
	}
}

// firstDifference names the first link the page shows otherwise than the document lists it.
func firstDifference(seen, wanted []any) string {
	for index := range max(len(seen), len(wanted)) {
		shown, listed := at(seen, index), at(wanted, index)
		if !equalValues(shown, listed) {
			return fmt.Sprintf("the page shows %s where the document lists %s", inspectValue(shown), inspectValue(listed))
		}
	}
	return "no single link differs"
}

// sortByID is sort_by { |row| row['id'] } (stable here; links have distinct ids).
func sortByID(rows []any) []any {
	sorted := append([]any{}, rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return toS(asMap(sorted[i])["id"]) < toS(asMap(sorted[j])["id"])
	})
	return sorted
}

// cssRGB is how the browser reports a #rrggbb color it computed.
func cssRGB(hex string) string {
	var red, green, blue int
	_, _ = fmt.Sscanf(hex, "#%02x%02x%02x", &red, &green, &blue)
	return fmt.Sprintf("rgb(%d, %d, %d)", red, green, blue)
}
