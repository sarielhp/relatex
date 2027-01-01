package pdftag

import (
	"cmp"
	"fmt"
	"html"
	"slices"
	"strings"
)

// The catalog's tagging entries, the XMP identification and the link annotations' structure.

// catalog marks the document tagged, names its language and title and identifies PDF/UA-2.
func (w *treeWriter) catalog(treeRoot string) {
	ref := w.file.root()
	dict := copyDict(w.file.refDict(ref))
	dict["/StructTreeRoot"] = pdfStringValue(treeRoot)
	dict["/MarkInfo"] = w.markInfo(dict["/MarkInfo"])
	dict["/Lang"] = pdfStringValue("u:" + w.language)
	preferences := copyDict(w.file.dict(dict["/ViewerPreferences"]))
	preferences["/DisplayDocTitle"] = pdfBool(true)
	dict["/ViewerPreferences"] = preferences
	if properties := w.withoutAutoStates(dict["/OCProperties"]); properties != nil {
		dict["/OCProperties"] = properties
	}
	dict["/Metadata"] = pdfStringValue(w.file.addStream(pdfDict{"/Type": pdfStringValue("/Metadata"), "/Subtype": pdfStringValue("/XML")},
		[]byte(xmp(w.title, w.language))))
	w.file.set(ref, dict)
}

func (w *treeWriter) markInfo(value pdfValue) pdfValue {
	existing := w.file.dict(value)
	marked := copyDict(existing)
	marked["/Marked"] = pdfBool(true)
	if ref := textOf(value); existing != nil && isRef(ref) {
		w.file.set(ref, marked)
		return value
	}
	return marked
}

// withoutAutoStates is the optional content properties without the AS key of any configuration
// (PDF/UA-2 8.7-2: pdfTeX's ocg package writes one with a View, a Print and an Export entry), nil
// when there are none to change. The View entry is folded into the configuration first: an OCG whose
// Usage says its View state is OFF (ON) is listed OFF (taken off the list), as a viewer applies the
// entry, so the pages show what they showed. Print and Export say nothing about the screen.
func (w *treeWriter) withoutAutoStates(value pdfValue) pdfDict {
	properties := w.file.dict(value)
	if properties == nil {
		return nil
	}
	result, changed := copyDict(properties), false
	list := slices.Clone(w.file.array(properties["/Configs"]))
	configs := append(pdfArray{properties["/D"]}, list...)
	for index, config := range configs {
		dict := w.file.dict(config)
		if dict == nil || dict["/AS"] == nil {
			continue
		}
		dict = w.foldViewState(dict)
		delete(dict, "/AS")
		changed = true
		if index == 0 {
			result["/D"] = dict
		} else {
			list[index-1] = dict
		}
	}
	if !changed {
		return nil
	}
	if len(list) > 0 {
		result["/Configs"] = list
	}
	return result
}

// foldViewState returns a copy of the configuration with its AS array's View entries applied to
// its OFF list.
func (w *treeWriter) foldViewState(config pdfDict) pdfDict {
	result := copyDict(config)
	off := slices.Clone(w.file.array(config["/OFF"]))
	for _, entry := range w.file.array(config["/AS"]) {
		state := w.file.dict(entry)
		if state.text("/Event") != "/View" {
			continue
		}
		for _, group := range w.file.array(state["/OCGs"]) {
			view := w.file.dict(w.file.dict(w.file.dict(group)["/Usage"])["/View"])
			switch view.text("/ViewState") {
			case "/OFF":
				if !slices.ContainsFunc(off, func(item pdfValue) bool { return pdfValueEqual(item, group) }) {
					off = append(off, group)
				}
			case "/ON":
				off = slices.DeleteFunc(off, func(item pdfValue) bool { return pdfValueEqual(item, group) })
			}
		}
	}
	delete(result, "/OFF")
	if len(off) > 0 {
		result["/OFF"] = off
	}
	return result
}

// byteOrderMark begins an XMP packet's begin attribute.
const byteOrderMark = string(rune(0xfeff))

// xmp is the metadata packet: title, language and the PDF/UA-2 identification.
func xmp(title, language string) string {
	title, language = html.EscapeString(title), html.EscapeString(language)
	return `<?xpacket begin="` + byteOrderMark + `" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/"
    xmlns:pdfuaid="http://www.aiim.org/pdfua/ns/id/" xmlns:pdf="http://ns.adobe.com/pdf/1.3/"
    xmlns:xmp="http://ns.adobe.com/xap/1.0/">
   <dc:title><rdf:Alt><rdf:li xml:lang="x-default">` + title + `</rdf:li></rdf:Alt></dc:title>
   <dc:language><rdf:Bag><rdf:li>` + language + `</rdf:li></rdf:Bag></dc:language>
   <dc:format>application/pdf</dc:format>
   <pdfuaid:part>2</pdfuaid:part>
   <pdfuaid:rev>2024</pdfuaid:rev>
   <pdf:Producer>relatex (tagged from the model, route 2)</pdf:Producer>
   <xmp:CreatorTool>relatex</xmp:CreatorTool>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`
}

