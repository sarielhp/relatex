package epub

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/split"
)

// FirstDocument is the content document the package opens on.
const FirstDocument = "index.xhtml"

// splitPage divides the body into one content document per top-level section, the front matter
// before them in the first, the notes and the contents after them in the last. It keeps one
// document when the page has fewer than two top-level sections or when a split would leave a
// reference that cannot cross files (an ARIA or table-header id, a drawing's url(#id)). Links to
// another file's ids are rewritten to name the file.
func splitPage(p *page, noteSections map[string]string) (documents []contentDocument, reason string) {
	documents, reason = sectionDocuments(p.body, noteSections)
	return linkedDocuments(p, documents, reason)
}

// splitBookPage divides a book's body into the documents of its split (decision 081): the front
// matter, each part's opening and each chapter, the contents after the last. A paper, or a book
// written with --split none, is divided by its top-level sections (splitPage).
func splitBookPage(p *page, doc *paperdoc.Document, mode string) (documents []contentDocument, reason string, chapters bool) {
	if mode != "none" {
		if division, _ := split.DivideDocument(doc, p.body); division != nil {
			documents, reason = linkedDocuments(p, chapterDocuments(division), "")
			return documents, reason, reason == ""
		}
	}
	documents, reason = splitPage(p, split.NoteSections(doc))
	return documents, reason, false
}

// chapterDocuments are the split's units as content documents: the first named index.xhtml and
// holding what precedes main, the last also holding what follows it (excluding duplicate contents
// nav, since nav.xhtml is the single TOC). Each unit gets its own title and promoted h1 heading.
func chapterDocuments(division *split.Division) []contentDocument {
	documents := make([]contentDocument, len(division.Units))
	printed := division.Printed()
	for index, unit := range division.Units {
		name := strings.TrimSuffix(unit.Name, ".html") + ".xhtml"
		main := split.Levelled(unit.Main, printed)
		body := []*pagetree.Node{main}
		if index == 0 {
			name = FirstDocument
			body = append(append([]*pagetree.Node{}, division.Before...), main)
		}
		if index == len(division.Units)-1 {
			body = append(body, division.After...)
		}
		documents[index] = contentDocument{name: name, title: unit.Title, body: body}
	}
	return documents
}

// linkedDocuments are the documents with their links into each other, or the whole page and the
// reason when there are none or a reference cannot cross files. Duplicate <nav id="contents"> blocks
// are removed from spine documents (nav.xhtml owns the TOC) and links to #contents point there.
func linkedDocuments(p *page, documents []contentDocument, reason string) ([]contentDocument, string) {
	whole := []contentDocument{{name: FirstDocument, body: p.body.Children}}
	if documents == nil {
		return stripSpineContents(whole), reason
	}
	owner := idOwners(documents)
	for index, document := range documents {
		if broken := crossReference(document, index, owner); broken != "" {
			return stripSpineContents(whole), broken
		}
	}
	titles := joinedTitles(documents)
	if len(titles) > 0 && p.contents != nil {
		p.contents.Walk(func(n *pagetree.Node) { redirectNumber(n, titles) })
	}
	for index, document := range documents {
		rewriteLinks(document, index, owner, documents, titles)
	}
	return stripSpineContents(documents), ""
}

// sectionDocuments is the split of the body, or nil and the reason the page stays whole.
// Footnotes are assigned to the section that first cites them (split.AssignNotes), and each
// section gets its own title and promoted h1 heading (split.Levelled).
func sectionDocuments(body *pagetree.Node, noteSections map[string]string) ([]contentDocument, string) {
	mainIndex, main := childNamed(body, "main")
	if main == nil {
		return nil, "the page has no main element"
	}
	wrapperIndex, wrapper := documentWrapper(main)
	if wrapper == nil {
		return nil, "the page has no document element"
	}
	groups := sectionGroups(wrapper)
	if len(groups) < 2 {
		return nil, "the document has fewer than two top-level sections"
	}
	assigned := split.AssignNotes(groups, main.Children[wrapperIndex+1:], noteSections)
	documents := make([]contentDocument, len(groups))
	for index, group := range groups {
		shell := &pagetree.Node{Name: wrapper.Name, Attrs: withoutID(wrapper.Attrs), Children: group}
		if index == 0 {
			shell.Attrs = wrapper.Attrs
		}
		mainChildren := []*pagetree.Node{shell}
		var bodyChildren []*pagetree.Node
		if index == 0 {
			bodyChildren = append(bodyChildren, body.Children[:mainIndex]...)
			mainChildren = slices.Concat(main.Children[:wrapperIndex:wrapperIndex], []*pagetree.Node{shell})
		}
		mainChildren = append(mainChildren, assigned[index]...)
		sectionMain := &pagetree.Node{Name: "main", Attrs: main.Attrs, Children: mainChildren}
		if firstHeadingName(sectionMain) != "h1" {
			sectionMain = split.Levelled(sectionMain, nil)
		}
		bodyChildren = append(bodyChildren, sectionMain)
		if index == len(groups)-1 {
			bodyChildren = append(bodyChildren, body.Children[mainIndex+1:]...)
		}
		documents[index] = contentDocument{name: documentName(index), title: groupTitle(group), body: bodyChildren}
	}
	return documents, ""
}

func firstHeadingName(root *pagetree.Node) string {
	found := ""
	root.Walk(func(n *pagetree.Node) {
		if found == "" && len(n.Name) == 2 && n.Name[0] == 'h' && n.Name[1] >= '1' && n.Name[1] <= '6' {
			found = n.Name
		}
	})
	return found
}

