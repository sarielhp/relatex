package paperdoc

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/canonjson"
)

// floatTypes is PaperFloats::TYPES.
var floatTypes = []string{"figure_float", "table_float", "float_caption"}

// floatBodyTypes are the blocks a float body holds: paragraphs, and displays (a TikZ picture
// set in \[ \] inside a subfigure; third cohort 817), and the lists and theorems set in it (an
// algorithm's steps; the Geometric Approximation Algorithms book).
var floatBodyTypes = []string{"paragraph", "display_math", "ordered_list", "unordered_list", "description_list", "theorem", "proof", "code", "framed"}

var captionSources = []string{"caption-package-public-hooks", "latex-native-caption-hooks-1"}

// floats is PaperFloats: observed float members grouped without moving or rewriting retained
// blocks.
type floats struct {
	b        *builder
	blocks   []*blockIn
	byEntity map[int64][]*blockIn
	frames   []FloatFrameIn
	captions []CaptionIn
	// displays are the display environments (equation_context); the print tree places some in a float.
	displays []EquationContextIn
	// tree is the print tree's float membership: the displays and the lists and theorems set in a float's body.
	tree areas.Floats
}

func projectFloats(frames []FloatFrameIn, captions []CaptionIn, displays []EquationContextIn, tree areas.Floats, b *builder) {
	f := &floats{
		b:        b,
		blocks:   b.allBlocks(),
		byEntity: map[int64][]*blockIn{},
		frames:   frames,
		captions: captions,
		displays: displays,
		tree:     areas.OrNone(tree),
	}
	for _, block := range f.blocks {
		f.byEntity[block.entity] = append(f.byEntity[block.entity], block)
	}
	f.project()
}

func (f *floats) project() {
	frames := map[int64]FloatFrameIn{}
	for _, row := range f.frames {
		frames[row.Entity] = row
	}
	if len(frames) != len(f.frames) {
		fail("Duplicate native float identity")
	}
	for _, caption := range f.captions {
		if len(f.byEntity[caption.Entity]) == 0 || caption.Float == 0 {
			continue
		}
		if _, ok := frames[caption.Float]; !ok {
			fail("Retained caption without native float")
		}
	}
	for _, frame := range f.frames {
		f.projectFrame(frame)
	}
	validateFloats(f.b.nodes, f.b.order)
}

func (f *floats) projectFrame(frame FloatFrameIn) {
	if frame.Source != "latex-float-environment-hooks" {
		fail("Unsupported native float source")
	}
	captions := []CaptionIn{}
	for _, row := range f.captions {
		if row.Float == frame.Entity {
			validateCaption(frame, row)
			captions = append(captions, row)
		}
	}
	named := f.namedCaptions(captions)
	main, hasMain := f.ownCaption(captions, named)
	captionBlocks := []*blockIn{}
	if hasMain {
		captionBlocks = f.byEntity[main.Entity]
	}
	body := f.byEntity[frame.Entity]
	if len(captionBlocks) == 0 && len(body) == 0 {
		return
	}
	// A float whose body the reading did not retain (a PostScript figure, a display array in a
	// table; second cohort 297, 317) keeps its caption and says what it lost.
	structures := f.memberStructures(frame)
	if !slices.ContainsFunc(body, retainedBlock) && len(structures) == 0 && !f.displayRetained(frame) {
		f.b.diagnostics.Add("float.body_missing", "a float keeps its caption but its body was not retained", nil)
	}
	entities := f.memberEntities(frame, captions)
	children := f.memberChildren(entities, structures)
	parent, first := f.memberParent(children)
	if parent == nil {
		// A frame with allowframebreaks splits its content across pages anywhere, a figure too: its
		// image ends one page and its caption opens the next. The pieces stay where they were set.
		f.b.diagnostics.Add("float.split", "a float broken across pages is kept as its parts, its caption not joined to its body", nil)
		return
	}
	grouped := f.captioned(children, named, main, hasMain, captionBlocks)
	id := f.b.uid("float", frame.Entity)
	// Other float types (algorithm, listing) are figures with their own caption counter.
	kind := "figure_float"
	if frame.Category == "table" {
		kind = "table_float"
	}
	f.addNode(id, kind, grouped, "float_context:"+strconv.FormatInt(frame.Seq, 10))
	if f.b != nil {
		f.b.nodes[id].Semantics = f.frameSemantics(frame)
		f.attachPanels(id, frame, entities, captions)
	}
	own := parent.Children
	parent.Children = append(append(slices.Clone(own[:first]), id), own[first+len(children):]...)
}

