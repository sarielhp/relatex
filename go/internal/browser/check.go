package browser

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reportclone"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

func fail(format string, args ...any) { stagefail.Fail(format, args...) }
func refuse(err error) {
	if err != nil {
		fail("%v", err)
	}
}

func checked[T any](value T, err error) T {
	refuse(err)
	return value
}

func rejectIf(invalid bool, message string) {
	if invalid {
		fail("%s", message)
	}
}

func expectEqual(observed, expected any, message string) {
	if !equalValues(observed, expected) {
		fail("%s", message)
	}
}

func lookupFail(message string) { panic(stagefail.Failure{Message: message, Lookup: true}) }
func failureMessage(value any) (string, bool) {
	f, ok := value.(stagefail.Failure)
	return f.Message, ok
}
func equalValues(a, b any) bool                { return canonjson.Equal(a, b) }
func numberOf(v any) (float64, bool)           { return canonjson.AsNumber(v) }
func roundFloat(v float64, digits int) float64 { return rubynum.Round(v, digits) }
func toS(v any) string                         { return ojson.ToS(v) }
func inspectValue(v any) string                { return ojson.Inspect(v) }
func inspectString(s string) string            { return ojson.InspectString(s) }
func stripText(s string) string                { return strings.Trim(s, " \t\n\v\f\r\x00") }
func mergeMaps(items ...map[string]any) map[string]any {
	result := map[string]any{}
	for _, m := range items {
		maps.Copy(result, m)
	}
	return result
}
func pickKeys(m map[string]any, keys ...string) map[string]any {
	result := map[string]any{}
	for _, key := range keys {
		if value, ok := m[key]; ok {
			result[key] = value
		}
	}
	return result
}
func fetchOr(m map[string]any, key string, fb any) any {
	if value, ok := m[key]; ok {
		return value
	}
	return fb
}
func fetch(m map[string]any, key string) any               { return readField(m, key).required() }
func fetchMap(m map[string]any, key string) map[string]any { return asMap(fetch(m, key)) }
func fetchList(m map[string]any, key string) []any         { return asListVal(fetch(m, key)) }
func require[T any](raw any, kind string) T {
	v, ok := raw.(T)
	if !ok {
		fail("expected %s, got %T", kind, raw)
	}
	return v
}
func fetchString(m map[string]any, key string) string {
	return require[string](fetch(m, key), "a string")
}
func fetchInt(m map[string]any, key string) int64 { return require[int64](fetch(m, key), "an integer") }
func asMap(v any) map[string]any                  { return require[map[string]any](v, "an object") }
func asListVal(v any) []any                       { return require[[]any](v, "an array") }
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func nodeByID(nodes map[string]any, id any) map[string]any {
	key := ojson.ToS(id)
	node, ok := nodes[key].(map[string]any)
	if !ok {
		panic(stagefail.Failure{Message: "key not found: " + ojson.InspectString(key), Lookup: true})
	}
	return node
}

