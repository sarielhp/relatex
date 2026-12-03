package paperdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"sync"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/roles"
)

var (
	// blockTypes and structures are the registry's document blocks and containers (schemas/roles.json).
	blockTypes = roles.Documents("block")
	structures = roles.Documents("container")
	nodeID     = regexp.MustCompile(`\An-[0-9a-f]{64}\z`)
	ruleColor  = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)
	textColor  = regexp.MustCompile(`\A#[0-9a-f]{6}\z`)
	validMath  sync.Map
)

// Structures is PaperDocumentValidation::STRUCTURES.
var Structures = structures

type validation struct {
	doc       *Document
	nodes     map[string]*Node
	seen      []string
	seenSet   map[string]bool
	blocks    []string
	callsites []noteCallsite
	// labelMath is each block's formulas its notes' labels own (a mark set as a formula), in order.
	labelMath map[string][]string
}

type noteCallsite struct {
	target, callsite, block string
}

func validateTyped(doc *Document) {
	if doc == nil {
		fail("expected a document, got nil")
	}
	expected := map[string]string{"paper-0.1": "paper-reading-diagnostic-v1", "paper-0.2": "paper-reading-diagnostic-v2"}
	profile, ok := expected[doc.SchemaVersion]
	if !ok {
		lookupFail(fmt.Sprintf("key not found: %q", doc.SchemaVersion))
	}
	if doc.Profile != profile {
		fail("Paper version and profile differ")
	}
	if doc.Status != "diagnostic" || doc.Qualified {
		fail("Invalid paper document status")
	}
	v := &validation{doc: doc, nodes: doc.Nodes, seenSet: map[string]bool{}}
	v.labelMath = noteLabelMathTyped(doc)
	v.validate()
}

func (v *validation) node(id string) *Node {
	n, ok := v.nodes[id]
	if !ok || n == nil {
		lookupFail("key not found: " + id)
	}
	return n
}

func (v *validation) sortedIDs() []string {
	return sortedKeys(v.nodes)
}

func (v *validation) validate() {
	v.validateDocument()
	if !slices.Equal(v.descendantBlocks(v.doc.Root, map[string]bool{}), v.doc.MainBlockOrder) {
		fail("Main paper block order mismatch")
	}
	v.validateCallsites()
	v.validateImages()
	v.validateTableGrids()
	v.validateLists()
	validateFloats(v.nodes, v.sortedIDs())
	validateFontModelTyped(v.doc)
	validateFrontPageTyped(v.doc)
	validateExtLinksTyped(v.doc)
	validateBookIndexTyped(v.doc)
	validateCitations(CitationGraphFromMap(v.doc.Citations), v.nodes, v.doc.BlockOrder)
}

func (v *validation) validateDocument() {
	defer incomplete("Invalid document: ")
	if v.node(v.doc.Root).Type != "document" {
		fail("Unexpected root type")
	}
	v.validateProfile()
	roots := append([]string{v.doc.Root}, v.doc.NoteOrder...)
	for _, root := range roots {
		v.visit(root, 0)
	}
	seen := slices.Clone(v.seen)
	sort.Strings(seen)
	if !slices.Equal(seen, v.sortedIDs()) {
		fail("Unowned document nodes")
	}
	if !slices.Equal(v.blocks, v.doc.BlockOrder) {
		fail("Document block order mismatch")
	}
	names := sortedKeys(v.doc.Labels)
	targets := append(slices.Clone(blockTypes), "math_row", "document_page_total", "table_cell")
	for _, name := range names {
		label := v.doc.Labels[name]
		if label.Status != "verified" {
			fail("Unverified label")
		}
		if !slices.Contains(targets, v.node(label.Target).Type) {
			fail("Invalid label target")
		}
	}
}

func (v *validation) validateProfile() {
	for _, label := range v.doc.Labels {
		if label == nil || label.Number == nil || len(label.Extra) > 0 || label.Target == "" || label.Status == "" {
			fail("Malformed paper label")
		}
	}
	if !sha256Hex.MatchString(v.doc.Identity.InputSHA256) || len(v.doc.Identity.Extra) > 0 {
		fail("Invalid paper digest")
	}
	if !slices.Equal(v.doc.UnverifiedRequirements, gapsTyped) {
		fail("Missing paper verification gaps")
	}
	seen := map[string]bool{}
	for _, id := range v.doc.NoteOrder {
		if seen[id] || v.node(id).Type != "note" {
			fail("Invalid note root inventory")
		}
		seen[id] = true
	}
}

