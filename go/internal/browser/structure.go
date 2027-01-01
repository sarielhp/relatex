package browser

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

const mediaVersion = "media-1"

// texPoints is 72.27, a variable: Ruby computes 65_536 * 72.27 at run time.
var texPoints = 72.27

func pixels(value any) float64 {
	number, ok := numberOf(value)
	if !ok {
		fail("undefined method '*' for %T", value)
	}
	return number * 96.0 / (65_536 * texPoints)
}

type imageSpan struct {
	repeat, inCell                             bool
	record                                     map[string]any // passed intact to the figure and HTML schema adapters
	id, asset, width, height, depth, placement field
}

func readImageSpan(record map[string]any) imageSpan {
	r := fieldsOf(record)
	return imageSpan{false, false, record, r("id"), r("asset"), r("width_sp"), r("height_sp"), r("depth_sp"), r("placement")}
}

// imageSpans follows reading order, including rich table cells in display order.
func imageSpans(document paperView) []imageSpan {
	var result []imageSpan
	prints := map[string]int{}
	nodes := document.nodes()
	for _, id := range document.blocks() {
		for _, shown := range shownSpans(document.resourceRoot, fetchList(nodeByID(nodes, id), "content")) {
			span := shown.Span
			// A symbol drawn as a picture (an author's QED mark, the duck; decision 176) shows its image as an img,
			// as PaperImages.occurrences counts it (books/0004: "Browser changed paper image count").
			if image, ok := asMap(span)["image"].(map[string]any); ok && fetch(span, "type") == "symbol" {
				span = image
			}
			if fetch(span, "type") == "image" {
				id := fetchString(span, "id")
				prints[id]++
				if shown.Repeat {
					span = maps.Clone(span)
					span["id"] = fmt.Sprintf("%s-print-%d", id, prints[id])
				}
				image := readImageSpan(span)
				image.repeat, image.inCell = shown.Repeat, shown.inCell
				result = append(result, image)
			}
		}
	}
	return result
}

func (p paperView) displayedPaths(spans []imageSpan) map[string]string {
	if len(spans) == 0 {
		return nil
	}
	displayed, _ := figures.Plan(p.resourceRoot, p.record)
	return displayed
}

// withoutSources projects the retained span to the fields a page can show.
func withoutSources(value any) any {
	switch typed := value.(type) {
	case []any:
		projected := make([]any, 0, len(typed))
		for _, item := range typed {
			projected = append(projected, withoutSources(item))
		}
		return projected
	case map[string]any:
		projected := map[string]any{}
		for key, item := range typed {
			projected[key] = withoutSources(item)
		}
		if projected["type"] == "image" {
			// The page shows a figure's description (its alt) but not where the text came from.
			delete(projected, "source")
			delete(projected, "source_file")
			delete(projected, "source_line")
			delete(projected, "alt_provenance")
		}
		if projected["type"] == "reference" || projected["type"] == "math" {
			// The use number groups spans into one link; the run check reads that, the page shows no number.
			delete(projected, "use")
		}
		if projected["type"] == "reference" {
			delete(projected, "page") // its link has no name, which the page's label check judges
		}
		return projected
	default:
		return value
	}
}

// verifyImageFiles checks both displayed and original files against their document digests.
func verifyImageFiles(document paperView, directory string) {
	displayed, originals := figures.Plan(document.resourceRoot, document.record)
	for _, figures := range []struct {
		paths   map[string]string
		problem string
	}{{displayed, "Linked image file changed"}, {originals, "Figure source file changed"}} {
		for _, digest := range sortedKeys(figures.paths) {
			relative := figures.paths[digest]
			if command.FileDigest(filepath.Join(directory, relative)) != digest {
				fail("%s: %s", figures.problem, relative)
			}
		}
	}
}

var imageAttributes = []string{"alt", "data-asset", "data-height-sp", "data-kind", "data-width-sp", "id", "src", "style"}