const (
	floatsScript = `[...document.querySelectorAll('main [data-structure]')]
  .filter(e => ['figure_float','table_float','float_caption'].includes(e.dataset.structure))
  .map(e => ({id:e.id,type:e.dataset.structure,tag:e.localName,
             caption:e.getAttribute('aria-labelledby'), role:e.getAttribute('role'),
             float_parent:e.dataset.structure === 'float_caption' ? e.parentElement.id : null}))`
	listsScript = `[...document.querySelectorAll('main [data-structure]')]
  .filter(e => ['ordered_list','unordered_list','description_list','list_item'].includes(e.dataset.structure))
  .map(e => ({id:e.id,type:e.dataset.structure,tag:e.localName,list_style:getComputedStyle(e).listStyleType}))`
	pageTotalsScript = `[...document.querySelectorAll('main [data-document-page-total]')].map(e => ({
  id: e.id, count: Number(e.dataset.documentPageTotal), source_label: e.dataset.sourceLabel,
  pdf_sha256: e.dataset.pdfSha256, anchor: e.dataset.sourceAnchor, text: e.textContent,
  visible: e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().height > 0 && getComputedStyle(e).visibility === 'visible'
}))`
	// imagesScript measures each image with its top scrolled to the viewport's: Chromium's client
	// rects are single floats, so far down a long page (a book, 2^18 px and more) a box's edges
	// round to 1/32 px or coarser, and its height with them.
	// A figure shown as inline SVG (decision 146) reads back as the file it names (data-src), its
	// root's attributes and its whole markup: each element's name, attributes and children, blank text
	// left out.
	imagesScript = `(() => {
  const [x, y] = [window.scrollX, window.scrollY];
  const kept = c => c.nodeType === Node.ELEMENT_NODE || (c.nodeType === Node.TEXT_NODE && c.textContent.trim() !== '');
  const markup = n => n.nodeType === Node.ELEMENT_NODE ? {tag: n.localName,
    attributes: Object.fromEntries([...n.attributes].map(a => [a.name, a.value])),
    children: [...n.childNodes].filter(kept).map(markup)} : n.textContent;
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
  const images = [...document.querySelectorAll('main img[data-kind="image"], main svg[data-kind="image"]')].map(e => {
    window.scrollBy(0, e.getBoundingClientRect().top);
    const box = e.getBoundingClientRect();
    const visible = getComputedStyle(e).visibility === 'visible' && box.width > 0 && box.height > 0;
    if (e.localName === 'svg') return {
      id: e.id, asset: e.dataset.asset, src: e.dataset.src, inline: true,
      width: box.width, height: box.height, rem,
      style: e.getAttribute('style'),
      attributes: [...e.attributes].map(a => a.name).sort(), visible,
      root: Object.fromEntries([...e.attributes].map(a => [a.name, a.value])),
      content: [...e.childNodes].filter(kept).map(markup)
    };
    return {
      id: e.id, asset: e.dataset.asset, src: e.getAttribute('src'), current: e.currentSrc, ...(e.hasAttribute('srcset') ? {srcset: e.getAttribute('srcset')} : {}),
      complete: e.complete, natural_width: e.naturalWidth, natural_height: e.naturalHeight,
      width: box.width, height: box.height, rem,
      style: e.getAttribute('style'),
      attributes: [...e.attributes].map(a => a.name).sort(), visible
    };
  });
  window.scrollTo(x, y);
  return images;
})()`
	notesScript = `[...document.querySelectorAll('main [data-note]')].map(e => ({
  id: e.id, number: e.dataset.note,
  children: [...e.children].filter(c => c.hasAttribute('data-block') || c.hasAttribute('data-structure')).map(c => c.id),
  labels: [...e.querySelectorAll('[data-note-label]')].map(c => {
    const styled = c.querySelector('[data-text-style]');
    return {text:c.textContent, block:c.dataset.blockTarget,
            ...(styled ? {style:JSON.parse(styled.dataset.textStyle)} : {}),
            ...(c.id ? {math:c.id} : {})};
  }),
  backlinks: [...e.querySelectorAll('[data-note-backref]')].map(c => c.getAttribute('href').slice(1))
}))`

	textPaintScript = `[...document.querySelectorAll('main [data-kind="text"],main [data-kind="text"] *,main [data-kind="reference"],main [data-kind="reference"] *,main [data-kind="note_reference"],main math,main math *,main [data-page-decoration]')]
  .map(e => {const s=getComputedStyle(e);return {color:s.color,opacity:s.opacity}})`
	// continuationsScript flags the styled nodes that are a continuation piece (data-join-cont), in node order.
	continuationsScript = "[...document.querySelectorAll('main [data-text-style]')].map(e => e.hasAttribute('data-join-cont'))"
	platformFontsScript = "[...document.querySelectorAll('main [data-text-style]:not([data-join-cont])')]." +
		"some(e => getComputedStyle(e).fontFamily.startsWith('ltd-'))"
)

type checker struct {
	browser      *connection
	resourceRoot string
	// allFonts reads the faces of every styled node even on a page without a linked family: a book's
	// check pages are joined, and the whole page lists every node once any of its pages uses one.
	allFonts bool
}

// CheckPaper verifies the offline page and records its browser session. Fatal marks a page that is not
// known to be safe, Differs a safe one that is not the document's.
func CheckPaper(resourceRoot, htmlRoot string, document map[string]any) (_ Verification, _ Measurement, err error) {
	safe := false
	defer judged(&err, &safe)
	page, err := os.ReadFile(filepath.Join(htmlRoot, "index.html"))
	if err != nil {
		return Verification{}, Measurement{}, err
	}
	if gated := gatePage("index.html", string(page)); gated != nil {
		return Verification{}, Measurement{}, gated
	}
	result, session, err := withPage(htmlRoot, func(browser *connection) checkedPage {
		return (&checker{browser: browser, resourceRoot: resourceRoot}).check(htmlRoot, readPaper(resourceRoot, document), &safe)
	})
	if err != nil {
		return Verification{}, Measurement{}, err
	}
	result.verification.session = session
	return result.verification, result.measurement, nil
}

