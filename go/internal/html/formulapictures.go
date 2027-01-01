package html

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Drawings inside a formula: the formula has a box of the drawing's size (mathexport.PictureBoxes) while the
// model keeps the drawing as an image span beside the formula (or in an adjacent image-only
// paragraph). CSS anchor positioning places the image over its box without altering the MathML
// tree, image attributes, inline styles, or block spans. The letters that imitate a diagram in its
// box are not shown beside the diagram itself; they stay in the formula's text.

const (
	formulaPicMaxMargin = 4.0
	formulaPicTolerance = 0.1
	spPerTeXPoint       = 65536.0
)

type formulaPicPlace struct {
	mathID, imageID, containerID, collapsedID string
	slot                                      int
	drawn                                     bool
}

type formulaPictureIndex struct {
	byMath  map[string][]formulaPicPlace
	placed  map[string]bool
	used    map[string]map[int]bool
	order   []string
	slotCSS map[string]map[int]string
}

func (p *Paper) formulaPictures() *formulaPictureIndex {
	if p.formulaPics != nil {
		return p.formulaPics
	}
	idx := &formulaPictureIndex{
		byMath:  map[string][]formulaPicPlace{},
		placed:  map[string]bool{},
		used:    map[string]map[int]bool{},
		slotCSS: map[string]map[int]string{},
	}
	p.formulaPics = idx
	if p.doc == nil || p.doc.Nodes == nil {
		return idx
	}
	labelled, visited := map[string]bool{}, map[string]bool{}
	for _, label := range p.doc.Labels {
		if label != nil && label.Target != "" {
			labelled[label.Target] = true
		}
	}
	var walk func(string)
	walk = func(id string) {
		node := p.doc.Nodes[id]
		if id == "" || visited[id] || node == nil {
			return
		}
		visited[id] = true
		if node.Type == "display_math" || node.Type == "paragraph" {
			p.matchBlockPictures(idx, node)
		}
		for _, child := range node.Children {
			walk(child)
		}
		if len(node.Children) > 1 {
			p.matchSiblingPictures(idx, node, labelled)
		}
	}
	walk(p.doc.Root)
	for _, noteID := range p.doc.NoteOrder {
		walk(noteID)
	}
	return idx
}

func (p *Paper) contentWithoutFormulaPictures(content []*paperdoc.Span) []*paperdoc.Span {
	placed := p.formulaPictures().placed
	if len(placed) == 0 {
		return content
	}
	return slices.DeleteFunc(slices.Clone(content), func(span *paperdoc.Span) bool {
		return span != nil && span.Type == "image" && span.ID != nil && placed[*span.ID]
	})
}

// markFormulaPictures marks the boxes of a formula that hold a drawing, for recordFormulaPictureSlots.
func (p *Paper) markFormulaPictures(mathID string, math *mathexport.Node, source string) {
	boxes := []int{}
	for _, place := range p.formulaPictures().byMath[mathID] {
		boxes = append(boxes, place.slot)
	}
	if len(boxes) > 0 {
		mathexport.MarkPictureBoxes(math, source, boxes)
	}
}

// recordFormulaPictureSlots keeps where the marked boxes stand in the formula of the page, which it returns without the marks.
func (p *Paper) recordFormulaPictureSlots(mathID, rendered string) string {
	rendered, ways := mathexport.TakePictureMarks(rendered)
	if len(ways) > 0 {
		selectors := make(map[int]string, len(ways))
		for slot, way := range ways {
			selectors[slot] = slotSelector("#"+mathID, way)
		}
		p.formulaPictures().slotCSS[mathID] = selectors
	}
	return rendered
}

func (p *Paper) withFormulaPictureCSS(page string) string {
	if p.formulaPics == nil || len(p.formulaPics.slotCSS) == 0 {
		return page
	}
	var out strings.Builder
	containers, collapsed, anchor := map[string]bool{}, map[string]bool{}, 0
	for _, mathID := range p.formulaPics.order {
		selectors := p.formulaPics.slotCSS[mathID]
		for _, place := range p.formulaPics.byMath[mathID] {
			if selectors[place.slot] == "" {
				continue
			}
			anchor++
			if !containers[place.containerID] {
				containers[place.containerID] = true
				out.WriteString("#" + place.containerID + "{position:relative}\n")
			}
			if place.collapsedID != "" && !collapsed[place.collapsedID] {
				collapsed[place.collapsedID] = true
				out.WriteString("#" + place.collapsedID + "{margin:0;line-height:0}\n")
			}
			name := "--fp-" + strconv.Itoa(anchor)
			if place.drawn { // what is in the box, for a browser hides the image of an anchor that is hidden itself
				out.WriteString(selectors[place.slot] + " > *{visibility:hidden}\n")
			}
			out.WriteString(selectors[place.slot] + "{anchor-name:" + name + "}\n#" + place.imageID +
				"{position:absolute;position-anchor:" + name + ";align-self:anchor-center;justify-self:anchor-center;max-width:none}\n")
		}
	}
	if out.Len() == 0 {
		return page
	}
	// A reader without anchors shows the drawings beside the formula, as before.
	return strings.Replace(page, "</style>", "@supports (anchor-name:--fp) {\n"+out.String()+"}\n</style>", 1)
}

func (p *Paper) matchBlockPictures(idx *formulaPictureIndex, node *paperdoc.Node) {
	if !slices.ContainsFunc(node.Content, placeableImage) {
		return
	}
	for i, span := range node.Content {
		mathID, slots := p.mathSpanSlots(span)
		if len(slots) == 0 {
			continue
		}
		cands := blockImageCandidates(node, i, idx.placed)
		idx.assignSequential(mathID, slots, cands, node.ID, "")
	}
}

