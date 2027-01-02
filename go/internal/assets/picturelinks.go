package assets

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/pdfpage"
)

// A citation TeX sets inside a picture cropped from the PDF (an Inkscape pdf_tex label's
// \cite) has no retained text in the document: the picture is one drawing, so the link would
// be lost. The drawing's SVG carries it instead: an <a> around the glyphs the PDF's cite.KEY
// annotation covers, naming the bibliography entry's block, the target the document's other
// links to that key use. The citations check counts these <a> elements as document links. A
// reference to a label in such a picture (the chapters of a tikzcd diagram, books/0011) is kept the same way.

// pictureCitationLink is one such annotation inside one cropped picture, in the crop's
// coordinates (bp from its top-left, the display SVG's); key is its destination, and printed its rectangle on its page.
type pictureCitationLink struct {
	key     string
	target  string
	rect    [4]float64
	page    int
	printed [4]float64
}

// pdfCitation is a link annotation of the ordinary PDF to a named destination (cite.KEY without biblatex's number), its rectangle in the page's
// shown coordinates (bp from the page's top-left, as the checker's PdfLinks reads it).
type pdfCitation struct {
	page int
	key  string
	rect [4]float64
}

var (
	citationDestination = regexp.MustCompile(`\Acite\.(?:[0-9]+@)?(.+)\z`)
)

// linkReach is how far outside an annotation's rectangle a glyph's origin may lie and still
// be the annotation's: hyperref widens the rectangle by its 1pt link margin, and the crop
// box rounds outward by under a point, so a little reach costs nothing.
const linkReach = 1.5

// addPictureLinks wraps the linked glyphs of every cropped picture's display SVGs in <a>
// elements, matched per placement: a display carries only the annotations of the placement
// it displays (display.placement), never another placement's. An empty pdf means the caller
// already declared that the ordinary PDF could not be read. Links that cannot be placed (the
// annotations unreadable, a display no glyph matches) degrade to a warning diagnostic naming
// the loss; no conversion fails for them here.
func addPictureLinks(printed PrintedLinks, document map[string]any, files map[string][]byte, pictures map[string][]DrawnPicture, diags *diagnostics.Diagnostics) {
	defer func() { _ = recover() }()
	if printed.PDF == "" {
		return
	}
	targets := citationEntryTargets(document)
	for destination, block := range printed.Labels {
		if _, cited := targets[destination]; !cited {
			targets[destination] = block
		}
	}
	if len(targets) == 0 {
		return
	}
	refs := decodePictureAssets(document, files)
	if len(refs) == 0 {
		return
	}
	annotations, ok, reason := readCitationAnnotations(printed.PDF)
	if !ok {
		warnPictureLinkLoss(diags, []string{"the PDF's link annotations could not be read (" + reason + ")"})
		return
	}
	if len(annotations) == 0 {
		return
	}
	failures := []string{}
	words := &pageWords{pdf: printed.PDF}
	for _, ref := range refs {
		byPlacement := pictureLinksByPlacement(ref.sha, pictures, annotations, targets)
		if len(byPlacement) == 0 {
			continue
		}
		if failure := wrapPictureAssetLinks(ref, byPlacement, words); failure != "" {
			failures = append(failures, ref.sha[:12]+": "+failure)
		}
	}
	warnPictureLinkLoss(diags, failures)
}

// warnPictureLinkLoss declares the citations and references in pictures whose links stayed lost, under
// figure.citation_link_lost (warning) in profiles/diagnostics.json, which names this
// loss exactly (link.unsupported stays for links that wrap a graphic or another link).
func warnPictureLinkLoss(diags *diagnostics.Diagnostics, failures []string) {
	if diags == nil || len(failures) == 0 {
		return
	}
	diags.Add("figure.citation_link_lost", fmt.Sprintf("%d picture link(s) could not be carried into their drawing's SVG (%s); the citation or reference prints as plain text in the drawing",
		len(failures), strings.Join(failures, "; ")), int64(len(failures)))
}