func script(resourceRoot, name string) string {
	return string(checked(os.ReadFile(filepath.Join(resourceRoot, "lib", "relatex", name))))
}

type checkedPage struct {
	verification Verification
	measurement  Measurement
}

func (c *checker) check(directory string, document paperView, safe *bool) checkedPage {
	c.browser.goTo(pageURL("index.html"))
	c.verifySafety()
	*safe = true
	verifyImageFiles(document, directory)
	result := verifyInventory(directory, c.inventory(), document)
	return checkedPage{result, c.measureAccessibility()}
}

func verifyInventory(directory string, inventory ojson.Object, document paperView) Verification {
	refuse(ojson.WriteFile(filepath.Join(directory, "dom.json"), inventory))
	plain := readDOM(contrast.Restore(inventory.Plain(), document.record))
	cells := verifyPaper(plain, asList(inventory.Get("math")), document)
	return report(plain, document, cells)
}

// Stringifying in Chromium retains negative zero and JavaScript object order.
func (c *checker) evaluateJSON(source string) any {
	expression := strings.TrimSuffix(strings.TrimSpace(source), ";")
	text, ok := c.browser.evaluate("JSON.stringify(" + expression + ")").(string)
	rejectIf(!ok, "Browser inventory is not JSON")
	return checked(ojson.Decode(strings.NewReader(text)))
}

func (c *checker) inventory() ojson.Object {
	// The checks measure the light theme: its ink is the PDF's text paint. Without a choice the page follows the system.
	c.browser.page("Runtime.evaluate", ojson.Object{{"expression", "document.documentElement.setAttribute('data-theme', 'light')"}})
	c.browser.page("Runtime.evaluate", ojson.Object{{"expression", "document.fonts.ready.then(() => true)"}, {"awaitPromise", true}})
	base, ok := c.evaluateJSON(script(c.resourceRoot, "browser_inventory.js")).(ojson.Object)
	rejectIf(!ok, "Browser inventory is not an object")
	extra := []struct {
		key    string
		source string
	}{{"lists", listsScript}, {"floats", floatsScript}, {"notes", notesScript}, {"images", imagesScript},
		{"tables", script(c.resourceRoot, "table_inventory.js")}, {"page_totals", pageTotalsScript}, {"text_styles", textStylesScript},
		{"citations", citationsScript}, {"frontmatter", frontmatterScript}}
	for _, entry := range extra {
		base = base.Set(entry.key, c.evaluateJSON(entry.source))
	}
	base = base.Set("platform_fonts", c.platformFonts())
	return base.Set("text_paint", c.evaluateJSON(textPaintScript))
}

// platformFonts reads the faces Chromium used when a linked family appears on the page.
func (c *checker) platformFonts() any {
	if present, _ := c.browser.evaluate(platformFontsScript).(bool); !present && !c.allFonts {
		return []any{}
	}
	c.browser.page("DOM.enable", nil)
	c.browser.page("CSS.enable", nil)
	document := cdpFields(c.browser.page("DOM.getDocument", nil))
	root := document("root").object()["nodeId"]
	nodes := cdpFields(c.browser.page("DOM.querySelectorAll",
		ojson.Object{{"nodeId", root}, {"selector", "main [data-text-style]"}}))
	continuations, _ := c.browser.evaluate(continuationsScript).([]any)
	result := []any{}
	for index, node := range nodes("nodeIds").list() {
		fonts, _ := c.browser.page("CSS.getPlatformFontsForNode", ojson.Object{{"nodeId", node}}).(ojson.Object)
		faces := asListVal(ojson.Plain(fonts.Get("fonts")))
		if joined, _ := continuations[index].(bool); joined && len(result) > 0 {
			// a piece cut after a formula (data-join-cont) is part of the run before it
			result[len(result)-1] = append(asListVal(result[len(result)-1]), faces...)
			continue
		}
		result = append(result, faces)
	}
	return result
}

