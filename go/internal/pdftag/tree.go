package pdftag

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// The structure tree, the parent tree, the pages and the catalog written into the patch.

const (
	pdf2Namespace  = "http://iso.org/pdf2/ssn"
	pdf17Namespace = "http://iso.org/pdf/ssn"
)

// pdf17Roles are the roles PDF 2.0's namespace dropped: they belong to the PDF 1.7 namespace,
// which PDF/UA-2 allows beside it (8.2.4).
var pdf17Roles = map[string]bool{"TOC": true, "TOCI": true, "BlockQuote": true, "Code": true, "Reference": true}

// treeWriter writes the structure.
type treeWriter struct {
	t         *tagger
	file      *pdfFile
	pages     []page
	namespace string
	legacy    string           // the PDF 1.7 namespace, once an element needs it
	parents   map[int][]string // page index → MCID → element
	annots    []string         // StructParent key − page count → element
	roles     map[string]int
	links     int
	linkRefs  []string
	title     string
	language  string
	refs      map[*selem]string
}

func newTreeWriter(t *tagger, pages []page) *treeWriter {
	return &treeWriter{t: t, file: t.file, pages: pages, parents: map[int][]string{}, roles: map[string]int{},
		refs: map[*selem]string{}}
}

// write writes everything the tagging changes.
func (w *treeWriter) write(root *selem, results []pageResult) error {
	w.language = w.t.doc.Language.Tag
	if w.language == "" {
		w.language = "en"
	}
	w.title = w.documentTitle()
	root.kids = append(root.kids, w.t.orphans...)
	for index, p := range w.pages {
		w.linkAnnotations(index, p, root)
	}
	if !prune(root) {
		return errors.New("nothing of the document was bound to the PDF")
	}
	settleContents(root)
	order(root)
	w.namespace = w.addNamespace(pdf2Namespace)
	w.assign(root)
	w.destinations(root)
	treeRoot := w.file.add(nil)
	w.element(root, treeRoot)
	for index, p := range w.pages {
		w.page(index, p, results[index])
	}
	w.file.set(treeRoot, pdfDict{"/Type": pdfStringValue("/StructTreeRoot"), "/K": pdfStringValue(w.refs[root]),
		"/ParentTree": w.parentTree(), "/ParentTreeNextKey": pdfInt(len(w.pages) + len(w.annots)),
		"/Namespaces": w.namespaces()})
	w.catalog(treeRoot)
	return nil
}

// prune drops elements without content; it reports whether the element stays.
func prune(element *selem) bool {
	kept := element.kids[:0]
	for _, kid := range element.kids {
		if prune(kid) {
			kept = append(kept, kid)
		}
	}
	element.kids = kept
	return len(element.mcrs) > 0 || len(element.kids) > 0 || element.objr != nil || element.role == "Document" ||
		element.role == "TD" || element.role == "TH"
}

// position is where an element's content begins, for ordering a leaf's kids. A Link that holds
// marked content is placed by its own MCRs, like any element: element.first is a layout paint
// index (links.go bindLink), while an MCR's first is a content ordinal. The two numberings
// differ wherever the layout skips or adds paints (a figure's text, form XObjects, fill and
// stroke), so only a Link without marked content (an OBJR alone) sorts by element.first, which besideText gives as a
// content ordinal; one that follows a formula
// has the formula's place, behind which a stable sort leaves it.
func position(element *selem) (int, int) {
	if element.after != nil {
		return position(element.after)
	}
	if element.objr != nil && element.first.page > 0 && len(element.mcrs) == 0 {
		return element.first.page, element.first.index
	}
	page, first := 1<<30, 0
	for _, m := range element.mcrs {
		if m.page < page || (m.page == page && m.first < first) {
			page, first = m.page, m.first
		}
	}
	for _, kid := range element.kids {
		if kp, kf := position(kid); kp < page || (kp == page && kf < first) {
			page, first = kp, kf
		}
	}
	return page, first
}