// citationEntryTargets is the destination cite.KEY -> the bibliography entry's first block, for keys exactly one
// entry anchors: two items under one key print one destination, and which entry a link to
// the key names is the retained record's, not the drawing's to guess.
func citationEntryTargets(document map[string]any) map[string]string {
	targets := map[string]string{}
	graph, ok := document["citations"].(map[string]any)
	if !ok {
		return targets
	}
	entries, _ := graph["entries"].([]any)
	counts := map[string]int{}
	blocks := map[string]string{}
	for _, raw := range entries {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		key, _ := entry["key"].(string)
		rows, _ := entry["blocks"].([]any)
		if key == "" || len(rows) == 0 {
			continue
		}
		block, _ := rows[0].(string)
		if block == "" {
			continue
		}
		counts[key]++
		blocks[key] = block
	}
	for key, count := range counts {
		if count == 1 {
			targets["cite."+key] = blocks[key]
		}
	}
	return targets
}

// readCitationAnnotations is every link annotation to a named destination of the PDF, read with qpdf as
// the checker's PdfLinks reads it. ok is false (with the reason) when qpdf is missing, fails
// to read the PDF, or its JSON cannot be parsed.
func readCitationAnnotations(pdf string) (annotations []pdfCitation, ok bool, reason string) {
	defer func() {
		if recover() != nil {
			annotations, ok, reason = nil, false, "qpdf JSON could not be read"
		}
	}()
	tool := command.Resolve("qpdf")
	if tool == "" {
		return nil, false, "qpdf not found"
	}
	data, found := pdfpage.JSON(tool, pdf)
	if !found {
		return nil, false, "qpdf failed to read the PDF"
	}
	annotations, err := parseCitationAnnotations(data)
	if err != nil {
		return nil, false, err.Error()
	}
	return annotations, true, ""
}

func parseCitationAnnotations(data []byte) ([]pdfCitation, error) {
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("qpdf JSON: %w", err)
	}
	objects, err := pdfpage.Objects(document)
	if err != nil {
		return nil, err
	}
	deref := func(value any) any {
		if ref, isRef := value.(string); isRef && pdfpage.Reference.MatchString(ref) {
			if object, found := objects["obj:"+ref].(map[string]any); found {
				return object["value"]
			}
		}
		return value
	}
	pages, _ := document["pages"].([]any)
	annotations := []pdfCitation{}
	for _, raw := range pages {
		annotations = append(annotations, pageCitationAnnotations(raw, deref)...)
	}
	return annotations, nil
}

// pageCitationAnnotations is the link annotations of one qpdf page, in shown coordinates.
func pageCitationAnnotations(raw any, deref func(any) any) []pdfCitation {
	page, _ := raw.(map[string]any)
	number := int(pdfpage.Number(page["pageposfrom1"]))
	dict := pdfpage.Dict(deref(page["object"]))
	if dict == nil || number == 0 {
		return nil
	}
	box := inheritedBox(dict, deref)
	rotation := inheritedRotation(dict, deref)
	annotations := []pdfCitation{}
	for _, ref := range pdfpage.Array(deref(dict["/Annots"])) {
		if annotation, found := annotationCitation(ref, number, box, rotation, deref); found {
			annotations = append(annotations, annotation)
		}
	}
	return annotations
}

// annotationCitation is one annotation as a pdfCitation when it is a link to a named destination.
func annotationCitation(ref any, page int, box [4]float64, rotation int, deref func(any) any) (pdfCitation, bool) {
	annotation := pdfpage.Dict(deref(ref))
	if annotation == nil || annotation["/Subtype"] != "/Link" {
		return pdfCitation{}, false
	}
	key, found := linkDestination(annotation, deref)
	if !found {
		return pdfCitation{}, false
	}
	rect, found := pdfpage.Rect(pdfpage.Array(deref(annotation["/Rect"])), deref)
	if !found {
		return pdfCitation{}, false
	}
	return pdfCitation{page: page, key: key, rect: shownRect(box, rotation, rect)}, true
}

// inheritedBox is a page's CropBox, else its MediaBox, each inherited from its parents as
// PDF allows, dereferenced to four numbers.
func inheritedBox(page map[string]any, deref func(any) any) [4]float64 {
	for _, key := range []string{"/CropBox", "/MediaBox"} {
		if rect, found := pdfpage.Rect(pdfpage.Array(pdfpage.Inherited(page, key, deref)), deref); found {
			return rect
		}
	}
	return [4]float64{}
}

func inheritedRotation(page map[string]any, deref func(any) any) int {
	value := pdfpage.Inherited(page, "/Rotate", deref)
	if number, isNumber := value.(float64); isNumber {
		return normalizeRotation(int(number))
	}
	return 0
}

// normalizeRotation is a /Rotate in 0, 90, 180 or 270: a negative value (-90) turns as 270.
func normalizeRotation(degrees int) int {
	rotation := degrees % 360
	if rotation < 0 {
		rotation += 360
	}
	return rotation
}