func report(inventory *domSnapshot, document paperView, cells []shrunkCell) Verification {
	references := int64(0)
	nodes := document.nodes()
	for _, id := range sortedKeys(nodes) {
		content := asList(asMap(nodes[id])["content"])
		for _, span := range content {
			if asMap(span)["type"] == "reference" {
				references++
			}
		}
	}
	rows := int64(0)
	for _, math := range inventory.math.list() {
		rows += int64(len(fetchList(asMap(math), "rows")))
	}
	images := int64(len(imageSpans(document)))
	status := readField(document.assets.object(), "status")
	status.raw = reportclone.Clone(status.raw, nil)
	return Verification{blocks: int64(len(inventory.blocks.list())), math: int64(len(inventory.math.list())), rows: rows, references: references,
		labels: int64(len(document.labels.object())), notes: int64(len(document.noteOrder.list())), images: images, assetStatus: status,
		requirements: reportclone.Clone(document.requirements.required(), nil), cells: slices.Clone(cells)}
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }

type paperNode struct{ kind, content, id, count, sourceLabel, digest, anchor field }

// nodeValues reads all node objects in key order before checking their contents.
func (p paperView) nodeValues() []paperNode {
	nodes := p.nodes()
	values := make([]paperNode, 0, len(nodes))
	for _, id := range sortedKeys(nodes) {
		r := fieldsOf(nodes[id])
		values = append(values, paperNode{r("type"), r("content"), r("id"), r("count"), r("source_label"), r("pdf_sha256"), r("anchor")})
	}
	return values
}

// observedMath is the inventory's math in the browser's key order, for the failure message.
func verifyPaper(inventory *domSnapshot, observedMath []any, document paperView) []shrunkCell {
	paperdoc.Validate(document.record, document.resourceRoot)
	verifyTextStyles(inventory, document)
	verifyPlatformFonts(inventory, document)
	verifyTextPaint(inventory, document)
	verifyCitations(inventory, document)
	verifyFrontmatter(inventory, document)
	nodes := document.nodes()
	blocks := []projectedNode{}
	hidden, backdrops := contrast.Hidden(document.record), contrast.DocumentBackdrops(document.record)
	for _, id := range document.blocks() {
		node := nodeByID(nodes, id)
		block := readNode(node, "content")
		block.body.raw = hiddenMarks(block.body.list(), hidden, backdrops)
		if asMap(node)["type"] == "heading" {
			block.body.raw = headingRuleMarks(block.body.list())
		}
		blocks = append(blocks, block)
	}
	structures := orderedStructures(document)
	validateLists(inventory, structures, nodes)
	validateFloats(document.resourceRoot, inventory, structures, nodes)
	inventory.blocks.raw = verifyGrounds(inventory.blocks.list(), blocks, document.record)
	verifyBlocksAndMath(document.resourceRoot, inventory, observedMath, blocks, structures, nodes, mathintent.MacrosOf(document.record), stylemodel.BaseSize(document.record), mathexport.MeaningsOf(document.record), hidden, htmlkit.NewReferenceNames(paperdoc.FromMap(document.record)).FormulaLink)
	backlinks := verifyNotes(inventory, document)
	verifyPageTotals(inventory, document)
	callsites := make([]string, len(backlinks))
	for i, id := range backlinks {
		callsites[i] = toS(id)
	}
	imageIDs, shownImages := validateImages(inventory, document)
	tableIDs, cells := validateTables(inventory, document)
	ids := append(append(append(append(shownNodes(document), callsites...), imageIDs...), tableIDs...), pageAnchors(document)...)
	verifySmallFormulas(inventory, document.nodes())
	verifyCloseLines(inventory, document.nodes())
	verifyPanels(inventory, document.nodes())
	validateRendering(safeInventory(inventory, document, shownImages), ids, hiddenFormulas(blocks))
	return cells
}

// hiddenMarks projects the screen-reader mark for hidden ink outside an author-provided fill.
func hiddenMarks(content []any, hidden map[string]bool, backdrops contrast.Backdrops) []any {
	fills := contrast.BehindOn(content, "", backdrops)
	marked := make([]any, len(content))
	for index, value := range content {
		span := asMap(value)
		color, _ := span["color"].(string)
		if span["type"] != "rule" && fills[index] == "" && hidden[color] {
			span = mergeMaps(span, map[string]any{"aria_hidden": "true"})
		}
		marked[index] = span
	}
	return marked
}