// textRoles are the leaves a link inside their text becomes a kid of.
var textRoles = map[string]bool{"P": true, "Code": true, "H1": true, "H2": true, "H3": true, "H4": true, "H5": true,
	"H6": true, "Caption": true, "TD": true, "TH": true}

// linkAnnotations gives each link annotation of a page a Link element, inside the text it covers
// or at the end of the document, and the annotation its structure key and description. A link over artifacts is one.
func (w *treeWriter) linkAnnotations(index int, p page, root *selem) {
	annots := w.file.array(p.dict["/Annots"])
	if len(annots) == 0 {
		return
	}
	frame := w.file.frameOf(p)
	for _, value := range annots {
		ref := textOf(value)
		annot := w.file.refDict(ref)
		if annot == nil || !isRef(ref) {
			continue
		}
		role := "Annot"
		switch annot.text("/Subtype") {
		case "/Link":
			role = "Link"
		case "/Widget":
			role = "Form" // PDF/UA-2 8.10.1: a widget belongs to a Form element
		}
		if role == "Link" && w.overArtifacts(ref, index+1, frame) {
			w.t.report.ArtifactLinks++
			w.linkRefs = append(w.linkRefs, ref)
			continue
		}
		key := len(w.pages) + len(w.annots)
		w.annots = append(w.annots, "")
		element, over := w.t.linkElements[ref], ""
		if element == nil && role == "Link" {
			element = w.linkAround(annot, index+1, frame)
		}
		if element == nil {
			element = &selem{role: role}
			over = w.placeLink(element, index+1, w.file.array(annot["/Rect"]), frame, root)
		}
		reference := &objectReference{object: ref, page: p.ref, key: key}
		if element.objr == nil {
			element.objr = reference
		} else {
			element.more = append(element.more, reference)
		}
		dict := copyDict(annot)
		dict["/StructParent"] = pdfInt(key)
		if _, has := dict["/Contents"]; !has {
			dict["/Contents"] = pdfStringValue("u:" + w.linkText(annot, cmp.Or(over, element.name)))
		}
		w.file.set(ref, dict)
		w.links++
		w.linkRefs = append(w.linkRefs, ref)
	}
}

// overArtifacts reports whether a link that stays in the document lies over nothing of the structure tree: the title in
// the head of each slide, Beamer's navigation symbols, the end of a citation's box on the next line. It would be a link
// without words at the document's end. A link out of the document says where it leads and stays, unless a Link of the text
// leads there and words are printed under it, or it has no size: a running head repeats the authors' links on every page, an icon does not, and a link broken over
// two lines may leave an empty box.
// One stays too whose words the model knows, though its box may be too narrow to hold them (an author's mark set in no
// width). A picture that the box only touches, a slide's block that reaches the line at its foot, is not what the link is
// for.
func (w *treeWriter) overArtifacts(ref string, number int, frame pageFrame) bool {
	annot := w.file.refDict(ref)
	_, direct := annot["/Dest"]
	action := w.file.dict(annot["/A"]).text("/S")
	at := slices.IndexFunc(w.t.prepared, func(page *prepared) bool { return page.number == number })
	inside := direct || action == "/GoTo" || action == "/Named"
	if at < 0 || w.t.linkElements[ref] != nil || !inside && !w.repeats(annot) {
		return false
	}
	page := w.t.prepared[at]
	if page.mapper == nil || page.failure != "" {
		return false
	}
	boxes := rectangles(annot, frame)
	free := inside || !slices.ContainsFunc(boxes, hasArea)
	for ordinal, glyph := range w.t.painted[number] {
		if !slices.ContainsFunc(boxes, glyph.inBox) {
			continue
		}
		ref := glyphRef{number, ordinal}
		if w.t.pictured[ref] != "" || w.t.binding.leafOf[ref] != "" {
			return false
		}
		free = true
	}
	w.eachPicture(page, func(_ *selem, picture bounds) {
		free = free && !slices.ContainsFunc(boxes, func(box bounds) bool {
			common := box.intersect(picture)
			return common[2]-common[0] > pictureSlack && common[3]-common[1] > pictureSlack
		})
	})
	return free
}