// linkDestination is the name an annotation leads to, biblatex's cite.0@KEY as cite.KEY.
func linkDestination(annotation map[string]any, deref func(any) any) (string, bool) {
	dest, _ := deref(annotation["/Dest"]).(string)
	if dest == "" {
		// An action of another kind leads out of the document: GoToR to a place of the same name in another file.
		if action := pdfpage.Dict(deref(annotation["/A"])); action != nil && action["/S"] == "/GoTo" {
			dest, _ = action["/D"].(string)
		}
	}
	// qpdf marks a text string "u:" (unicode) or "b:" (binary).
	dest = strings.TrimPrefix(strings.TrimPrefix(dest, "u:"), "b:")
	if match := citationDestination.FindStringSubmatch(dest); match != nil {
		dest = "cite." + match[1]
	}
	return dest, dest != ""
}

// shownRect is a PDF rectangle (bottom-left origin, page's own space) in the shown page's
// coordinates (top-left origin, y down), turned clockwise by rotation.
func shownRect(box [4]float64, rotation int, rect [4]float64) [4]float64 {
	shown := func(x, y float64) (float64, float64) {
		switch rotation {
		case 90:
			return y - box[1], x - box[0]
		case 180:
			return box[2] - x, y - box[1]
		case 270:
			return box[3] - y, box[2] - x
		default:
			return x - box[0], box[3] - y
		}
	}
	x0, y0 := shown(rect[0], rect[1])
	x1, y1 := shown(rect[2], rect[3])
	return [4]float64{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)}
}

// pictureLinksByPlacement are the annotations inside each placement of one cropped picture,
// keyed by the placement's display id (DrawnPicture.PlacementID, the display.placement a
// display SVG carries): placements of one asset never share links, so an asset placed twice
// links each display only with its own placement's annotations. Placements sharing one
// display id (one display shown twice) union their links for that display.
func pictureLinksByPlacement(sha string, pictures map[string][]DrawnPicture, annotations []pdfCitation, targets map[string]string) map[string][]pictureCitationLink {
	byPlacement := map[string][]pictureCitationLink{}
	for _, placement := range pictures["rendered/"+sha+".pdf"] {
		links := pictureLinksForPlacement(placement, annotations, targets)
		if len(links) == 0 {
			continue
		}
		byPlacement[placement.PlacementID] = mergeLinks(byPlacement[placement.PlacementID], links)
	}
	return byPlacement
}

func mergeLinks(current, added []pictureCitationLink) []pictureCitationLink {
	seen := map[string]bool{}
	for _, link := range current {
		seen[linkID(link)] = true
	}
	for _, link := range added {
		if !seen[linkID(link)] {
			seen[linkID(link)] = true
			current = append(current, link)
		}
	}
	return current
}

func linkID(link pictureCitationLink) string {
	return fmt.Sprintf("%s %.2f %.2f %.2f %.2f", link.target, link.rect[0], link.rect[1], link.rect[2], link.rect[3])
}

// pictureLinksForPlacement are the annotations inside one placement, their rectangles
// relative to the placement box (the crop the display SVG shows).
func pictureLinksForPlacement(placement DrawnPicture, annotations []pdfCitation, targets map[string]string) []pictureCitationLink {
	links := []pictureCitationLink{}
	seen := map[string]bool{}
	box := placement.Box
	for _, annotation := range annotations {
		target, found := targets[annotation.key]
		if !found || annotation.page != placement.Page {
			continue
		}
		centreX := (annotation.rect[0] + annotation.rect[2]) / 2
		centreY := (annotation.rect[1] + annotation.rect[3]) / 2
		if centreX < box[0] || centreX > box[2] || centreY < box[1] || centreY > box[3] {
			continue
		}
		link := pictureCitationLink{key: annotation.key, target: target, page: annotation.page, printed: annotation.rect, rect: [4]float64{
			annotation.rect[0] - box[0], annotation.rect[1] - box[1], annotation.rect[2] - box[0], annotation.rect[3] - box[1]}}
		if seen[linkID(link)] {
			continue
		}
		seen[linkID(link)] = true
		links = append(links, link)
	}
	return links
}