// headingRuleMarks projects the screen-reader mark of a heading's drawn rules: decoration, hidden.
func headingRuleMarks(content []any) []any {
	marked := make([]any, len(content))
	for index, value := range content {
		span := asMap(value)
		if span["type"] == "rule" {
			span = mergeMaps(span, map[string]any{"aria_hidden": "true"})
		}
		marked[index] = span
	}
	return marked
}

func verifyBlocksAndMath(root string, inventory *domSnapshot, observedMath []any, blocks, structures []projectedNode, nodes map[string]any, macros mathintent.Macros, base int64, meanings mathexport.Meanings, hidden map[string]bool, names func(label, target, text string) string) {
	expectedMath := []any{}
	recorded := []formulaRuns{}
	projected := []any{}
	sets := paperSets(nodes)
	for _, block := range blocks {
		for _, formula := range formulasOf(root, block.body.list(), hidden) {
			node := nodeByID(nodes, formula.Span["node"])
			expected := mathInventory(node, macros, base, meanings, sets, formula.hidden, names)
			if formula.Span["link_target"] != nil || formula.Span["external_link"] != nil {
				expected = slices.DeleteFunc(expected, func(pair ojson.Pair) bool { return pair.Key() == "cellLinks" })
			}
			expectedMath = append(expectedMath, shownMath(expected, formula.Repeat))
			var runs formulaRuns
			if asMap(node)["math_colors"] != nil {
				runs = recordedRuns(node, formula.hidden)
			}
			recorded = append(recorded, runs)
		}
		content := []any{}
		for _, span := range block.body.list() {
			content = append(content, withoutSources(browserSpan(root, asMap(span))))
		}
		block.body.raw = content
		projected = append(projected, block.record())
	}
	expectEqual(inventory.blocks.list(), projected, "Browser changed paper blocks")
	records := make([]any, len(structures))
	for i, n := range structures {
		records[i] = n.record()
	}
	expectEqual(inventory.structures.list(), records, "Browser changed paper structures")
	observed := withoutMarkNames(inventory.math.list())
	if equalValues(observed, ojson.Plain(expectedMath)) {
		verifyMathColors(observed, recorded)
		return
	}
	index := 0
	for index < len(observed) && index < len(expectedMath) && equalValues(observed[index], ojson.Plain(expectedMath[index])) {
		index++
	}
	// Ruby's zip(...).index finds no pair when the inventory is a prefix: nil.to_i is 0.
	if index == len(observed) {
		index = 0
	}
	fail("Browser changed paper MathML (formula %d): %s for %s", index, prefix(generate(at(observedMath, index)), 300),
		prefix(generate(at(expectedMath, index)), 300))
}

// shownFormula is a formula where the page shows it, with the inks hidden there.
type shownFormula struct {
	inline.Shown
	hidden map[string]bool
}

// formulasOf are the formulas of a block in the page's order. An ink the author hid is hidden on the page's paper only:
// on an author's fill it is painted (a table's inks are never hidden).
func formulasOf(root string, content []any, hidden map[string]bool) []shownFormula {
	formulas := []shownFormula{}
	fills := contrast.Behind(content)
	for index, value := range content {
		inks := hidden
		if fills[index] != "" {
			inks = nil
		}
		for _, shown := range inline.FlatShown(root, []any{value}) {
			if shown.Span["type"] == "math" {
				formulas = append(formulas, shownFormula{shown, inks})
			}
		}
	}
	return formulas
}

func at(list []any, index int) any {
	if index < len(list) {
		return list[index]
	}
	return nil
}

// generate is JSON.generate of a value (objects in their order).
func generate(value any) string { return string(ojson.Marshal(value)) }

func prefix(text string, count int) string {
	runes := []rune(text)
	return string(runes[:min(count, len(runes))])
}

// shownMath is a formula's expected inventory where the page shows it: a repeated table row's copy
// holds it without ids (html.Paper.repeatCopy), so its id is "" and it has no rows with ids.
func shownMath(inventory ojson.Object, repeat bool) ojson.Object {
	if !repeat {
		return inventory
	}
	return slices.Clone(inventory).Set("id", "").Set("rows", []any{})
}

// paperSets are the letters the document uses as sets.
func paperSets(nodes map[string]any) mathexport.PaperLetters {
	formulas := []string{}
	for _, node := range nodes {
		if source, ok := asMap(node)["mathml"].(string); ok {
			formulas = append(formulas, source)
		}
	}
	return mathexport.PaperLettersOf(formulas)
}

