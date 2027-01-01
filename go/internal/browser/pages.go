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
	citationsScript = `[...document.querySelectorAll('main [data-block]')].flatMap(block => [...(block.matches('dt.description-term:not([aria-hidden], [data-cell-block]) + dd > p[data-block]:first-of-type') ? block.parentElement.previousElementSibling.children : []), ...block.children].flatMap(c => c.classList.contains('runin-heading') ? [...c.children] : [c]).flatMap(function flat(c) { return c.matches('[data-join], a[data-citation-run], a[data-reference-run], a[data-web-run]') ? [...c.children].flatMap(flat) : [c]; }).filter(c => !c.hasAttribute('data-join-cont')).flatMap((e,index) => {
  const link = e.parentElement.matches('a[data-citation-run]') ? e.parentElement : e;
  const identities = {};
  for (const field of ['citation','citation_link','bibliography_entry']) {
    const value = link.getAttribute('data-' + field.replaceAll('_','-'));
    if (value !== null) identities[field] = Number(value);
  }
  if (!Object.keys(identities).length) return [];
  /* A link to a formula's row names the row; the row links are compared by themselves (rowLinks). */
  /* A piece of a reference's one link reads that link, and a formula in a link to the web that is printed in pieces; the space between two pieces is no piece. */
  const run = e.dataset.kind !== 'text' && e.parentElement.matches('a[data-reference-run], a[data-web-run]') ? e.parentElement : null;
  const target = run ?? link, rowTarget = target.dataset.rowTarget;
  return [{block:block.id,index,identities,tag:target.localName,href:rowTarget === undefined ? target.getAttribute('href') : '#' + rowTarget,
           continues:!!run && run.dataset.webRun === undefined && e !== run.firstElementChild,
           keys:link.dataset.citationKeys ? JSON.parse(link.dataset.citationKeys) : null,
           targets:link.dataset.citationTargets ? JSON.parse(link.dataset.citationTargets) : null}];
}))`
	frontmatterScript = `(() => {
  /* A formula's TeX annotation (decisions 100, 141) is not shown: the link's text leaves it out. */
  /* MathML lays out no white space between its elements, only inside its token elements (mi, mn, mo, mtext, ms):
     the spaces that set a link letter apart are not shown. */
  /* A root is drawn, and the clipped name of a formula's link is not shown. */
  const shownText = e => { const c = e.cloneNode(true); c.querySelectorAll("annotation, annotation-xml, [data-link-name]").forEach(a => a.remove());
    c.querySelectorAll("msqrt").forEach(r => r.prepend("√"));
    const w = document.createTreeWalker(c, NodeFilter.SHOW_TEXT), unshown = [];
    while (w.nextNode()) { const p = w.currentNode.parentElement;
      if (p && p.closest("math") && !p.closest("mi, mn, mo, mtext, ms") && !w.currentNode.data.trim()) unshown.push(w.currentNode); }
    unshown.forEach(t => t.remove()); return c.textContent; };
  const visible = e => e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().height > 0 &&
    getComputedStyle(e).visibility === 'visible';
  /* The term of a description item holds the first spans of the block after it (decision 214). */
  const blockOf = e => e.closest('dt.description-term:not([data-cell-block])')?.nextElementSibling?.querySelector(':scope > p[data-block]') ?? e.closest('[data-block]');
  const termOf = e => e?.matches('dt.description-term:not([aria-hidden], [data-cell-block]) + dd > p[data-block]:first-of-type') ? [...e.parentElement.previousElementSibling.children] : [];
  // The pieces of a link to the web that is printed in several (data-web-run); the link itself when words stand in it outside them.
  const webPieces = e => {
    if (!e.hasAttribute('data-web-run')) return [e];
    const inside = [...e.children].filter(c => c.dataset.webPiece), rest = [...e.childNodes].filter(c => !inside.includes(c));
    return inside.length > 1 && !rest.some(c => c.textContent.trim()) ? inside : [e];
  };
  const textStart = e => {
    if (e.dataset.webPiece) return 0;
    const range = document.createRange();
    range.setStart(e.parentElement,0); range.setEndBefore(e);
    return [...range.toString()].length;
  };
  const authors = [...document.querySelectorAll('meta[name="author"]')].map(m => m.content);
  return {
    metadata: authors.length || document.querySelector('meta[name="description"]') ? {title:document.title,authors,
      ...(document.querySelector('meta[name="description"]') ?
        {abstract:document.querySelector('meta[name="description"]').content} : {})} : null,
    decorations:[...document.querySelectorAll('main [data-page-decoration]')].map(e => ({
      id:e.id,page:Number(e.dataset.sourcePage),source:e.dataset.decorationSource,
      candidate:Number(e.dataset.candidate),glyphs:Number(e.dataset.glyphs),text:e.textContent,visible:visible(e),
      ...(e.children.length ? {runs:[...e.children].map(c => ({text:c.textContent,...(c.dataset.math ? {math:true} : {style:JSON.parse(c.dataset.textStyle)})}))} : {})})),
    notice_links:[...document.querySelectorAll('.print-notices a')].map(e => ({
      href:e.getAttribute('href'),text:e.textContent,rel:e.getAttribute('rel'),visible:visible(e),
      foot:!!e.closest('.print-foot'),picture:e.childNodes.length === 1 && e.firstElementChild?.localName === 'img'})),
    notice_images:[...document.querySelectorAll('.print-notices img')].map(e => ({
      href:e.closest('a')?.getAttribute('href') || '',alt:e.getAttribute('alt'),src:e.getAttribute('src'),
      width:e.dataset.widthSp,height:e.dataset.heightSp,foot:!!e.closest('.print-foot'),visible:visible(e),
      complete:e.complete && e.naturalWidth > 0})),
    links:[...document.querySelectorAll('a')].filter(e => !e.getAttribute('href').startsWith('#') && !e.closest('.print-notices')).flatMap(webPieces).map(e => ({
      id:e.dataset.externalLink || e.dataset.webPiece || null,href:e.closest('a').getAttribute('href'),text:shownText(e).replace(/[\u2061-\u2064]/g, ''),
      ...(e.querySelector('math') ? {math_node:e.querySelector('math').id} : {
        block:blockOf(e)?.id || null,
        ...(e.closest('[data-rich-cell]') ? {cell:e.closest('[data-rich-cell]').dataset.richCell} : {}),
        span:(g => g(g, e.closest('[data-cell-content]') || blockOf(e)))((g, el) => [...termOf(el), ...el?.children || []].flatMap(c => c.hasAttribute('data-cell-block') ? g(g, c) : [c])).flatMap(c => c.classList.contains('runin-heading') ? [...c.children] : [c]).flatMap(function flat(c) { return c.matches('[data-join], a[data-citation-run], a[data-reference-run], a[data-web-run]') ? [...c.children].flatMap(flat) : [c]; }).filter(c => !c.hasAttribute('data-join-cont')).indexOf(e.dataset.webPiece ? e : e.parentElement),
        start:textStart(e)}),rel:e.closest('a').getAttribute('rel'),visible:visible(e)}))
  };
})()`
)