// markOrder is the number of an element's first marked content on its page, which follow each other as the page is painted. It decides
// between an element without a glyph, a picture in a line, and the words behind it, whose first glyph has the same ordinal. A Link without
// marked content stands behind what has its place.
func markOrder(element *selem) int {
	if element.after != nil {
		return markOrder(element.after)
	}
	page, first := position(element)
	order := math.MaxInt
	for _, m := range element.mcrs {
		if m.page == page && m.first == first {
			order = min(order, m.mcid)
		}
	}
	for _, kid := range element.kids {
		if kp, kf := position(kid); kp == page && kf == first {
			order = min(order, markOrder(kid))
		}
	}
	return order
}

// place is where marked content is read among its page's: a listing's line number before everything of its line.
func (m mcr) place() int {
	if m.lead {
		return -1
	}
	return m.first
}

// takeFormulas puts each formula that stands in the middle of a link's text into the Link: the raised plus of the citation
// "AGI⁺24" is read where it is printed, not after the link.
func takeFormulas(host *selem) {
	for _, link := range slices.Clone(host.kids) {
		if link.role != "Link" || len(link.mcrs) < 2 {
			continue
		}
		host.kids = slices.DeleteFunc(host.kids, func(kid *selem) bool {
			inside := kid.role == "Formula" && len(kid.mcrs) > 0 && !slices.ContainsFunc(kid.mcrs, func(m mcr) bool {
				return !slices.ContainsFunc(link.mcrs, m.follows) || !slices.ContainsFunc(link.mcrs, func(of mcr) bool { return of.follows(m) })
			})
			if inside {
				link.kids = append(link.kids, kid)
			}
			return inside
		})
	}
}

// follows reports whether marked content is read after another one of its page.
func (m mcr) follows(other mcr) bool { return m.page == other.page && m.place() > other.place() }

// order sorts each leaf's marked content and inline kids by where they begin.
func order(element *selem) {
	takeFormulas(element)
	for _, kid := range element.kids {
		order(kid)
	}
	slices.SortStableFunc(element.mcrs, func(a, b mcr) int {
		return cmp.Or(cmp.Compare(a.page, b.page), cmp.Compare(a.place(), b.place()))
	})
	if element.leaf == "" {
		return
	}
	slices.SortStableFunc(element.kids, func(a, b *selem) int {
		ap, af := position(a)
		bp, bf := position(b)
		return cmp.Or(cmp.Compare(ap, bp), cmp.Compare(af, bf))
	})
}

// assign gives every element its object.
func (w *treeWriter) assign(element *selem) {
	w.refs[element] = w.file.add(nil)
	for _, kid := range element.kids {
		w.assign(kid)
	}
}

// element writes an element and its kids.
func (w *treeWriter) element(element *selem, parent string) {
	ref := w.refs[element]
	w.roles[element.role]++
	record := structureElement{role: element.role, parent: parent, namespace: w.namespaceOf(element.role), kids: w.kids(element)}
	w.attributes(element, &record)
	for _, other := range append([]*selem{element.ref}, element.calls...) {
		if target := w.refs[other]; target != "" {
			record.references = append(record.references, pdfStringValue(target))
		}
	}
	w.file.set(ref, record.dictionary())
	for _, kid := range element.kids {
		w.element(kid, ref)
	}
}

// namespaceOf is the namespace a role belongs to.
func (w *treeWriter) namespaceOf(role string) string {
	if !pdf17Roles[role] {
		return w.namespace
	}
	if w.legacy == "" {
		w.legacy = w.addNamespace(pdf17Namespace)
	}
	return w.legacy
}

func (w *treeWriter) addNamespace(name string) string {
	return w.file.add(pdfDict{"/Type": pdfStringValue("/Namespace"), "/NS": pdfStringValue("u:" + name)})
}