// mathInventory is the browser's expected inventory of one formula node, its parts in the colours the document records
// (an ink the author hid is not shown).
func mathInventory(node map[string]any, macros mathintent.Macros, base int64, meanings mathexport.Meanings, sets mathexport.PaperLetters, hidden map[string]bool, names func(label, target, text string) string) ojson.Object {
	root := mathexport.ParsePaper(fetchString(node, "mathml"))
	hash := mathexport.MeaningHash(root)
	if alt := mathexport.AltText(root); alt != "" {
		root.SetAttribute("alttext", alt)
	}
	mathexport.FitToPage(root, base)
	recorded := paperdoc.NodeFromMap(node)
	mathexport.SetFrameSizes(root, recorded.FrameSizes, base)
	mathexport.SetInks(root, recorded.MathColors)
	mathexport.SetGrounds(root, recorded.MathGrounds)
	mathexport.SetArrayRows(root, recorded.ArrayRows)
	mathexport.MarkPaperLetters(root, sets)
	projected := mathexport.ParseRaw(mathexport.ProjectPageMeanings(root, node, macros, hash, meanings, func(ink string) string {
		if hidden[ink] {
			return ""
		}
		return ink
	}))
	result := ojson.Object{{"id", fetch(node, "id")}, {"tree", mathTree(projected)}, {"rows", fetch(node, "children")}}
	content, _ := node["content"].([]any)
	var links []any
	for _, link := range mathexport.CellReferences(projected, content, names) {
		links = append(links, ojson.Object{{"href", "#" + link.Target}, {"text", link.Text}, {"label", link.Box}, {"focusable", true}})
	}
	if len(links) > 0 {
		result = result.Set("cellLinks", links)
	}
	return result
}

// mathTree is BrowserCheck#math_tree: as the browser inventory's trim(), a text of Unicode
// space (the no-break space included) is dropped, and a colour is read apart from its element's style.
func mathTree(element *mathexport.Node) ojson.Object {
	children := []any{}
	for _, child := range element.Children {
		if !child.Text {
			children = append(children, mathTree(child))
			continue
		}
		if value := child.Value(); strings.TrimFunc(value, rubySpaceOrBOM) != "" {
			children = append(children, value)
		}
	}
	attributes, color := ojson.Object{}, ""
	for _, attribute := range element.Attrs {
		value := attribute.Value()
		if attribute.Expanded() == "style" {
			value, color = mathexport.CutInk(value)
			if value == "" {
				continue
			}
		}
		attributes = attributes.Set(attribute.Expanded(), value)
	}
	result := ojson.Object{{"tag", element.Name}, {"attributes", attributes}, {"children", children}}
	if color != "" {
		result = result.Set("color", color)
	}
	return result
}

// Only formula IDs with verified hidden ink in the document may disappear.
// The browser must also report the matching aria-hidden mark in its block.
func hiddenFormulas(blocks []projectedNode) []string {
	var ids []string
	for _, block := range blocks {
		for _, raw := range block.body.list() {
			span := asMap(raw)
			if span["type"] == "math" && span["aria_hidden"] == "true" {
				ids = append(ids, toS(span["node"]))
			}
		}
	}
	return ids
}

// unlike names the first elements that do not show although they should, or show although their ink is hidden; "" when there are none.
func unlike(invisible, hidden []string) string {
	var named []string
	for _, id := range invisible {
		if !slices.Contains(hidden, id) {
			named = append(named, id)
		}
	}
	for _, id := range hidden {
		if !slices.Contains(invisible, id) {
			named = append(named, id+" (shown, but hidden in the document)")
		}
	}
	if len(named) == 0 {
		return ""
	}
	return ": " + strings.Join(named[:min(len(named), 5)], ", ")
}