// validateImages returns all image anchors, including inline SVG ids, and the img count.
func validateImages(inventory *domSnapshot, document paperView) ([]string, int) {
	spans := imageSpans(document)
	images := inventory.images.list()
	rejectIf(len(images) != len(spans), "Browser changed paper image count")
	displayed := document.displayedPaths(spans)
	base := stylemodel.BaseSize(document.record)
	ids, shown := []string{}, 0
	for index, span := range spans {
		image := readImage(images[index])
		asset, ok := fetchMap(document.assets.object(), "items")[span.asset.stringValue()].(map[string]any)
		if !ok {
			lookupFail("key not found: " + inspectValue(span.asset.raw))
		}
		expected := htmlkit.FigurePath(displayed, document.record, span.record)
		if !equalValues([]any{image.id.raw, image.asset.raw, image.src.raw}, []any{span.id.required(), span.asset.required(), expected}) ||
			!truthy(image.visible.required()) {
			fail("Browser changed media bytes, decoding or occurrence")
		}
		_, inline := htmlkit.InlinePicture(document.record, span.record)
		rejectIf(inline != truthy(image.inline.raw), "Browser changed how a figure is shown (inline SVG or img)")
		attributes := slices.Clone(imageAttributes)
		if inline {
			markup := validateInlinePicture(image, span, document)
			ids = append(ids, markup.ids...)
			attributes = append(slices.Clone(inlineAttributes), sortedKeys(markup.root)...)
		} else {
			copied := smallCopy(image, expected)
			rejectIf(!strings.HasSuffix(image.current.stringValue(), "/"+cmp.Or(copied, expected)) || !truthy(image.complete.required()), "Browser changed media bytes, decoding or occurrence")
			if copied != "" {
				validateSmallCopy(image, span, base)
				attributes = append(attributes, "srcset")
			} else {
				validateImageDecoding(image, span, asset)
			}
			shown++
		}
		attributes = append(attributes, recordedAttributes(span)...)
		slices.Sort(attributes)
		attributes = slices.Compact(attributes)
		expectEqual(image.attributes.required(), canonjson.Strings(attributes), "Unexpected paper image attributes")
		validateImageSize(image, span, base)
		ids = append(ids, toS(span.id.required()))
	}
	return ids, shown
}

// recordedAttributes are the attributes an image has only for what the document records of it: its placement, a decorative image's
// role, a long description's reference (decision 096), and the placeholder flag and caption reference of an undescribed image.
func recordedAttributes(span imageSpan) []string {
	var attributes []string
	if span.placement.present {
		attributes = append(attributes, "data-depth-sp", "data-placement")
	}
	if span.record["decorative"] == true {
		attributes = append(attributes, "role")
	}
	if htmlkit.Undescribed(span.record) && span.record["external_link"] == nil {
		attributes = append(attributes, htmlkit.UndescribedAttribute)
	}
	if _, described := htmlkit.LongDescription(span.record); described {
		attributes = append(attributes, "aria-describedby", "aria-details")
	}
	return attributes
}

func validateImageDecoding(image imageObservation, span imageSpan, asset map[string]any) {
	if !span.placement.present {
		expected := asset
		if asset["schema_version"] == mediaVersion {
			expected = fetchMap(asset, "metadata")
		}
		expectEqual([]any{image.naturalWidth.raw, image.naturalHeight.raw}, []any{expected["pixel_width"], expected["pixel_height"]}, "Browser changed source raster decoding")
		return
	}
	for index, intrinsic := range []field{image.naturalWidth, image.naturalHeight} {
		expected := pixels([]field{span.width, span.height}[index].required())
		observed, _ := numberOf(intrinsic.required())
		rejectIf(!(observed > 0) || math.Abs(observed-expected) >= 1.0, "Browser changed SVG intrinsic dimensions")
	}
}

// validateImageSize: the style is the size printed once to six places, as the HTML writes it;
// rounding first and printing after differs on an exact tie (13114596 sp is 265.8203125 px,
// written 265.820312; fifth cohort 1262).
func validateImageSize(image imageObservation, span imageSpan, base int64) {
	rejectIf(image.style.required() != imageStyle(span, base), "Browser changed image style")
	size := pixels
	if span.inCell {
		size = readTableScale(base, image.rem).pixels
	}
	for _, dimension := range [][2]field{{image.width, span.width}, {image.height, span.height}} {
		value, _ := numberOf(dimension[0].required())
		rejectIf(math.Abs(value-roundFloat(size(dimension[1].required()), 6)) >= tolerance, "Browser changed image display geometry")
	}
}