// panelImages returns the image uids in the given subfigure panels.
func (f *floats) panelImages(entities []int64, sub int64) []string {
	var images []string
	for _, entity := range entities {
		for _, block := range f.byEntity[entity] {
			images = f.blockPanelImages(block, sub, images)
		}
	}
	return images
}

// blockPanelImages appends the images of block that belong to subfigure sub.
func (f *floats) blockPanelImages(block *blockIn, sub int64, images []string) []string {
	for _, span := range block.content {
		if span.kind == "image" && f.b.alternatives.SubFor(span.graphicUse, span.rendered) == sub {
			images = append(images, f.b.uid("image", span.id))
		}
	}
	return images
}

// panelRefs are the frame's subfigure panels in caption order.
func (f *floats) panelRefs(entities []int64, captions []CaptionIn) []PanelRef {
	var refs []PanelRef
	seen := map[int64]bool{}
	for _, caption := range captions {
		if caption.Sub < 1 || len(f.byEntity[caption.Entity]) == 0 || seen[caption.Sub] {
			continue
		}
		images := f.panelImages(entities, caption.Sub)
		if len(images) == 0 {
			continue
		}
		seen[caption.Sub] = true
		refs = append(refs, PanelRef{
			Sub:     caption.Sub,
			Caption: f.b.uid("block", f.byEntity[caption.Entity][0].id),
			Images:  images,
		})
	}
	return refs
}

func (f *floats) attachPanels(id string, frame FloatFrameIn, entities []int64, captions []CaptionIn) {
	refs := f.panelRefs(entities, captions)
	if len(refs) == 0 {
		return
	}
	node := f.b.nodes[id]
	if node.Semantics == nil {
		node.Semantics = &Semantics{Kind: new("float"), Entity: new(frame.Entity)}
	}
	node.Semantics.Panels = refs
}
func (f *floats) frameSemantics(frame FloatFrameIn) *Semantics {
	sem := f.b.semanticsFor(frame.Entity, "float")
	if frame.WidthSP == nil && frame.HeightSP == nil && frame.Placement == nil {
		return sem
	}
	if sem == nil {
		sem = &Semantics{Kind: new("float"), Entity: new(frame.Entity)}
	}
	if frame.WidthSP != nil {
		sem.WidthSP = new(*frame.WidthSP)
	}
	if frame.HeightSP != nil {
		sem.HeightSP = new(*frame.HeightSP)
	}
	if frame.Placement != nil {
		sem.Placement = new(*frame.Placement)
	}
	return sem
}

// ownCaption is the float's own caption: the one caption that prints the float's kind and number,
// wherever it is set (a table captioned above its subtables, whose subcaptions print no head:
// "Long LOS", "Mortality"; papers4/1090); else the last caption with blocks, since subfigure
// captions (subfig, subcaption) come first. The others stay in the body as ordinary paragraphs.
func (f *floats) ownCaption(captions, named []CaptionIn) (CaptionIn, bool) {
	if len(named) == 1 {
		return named[0], true
	}
	for _, caption := range slices.Backward(captions) {
		if _, ok := f.byEntity[caption.Entity]; ok {
			return caption, true
		}
	}
	return CaptionIn{}, false
}

// captioned is the float's members with its caption blocks grouped: each named caption of a
// float with several, else its own (main) caption.
func (f *floats) captioned(children []string, named []CaptionIn, main CaptionIn, hasMain bool, captionBlocks []*blockIn) []string {
	grouped := slices.Clone(children)
	if len(named) > 1 {
		for _, caption := range named {
			grouped = f.addCaption(grouped, caption, f.byEntity[caption.Entity])
		}
	} else if hasMain && len(captionBlocks) > 0 {
		grouped = f.addCaption(grouped, main, captionBlocks)
	}
	return grouped
}