func validateRendering(inventory *domSnapshot, ids, hidden []string) {
	observed := []string{}
	for _, id := range inventory.ids.list() {
		observed = append(observed, toS(id))
	}
	sort.Strings(observed)
	ids = slices.Sorted(slices.Values(ids))
	rejectIf(!slices.Equal(observed, ids), "Browser changed or duplicated anchors")
	verifyPageBreaks(inventory, ids)
	expectEqual(inventory.brokenLinks.required(), int64(0), "Broken browser references")
	verifyCitationBacklinks(inventory)
	verifyContentsLinks(inventory)
	verifyRowLinks(inventory)
	var invisible []string
	for _, id := range inventory.invisible.list() {
		invisible = append(invisible, toS(id))
	}
	rejectIf(!slices.Equal(invisible, hidden), "Invisible browser content"+unlike(invisible, hidden))
	rejectIf(!truthy(inventory.nativeMath.required()) || !truthy(inventory.mathNamespaces.required()), "Native MathML unavailable or invalid")
	for _, fraction := range inventory.fractions.list() {
		rejectIf(!truthy(fraction), "Fraction layout failed")
	}
	for _, stroke := range inventory.strokes.list() {
		rejectIf(!truthy(stroke), "Stroke layout failed")
	}
	if len(inventory.resources.list()) == 0 && equalValues(inventory.unsafeNodes.required(), int64(0)) {
		return
	}
	fail("Unexpected resources or unsafe browser markup")
}

func truthy(value any) bool { return value != nil && value != false }

// pageBreakID is a page-break marker's id (epub.MarkWebPages).
var pageBreakID = regexp.MustCompile(`\Apage-[1-9][0-9]*(?:-[1-9][0-9]*)?\z`)

// Page markers must be named, empty, out of flow, and distinct from other anchors.
func verifyPageBreaks(inventory *domSnapshot, ids []string) {
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	breaks, _ := inventory.pageBreaks.raw.([]any)
	for _, value := range breaks {
		row := asMap(value)
		id, _ := row["id"].(string)
		label, _ := row["label"].(string)
		size, _ := numberOf(row["size"])
		rest, named := strings.CutPrefix(label, "Page ")
		if seen[id] || !pageBreakID.MatchString(id) || !named || strings.TrimSpace(rest) == "" || !truthy(row["empty"]) ||
			!truthy(row["main"]) || !truthy(row["flow"]) || size > 1 {
			fail("Invalid page-break markers")
		}
		seen[id] = true
	}
}

// orderedStructures walks the document and notes in reading order, omitting note roots.
func orderedStructures(document paperView) []projectedNode {
	nodes := document.nodes()
	var result []projectedNode
	var walk func(any)
	walk = func(id any) {
		node := readNode(nodeByID(nodes, id), "children")
		if !slices.Contains(paperdoc.Structures, node.kind.stringValue()) {
			return
		}
		if node.kind.raw != "note" {
			result = append(result, node)
		}
		for _, child := range node.body.list() {
			walk(child)
		}
	}
	walk(document.root.required())
	for _, root := range document.noteOrder.list() {
		walk(root)
	}
	return result
}

// pageAnchors are the page's own anchors beyond the document's nodes: the table of contents when the
// main text has headings, the main element and the index anchors.
func pageAnchors(document paperView) []string {
	nodes := document.nodes()
	// The main element, which the skip link targets (decision 088).
	anchors := []string{htmlkit.MainID}
	for _, id := range document.mainOrder.list() {
		if nodeByID(nodes, id)["type"] == "heading" {
			anchors = append(anchors, htmlkit.ContentsID)
			break
		}
	}
	// The linked index's anchors (decision 084).
	for _, list := range bookindex.Anchors(document.record) {
		for _, anchor := range list {
			anchors = append(anchors, fetchString(anchor, "id"))
		}
	}
	// The long descriptions of figures (decisions 096, 110): each a disclosure and its text.
	for _, span := range imageSpans(document) {
		if span.repeat {
			continue // every printed copy refers to the first disclosure
		}
		if _, described := htmlkit.LongDescription(span.record); described {
			id := toS(span.id.required())
			anchors = append(anchors, htmlkit.DescriptionID(span.record), htmlkit.DetailsID(span.record), id+"-summary")
			if details, ok := span.record["description_details"].(string); ok && strings.TrimSpace(details) != "" {
				anchors = append(anchors, id+"-more")
			}
		}
	}
	// The bibliography run's wrapper (decision 111), when the page writes it: the English page's
	// doc-bibliography div around the entries.
	if id := bibliographyWrapperID(document); id != "" {
		anchors = append(anchors, id)
	}
	return anchors
}

// bibliographyWrapperID is the run's wrapper id, or "" when no run applies or the page is not
// English (the wrapper's name is the English word).
func bibliographyWrapperID(document paperView) string {
	if !htmlkit.English(document.record) {
		return ""
	}
	if _, _, _, ok := htmlkit.BibliographyRun(document.record); !ok {
		return ""
	}
	return htmlkit.BibliographyID(document.record)
}