// imageStyle is the inline style the HTML writes for an image span: TeX pixels, or in a table cell
// the table's scale.
func imageStyle(span imageSpan, base int64) string {
	length := func(sp any) string { return htmlkit.Pixels(sp) + "px" }
	if span.inCell {
		length = htmlkit.NewTableScale(base).Length
	}
	style := "width:" + length(span.width.required()) + ";height:" + length(span.height.required())
	if span.placement.present {
		style += ";vertical-align:" + length(negated(span.depth.required()))
	}
	return style
}

// negated is -value in the value's own type: -0 of an Integer is 0, not -0.0.
func negated(value any) any {
	if integer, ok := value.(int64); ok {
		return -integer
	}
	return -number(value)
}

var listTags = map[string]string{"ordered_list": "ol", "unordered_list": "ul", "description_list": "dl", "list_item": "li"}

// listStyleType: a list prints its markers as text (none); an item whose marker a beamer theme
// draws shows its shape (decision 127).
func listStyleType(node map[string]any) string {
	if marker, ok := node["marker"].(map[string]any); ok && node["type"] == "list_item" {
		return fetchString(marker, "shape")
	}
	return "none"
}

func descriptionItemIDs(nodes map[string]any) map[string]bool {
	items := map[string]bool{}
	for _, value := range nodes {
		node, ok := value.(map[string]any)
		if !ok || node["type"] != "description_list" {
			continue
		}
		children, _ := node["children"].([]any)
		for _, child := range children {
			if id, ok := child.(string); ok {
				items[id] = true
			}
		}
	}
	return items
}

func validateLists(inventory *domSnapshot, structures []projectedNode, nodes map[string]any) {
	descItems := descriptionItemIDs(nodes)
	expected := []any{}
	for _, node := range structures {
		kind := node.kind.stringValue()
		if tag, ok := listTags[kind]; ok {
			if kind == "list_item" && descItems[node.id.stringValue()] {
				tag = "div"
			}
			expected = append(expected, toCanon(expectedList{
				ID: node.id.raw, Type: node.kind.raw, Tag: tag,
				ListStyle: listStyleType(nodeByID(nodes, node.id.raw)),
			}))
		}
	}
	expectEqual(inventory.lists.list(), expected, "Browser changed semantic list elements or markers")
}

var floatTypes = []string{"figure_float", "table_float", "float_caption"}

func validateFloats(root string, inventory *domSnapshot, structures []projectedNode, nodes map[string]any) {
	expected := []any{}
	for _, node := range structures {
		kind := node.kind.stringValue()
		if !slices.Contains(floatTypes, kind) {
			continue
		}
		var parent, role any
		if kind != "float_caption" {
			// A named table's float is a group; no figure carries a name (decision 183, amendment 1).
			if htmlkit.FigureGrouped(root, node.record(), nodes) {
				role = "group"
			}
		}
		tag := "figure"
		if kind == "float_caption" {
			parent = floatParent(structures, node.id.required())
			tag = captionTag(structures, nodes, parent, node.id.required())
		}
		expected = append(expected, toCanon(expectedFloat{
			ID: node.id.raw, Type: node.kind.raw, Tag: tag,
			Caption: nil, Role: role, FloatParent: parent,
		}))
	}
	expectEqual(inventory.floats.list(), expected, "Browser changed semantic float/caption associations")
}

// captionTag is the element a caption is written as (htmlkit.CaptionTags): figcaption, or div between
// its float's blocks; figcaption when the caption has no float.
func captionTag(structures []projectedNode, nodes map[string]any, parent, id any) string {
	for _, row := range structures {
		if kind := row.kind.stringValue(); parent != nil && kind != "float_caption" && slices.Contains(floatTypes, kind) && equalValues(row.id.required(), parent) {
			if tag, ok := htmlkit.CaptionTags(row.record(), nodes)[fmt.Sprint(id)]; ok {
				return tag
			}
		}
	}
	return "figcaption"
}

func floatParent(structures []projectedNode, id any) any {
	for _, row := range structures {
		if slices.ContainsFunc(row.body.list(), func(child any) bool { return equalValues(child, id) }) {
			return row.id.required()
		}
	}
	return nil
}