// wrapPictureAssetLinks puts one <a> per link around its glyphs in each display SVG, with
// only the links of that display's own placement. It returns why nothing (or not every owed
// display) could be linked: "" when every display carrying links was linked.
func wrapPictureAssetLinks(ref pictureAssetRef, byPlacement map[string][]pictureCitationLink, words *pageWords) (failure string) {
	defer func() {
		if recover() != nil {
			failure = "its display SVG could not be parsed"
		}
	}()
	_, displays := ref.readDisplays()
	replaced := []pictureDisplay{}
	owed, linked := 0, 0
	for _, display := range displays {
		links := linksForDisplay(display, byPlacement)
		if len(links) == 0 {
			continue
		}
		owed++
		root := parseREXML(string(display.svg))
		count := 0
		wrapLinkedChildren(root, links, &count, identityAffine)
		count += addLinkAreas(root, links, words)
		if count == 0 {
			continue
		}
		linked++
		var out strings.Builder
		root.write(&out)
		replaced = append(replaced, pictureDisplay{key: display.key,
			svg: mediamodel.ValidateSVG([]byte(out.String())), placement: display.placement})
	}
	if len(replaced) > 0 {
		ref.writeDisplays(replaced)
	}
	switch {
	case owed == 0:
		return "no display carries the placement its annotation was read for"
	case linked < owed:
		return "no glyph in a display SVG matched its citation annotation"
	default:
		return ""
	}
}

// linksForDisplay is the links of a display's own placement (display.placement). A placement
// recorded without an id (legacy pictures) keys its links under "" and serves every display;
// a display without placement information takes the sole placement's links.
func linksForDisplay(display pictureDisplay, byPlacement map[string][]pictureCitationLink) []pictureCitationLink {
	if links, found := byPlacement[displayPlacementID(display)]; found {
		return links
	}
	if links, found := byPlacement[""]; found {
		return links
	}
	if display.placement == nil && len(byPlacement) == 1 {
		for _, links := range byPlacement {
			return links
		}
	}
	return nil
}

// displayPlacementID is a display's placement id: the string a representation stores, or the
// id of the placement map a legacy representation stores.
func displayPlacementID(display pictureDisplay) string {
	switch placement := display.placement.(type) {
	case string:
		return placement
	case map[string]any:
		id, _ := placement["id"].(string)
		return id
	default:
		return ""
	}
}

var pictureSkip = map[string]bool{"defs": true, "clipPath": true, "mask": true, "pattern": true, "symbol": true}

// svgMatrix is an SVG matrix(a,b,c,d,e,f): x'=ax+cy+e, y'=bx+dy+f.
type svgMatrix [6]float64

var identityAffine = svgMatrix{1, 0, 0, 1, 0, 0}

// composeAffine is parent after child: the transform of a glyph under transformed ancestors.
func composeAffine(parent, child svgMatrix) svgMatrix {
	return svgMatrix{
		float64(parent[0]*child[0]) + float64(parent[2]*child[1]),
		float64(parent[1]*child[0]) + float64(parent[3]*child[1]),
		float64(parent[0]*child[2]) + float64(parent[2]*child[3]),
		float64(parent[1]*child[2]) + float64(parent[3]*child[3]),
		float64(parent[0]*child[4]) + float64(parent[2]*child[5]) + parent[4],
		float64(parent[1]*child[4]) + float64(parent[3]*child[5]) + parent[5],
	}
}

func (matrix svgMatrix) apply(x, y float64) (float64, float64) {
	return float64(matrix[0]*x) + float64(matrix[2]*y) + matrix[4], float64(matrix[1]*x) + float64(matrix[3]*y) + matrix[5]
}

// nodeMatrix is an element's own transform, identity when it has none; ok is false for a
// transform that is not a matrix(...) (its subtree cannot be placed reliably).
func nodeMatrix(node *rxNode) (svgMatrix, bool) {
	raw, has := node.attribute("transform")
	if !has {
		return identityAffine, true
	}
	matrix, ok := parseMatrix(raw)
	return svgMatrix(matrix), ok
}