func (v *validation) visit(identifier string, depth int) {
	if v.seenSet[identifier] || depth > 64 {
		fail("Document cycle, repeated owner, or excessive depth")
	}
	node := v.node(identifier)
	if !nodeID.MatchString(identifier) || node.ID != identifier {
		fail("Invalid document ID")
	}
	v.seen = append(v.seen, identifier)
	v.seenSet[identifier] = true
	v.validateNode(node)
	for _, child := range node.Children {
		v.visit(child, depth+1)
	}
	for _, child := range v.cellChildren(node) {
		v.visit(child, depth+1)
	}
}

func (v *validation) validateNode(node *Node) {
	if node.Type == "document_page_total" {
		v.validatePageTotal(node)
		return
	}
	v.validateDocumentNode(node)
	if !slices.Contains(structures, node.Type) {
		return
	}
	for _, child := range node.Children {
		if v.node(child).Type == "note" {
			fail("Notes must be separate reading roots")
		}
	}
}

func (v *validation) validateDocumentNode(node *Node) {
	kind := node.Type
	block := slices.Contains(blockTypes, kind)
	cell := slices.Contains(cellNodeTypes, kind)
	if !supportedNode(kind) {
		fail("Unsupported document node: %s", kind)
	}
	if node.Continues != nil || hasExtraKey(node.Extra, "continues") {
		if hasExtraKey(node.Extra, "continues") {
			fail("A continued node continues no node of its type")
		}
		v.validateContinuation(kind, *node.Continues)
	}
	v.checkNodeFields(node, kind, block, cell)
	if (node.Align != nil || hasExtraKey(node.Extra, "align")) && kind != "paragraph" {
		fail("Only a paragraph has an alignment")
	}
	validateItemMarker(node)
	requireCaptionInCell(kind, node)
	switch {
	case slices.Contains(structures, kind):
		allowed := append(slices.Clone(structures[1:]), blockTypes...)
		for _, child := range node.Children {
			childType := v.node(child).Type
			if childType == "document_page_total" && kind == "document" {
				continue
			}
			if !slices.Contains(allowed, childType) {
				fail("Invalid structural child")
			}
		}
	case block:
		v.blocks = append(v.blocks, node.ID)
		v.validateBlock(node)
		v.validateCellBlocks(node)
	case kind == "math":
		v.validateMathReferences(node)
		v.validateMath(node)
	case kind == "math_row":
		if len(node.Children) > 0 {
			fail("Math row cannot own children")
		}
	}
}

func (v *validation) checkNodeFields(node *Node, kind string, block, cell bool) {
	if rawProv, hasRaw := node.Extra["provenance"]; hasRaw {
		pm, ok := rawProv.(map[string]any)
		if !ok || strField(pm, "inspection_key") == "" || strField(pm, "source_hint") == "" {
			fail("Unknown or missing node fields")
		}
	} else if node.Provenance.InspectionKey == "" || node.Provenance.SourceHint == "" {
		fail("Unknown or missing node fields")
	}
	for key := range node.Extra {
		if !slices.Contains([]string{"semantics", "align", "marker", "continues", "caption", "provenance"}, key) {
			fail("Unknown or missing node fields")
		}
	}
	if !nodeFieldsOK(node, kind, block, cell) {
		fail("Unknown or missing node fields")
	}
}

// nodeFieldsOK is whether a node holds exactly the fields its kind allows.
func nodeFieldsOK(node *Node, kind string, block, cell bool) bool {
	switch {
	case block:
		return node.Content != nil && node.MathML == nil && node.Tex == nil && !node.HasNote && node.Index == nil && len(node.Range) == 0
	case cell:
		return len(node.Range) == 2 && node.Content == nil && (kind == "cell_list") == (node.List != nil)
	case kind == "math":
		return node.MathML != nil && node.Tex != nil
	case kind == "math_row":
		return node.Index != nil && node.HasTag && node.MathMLPath != nil && node.Content == nil
	case kind == "note":
		return node.Number != nil && node.SourceParent != nil && node.HasNote && node.Content == nil
	default:
		return node.Content == nil && node.MathML == nil && node.Tex == nil && !node.HasNote && node.Index == nil && len(node.Range) == 0
	}
}

func (v *validation) validateContinuation(kind string, first string) {
	if kind != "proof" && kind != "theorem" {
		fail("Only a proof or theorem continues another node")
	}
	if v.node(first).Type != kind {
		fail("A continued node continues no node of its type")
	}
}

