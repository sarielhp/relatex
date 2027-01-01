package pdftag

import (
	"cmp"
	"math"
	"strings"
)

// Structure destinations (PDF/UA-2 8.8): every link and outline item that goes to a place in the
// document also names the structure element there: what the document's own references to it lead to (linktargets.go), else
// the first one the place shows (destplaces.go).

// destinations adds structure destinations to the links and the outline.
func (w *treeWriter) destinations(root *selem) {
	resolver := &destResolver{w: w, places: w.places(root), root: w.refs[root], pageIndex: map[string]int{}, known: w.t.knownTargets()}
	for index, p := range w.pages {
		resolver.pageIndex[p.ref] = index
	}
	w.finishMadeLinks(resolver.places)
	for _, ref := range w.linkRefs {
		if _, made := w.t.made[ref]; made {
			continue
		}
		dict := copyDict(w.file.refDict(ref))
		if resolver.retarget(ref, dict) {
			w.file.set(ref, dict)
		}
	}
	catalog := copyDict(w.file.refDict(w.file.root()))
	outlines := w.file.dict(catalog["/Outlines"])
	resolver.outline(outlines["/First"], 0)
	if open, ok := catalog["/OpenAction"]; ok {
		wrapper := pdfDict{"/A": open}
		if _, isArray := w.file.resolve(open).(pdfArray); isArray {
			wrapper = pdfDict{"/Dest": open}
		}
		if resolver.retarget("", wrapper) {
			catalog["/OpenAction"] = wrapper["/A"]
			w.file.set(w.file.root(), catalog)
		}
	}
}

// destResolver finds the structure element a destination names.
type destResolver struct {
	w         *treeWriter
	places    *elementPlaces
	root      string
	pageIndex map[string]int
	known     func(annot, key string) knownTarget // the element that the document knows an annotation's destination (destKey) to mark
}

// outline retargets the outline items from first on, and their kids.
func (r *destResolver) outline(item pdfValue, depth int) {
	for count := 0; item != nil && count < 100000 && depth < 64; count++ {
		ref := textOf(item)
		dict := r.w.file.refDict(ref)
		if dict == nil {
			return
		}
		changed := copyDict(dict)
		if r.retarget("", changed) {
			r.w.file.set(ref, changed)
		}
		r.outline(dict["/First"], depth+1)
		item = dict["/Next"]
	}
}

// retarget turns a /Dest or a GoTo action into a GoTo action with a structure destination. annot: the link annotation it is
// of, "" for another's.
func (r *destResolver) retarget(annot string, dict pdfDict) bool {
	action := r.w.file.dict(dict["/A"])
	dest, hasDest := dict["/Dest"]
	switch {
	case action != nil && action.text("/S") == "/GoTo":
		dest = action["/D"]
	case action == nil && hasDest:
		action = pdfDict{"/S": pdfStringValue("/GoTo"), "/D": dest}
	default:
		return false
	}
	target := r.element(dest, r.known(annot, r.w.file.destKey(dict)))
	if target == nil {
		return false
	}
	changed := copyDict(action)
	changed["/SD"] = target
	delete(dict, "/Dest")
	dict["/A"] = changed
	return true
}

// element replaces only the page reference with the element a destination marks; one on another page is shown from its top.
func (r *destResolver) element(dest pdfValue, known knownTarget) pdfArray {
	explicit := r.explicit(dest, 0)
	if len(explicit) < 2 {
		return nil
	}
	pageRef := textOf(explicit[0])
	index, ok := r.pageIndex[pageRef]
	if !ok {
		return nil
	}
	frame := r.w.file.frameOf(r.w.pages[index])
	where := r.place(frame, explicit)
	where.page = index + 1
	marked, away := r.places.marked(known, where)
	target := pdfStringValue(cmp.Or(r.w.refs[marked], r.root))
	if away { // the search reads the document from its first page
		if top, stands := r.places.top(marked); stands {
			left, up := r.w.file.frameOf(r.w.pages[top.page-1]).user(top.x, top.top)
			return pdfArray{target, pdfStringValue("/XYZ"), pdfNumber(decimal(left)), pdfNumber(decimal(up)), nil}
		}
	}
	return append(pdfArray{target}, explicit[1:]...)
}

// place is where on the displayed page a target begins. A null coordinate retains the viewer's
// position, which we cannot know: the page's top, or no distance across. Numeric zero is a real
// coordinate. On quarter turns, user-space x determines the displayed row.
func (r *destResolver) place(frame pageFrame, dest pdfArray) place {
	corner := func(left, top int) place {
		x, down := math.NaN(), 0.0
		ux, hasX := r.coordinate(dest, left)
		uy, hasY := r.coordinate(dest, top)
		across, row := frame.layout(ux, uy)
		if frame.rotate == 90 || frame.rotate == 270 {
			hasX, hasY = hasY, hasX
		}
		if hasX {
			x = across
		}
		if hasY {
			down = row
		}
		return place{x: x, top: down}
	}
	const none = 0
	switch textOf(dest[1]) {
	case "/XYZ":
		return corner(2, 3)
	case "/FitH", "/FitBH":
		return corner(none, 2)
	case "/FitV", "/FitBV":
		return corner(2, none)
	case "/FitR":
		if len(dest) >= 6 {
			a, b := corner(2, 3), corner(4, 5)
			return place{x: min(a.x, b.x), top: min(a.top, b.top)}
		}
	}
	return corner(none, none)
}

// coordinate is a target's number at an index, false for null and for index 0, the page.
func (r *destResolver) coordinate(dest pdfArray, index int) (float64, bool) {
	if index == 0 || index >= len(dest) {
		return 0, false
	}
	number, ok := r.w.file.resolve(dest[index]).(pdfNumber)
	return numberOf(number), ok
}

// explicit resolves a named destination to its array.
func (r *destResolver) explicit(dest pdfValue, depth int) pdfArray {
	if depth > 4 {
		return nil
	}
	switch value := r.w.file.resolve(dest).(type) {
	case pdfArray:
		return value
	case pdfDict:
		return r.explicit(value["/D"], depth+1)
	case pdfStringValue:
		if strings.HasPrefix(string(value), "/") {
			catalogDests := r.w.file.dict(r.w.file.refDict(r.w.file.root())["/Dests"])
			return r.explicit(catalogDests[string(value)], depth+1)
		}
		names := r.w.file.dict(r.w.file.refDict(r.w.file.root())["/Names"])
		return r.explicit(r.lookup(names["/Dests"], string(value), 0), depth+1)
	}
	return nil
}

// lookup finds a key in a name tree.
func (r *destResolver) lookup(node pdfValue, key string, depth int) pdfValue {
	dict := r.w.file.dict(node)
	if dict == nil || depth > 32 {
		return nil
	}
	names := r.w.file.array(dict["/Names"])
	for i := 0; i+1 < len(names); i += 2 {
		if names[i] == pdfStringValue(key) {
			return names[i+1]
		}
	}
	for _, kid := range r.w.file.array(dict["/Kids"]) {
		if found := r.lookup(kid, key, depth+1); found != nil {
			return found
		}
	}
	return nil
}