// memberStructures maps each block of a list or theorem set in the float's body (the print tree's direct members of
// the float) to that member's structure entity: the member joins the float whole.
func (f *floats) memberStructures(frame FloatFrameIn) map[string]int64 {
	result := map[string]int64{}
	members := f.tree.Members(frame.Entity)
	if len(members) == 0 {
		return result
	}
	groups := map[int64]*structureNodeIn{}
	for _, node := range f.b.reading.structure.nodes {
		groups[node.id] = node
	}
	var collect func(member, id int64)
	collect = func(member, id int64) {
		node, ok := groups[id]
		if !ok {
			return
		}
		for _, item := range node.content {
			if item.block != nil {
				result[*item.block] = member
			} else {
				collect(member, item.structure)
			}
		}
	}
	for _, member := range members {
		collect(member, member)
	}
	return result
}

// displayIn: the print tree places the display environment in the float.
func (f *floats) displayIn(row EquationContextIn, frame FloatFrameIn) bool {
	float, _ := f.tree.DisplayFloat(row.Entity)
	return float != 0 && float == frame.Entity
}

// displayRetained reports whether a display environment set in the float (an array or align in
// a table) kept content: that display is the float's body, so the body is not missing.
func (f *floats) displayRetained(frame FloatFrameIn) bool {
	for _, row := range f.displays {
		if !f.displayIn(row, frame) {
			continue
		}
		for _, block := range f.byEntity[row.Entity] {
			if block.kind == "display_math" && len(block.content) > 0 {
				return true
			}
		}
	}
	return false
}

// memberEntities are the float's own entity, its captions' and the display environments set
// inside it (amsldoc's table of display examples).
func (f *floats) memberEntities(frame FloatFrameIn, captions []CaptionIn) []int64 {
	entities := []int64{frame.Entity}
	for _, row := range captions {
		entities = append(entities, row.Entity)
	}
	for _, row := range f.displays {
		if f.displayIn(row, frame) {
			entities = append(entities, row.Entity)
		}
	}
	return entities
}

// captionOpening is how a float's own caption begins: its kind and number ("Figure 2:",
// "Fig. 3.", "TABLE IV", "Figure A.1", "Table B.2", "Figure S3"). A caption that opens with a
// letter alone ("Panel A") is no number of a figure: a panel's caption may begin so.
var captionOpening = regexp.MustCompile(`\A\p{L}+\b\.?\s*(?:[0-9]+|[IVXLCivxlc]+|\p{Lu}{1,2}[.-]?[0-9]+)\b`)

// captionHeadKind is the kind a caption head opens with: "Figure", "Fig.", "TABLE".
var captionHeadKind = regexp.MustCompile(`\A\p{L}+\.?`)

// captionHeadNumber reads the number after a caption head's kind: digits or a letter with digits ("1", "S3"), a
// Roman numeral or an appendix letter ("IV", "A"), then the number's .digits parts ("1.1", "2.3.4", "A.1").
var captionHeadNumber = regexp.MustCompile(`\A(?:[A-Za-z]*[0-9]+|[IVXLCivxlc]+|[A-Z])(?:\.[0-9]+)*`)

// CaptionHead is the kind and number a caption's text opens with ("" when it reads none): the derivation the
// collector's printed caption heads are compared with (reading.ShadowCaptionHeads). It reads the whole printed
// number, chapter part and all ("Figure 1.1", "Figure A.1", "Figure S3"); captionOpening, which decides a caption
// is its float's own, needs only the number's first component.
func CaptionHead(text string) string {
	text = strings.TrimSpace(text)
	kind := captionHeadKind.FindString(text)
	if kind == "" {
		return ""
	}
	offset := len(text) - len(strings.TrimLeftFunc(text[len(kind):], unicode.IsSpace))
	number := captionHeadNumber.FindString(text[offset:])
	if number == "" || !captionHeadEnds(text[offset:], len(number)) {
		return ""
	}
	return text[:offset+len(number)]
}