func (v *validation) validateBlock(node *Node) {
	grids, rest := []*Span{}, []*Span{}
	for _, span := range node.Content {
		if span.Type == "table_grid" {
			grids = append(grids, span)
		} else {
			rest = append(rest, span)
		}
	}
	if len(grids) > 0 {
		v.validateTableBlock(node, grids)
	}
	for _, span := range rest {
		v.validateSpan(span)
	}
	v.validateInline(node)
}

func (v *validation) validateSymbolMark(span *Span) {
	hasText := span.Text != nil || hasExtraKey(span.Extra, "text")
	hasImg := span.Image != nil
	hasOther := hasExtraKey(span.Extra, "image")
	if hasOther || (textOf(span.Name) != "qed" && (hasText || hasImg)) || (hasText && hasImg) {
		fail("Invalid QED mark")
	}
	if hasImg {
		if !namedMark(span.Image) && !legacyMark(span.Image) {
			fail("A QED mark's image is named End of proof")
		}
		v.validateImageSpan(span.Image)
	}
}

func namedMark(mark *Span) bool {
	return (mark.Decorative == nil || !*mark.Decorative) && textOf(mark.Alt) == EndOfProof && textOf(mark.AltProvenance) == Inferred
}

func legacyMark(mark *Span) bool {
	return mark.Decorative != nil && *mark.Decorative && mark.Alt == nil && !hasExtraKey(mark.Extra, "alt") && textOf(mark.AltProvenance) == Inferred
}

func (v *validation) validateSpan(span *Span) {
	switch span.Type {
	case "image":
		v.validateImageSpan(span)
		return
	case "rule":
		validateRuleSpan(span)
	case "symbol":
		v.validateSymbolMark(span)
	}
	validateSpanColor(span)
	validateSpanLanguage(span)
	validateSpanGlyphName(span)
	validateLineBreak(span)
	v.validateMathLink(span)
	if span.Style != nil || hasExtraKey(span.Extra, "style") {
		if span.Type != "text" && span.Type != "reference" && span.Type != "note_reference" {
			fail("Style on non-text content")
		}
		if hasExtraKey(span.Extra, "style") {
			fail("Invalid observed text font")
		}
		validateStyleTyped(span.Style)
	}
}

func (v *validation) validateMathLink(span *Span) {
	hasLabel := span.LinkLabel != nil || hasExtraKey(span.Extra, "link_label")
	hasTarget := span.LinkTarget != nil || hasExtraKey(span.Extra, "link_target")
	if !hasLabel && !hasTarget {
		return
	}
	if span.Type != "math" || span.LinkLabel == nil || span.LinkTarget == nil || hasExtraKey(span.Extra, "link_label") || hasExtraKey(span.Extra, "link_target") {
		fail("Invalid formula link")
	}
	entry := v.doc.Labels[*span.LinkLabel]
	if entry == nil || entry.Target != *span.LinkTarget {
		fail("Formula link target mismatch")
	}
}

func validateSpanColor(span *Span) {
	hasRaw := hasExtraKey(span.Extra, "color")
	if (!hasRaw && span.Color == nil) || span.Type == "rule" {
		return
	}
	if hasRaw || (span.Type != "text" && span.Type != "reference") || !textColor.MatchString(*span.Color) || *span.Color == "#000000" {
		fail("Invalid text color")
	}
}

func gridOccurrence(span *Span) bool {
	return span.ID != nil && nodeID.MatchString(*span.ID) && (span.Grid != nil || hasExtraKey(span.Extra, "grid")) && len(span.Extra) == 0
}

func (v *validation) validateTableBlock(node *Node, grids []*Span) {
	rich := true
	for _, span := range grids {
		rich = rich && span.Grid.Rich()
	}
	if rich {
		if v.doc.SchemaVersion != "paper-0.2" {
			fail("Rich table requires paper-0.2")
		}
		for _, span := range grids {
			if !gridOccurrence(span) {
				fail("Invalid rich table occurrence")
			}
			validateTableWithModel(span.Grid, v.nodes)
		}
		return
	}
	if len(grids) != 1 || len(node.Content) != 1 || node.Type != "paragraph" {
		fail("Grid requires an exclusive paragraph block")
	}
	if !gridOccurrence(grids[0]) {
		fail("Invalid table grid occurrence")
	}
	validateTableWithModel(grids[0].Grid, v.nodes)
}