// namespaces are the namespaces the tree uses.
func (w *treeWriter) namespaces() pdfArray {
	if w.legacy == "" {
		return pdfArray{pdfStringValue(w.namespace)}
	}
	return pdfArray{pdfStringValue(w.namespace), pdfStringValue(w.legacy)}
}

// kids is an element's /K: marked content, kid elements in their order, then links.
func (w *treeWriter) kids(element *selem) pdfArray {
	type entry struct {
		page, first, order int
		value              pdfValue
	}
	var entries []entry
	for _, m := range element.mcrs {
		pageRef := w.pages[m.page-1].ref
		entries = append(entries, entry{m.page, m.place(), m.mcid, m.reference(pageRef)})
		w.parents[m.page-1] = setAt(w.parents[m.page-1], m.mcid, w.refs[element])
	}
	for _, kid := range element.kids {
		page, first := position(kid)
		entries = append(entries, entry{page, first, markOrder(kid), pdfStringValue(w.refs[kid])})
	}
	if element.leaf != "" {
		slices.SortStableFunc(entries, func(a, b entry) int {
			return cmp.Or(cmp.Compare(a.page, b.page), cmp.Compare(a.first, b.first), cmp.Compare(a.order, b.order))
		})
	}
	values := make(pdfArray, 0, len(entries)+1)
	for _, e := range entries {
		values = append(values, e.value)
	}
	if element.objr != nil {
		for _, annotation := range append([]*objectReference{element.objr}, element.more...) {
			values = append(values, annotation.dictionary())
			w.annots[annotation.key-len(w.pages)] = w.refs[element]
		}
	}
	return values
}

func setAt(list []string, index int, value string) []string {
	for len(list) <= index {
		list = append(list, "")
	}
	list[index] = value
	return list
}

// attributes adds an element's alternative text, MathML, language and list or table attributes.
func (w *treeWriter) attributes(element *selem, record *structureElement) {
	if element.alt != "" {
		record.alt = "u:" + element.alt
	}
	if element.title != "" {
		record.title = "u:" + element.title
	}
	if element.mathml != "" {
		files := []string{w.mathFile(element)}
		if element.tex != "" {
			files = append(files, w.texFile(element))
		}
		record.files = files
	}
	if element.long != "" {
		record.files = []string{w.descriptionFile(element)}
	}
	switch element.role {
	case "Document":
		record.language = "u:" + w.language
	case "L":
		numbering := "/Disc"
		if element.unmarked {
			numbering = "/None"
		}
		record.attributes = pdfDict{"/O": pdfStringValue("/List"), "/ListNumbering": pdfStringValue(numbering)}
	case "TH", "TD":
		record.attributes = cellAttributes(element)
	}
}

// cellAttributes are a table cell's spans and, for a header, its scope.
func cellAttributes(element *selem) pdfDict {
	attributes := pdfDict{"/O": pdfStringValue("/Table")}
	if element.role == "TH" {
		attributes["/Scope"] = pdfStringValue(cmp.Or(element.scope, "/Column"))
	}
	if element.span[0] > 1 {
		attributes["/ColSpan"] = pdfInt(element.span[0])
	}
	if element.span[1] > 1 {
		attributes["/RowSpan"] = pdfInt(element.span[1])
	}
	return attributes
}

// mathFile is a formula's MathML as an associated file.
func (w *treeWriter) mathFile(element *selem) string {
	return w.formulaFile("mml", "/application/mathml+xml", "MathML", element.mathml)
}

// texFile is a formula's TeX as an associated file beside its MathML (decision 141), the
// application/x-tex the HTML annotation carries too.
func (w *treeWriter) texFile(element *selem) string {
	return w.formulaFile("tex", "/application/x-tex", "LaTeX", element.tex)
}