// captionHeadEnds reports whether the number ending at end is whole: what follows is no letter or digit, which
// would make it part of a longer number ("Figure 1a", "Figure 12b"), and no further number part (a dot and digits).
func captionHeadEnds(text string, end int) bool {
	rest := text[end:]
	if rest == "" {
		return true
	}
	r, size := utf8.DecodeRuneInString(rest)
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return false
	}
	if r != '.' {
		return true
	}
	next, _ := utf8.DecodeRuneInString(rest[size:])
	return !unicode.IsDigit(next)
}

// namedCaptions are the numbered captions of a float that read as its own: a float with several
// of them (a second \caption) keeps every one as a caption of its own; a subfigure's caption
// stays a body paragraph. Whether a caption opens with a kind and number is read in the head the collector saw it
// print where it did (the caption semantics' printed_head, the caption-head switch of collector step 7), else in its
// first block's text (the frozen legacy reading).
func (f *floats) namedCaptions(captions []CaptionIn) []CaptionIn {
	named := []CaptionIn{}
	for _, caption := range captions {
		blocks := f.byEntity[caption.Entity]
		if len(blocks) == 0 || !caption.Numbered {
			continue
		}
		opening := strings.TrimSpace(blockText(blocks[0]))
		if printed, observed := f.printedHead(caption); observed {
			opening = printed
		}
		if captionOpening.MatchString(opening) {
			named = append(named, caption)
		}
	}
	return named
}

// printedHead is the head the collector saw a caption print, false where it has none.
func (f *floats) printedHead(caption CaptionIn) (string, bool) {
	if f.b == nil {
		return "", false
	}
	semantics := f.b.semanticsFor(caption.Entity, "caption")
	if semantics == nil || semantics.PrintedHead == nil {
		return "", false
	}
	return *semantics.PrintedHead, true
}

func blockText(block *blockIn) string {
	var text strings.Builder
	for _, span := range block.content {
		text.WriteString(textOf(span.text))
	}
	return text.String()
}

func validateCaption(frame FloatFrameIn, caption CaptionIn) {
	if frame.Source != "latex-float-environment-hooks" || !slices.Contains(captionSources, caption.Source) ||
		!canonjson.Equal(frame.Parent, caption.Parent) ||
		frame.Seq >= caption.Seq {
		fail("Inconsistent native float/caption association")
	}
}

func containsAll(list []string, values []string) bool {
	for _, value := range values {
		if !slices.Contains(list, value) {
			return false
		}
	}
	return true
}

// memberChildren are the float's members in document order: its blocks, and each member structure once, where
// its first block stands. A block inside a member structure (a display equation of a list item, set with the
// float's own entity) is held by that structure, not a member beside it: its parent is the item, not the
// structure's parent, and no structure holds both.
func (f *floats) memberChildren(entities []int64, structures map[string]int64) []string {
	children := []string{}
	seen := map[int64]bool{}
	for _, block := range f.blocks {
		member, inStructure := structures[block.id]
		switch {
		case inStructure:
			if !seen[member] {
				seen[member] = true
				children = append(children, f.b.uidOf("main", member))
			}
		case slices.Contains(entities, block.entity):
			children = append(children, f.b.uid("block", block.id))
		}
	}
	return children
}

// memberParent is the one structure holding all the float's members, and the index of the first;
// nil when no structure holds them all (a float split across pages).
func (f *floats) memberParent(children []string) (*Node, int) {
	parents := []*Node{}
	for _, id := range f.b.order {
		node := f.b.nodes[id]
		if containsAll(node.Children, children) {
			parents = append(parents, node)
		}
	}
	if len(parents) == 0 {
		return nil, 0
	}
	if len(parents) != 1 {
		fail("Float members have different structural parents")
	}
	parent := parents[0]
	own := parent.Children
	first := slices.Index(own, children[0])
	if first+len(children) > len(own) || !slices.Equal(own[first:first+len(children)], children) {
		fail("Nonconsecutive native float blocks")
	}
	return parent, first
}