// wrapLinkedChildren rewrites node's children: consecutive glyph outlines in one link
// become one <a>, a text element is split at its linked characters, anything else recurses.
// parent is the accumulated transform of node's ancestors (its own <g> transforms included
// as the recursion descends), so a glyph's place is read in the display's coordinates.
func wrapLinkedChildren(node *rxNode, links []pictureCitationLink, count *int, parent svgMatrix) {
	if node.kind != "element" || pictureSkip[localName(node.name)] {
		return
	}
	own, ok := nodeMatrix(node)
	if !ok {
		return
	}
	accumulated := composeAffine(parent, own)
	children := node.children
	out := make([]*rxNode, 0, len(children))
	for index := 0; index < len(children); {
		child := children[index]
		switch {
		case child.kind == "element" && localName(child.name) == "text":
			replacements, added := splitLinkedText(child, links, accumulated)
			out = append(out, replacements...)
			*count += added
			index++
		case glyphUse(child):
			if link, found := glyphLink(child, links, accumulated); found {
				run, next := linkedGlyphRun(children, index, link, links, accumulated)
				out = append(out, linkElement(links[link], run))
				*count++
				index = next
			} else {
				out = append(out, child)
				index++
			}
		default:
			if child.kind == "element" {
				wrapLinkedChildren(child, links, count, accumulated)
			}
			out = append(out, child)
			index++
		}
	}
	node.children = joinedLinks(out)
}

// joinedLinks puts neighbours that are one link together: its words are texts and its spaces outlines ("Ch. 2"). Such a link says its words,
// with the spaces, as its name.
func joinedLinks(children []*rxNode) []*rxNode {
	out := make([]*rxNode, 0, len(children))
	last := -1 // the link that only white space follows so far
	for _, child := range children {
		switch {
		case child.kind == "text" && strings.TrimSpace(child.text) == "":
			out = append(out, child)
			continue
		case last >= 0 && linkTarget(child) != "" && linkTarget(child) == linkTarget(out[last]):
			out[last].children = append(out[last].children, child.children...)
			out = out[:last+1]
			out[last].attrs = append(slices.DeleteFunc(out[last].attrs, func(pair [2]string) bool { return pair[0] == "aria-label" }),
				[2]string{"aria-label", strings.TrimSpace(linkWords(out[last]))})
			continue
		}
		last = -1
		if linkTarget(child) != "" {
			last = len(out)
		}
		out = append(out, child)
	}
	return out
}

// linkTarget is where a link element leads, "" for anything else.
func linkTarget(node *rxNode) string {
	if node.kind != "element" || node.name != "a" {
		return ""
	}
	target, _ := node.attribute("href")
	return target
}

// linkWords are the characters a link shows, of its texts and its glyph outlines.
func linkWords(node *rxNode) string {
	if node.kind == "text" {
		return node.text
	}
	own, _ := node.attribute("data-text")
	words := []string{own}
	for _, child := range node.children {
		words = append(words, linkWords(child))
	}
	return strings.Join(words, "")
}

// linkedGlyphRun is the run of sibling glyph outlines belonging to link starting at index
// (whitespace text between two of them rides along), and the index after the run.
func linkedGlyphRun(children []*rxNode, index int, link int, links []pictureCitationLink, parent svgMatrix) ([]*rxNode, int) {
	run := []*rxNode{children[index]}
	next := index + 1
	for next < len(children) {
		child := children[next]
		if child.kind == "text" && strings.TrimSpace(child.text) == "" {
			look := nextLinkedGlyph(children, next, link, links, parent)
			if look < 0 {
				break
			}
			run = append(run, children[next:look]...)
			next = look
			continue
		}
		if !glyphUse(child) || !sameLink(child, link, links, parent) {
			break
		}
		run = append(run, child)
		next++
	}
	return run, next
}

// nextLinkedGlyph is the index of the next glyph of link after the layout whitespace at
// from, or -1 when the whitespace is not between two glyphs of the link.
func nextLinkedGlyph(children []*rxNode, from, link int, links []pictureCitationLink, parent svgMatrix) int {
	look := from
	for look < len(children) && children[look].kind == "text" && strings.TrimSpace(children[look].text) == "" {
		look++
	}
	if look < len(children) && glyphUse(children[look]) && sameLink(children[look], link, links, parent) {
		return look
	}
	return -1
}

func sameLink(use *rxNode, link int, links []pictureCitationLink, parent svgMatrix) bool {
	found, ok := glyphLink(use, links, parent)
	return ok && found == link
}

// glyphUse is a painted glyph outline: a <use data-text>.
func glyphUse(node *rxNode) bool {
	if node.kind != "element" || localName(node.name) != "use" {
		return false
	}
	_, ok := node.attribute("data-text")
	return ok
}

// glyphLink is the index of the link whose rectangle holds the glyph's origin in the
// display's coordinates: its own transform composed under its ancestors' (parent).
func glyphLink(use *rxNode, links []pictureCitationLink, parent svgMatrix) (int, bool) {
	own, ok := nodeMatrix(use)
	if !ok {
		return 0, false
	}
	x, y := composeAffine(parent, own).apply(0, 0)
	return linkAt(x, y, links)
}