// repeats reports whether a Link of the text leads where an annotation leads.
func (w *treeWriter) repeats(annot pdfDict) bool {
	for ref := range w.t.linkElements {
		if w.file.sameTarget(annot, w.file.refDict(ref)) {
			return true
		}
	}
	return false
}

// linkAround is the Link that holds all the text an annotation lies over and leads where it leads: \hyperref around a
// \ref writes an annotation for each, and the number was announced as a link again. PDF/UA-2 allows several annotations in
// a Link when they have one target. Nil when there is none.
func (w *treeWriter) linkAround(annot pdfDict, number int, frame pageFrame) *selem {
	boxes := rectangles(annot, frame)
	around := ""
	for ordinal, glyph := range w.t.painted[number] {
		leaf := w.t.binding.leafOf[glyphRef{number, ordinal}]
		if leaf == "" || !slices.ContainsFunc(boxes, glyph.inBox) {
			continue
		}
		if w.t.linkHosts[leaf] == nil || around != "" && leaf != around {
			return nil
		}
		around = leaf
	}
	element := w.t.builder.leaves[around]
	if element == nil || element.role != "Link" || element.objr == nil {
		return nil
	}
	if !w.file.sameTarget(annot, w.file.refDict(element.objr.object)) {
		return nil
	}
	return element
}

// placeLink puts a Link without text of its own inside the first text leaf whose glyph lies in the annotation's
// rectangle, or right after the formula or figure whose glyphs lie there (a \cite in an equation), or in the text beside
// it (besideText), or right after the picture under it, else at the end of the document. It returns the text under the rectangle there, which another Link of the text may hold.
func (w *treeWriter) placeLink(element *selem, number int, rect pdfArray, frame pageFrame, root *selem) (over string) {
	box := rectBounds(rect, frame)
	var host *selem
	var first glyphRef
	var text strings.Builder
	for ordinal, glyph := range w.t.painted[number] {
		if !glyph.inBox(box) {
			continue
		}
		under := w.readIn(cmp.Or(w.t.pictured[glyphRef{number, ordinal}], w.t.binding.leafOf[glyphRef{number, ordinal}]))
		if under == nil {
			continue
		}
		if host == nil || textRoles[under.role] && !textRoles[host.role] {
			host, first = under, glyphRef{number, ordinal}
			text.Reset()
		}
		if under == host {
			text.WriteString(glyph.text)
		}
	}
	if host == nil {
		if host, first = w.besideText(number, box); host != nil {
			element.first = first
			host.kids = append(host.kids, element)
			return ""
		}
		host = w.pictureUnder(number, box)
	}
	switch {
	case host != nil && textRoles[host.role]:
		element.first = first
		host.kids = append(host.kids, element)
	case host == nil || !root.insertAfter(host, element):
		root.kids = append(root.kids, element)
		return ""
	}
	return text.String()
}

// insertAfter puts a Link into the tree right after another element and the Links that already follow it; false when the
// tree does not hold the element.
func (s *selem) insertAfter(place, link *selem) bool {
	at := slices.Index(s.kids, place)
	if at < 0 {
		return slices.ContainsFunc(s.kids, func(kid *selem) bool { return kid.insertAfter(place, link) })
	}
	for at++; at < len(s.kids) && s.kids[at].after == place; {
		at++
	}
	link.after = place
	s.kids = slices.Insert(s.kids, at, link)
	return true
}

// linkText describes a link annotation that has no Contents: by its target, by the name of the reference it is, or by the
// text it lies over in a formula or figure, which the Link beside it does not hold.
func (w *treeWriter) linkText(annot pdfDict, over string) string {
	if over = strings.TrimSpace(over); over != "" {
		return "Go to " + over
	}
	action := w.file.dict(annot["/A"])
	switch action.text("/S") {
	case "/URI":
		return "Link to " + pdfText(action["/URI"])
	case "/Named":
		return "Go to the " + strings.ToLower(strings.TrimPrefix(fmt.Sprint(action["/N"]), "/")) + " page"
	case "/GoTo":
		return "Go to " + pdfText(action["/D"])
	}
	if dest, ok := annot["/Dest"]; ok {
		return "Go to " + pdfText(dest)
	}
	return "Link"
}

// pdfText is a qpdf JSON string or name as text.
func pdfText(value pdfValue) string {
	v, ok := value.(pdfStringValue)
	if !ok {
		return "a place in the document"
	}
	text := string(v)
	for _, prefix := range []string{"u:", "/"} {
		if after, ok := strings.CutPrefix(text, prefix); ok {
			return after
		}
	}
	if strings.HasPrefix(text, "b:") {
		return "a place in the document"
	}
	return text
}