func (p *Paper) matchSiblingPictures(idx *formulaPictureIndex, parent *paperdoc.Node, labelled map[string]bool) {
	for i, childID := range parent.Children {
		para := p.doc.Nodes[childID]
		imgs := pictureParagraphImages(para, labelled, idx.placed)
		if len(imgs) == 0 {
			continue
		}
		for _, neighbor := range []int{i + 1, i - 1} {
			if neighbor < 0 || neighbor >= len(parent.Children) {
				continue
			}
			if p.placeSiblingIntoDisplay(idx, parent.ID, para.ID, imgs, p.doc.Nodes[parent.Children[neighbor]]) {
				break
			}
		}
	}
}

func (p *Paper) placeSiblingIntoDisplay(idx *formulaPictureIndex, parentID, paraID string, imgs []*paperdoc.Span, display *paperdoc.Node) bool {
	if display == nil || display.Type != "display_math" {
		return false
	}
	for _, span := range display.Content {
		mathID, slots := p.mathSpanSlots(span)
		if len(slots) == 0 {
			continue
		}
		if matches := idx.fitAllSlots(mathID, slots, imgs); matches != nil {
			for k, img := range imgs {
				idx.addPlace(formulaPicPlace{mathID, *img.ID, parentID, paraID, matches[k], slots[matches[k]].Drawn})
			}
			return true
		}
	}
	return false
}

func (p *Paper) mathSpanSlots(span *paperdoc.Span) (string, []mathexport.PictureBox) {
	if span == nil || span.Type != "math" || span.Node == nil {
		return "", nil
	}
	mathNode := p.doc.Nodes[*span.Node]
	if mathNode == nil || mathNode.MathML == nil {
		return "", nil
	}
	_, boxes := mathexport.PictureBoxes(*mathNode.MathML)
	return mathNode.ID, boxes
}

func (idx *formulaPictureIndex) assignSequential(mathID string, slots []mathexport.PictureBox, imgs []*paperdoc.Span, containerID, collapsedID string) {
	next := 0
	for _, img := range imgs {
		for s := next; s < len(slots); s++ {
			if !idx.used[mathID][s] && fitsFormulaSlot(img, slots[s]) {
				idx.addPlace(formulaPicPlace{mathID, *img.ID, containerID, collapsedID, s, slots[s].Drawn})
				next = s + 1
				break
			}
		}
	}
}

func (idx *formulaPictureIndex) fitAllSlots(mathID string, slots []mathexport.PictureBox, imgs []*paperdoc.Span) []int {
	matches := make([]int, len(imgs))
	next := 0
	for k, img := range imgs {
		found := -1
		for s := next; s < len(slots); s++ {
			if !idx.used[mathID][s] && fitsFormulaSlot(img, slots[s]) {
				found = s
				next = s + 1
				break
			}
		}
		if found < 0 {
			return nil
		}
		matches[k] = found
	}
	return matches
}

func (idx *formulaPictureIndex) addPlace(place formulaPicPlace) {
	if _, exists := idx.byMath[place.mathID]; !exists {
		idx.order = append(idx.order, place.mathID)
		idx.used[place.mathID] = map[int]bool{}
	}
	idx.byMath[place.mathID] = append(idx.byMath[place.mathID], place)
	idx.placed[place.imageID] = true
	idx.used[place.mathID][place.slot] = true
}

func blockImageCandidates(node *paperdoc.Node, mathIdx int, placed map[string]bool) []*paperdoc.Span {
	if node.Type == "display_math" {
		var imgs []*paperdoc.Span
		for _, span := range node.Content {
			if placeableImage(span) && !placed[*span.ID] {
				imgs = append(imgs, span)
			}
		}
		return imgs
	}
	var found []*paperdoc.Span
	for i := mathIdx - 1; i >= 0; i-- {
		if placeableImage(node.Content[i]) && !placed[*node.Content[i].ID] {
			found = append(found, node.Content[i])
		} else if !isBlankText(node.Content[i]) {
			break
		}
	}
	slices.Reverse(found)
	for i := mathIdx + 1; i < len(node.Content); i++ {
		if placeableImage(node.Content[i]) && !placed[*node.Content[i].ID] {
			found = append(found, node.Content[i])
		} else if !isBlankText(node.Content[i]) {
			break
		}
	}
	return found
}

func pictureParagraphImages(node *paperdoc.Node, labelled, placed map[string]bool) []*paperdoc.Span {
	if node == nil || node.Type != "paragraph" || labelled[node.ID] {
		return nil
	}
	var imgs []*paperdoc.Span
	for _, span := range node.Content {
		if placeableImage(span) && !placed[*span.ID] {
			imgs = append(imgs, span)
		} else if !isBlankText(span) {
			return nil
		}
	}
	return imgs
}

func placeableImage(span *paperdoc.Span) bool {
	return span != nil && span.Type == "image" && span.ID != nil && *span.ID != "" && span.WidthSP != nil && span.HeightSP != nil
}

func isBlankText(span *paperdoc.Span) bool {
	return span != nil && span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == "")
}

func fitsFormulaSlot(span *paperdoc.Span, slot mathexport.PictureBox) bool {
	within := func(canvas, box float64) bool {
		return canvas > box-formulaPicTolerance && canvas < box+formulaPicMaxMargin
	}
	return span.WidthSP != nil && span.HeightSP != nil &&
		within(float64(*span.WidthSP)/spPerTeXPoint, slot.Width) &&
		within(float64(*span.HeightSP)/spPerTeXPoint, slot.Height+slot.Depth)
}

func slotSelector(prefix string, path []int) string {
	var out strings.Builder
	out.WriteString(prefix)
	for _, idx := range path {
		out.WriteString(" > :nth-child(" + strconv.Itoa(idx) + ")")
	}
	return out.String()
}