func (f *floats) addCaption(children []string, caption CaptionIn, blocks []*blockIn) []string {
	members := make([]string, 0, len(blocks))
	for _, block := range blocks {
		members = append(members, f.b.uid("block", block.id))
	}
	first := slices.Index(children, members[0])
	if first < 0 || first+len(members) > len(children) || !slices.Equal(children[first:first+len(members)], members) {
		fail("Nonconsecutive native caption blocks")
	}
	id := f.b.uid("float_caption", caption.Entity)
	f.addNode(id, "float_caption", members, "caption_context:"+strconv.FormatInt(caption.Seq, 10))
	// The head the collector saw the caption print (the caption-head switch, collector step 7) goes with it.
	f.b.nodes[id].Semantics = f.b.semanticsFor(caption.Entity, "caption")
	return append(append(slices.Clone(children[:first]), id), children[first+len(members):]...)
}

func (f *floats) addNode(id, kind string, children []string, source string) {
	if _, ok := f.b.nodes[id]; ok {
		fail("Duplicate paper float node")
	}
	f.b.nodes[id] = &Node{ID: id, Type: kind, Children: children, Provenance: Provenance{InspectionKey: source, SourceHint: "unavailable"}}
	f.b.order = append(f.b.order, id)
}

// validateFloats is PaperFloats.validate!; order is the nodes' insertion order.
func validateFloats(nodes map[string]*Node, order []string) {
	for _, id := range order {
		node, ok := nodes[id]
		if !ok {
			fail("expected a node, got nil")
		}
		kind := node.Type
		if !slices.Contains(floatTypes, kind) {
			continue
		}
		children := childNodes(nodes, node)
		if kind == "float_caption" {
			validateFloatCaption(nodes, order, node, children)
			continue
		}
		body := []*Node{}
		for _, child := range children {
			if child.Type != "float_caption" {
				body = append(body, child)
			}
		}
		for _, child := range body {
			if !slices.Contains(floatBodyTypes, child.Type) {
				fail("Invalid float body or caption ownership")
			}
		}
		// A float's category is the environment its author chose, not what it holds: it only
		// needs content of its own.
		if slices.ContainsFunc(body, retained) && !hasContent(body) {
			fail("Float category differs from body content")
		}
	}
}

// retained reports whether a body block holds anything: a paragraph left empty (its only content
// a picture the reading dropped) is a body not retained, so the float keeps its caption and says
// so (float.body_missing) instead of failing as a float of another category.
func retained(node *Node) bool {
	return node.Type != "paragraph" || len(node.Content) > 0 || len(node.Children) > 0
}

// retainedBlock is retained on a reading block (which has no children).
func retainedBlock(block *blockIn) bool {
	return block.kind != "paragraph" || len(block.content) > 0
}

// A structure member (a theorem or list set in a float: book 0003's ntheorem algorithms) has
// children and no content of its own.
func hasContent(body []*Node) bool {
	for _, child := range body {
		if len(child.Content) > 0 || len(child.Children) > 0 && child.Type != "paragraph" && child.Type != "display_math" {
			return true
		}
	}
	return false
}

func childNodes(nodes map[string]*Node, node *Node) []*Node {
	result := make([]*Node, 0, len(node.Children))
	for _, id := range node.Children {
		child, ok := nodes[id]
		if !ok {
			lookupFail("key not found: " + id)
		}
		result = append(result, child)
	}
	return result
}

func validateFloatCaption(nodes map[string]*Node, order []string, node *Node, children []*Node) {
	valid := len(children) > 0
	for _, child := range children {
		valid = valid && child.Type == "paragraph"
	}
	if !valid {
		fail("Invalid float caption content")
	}
	parentTypes := []string{}
	for _, id := range order {
		parent, ok := nodes[id]
		if !ok {
			fail("expected a node, got nil")
		}
		if slices.Contains(parent.Children, node.ID) {
			parentTypes = append(parentTypes, parent.Type)
		}
	}
	if len(parentTypes) != 1 || (parentTypes[0] != "figure_float" && parentTypes[0] != "table_float") {
		fail("Caption has no float parent")
	}
}