// groupTitle returns the text of the first heading in a section group, using math alttext when
// present to avoid raw Unicode math glyphs in <title>.
func groupTitle(group []*pagetree.Node) string {
	title := ""
	for _, node := range group {
		if title != "" {
			break
		}
		node.Walk(func(n *pagetree.Node) {
			if title != "" || len(n.Name) != 2 || n.Name[0] != 'h' || n.Name[1] < '1' || n.Name[1] > '6' {
				return
			}
			title = strings.Join(strings.Fields(n.HeadingText()), " ")
		})
	}
	return title
}

// stripSpineContents removes duplicate <nav id="contents"> elements from spine documents and
// redirects any link targeting #contents to nav.xhtml#toc so EPUB stays free of broken fragments.
func stripSpineContents(documents []contentDocument) []contentDocument {
	result := make([]contentDocument, len(documents))
	for index, doc := range documents {
		body := withoutContentsNav(doc.body)
		for _, node := range body {
			retargetContentsLinks(node)
		}
		doc.body = body
		result[index] = doc
	}
	return result
}

func withoutContentsNav(nodes []*pagetree.Node) []*pagetree.Node {
	kept := make([]*pagetree.Node, 0, len(nodes))
	for _, node := range nodes {
		if id, _ := node.Attr("id"); node.Name == "nav" && id == "contents" {
			continue
		}
		if len(node.Children) > 0 {
			node.Children = withoutContentsNav(node.Children)
		}
		kept = append(kept, node)
	}
	return kept
}

func retargetContentsLinks(node *pagetree.Node) {
	node.Walk(func(n *pagetree.Node) {
		href, ok := n.Attr("href")
		if n.Name != "a" || !ok {
			return
		}
		if href == "#contents" {
			n.SetAttr("href", NavigationName+"#toc")
		}
	})
}

func documentName(index int) string {
	if index == 0 {
		return FirstDocument
	}
	return fmt.Sprintf("section-%d.xhtml", index)
}

func childNamed(parent *pagetree.Node, name string) (int, *pagetree.Node) {
	for index, child := range parent.Children {
		if child.Name == name {
			return index, child
		}
	}
	return -1, nil
}

// documentWrapper is the element of the document's root node inside main.
func documentWrapper(main *pagetree.Node) (int, *pagetree.Node) {
	for index, child := range main.Children {
		if structure, _ := child.Attr("data-structure"); structure == "document" {
			return index, child
		}
	}
	return -1, nil
}

func withoutID(attrs []pagetree.Attribute) []pagetree.Attribute {
	result := []pagetree.Attribute{}
	for _, a := range attrs {
		if a.Name != "id" {
			result = append(result, a)
		}
	}
	return result
}

// sectionGroups are the wrapper's children in groups: the front matter before the first section
// (when it holds an element), then each section with what follows it up to the next section.
func sectionGroups(wrapper *pagetree.Node) [][]*pagetree.Node {
	groups := [][]*pagetree.Node{}
	var current []*pagetree.Node
	sections := 0
	for _, child := range wrapper.Children {
		if child.Name == "section" {
			sections++
			if hasElement(current) {
				groups = append(groups, current)
				current = nil
			}
		}
		current = append(current, child)
	}
	if hasElement(current) {
		groups = append(groups, current)
	}
	if sections < 2 {
		return nil
	}
	return groups
}

func hasElement(nodes []*pagetree.Node) bool {
	for _, n := range nodes {
		if n.Name != "" {
			return true
		}
	}
	return false
}

// idOwners maps each id to the index of the document that holds it.
func idOwners(documents []contentDocument) map[string]int {
	owner := map[string]int{}
	for index, document := range documents {
		for _, child := range document.body {
			child.Walk(func(n *pagetree.Node) {
				if id, ok := n.Attr("id"); ok {
					if _, seen := owner[id]; !seen {
						owner[id] = index
					}
				}
			})
		}
	}
	return owner
}

// crossReference names a same-document reference whose target the split put in another file.
func crossReference(document contentDocument, index int, owner map[string]int) string {
	broken := ""
	for _, child := range document.body {
		child.Walk(func(n *pagetree.Node) {
			for _, target := range split.LocalTargets(n) {
				if at, known := owner[target]; known && at != index && broken == "" {
					broken = fmt.Sprintf("<%s> refers to #%s in another section", n.Name, target)
				}
			}
		})
	}
	return broken
}

func joinedTitles(documents []contentDocument) map[string]string {
	titles := map[string]string{}
	for _, document := range documents {
		for _, child := range document.body {
			if child.Name == "main" {
				if number, title := split.JoinedTitle(child); number != "" && title != "" {
					titles["#"+number] = "#" + title
				}
			}
		}
	}
	return titles
}

// Keep page markers and the number's original ID. Only local hyperlinks
// to the hidden number should open the combined heading.
func redirectNumber(n *pagetree.Node, titles map[string]string) {
	if n.Name == "a" {
		if href, ok := n.Attr("href"); ok && titles[href] != "" {
			n.SetAttr("href", titles[href])
		}
	}
}

// rewriteLinks points each link to an id in another document at that document.
func rewriteLinks(document contentDocument, index int, owner map[string]int, documents []contentDocument, titles map[string]string) {
	for _, child := range document.body {
		child.Walk(func(n *pagetree.Node) {
			redirectNumber(n, titles)
			href, ok := n.Attr("href")
			// Leave the local TOC fragment for stripSpineContents. Once prefixed,
			// it would look like a link to another publication's contents.
			if n.Name != "a" || !ok || !strings.HasPrefix(href, "#") || href == "#contents" {
				return
			}
			if at, known := owner[href[1:]]; known && at != index {
				n.SetAttr("href", documents[at].name+href)
			}
		})
	}
}