func linkAt(x, y float64, links []pictureCitationLink) (int, bool) {
	for index, link := range links {
		rect := link.rect
		if x >= rect[0]-linkReach && x <= rect[2]+linkReach && y >= rect[1]-linkReach && y <= rect[3]+linkReach {
			return index, true
		}
	}
	return 0, false
}

func linkElement(link pictureCitationLink, children []*rxNode) *rxNode {
	return &rxNode{kind: "element", name: "a",
		attrs:    [][2]string{{"href", "#" + link.target}, {"style", "text-decoration:none"}},
		children: children}
}

// splitLinkedText is a text element cut at its linked characters: each run of tspans lying
// in one link becomes that link's <a> around its own text element (same face, same x per
// character), the rest stays as text. A text the reading cannot place is left whole. parent
// is the accumulated transform of the text's ancestors.
func splitLinkedText(text *rxNode, links []pictureCitationLink, parent svgMatrix) ([]*rxNode, int) {
	tspans, ok := textTspans(text)
	if !ok || len(tspans) == 0 {
		return []*rxNode{text}, 0
	}
	indices, linked, placed := tspanLinkIndices(text, tspans, links, parent)
	if !placed || !linked {
		return []*rxNode{text}, 0
	}
	return groupLinkedTspans(text, tspans, indices, links)
}

// textTspans is a text element's tspans; ok is false when it holds anything else. Layout
// whitespace between tspans is dropped, as replaceGlyphs drops it.
func textTspans(text *rxNode) ([]*rxNode, bool) {
	tspans := []*rxNode{}
	for _, child := range text.children {
		switch {
		case child.kind == "element" && localName(child.name) == "tspan":
			tspans = append(tspans, child)
		case child.kind == "text" && strings.TrimSpace(child.text) == "":
		default:
			return nil, false
		}
	}
	return tspans, true
}

// tspanLinkIndices is, per tspan, the index of the link holding its character (-1 when
// none); placed is false when a character's place cannot be read.
func tspanLinkIndices(text *rxNode, tspans []*rxNode, links []pictureCitationLink, parent svgMatrix) (indices []int, linked, placed bool) {
	indices = make([]int, len(tspans))
	for position, tspan := range tspans {
		indices[position] = -1
		x, y, ok := tspanOrigin(text, tspan, parent)
		if !ok {
			return nil, false, false
		}
		if index, found := linkAt(x, y, links); found {
			indices[position] = index
			linked = true
		}
	}
	return indices, linked, true
}

// groupLinkedTspans cuts the tspans into runs of one link (or none), each run in a clone of
// the text element, a linked run inside its <a>.
func groupLinkedTspans(text *rxNode, tspans []*rxNode, indices []int, links []pictureCitationLink) ([]*rxNode, int) {
	out := []*rxNode{}
	count := 0
	for start := 0; start < len(tspans); {
		end := start + 1
		for end < len(tspans) && indices[end] == indices[start] {
			end++
		}
		clone := &rxNode{kind: "element", name: text.name, attrs: slices.Clone(text.attrs), children: tspans[start:end]}
		if indices[start] >= 0 {
			out = append(out, linkElement(links[indices[start]], []*rxNode{clone}))
			count++
		} else {
			out = append(out, clone)
		}
		start = end
	}
	return out, count
}

// tspanOrigin is where a tspan's character sits in the display: its x (and y) placed by the
// text element's transform under its ancestors' (parent), or by its own x and the text's y
// when it has none.
func tspanOrigin(text, tspan *rxNode, parent svgMatrix) (float64, float64, bool) {
	x, ok := firstNumber(tspan, "x")
	if !ok {
		x, ok = firstNumber(text, "x")
		if !ok {
			return 0, 0, false
		}
	}
	y, _ := firstNumber(tspan, "y")
	if _, hasY := tspan.attribute("y"); !hasY {
		y, _ = firstNumber(text, "y")
	}
	own, parsed := nodeMatrix(text)
	if !parsed {
		return 0, 0, false
	}
	placedX, placedY := composeAffine(parent, own).apply(x, y)
	return placedX, placedY, true
}

// firstNumber is the first number of an attribute's list ("12" of "12 0").
func firstNumber(node *rxNode, name string) (float64, bool) {
	raw, ok := node.attribute(name)
	if !ok {
		return 0, false
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return 0, false
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	return value, err == nil
}