// formulaFile writes one supplementary associated file of a formula: its stream and its Filespec.
func (w *treeWriter) formulaFile(extension, subtype, desc, text string) string {
	name := fmt.Sprintf("formula-%d.%s", len(w.file.patch), extension)
	return w.associatedFile(name, subtype, desc, text)
}

// LongDescriptionDesc is the /Desc of a Figure's long description file (decision 110), as the
// tagged PDF of route 1 (removed on 2026-11-03) wrote it too.
const LongDescriptionDesc = "Long description"

// descriptionFile is a Figure's long description as an associated file (ISO 32000-2 14.13): plain
// UTF-8 text supplementing the Figure, whose /Alt stays the short text (decision 110).
func (w *treeWriter) descriptionFile(element *selem) string {
	name := fmt.Sprintf("figure-description-%d.txt", len(w.file.patch))
	return w.associatedFile(name, "/text/plain", LongDescriptionDesc, element.long)
}

func (w *treeWriter) associatedFile(name, subtype, description, text string) string {
	stream := pdfStringValue(w.file.addStream(pdfDict{"/Type": pdfStringValue("/EmbeddedFile"), "/Subtype": pdfStringValue(subtype)}, []byte(text)))
	filename := pdfStringValue("u:" + name)
	return w.file.add(pdfDict{"/Type": pdfStringValue("/Filespec"), "/F": filename, "/UF": filename,
		"/AFRelationship": pdfStringValue("/Supplement"), "/Desc": pdfStringValue("u:" + description),
		"/EF": pdfDict{"/F": stream, "/UF": stream}})
}

// parentTree maps each page's MCIDs and each annotation to their elements.
func (w *treeWriter) parentTree() pdfDict {
	var nums pdfArray
	for index := range w.pages {
		list := make(pdfArray, 0, len(w.parents[index]))
		for _, ref := range w.parents[index] {
			if ref == "" {
				list = append(list, nil)
				continue
			}
			list = append(list, pdfStringValue(ref))
		}
		nums = append(nums, pdfInt(index), list)
	}
	for index, ref := range w.annots {
		nums = append(nums, pdfInt(len(w.pages)+index), pdfStringValue(ref))
	}
	return pdfDict{"/Nums": nums}
}

// page writes a page's new content and its structure keys. The content replaces the page's
// content stream in place (qpdf's JSON update kept a page's old content when /Contents named a
// new stream, slides 0005 page 10); the page's further streams, if any, are emptied.
func (w *treeWriter) page(index int, p page, result pageResult) {
	dict := copyDict(p.dict)
	if result.content != nil {
		dict["/Contents"] = w.replacePageContent(dict["/Contents"], result.content)
	}
	dict["/StructParents"] = pdfInt(index)
	dict["/Tabs"] = pdfStringValue("/S")
	w.file.set(p.ref, dict)
}

func (w *treeWriter) replacePageContent(contents pdfValue, data []byte) pdfValue {
	refs := pdfArray{contents}
	if list := w.file.array(contents); len(list) > 0 {
		refs = list
	}
	for _, value := range refs {
		ref := textOf(value)
		w.file.setStream(ref, w.file.refDict(ref), data)
		data = nil
	}
	return refs[0]
}

// documentTitle is the front matter's title, else the first heading, else the job name.
func (w *treeWriter) documentTitle() string {
	if title, ok := w.t.doc.Frontmatter.Title.(string); ok && strings.TrimSpace(title) != "" {
		return strings.TrimSpace(title)
	}
	if title := strings.TrimSpace(w.t.doc.Metadata.TitleFallback.Text); title != "" {
		return title
	}
	for _, id := range w.t.doc.BlockOrder {
		n := w.t.doc.Nodes[id]
		if n.Type != "heading" {
			continue
		}
		var text strings.Builder
		for _, item := range n.Content {
			text.WriteString(item.Text)
		}
		if title := strings.TrimSpace(text.String()); title != "" {
			return title
		}
	}
	return jobName(w.t.options.PDF)
}