func (v *validation) validateInline(node *Node) {
	math := []string{}
	for _, span := range deepSpans(node.Content) {
		switch span.Type {
		case "image", "rule", "table_grid":
			continue
		case "text":
			if span.Text == nil {
				fail("Unknown or missing inline fields")
			}
		case "math":
			if span.Node == nil {
				fail("Unknown or missing inline fields")
			}
			if v.node(*span.Node).Type != "math" {
				fail("Invalid math use")
			}
			math = append(math, *span.Node)
		case "symbol":
			if span.Name == nil || (*span.Name != "qed_open_square" && *span.Name != "qed") {
				fail("Unknown symbol")
			}
		case "reference":
			v.validateInlineReference(span)
		case "note_reference":
			if span.Text == nil || span.Target == nil || span.Callsite == nil {
				fail("Unknown or missing inline fields")
			}
		default:
			fail("Unsupported inline node")
		}
	}
	expected := append(slices.Clone(v.labelMath[node.ID]), math...)
	if !slices.Equal(expected, node.Children) {
		fail("Math ownership mismatch")
	}
}

// validateInlineReference checks a reference span's fields and that its label targets the span's target.
func (v *validation) validateInlineReference(span *Span) {
	if span.Text == nil || span.Label == nil || span.Target == nil {
		fail("Unknown or missing inline fields")
	}
	label := v.doc.Labels[*span.Label]
	if label == nil {
		lookupFail(fmt.Sprintf("key not found: %q", *span.Label))
	}
	if label.Target != *span.Target {
		fail("Reference target mismatch")
	}
}

func noteLabelMathTyped(doc *Document) map[string][]string {
	owned := map[string][]string{}
	for _, id := range doc.NoteOrder {
		note := doc.Nodes[id]
		if note == nil {
			continue
		}
		for _, label := range note.Labels {
			if label.Math != nil {
				owned[label.Block] = append(owned[label.Block], *label.Math)
			}
		}
	}
	return owned
}

func (v *validation) validateMathReferences(node *Node) {
	for _, span := range node.Content {
		if span.Type != "reference" {
			fail("Invalid formula reference content")
		}
		if span.Text == nil || span.Label == nil || span.Target == nil || !v.validMathTextBox(span) {
			fail("Unknown or missing formula reference fields")
		}
		label := v.doc.Labels[*span.Label]
		if label == nil {
			lookupFail(fmt.Sprintf("key not found: %q", *span.Label))
		}
		if label.Target != *span.Target {
			fail("Reference target mismatch")
		}
	}
}

func (v *validation) validateMath(node *Node) {
	rows := make([]any, 0, len(node.Children))
	for _, id := range node.Children {
		rows = append(rows, v.node(id).Map())
	}
	bytes, err := canonjson.Marshal([]any{"Relatex::PaperMathML", textOf(node.MathML), rows})
	if err != nil {
		fail("%v", err)
	}
	sum := sha256.Sum256(bytes)
	key := hex.EncodeToString(sum[:])
	if _, ok := validMath.Load(key); ok {
		return
	}
	v.checkMath(node)
	validMath.Store(key, true)
}

func (v *validation) checkMath(node *Node) {
	math := mathml.ParsePaper(textOf(node.MathML))
	for index, id := range node.Children {
		row := v.node(id)
		path := fmt.Sprintf("/math/mtable/mtr[%d]", index+1)
		if row.Type != "math_row" || row.Index == nil || *row.Index != int64(index+1) || textOf(row.MathMLPath) != path {
			fail("Invalid mathematical row")
		}
		element := math.Row(index + 1)
		if element == nil {
			fail("Missing mathematical row")
		}
		cells := element.Elements()
		if len(cells) == 0 {
			fail("undefined method 'attributes' for nil")
		}
		var tag *string
		if cells[0].Attr("intent") == ":equation-label" {
			t := mathml.LabelText(cells[0])
			tag = &t
		}
		if (row.Tag == nil) != (tag == nil) || (row.Tag != nil && *row.Tag != *tag) {
			fail("Mathematical tag mismatch")
		}
	}
}