// textPaintColor is PDFTextPaint::COLOR.
const textPaintColor = "rgb(0, 0, 0)"

// rubySpaceOrBOM is [\p{Space}\uFEFF].
func rubySpaceOrBOM(character rune) bool { return unicode.IsSpace(character) || character == 0xFEFF }

func expectedStyles(document paperView) []stylemodel.Style {
	nodes := document.nodes()
	result := []stylemodel.Style{}
	for _, id := range document.blocks() {
		labels, err := fontmodel.NoteLabelSpans(document.record, id)
		if err != nil {
			panic(err)
		}
		for _, span := range labels {
			result = append(result, decodeExpectedStyle(fetchMap(span, "style")))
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

func spanStyles(root string, span map[string]any) []stylemodel.Style {
	if style, ok := span["style"]; ok {
		return []stylemodel.Style{decodeExpectedStyle(asMap(style))}
	}
	if span["type"] != "table_grid" {
		return nil
	}
	grid := fetchMap(span, "grid")
	result := []stylemodel.Style{}
	if grid["schema_version"] == tablemodel.Version {
		for _, inner := range inline.Flat(root, []any{span}, true) {
			if style, ok := inner["style"]; ok {
				result = append(result, decodeExpectedStyle(asMap(style)))
			}
		}
		return result
	}
	for _, row := range fetchList(grid, "rows") {
		for _, cell := range asListVal(row) {
			runs, _ := asMap(cell)["runs"].([]any)
			for _, run := range runs {
				if style, ok := asMap(run)["style"]; ok {
					result = append(result, decodeExpectedStyle(asMap(style)))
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
		styleMap := stylemodel.StyleToMap(want)
		expectEqual(observed("style").required(), styleMap, "Browser changed observed text font identity")
		properties := checked(stylemodel.PropertiesOf(want))
		// Text is sized against the body size, at the browser root text size.
		root, _ := numberOf(observed("root").required())
		properties.FontSize = float64(want.SizeSP) / float64(base) * root
		font, err := fontmodel.LookupFont(document.record, styleMap)
		if err != nil {
			panic(err)
		}
		if font != nil {
			properties.FontFamily = htmlkit.FontFamily(document.record, styleMap)
		}
		verifyStyleProperties(observed, properties, want)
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
		content := fetchList(nodeByID(document.nodes(), id), "content")
		for index, value := range content {
			span := asMap(value)
			link := external[span["node"]]
			// A linked text span holds its links as nested anchors; only math becomes the link itself.
			if hasKey(span, extlinks.Field) && span["type"] != "text" {
				link = field{"href", paperdoc.ExternalHref(document.record, span), true}
			}
			if row := expectedCitation(span, id, int64(index), catalogs, link); row != nil {
				row.Continues = continuesReference(content, index)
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
	} else if href == nil && span["link_target"] != nil {
		href = "#" + toS(span["link_target"])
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

// continuesReference reports whether content[index] is a later piece of a reference printed in several
// pieces, which are one link: the piece before it, spaces between them aside, has its label, target and use.
func continuesReference(content []any, index int) bool {
	label, target, ok := referencePiece(asMap(content[index]))
	use := asMap(content[index])["use"]
	if !ok || use == nil {
		return false
	}
	for at := index - 1; at >= 0; at-- {
		before := asMap(content[at])
		if beforeLabel, beforeTarget, piece := referencePiece(before); piece {
			return equalValues(before["use"], use) && equalValues(beforeLabel, label) && equalValues(beforeTarget, target)
		}
		text, _ := before["text"].(string)
		if before["type"] != "text" || truthy(before["line_break"]) || strings.TrimSpace(text) != "" {
			return false
		}
	}
	return false
}

// referencePiece is the label and target of a span that may be one piece of a reference's link.
func referencePiece(span map[string]any) (label, target any, ok bool) {
	if truthy(span["line_break"]) || span["external_link"] != nil || span["citation_link"] != nil {
		return nil, nil, false
	}
	switch span["type"] {
	case "reference":
		label, target = span["label"], span["target"]
	case "math":
		label, target = span["link_label"], span["link_target"]
	}
	return label, target, label != nil && target != nil
}

func fetchCatalog(catalog map[any]citationRecord, id any) *citationRecord {
	row, ok := catalog[id]
	if !ok {
		lookupFail("key not found: " + inspectValue(id))
	}
	return &row
}

// expectedFrontMetadata returns the metadata reported by the reading page script.
func expectedFrontMetadata(front map[string]any) any {
	if front == nil {
		return nil
	}
	meta := pickKeys(front, "title", "authors", "abstract")
	var metadata any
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
		// A title typed alone shows no author or description tag, and the page_title check compares its title.
		if len(names) == 0 {
			if _, ok := front["abstract"].(string); !ok {
				return metadata
			}
		}
	}
	metadata = meta
	return metadata
}

func verifyFrontmatter(inventory *domSnapshot, document paperView) {
	observed := asMap(inventory.frontmatter.required())
	front, _ := document.frontmatter.raw.(map[string]any)
	metadata := expectedFrontMetadata(front)
	expectEqual(fetch(observed, "metadata"), metadata, "Browser changed structured front matter")
	// The reading page shows no source page notices (decision 016, amendment 2026-11-17): the
	// retained decorations stay in the model, and none may appear in the page.
	if shown := fetchList(observed, "decorations"); len(shown) > 0 {
		fail("Browser page shows retained page decorations")
	}
	verifyNotices(asList(observed["notice_links"]), asList(observed["notice_images"]), document)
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