func verifyNotes(inventory *domSnapshot, document paperView) []any {
	notes := []any{}
	var ids []any
	for _, id := range document.noteOrder.list() {
		note := nodeByID(document.nodes(), id)
		backlinks := []any{}
		for _, call := range fetchList(note, "callsites") {
			id := fetch(asMap(call), "id")
			backlinks = append(backlinks, id)
			ids = append(ids, id)
		}
		notes = append(notes, mergeMaps(pickKeys(note, "id", "number", "children", "labels"), map[string]any{"backlinks": backlinks}))
	}
	expectEqual(inventory.notes.list(), notes, "Browser changed paper note links or labels")
	return ids
}

func verifyPageTotals(inventory *domSnapshot, document paperView) {
	expected := []any{}
	for _, node := range document.nodeValues() {
		if node.kind.raw != "document_page_total" {
			continue
		}
		expected = append(expected, toCanon(expectedPageTotal{
			ID: node.id.raw, Count: node.count.raw,
			SourceLabel: optionalField(node.sourceLabel),
			PDFSHA256:   optionalField(node.digest),
			Anchor:      optionalField(node.anchor),
			Text:        "Source PDF: " + toS(node.count.required()) + " pages.",
			Visible:     true,
		}))
	}
	expectEqual(inventory.pageTotals.list(), expected, "Browser changed document page metadata")
}

// safeInventory is the inventory validate_rendering! reads: the document's own images, links
// and linked files set aside.
func safeInventory(inventory *domSnapshot, document paperView, images int) *domSnapshot {
	fonts := readFontCatalog(document.fonts.raw).fileNames()
	fonts = append(fonts, mathexport.PageFonts(document.record)...)
	paths := []string{}
	spans := imageSpans(document)
	displayed := document.displayedPaths(spans)
	for _, span := range spans {
		// A figure shown as inline SVG (decision 146) loads no file.
		if _, inline := htmlkit.InlinePicture(document.record, span.record); inline {
			continue
		}
		if source := htmlkit.FigurePath(displayed, document.record, span.record); !slices.Contains(paths, source) {
			paths = append(paths, source)
		}
	}
	for _, value := range inventory.images.list() {
		if image := readImage(value); image.srcset.present {
			paths = append(paths, smallCopy(image, image.src.stringValue()))
		}
	}
	noticeFiles, noticePictures := noticeResources(inventory, document)
	paths = append(paths, noticeFiles...)
	resources := []any{}
	preview := previewScripts(inventory)
	for _, value := range inventory.resources.list() {
		uri := toS(value)
		if uri != browserFavicon && !linkedFile(uri, paths, "/") && !linkedFile(uri, fonts, "/fonts/") && !linkedFile(uri, preview, "/") {
			resources = append(resources, value)
		}
	}
	unsafe, _ := numberOf(inventory.unsafeNodes.required())
	broken, _ := numberOf(inventory.brokenLinks.required())
	safe := *inventory
	safe.unsafeNodes.raw = int64(unsafe) - int64(images) - int64(noticePictures) - int64(len(preview))
	descriptors := must(extlinks.ReadDescriptors(document.resourceRoot, document.record, true))
	safe.brokenLinks.raw = int64(broken) - int64(len(must(extlinks.AnchoredRecords(document.record, descriptors))))
	safe.resources.raw = resources
	return &safe
}

// linkedFile is linked_file? and linked_font?: a file the document links next to index.html,
// served at the page's origin.
func linkedFile(uri string, names []string, directory string) bool {
	if !strings.HasPrefix(uri, Origin) {
		return false
	}
	for _, name := range names {
		if strings.HasSuffix(uri, directory+name) {
			return true
		}
	}
	return false
}

// previewScripts: the page's own script, preview.js beside it (html.WritePreviewScript), as the
// scripts the inventory may discount; any other script stays unsafe markup.
func previewScripts(inventory *domSnapshot) []string {
	scripts, _ := inventory.scripts.raw.([]any)
	if len(scripts) == 1 && scripts[0] == "preview.js" {
		return []string{"preview.js"}
	}
	return nil
}