func (v *validation) validatePageTotal(node *Node) {
	if len(node.Children) > 0 || textOf(node.SourceLabel) != "TotPages" || node.Count == nil ||
		*node.Count < 1 || *node.Count > 100_000 || node.Anchor == nil || node.PDFSHA256 == nil ||
		!sha256Hex.MatchString(*node.PDFSHA256) || len(node.Extra) > 0 {
		fail("Invalid document page-total node")
	}
	count := *node.Count
	if node.Content != nil {
		if len(node.Content) != 1 || !validPageTotalReference(node.Content[0], node, count) {
			fail("Invalid document page-total reference")
		}
		v.validateSpan(node.Content[0])
	} else if !hasReferenceLabel(v.nodes, "TotPages") {
		fail("Missing document page-total reference")
	}
	root := v.node(v.doc.Root)
	label := v.doc.Labels["TotPages"]
	if label == nil {
		lookupFail(`key not found: "TotPages"`)
	}
	if !slices.Contains(root.Children, node.ID) || label.Target != node.ID ||
		textOf(label.Number) != strconv.FormatInt(count, 10) || !v.doc.Metadata.ownsPageTotal(node.ID) {
		fail("Document page-total ownership mismatch")
	}
}

func validateRuleSpan(span *Span) {
	if span.WidthSP == nil || span.HeightSP == nil || span.DepthSP == nil {
		fail("Invalid painted rule")
	}
	sizes := []int64{*span.WidthSP, *span.HeightSP, *span.DepthSP}
	if span.MarginLeftSP != nil && *span.MarginLeftSP != 0 || span.MarginRightSP != nil && *span.MarginRightSP != 0 {
		if span.MarginLeftSP == nil || span.MarginRightSP == nil {
			fail("Invalid painted rule")
		}
		sizes = append(sizes, *span.MarginLeftSP, *span.MarginRightSP)
	}
	for _, value := range sizes {
		if value <= -1_073_741_824 || value >= 1_073_741_824 {
			fail("Invalid painted rule")
		}
	}
	if sizes[0] <= 0 || sizes[1]+sizes[2] <= 0 || len(span.Extra) > 0 {
		fail("Invalid painted rule")
	}
	if span.Color != nil && !ruleColor.MatchString(*span.Color) {
		fail("Invalid painted rule")
	}
}

func validateDescribedSpan(span *Span) {
	described := span.Alt != nil || hasExtraKey(span.Extra, "alt")
	decorative := span.Decorative != nil || hasExtraKey(span.Extra, "decorative")
	long := span.LongDescription != nil || hasExtraKey(span.Extra, "long_description")
	details := span.DescriptionDetails != nil || hasExtraKey(span.Extra, "description_details")
	provenance := textOf(span.AltProvenance)
	switch {
	case described && !decorative:
		validateDescribed(span, long, details, provenance)
	case decorative && !described && !long && !details:
		validateDecorative(span, provenance)
	case decorative || long || details || span.AltProvenance != nil:
		fail("Invalid figure description")
	}
}

func (v *validation) validateImageSpan(span *Span) {
	validateDescribedSpan(span)
	if span.Placement != nil {
		if v.doc.SchemaVersion != "paper-0.2" {
			fail("Placement requires paper-0.2")
		}
		if span.DepthSP == nil {
			fail("Invalid paper image occurrence")
		}
		decodePlacementTyped(span.Placement)
		// Compare in wire order so a null outer dimension propagates its runtime error when reached.
		if !canonjson.Equal(span.Placement["width_sp"], *span.WidthSP) ||
			!canonjson.Equal(span.Placement["height_sp"], *span.HeightSP) ||
			!canonjson.Equal(span.Placement["depth_sp"], *span.DepthSP) {
			fail("Media span differs from placement geometry")
		}
	}
	valid := span.Asset != nil && sha256Hex.MatchString(*span.Asset) &&
		span.ID != nil && nodeID.MatchString(*span.ID) && len(span.Extra) == 0
	if span.Source != nil {
		valid = valid && mediamodel.SafeSourcePath(*span.Source)
	}
	if span.SourceFile != nil {
		valid = valid && mediamodel.SafeSourcePath(*span.SourceFile) && span.SourceLine != nil && *span.SourceLine >= 1 && span.Source != nil
	}
	valid = valid && span.WidthSP != nil && *span.WidthSP >= 1 && *span.WidthSP <= 1_073_741_823 &&
		span.HeightSP != nil && *span.HeightSP >= 1 && *span.HeightSP <= 1_073_741_823
	if !valid {
		fail("Invalid paper image occurrence")
	}
}

func (v *validation) contentSpans() []*Span {
	all := []*Span{}
	for _, id := range v.sortedIDs() {
		all = append(all, v.nodes[id].Content...)
	}
	return deepSpans(all)
}

func (v *validation) validateTableGrids() {
	ids, images := []string{}, []string{}
	for _, span := range v.contentSpans() {
		switch span.Type {
		case "table_grid":
			ids = append(ids, textOf(span.ID))
		case "image":
			images = append(images, textOf(span.ID))
		}
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || v.nodes[id] != nil || slices.Contains(images, id) {
			fail("Duplicate or conflicting grid identity")
		}
		seen[id] = true
	}
}

func (v *validation) validateImages() {
	images := []*Span{}
	seen := map[string]bool{}
	for _, span := range v.contentSpans() {
		if span.Type != "image" {
			continue
		}
		if span.ID == nil {
			lookupFail(`key not found: "id"`)
		}
		id := *span.ID
		if seen[id] || v.nodes[id] != nil {
			fail("Duplicate or conflicting paper image identity")
		}
		seen[id] = true
		images = append(images, span)
	}
	if v.doc.Assets == nil {
		lookupFail(`key not found: "assets"`)
	}
	validateAssetsInventoryTyped(v.doc, images)
}

func (v *validation) validateLists() {
	for _, id := range v.sortedIDs() {
		node := v.nodes[id]
		list := node.Type == "unordered_list" || node.Type == "ordered_list"
		for _, child := range node.Children {
			childType := v.node(child).Type
			if list && childType != "list_item" {
				fail("List contains a child outside an item")
			}
			if !list && childType == "list_item" {
				fail("List item has a non-list parent")
			}
		}
	}
}

func (v *validation) validateCallsites() {
	v.callsites = []noteCallsite{}
	for _, id := range v.doc.NoteOrder {
		v.validateNote(v.node(id))
	}
	actual := []*Span{}
	for _, id := range v.sortedIDs() {
		for _, span := range v.nodes[id].Content {
			if span.Type == "note_reference" {
				actual = append(actual, span)
			}
		}
	}
	expected := map[string][2]string{}
	for _, entry := range v.callsites {
		if _, repeated := expected[entry.callsite]; repeated {
			fail("Repeated declared callsite ID")
		}
		expected[entry.callsite] = [2]string{entry.target, entry.block}
	}
	observed := map[string][2]string{}
	for _, link := range v.actualNoteLinks() {
		observed[link.callsite] = [2]string{link.target, link.block}
	}
	if len(observed) != len(expected) {
		fail("Note callsite ownership mismatch")
	}
	for k, val := range observed {
		if exp, ok := expected[k]; !ok || val != exp {
			fail("Note callsite ownership mismatch")
		}
	}
	seen := map[string]bool{}
	for _, span := range actual {
		cs := textOf(span.Callsite)
		if seen[cs] {
			fail("Repeated note callsite ID")
		}
		seen[cs] = true
		if !nodeID.MatchString(cs) || v.nodes[cs] != nil {
			fail("Invalid or colliding callsite anchor")
		}
	}
}

func (v *validation) validateNote(note *Node) {
	blocks := v.descendantBlocks(note.ID, map[string]bool{})
	for _, label := range note.Labels {
		if !slices.Contains(blocks, label.Block) {
			fail("Unowned note label")
		}
		if label.Math != nil && (v.node(*label.Math).Type != "math" || label.Text == "") {
			fail("Invalid note label formula")
		}
		if label.Style != nil {
			validateStyleTyped(label.Style)
		}
	}
	for _, callsite := range note.Callsites {
		v.callsites = append(v.callsites, noteCallsite{target: note.ID, callsite: callsite.ID, block: callsite.Block})
	}
}

func (v *validation) descendantBlocks(identifier string, seen map[string]bool) []string {
	if seen[identifier] {
		fail("Repeated note descendant")
	}
	seen[identifier] = true
	node := v.node(identifier)
	if slices.Contains(blockTypes, node.Type) {
		return []string{identifier}
	}
	result := []string{}
	for _, child := range node.Children {
		result = append(result, v.descendantBlocks(child, seen)...)
	}
	return result
}

func (v *validation) actualNoteLinks() []noteCallsite {
	links := []noteCallsite{}
	for _, block := range v.doc.BlockOrder {
		for _, span := range deepSpans(v.node(block).Content) {
			if span.Type == "note_reference" {
				links = append(links, noteCallsite{target: textOf(span.Target), callsite: textOf(span.Callsite), block: block})
			}
		}
	}
	return links
}

func validPageTotalReference(span *Span, node *Node, count int64) bool {
	return span.Type == "reference" && len(span.Extra) == 0 && span.Text != nil && *span.Text == strconv.FormatInt(count, 10) &&
		span.Label != nil && *span.Label == textOf(node.SourceLabel) && span.Target != nil && *span.Target == node.ID
}
