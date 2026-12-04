// Package paperdoc is the Go port of Relatex::PaperDocument: the general reading-copy IR
// built from an inspected stream (the inspection), with its validation
// (PaperDocumentValidation and DocumentValidation), floats and citation graph.
// Diagnostic status cannot qualify a conversion.
package paperdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/roles"
	"github.com/sarielhp/relatex/internal/sourcealt"
)

// Gaps is PaperDocument::GAPS.
var Gaps = anyList(gapsTyped)

var gapsTyped = []string{"ordinary_fidelity", "independent_content", "independent_math", "metadata", "assets", "typed_lists",
	"citations", "text_style"}

// degradable: reader retention codes the export degrades instead of stopping on: the
// affected references print as unlinked text, an unmapped glyph as U+FFFD, an unmodeled
// table as its cells' plain text without painted rules. Every other unresolved code still
// stops export.
var degradable = map[string]string{"unresolved_label_owner": "label.unresolved_owner", "ambiguous_label": "label.ambiguous", "unresolved_math_row_target": "label.unresolved_math_row",
	"unresolved_reference_use": "reference.unresolved", "unmapped_reading_glyph": "text.unmapped_glyph",
	"unsupported_table_layout": "table.unmodeled", "unsupported_reading_node": "content.rule_omitted",
	"unclassified_running_rule":         "content.rule_omitted",
	"interleaved_reading_paragraph":     "paragraph.interrupted",
	"incomplete_reading_paragraph":      "text.paragraph_incomplete",
	"reference_inside_math_unsupported": "reference.unlinked_in_math",
	"footnote_call_number_mismatch":     "note.number_differs",
	"footnote_body_number_mismatch":     "note.number_differs",
	"footnote_body_without_call":        "note.uncalled", "footnote_title_note": "note.title_mark",
	"float_membership_untreed": "float.untreed", "table_membership_untreed": "table.untreed",
	"formula_membership_untreed": "math.untreed", "list_membership_untreed": "list.untreed",
	"heading_membership_untreed": "heading.untreed",
	"unresolved_footnote_call":   "note.unlinked_call", "footnote_body_untreed": "note.untreed",
	"upward_multirow": "table.span_flattened", "cut_multirow": "table.span_shortened",
	"dropped_columns":        "table.columns_dropped",
	"multiply_defined_label": "label.multiply_defined", "clamped_multirow": "table.span_flattened",
	"citation_inside_math": "citation.unlinked_in_math", "unread_math_nodes": "math.nodes_unread",
	"unsupported_qed_definition": "proof.qed_untyped", "unsupported_qed_context": "proof.qed_untyped",
	"unsupported_graphic_source":     "figure.source_unsupported",
	"unsupported_external_link":      "link.unsupported",
	"unclosed_structural_context":    "structure.context_unclosed",
	"heading_inside_block":           "structure.heading_in_block",
	"hook_unattached":                "collector.hook_unattached",
	"table_inside_formula":           "table.inside_formula",
	"tabularray_formula":             "table.tabularray_formula",
	"list_in_drawing":                "list.in_drawing",
	"unsupported_external_alignment": "math.alignment_unrowed",
	"unsupported_list_context":       "list.context_unsupported",
	"unsupported_graphic_transform":  "graphic.transform_unsupported",
	"unverified_page_reference":      "reference.page_unverified"}

const (
	unmapped     = "[unmapped]"
	painted      = "[rule]"
	mediaVersion = "media-1" // MediaAsset::VERSION
)

var (
	citationSources = []string{"natbib-command-hooks", "latex-command-hooks", "biblatex-command-hooks"}
)

// builder is one PaperDocument construction: it reads the typed reading and builds the typed document.
type builder struct {
	root      string
	reading   *readingIn
	displayed map[string]bool
	// continuations: by a multline display's first occurrence, the occurrences that continue it
	// (the reading's math_continuations); continued: those occurrences, whose lines its node holds.
	continuations map[string][]string
	continued     map[string]bool
	semantics     map[string]*Semantics
	diagnostics   *diagnostics.Diagnostics
	// citations is the citation evidence (the inspection's citation_retention), which ValidateCitations checks.
	citations   *CitationInput
	assets      *AssetsIn
	identity    Identity
	hasInputSHA bool
	inputSHA    any
	nodes       map[string]*Node
	order       []string
	groupSeen   map[string]bool
	pageTotal   *string
	referenced  []any
	labelsReady bool
	// alternatives are the authors' figure descriptions from the source (decision 096).
	alternatives *sourcealt.Evidence
	// itemMarkers are the drawn list markers of the reading blocks, by block id (decision 127).
	itemMarkers map[string]*Marker
	cellTargets map[string]*targetIn
}

func buildTyped(input BuildInput) *Document {
	defer incomplete("Incomplete paper reading: ")
	b := newBuilder(input)
	b.indexCellTargets()
	b.readContinuations()
	b.citations = b.citationEvidenceTyped(input.Citations, input.CitationDegraded, input.HasCitationEvents)
	b.verifyRetentionTyped(input.MathRetention)
	b.buildStructure(b.reading.structure, "main", nil)
	b.reportDrawnTitles(input.DrawnTitleCount)
	if displaced := b.reading.structure.displaced; displaced > 0 {
		b.diagnostics.Add("structure.displaced_block", fmt.Sprintf("%d blocks are printed outside the section that owns them; "+
			"they stay where the PDF prints them", displaced), nil)
	}
	for _, block := range b.reading.blocks {
		b.buildBlock(block)
	}
	for _, note := range b.reading.notes {
		b.buildNote(note)
	}
	b.buildMathTyped(input.MathDefinitions, input.MathOccurrences)
	b.buildDocumentPageTotals()
	projectFloats(input.FloatFrames, input.Captions, input.Equations, input.Floats, b)
	b.openSectionsWithHeadings()
	doc := b.assemble()
	b.applyHintsTyped(doc, input.Hints)
	b.runPostPasses(doc)
	doc.Language = b.resolveLanguage(input.LanguageRecords).Record()
	b.pruneUnlinkedCitationsTyped()
	doc.Citations = projectCitationsTyped(b.citations, doc.Nodes, doc.BlockOrder).Map()
	b.projectExtensions(doc, input)
	validateTyped(doc)
	return doc
}

func newBuilder(input BuildInput) *builder {
	reading := input.Reading
	if reading == nil {
		reading = &readingIn{structure: &structureIn{}, nestedMath: map[string]bool{}, taggedFormulas: map[string]bool{}}
	}
	assets := input.Assets
	if assets == nil {
		assets = &AssetsIn{Status: "unverified"}
	}
	alts := input.Alternatives
	if alts == nil {
		alts = sourcealt.ReadRecords(nil)
	}
	return &builder{
		root:         input.Root,
		displayed:    map[string]bool{},
		reading:      reading,
		diagnostics:  input.Diagnostics,
		identity:     Identity{ID: clonePtr(input.Identity.ID), InputSHA256: input.Identity.InputSHA256, Extra: cloneRecord(input.Identity.Extra)},
		nodes:        map[string]*Node{},
		groupSeen:    map[string]bool{},
		semantics:    input.Semantics,
		assets:       assets,
		alternatives: alts,
	}
}

func (b *builder) runPostPasses(doc *Document) {
	if proofs := b.inferProofs(doc.Root); proofs > 0 {
		b.diagnostics.Add("structure.proof_inferred", fmt.Sprintf("%d proofs written without an environment (a styled Proof heading and a "+
			"QED mark at a paragraph end) are marked as proofs", proofs), int64(proofs))
	}
	if marked := InferDecorative(b.nodes); marked > 0 {
		b.diagnostics.Add("figure.decorative_inferred", fmt.Sprintf("%d images that show nothing to describe are marked decorative (provenance inferred)", marked),
			int64(marked))
	}
	if named := InferIconAlt(b.nodes); named > 0 {
		b.diagnostics.Add("figure.icon_named", fmt.Sprintf("%d small icons are named by their file names (ORCID iD, Email, URL; provenance inferred)", named),
			int64(named))
	}
}

func (b *builder) projectExtensions(doc *Document, input BuildInput) {
	if input.ProjectExternalLinks != nil {
		links, err := input.ProjectExternalLinks(doc, b.uid)
		if err != nil {
			panic(err)
		}
		if links != nil {
			doc.ExternalLinks = links.Record()
			doc.SchemaVersion, doc.Profile = "paper-0.2", "paper-reading-diagnostic-v2"
		}
	}
	if graph, losses := bookindex.ProjectTyped(input.BookIndexBlocks, input.BookIndexRows, b.uid); graph != nil {
		doc.Index = graph
		for _, loss := range losses {
			b.diagnostics.Add(loss.Code, loss.Message, nil)
		}
	}
}

// applyHintsTyped applies the author's alt and table hints (decision 122) directly onto the typed document.
func (b *builder) applyHintsTyped(doc *Document, hints *authorhints.Hints) {
	applySourceAltHintsTyped(doc, hints)
	if unmatched := applyTableHintsTyped(doc, hints); len(unmatched) > 0 {
		b.diagnostics.Add("table.hint_unmatched", fmt.Sprintf("table hints name no table of the document (a \\label or the number "+
			"a table's caption prints): %s", strings.Join(unmatched, ", ")), int64(len(unmatched)))
	}
}

func (b *builder) assemble() *Document {
	mainOrder, noteOrder, blockOrder := []string{}, []string{}, []string{}
	for _, block := range b.reading.blocks {
		mainOrder = append(mainOrder, b.uid("block", block.id))
	}
	for _, note := range b.reading.notes {
		noteOrder = append(noteOrder, b.uid("note", note.id))
	}
	for _, block := range b.allBlocks() {
		blockOrder = append(blockOrder, b.uid("block", block.id))
	}
	labels := map[string]*Label{}
	for _, target := range b.reading.targets {
		labels[target.label] = &Label{Target: b.targetID(target), Number: new(target.number), Status: "verified"}
	}
	doc := &Document{SchemaVersion: "paper-0.1", Profile: "paper-reading-diagnostic-v1", Status: "diagnostic",
		Identity: b.identity, Root: b.uid("main", int64(0)), Nodes: b.nodes, MainBlockOrder: mainOrder,
		NoteOrder: noteOrder, BlockOrder: blockOrder, Labels: labels, Metadata: pageMetadata(b.pageTotal), Assets: cloneRecord(b.assets.Map()),
		UnverifiedRequirements: slices.Clone(gapsTyped)}
	if b.mediaAssets() || b.richGrids() {
		doc.SchemaVersion, doc.Profile = "paper-0.2", "paper-reading-diagnostic-v2"
	}
	return doc
}

func (b *builder) mediaAssets() bool {
	for _, asset := range b.assets.Items {
		if asset["schema_version"] == mediaVersion {
			return true
		}
	}
	return false
}

func (b *builder) richGrids() bool {
	for _, id := range b.order {
		for _, span := range b.nodes[id].Content {
			if span.Grid.Rich() {
				return true
			}
		}
	}
	return false
}

// uid is PaperDocument#uid: 'n-' + SHA-256 of JSON [input_sha256, scope, key].
func (b *builder) uid(scope string, key any) string { return b.uidOf(scope, key) }

// uidOf is uid with a scope of any type (a note scope is the note's id).
func (b *builder) uidOf(scope, key any) string {
	if !b.hasInputSHA {
		b.inputSHA = b.identity.InputSHA256
		if b.inputSHA == "" {
			raw, ok := b.identity.Extra["input_sha256"]
			if !ok {
				lookupFail(`key not found: "input_sha256"`)
			}
			b.inputSHA = raw
		}
		b.hasInputSHA = true
	}
	bytes, err := canonjson.Marshal([]any{b.inputSHA, scope, key})
	if err != nil {
		fail("%v", err)
	}
	sum := sha256.Sum256(bytes)
	return "n-" + hex.EncodeToString(sum[:])
}

func (b *builder) allBlocks() []*blockIn {
	result := slices.Clone(b.reading.blocks)
	for _, note := range b.reading.notes {
		result = append(result, note.blocks...)
	}
	return result
}

// node is the built node id names.
func (b *builder) node(id string) *Node {
	node, ok := b.nodes[id]
	if !ok {
		lookupFail("key not found: " + id)
	}
	return node
}

func (b *builder) store(identifier, kind string, children []string, source string) *Node {
	if _, ok := b.nodes[identifier]; ok {
		fail("Duplicate paper node")
	}
	node := &Node{ID: identifier, Type: kind, Children: children, Provenance: Provenance{InspectionKey: source, SourceHint: "unavailable"}}
	b.nodes[identifier] = node
	b.order = append(b.order, identifier)
	return node
}

func (b *builder) buildStructure(structure *structureIn, scope any, root *int64) {
	if !structure.verified {
		fail("Unverified paper structure")
	}
	selected := map[int64]*structureNodeIn{}
	for _, node := range structure.nodes {
		selected[node.id] = node
	}
	if len(selected) != len(structure.nodes) {
		fail("Duplicate paper structure")
	}
	start := int64(0)
	if root != nil {
		start = *root
	}
	b.buildGroup(selected, start, scope, root, 0)
}

// openSectionsWithHeadings makes a section open with its displayed heading: material read before
// the heading on the section's first page (beamer's headline navigation dots, a measured title
// fill) stays in reading order but belongs before the section, never between the section node and
// the heading that opens it (HeadingsObserved: a heading opens its section).
func (b *builder) openSectionsWithHeadings() {
	for _, id := range b.order {
		section := b.nodes[id]
		if section.Type != "section" {
			continue
		}
		first := -1
		for index, child := range section.Children {
			if b.nodes[child] != nil && b.nodes[child].Type == "heading" {
				first = index
				break
			}
		}
		if first <= 0 {
			continue
		}
		parent := b.parentOf(id)
		if parent == nil {
			continue
		}
		at := slices.Index(parent.Children, id)
		if at < 0 {
			continue
		}
		before := slices.Clone(section.Children[:first])
		section.Children = slices.Clone(section.Children[first:])
		base := slices.Clone(parent.Children[:at])
		rest := slices.Clone(parent.Children[at+1:])
		parent.Children = append(append(base, before...), append([]string{id}, rest...)...)
	}
}

// parentOf is the node whose children hold id (nil for the root).
func (b *builder) parentOf(id string) *Node {
	for _, node := range b.nodes {
		if slices.Contains(node.Children, id) {
			return node
		}
	}
	return nil
}

func (b *builder) buildGroup(groups map[int64]*structureNodeIn, identifier int64, scope any, noteRoot *int64, depth int) string {
	key := toS(scope) + "\x00" + strconv.FormatInt(identifier, 10)
	if b.groupSeen[key] || depth > 64 {
		fail("Repeated or excessively deep paper structure")
	}
	b.groupSeen[key] = true
	group, ok := groups[identifier]
	if !ok {
		lookupFail("key not found: " + strconv.FormatInt(identifier, 10))
	}
	children := []string{}
	for _, item := range group.content {
		if item.block != nil {
			children = append(children, b.uid("block", *item.block))
			continue
		}
		children = append(children, b.buildGroup(groups, item.structure, scope, noteRoot, depth+1))
	}
	isRoot := noteRoot != nil && identifier == *noteRoot
	ownID, kind := b.uidOf(scope, identifier), group.role
	if isRoot {
		ownID, kind = b.uidOf("note", scope), "note"
	}
	semantics := b.semanticsFor(identifier, "heading", "theorem")
	var marker *Marker
	if kind == "list_item" {
		marker = b.itemMarker(group)
	}
	var continues *string
	if group.continues != nil && !isRoot {
		if _, built := groups[*group.continues]; built {
			continues = new(b.uidOf(scope, *group.continues))
		}
	}
	node := b.store(ownID, kind, children, toS(scope)+"/structure:"+strconv.FormatInt(identifier, 10))
	node.Semantics, node.Marker, node.Continues = semantics, marker, continues
	return ownID
}

// semanticsFor: the author's construct for an entity (a run-in heading's command, a
// display's environment), when its kind is one this node can carry.
func (b *builder) semanticsFor(entity int64, kinds ...string) *Semantics {
	found, ok := b.semantics[strconv.FormatInt(entity, 10)]
	if ok && (found == nil || found.Kind == nil) {
		lookupFail(`key not found: "kind"`)
	}
	if ok && found.KindIs(kinds...) {
		return found.clone()
	}
	return nil
}

// withTitle adds a run-in heading's title to its paragraph's semantics (decision 088, amendment
// 1): title_spans, how many of the paragraph's first spans the collector saw set as the title.
func withTitle(semantics *Semantics, block *blockIn, spans int) *Semantics {
	if semantics == nil || semantics.Runin == nil || !*semantics.Runin || block.kind == "section" || block.titleSpans == nil ||
		*block.titleSpans < 1 || *block.titleSpans > int64(spans) {
		return semantics
	}
	titled := *semantics
	titled.TitleSpans = new(*block.titleSpans)
	return &titled
}

func (b *builder) buildBlock(block *blockIn) {
	kind := roles.BlockAs(block.kind)
	content := []*Span{}
	for _, span := range block.content {
		if !b.continues(span) {
			content = append(content, b.buildSpan(span))
		}
	}
	semantics := withTitle(b.semanticsFor(block.titleEntityOrEntity(), "heading", "equation"), block, len(content))
	node := b.store(b.uid("block", block.id), kind, mathChildren(content), block.id)
	node.Semantics, node.Content = semantics, content
}

func describe(image *Span, description sourcealt.Description) *Span {
	prov := "source"
	if description.Macro {
		prov = "source_macro"
	}
	if description.Inferred {
		prov = Inferred
	}
	image.AltProvenance = new(prov)
	if description.Decorative {
		image.Decorative = new(true)
		return image
	}
	image.Alt = new(description.Alt)
	if description.Long != "" {
		image.LongDescription = new(description.Long)
		if description.Details != "" {
			image.DescriptionDetails = new(description.Details)
		}
	}
	return image
}

func (b *builder) mappedMathML(mathml string) string {
	if !strings.ContainsFunc(mathml, mathControl) {
		if strings.ContainsRune(mathml, '\ufffd') {
			b.diagnostics.Add("math.unmapped_glyph", "a formula glyph without a Unicode mapping prints as U+FFFD", nil)
		}
		return mathml
	}
	b.diagnostics.Add("math.unmapped_glyph", "a formula glyph without a Unicode mapping prints as U+FFFD", nil)
	return strings.Map(func(character rune) rune {
		if mathControl(character) {
			return '\ufffd'
		}
		return character
	}, mathml)
}

func (b *builder) buildMathTyped(definitions map[int64][]string, occurrences []MathOccurrenceIn) {
	rows := map[string][]*mathRowIn{}
	for _, row := range b.reading.mathRows {
		rows[row.occurrence] = append(rows[row.occurrence], row)
	}
	references := map[string][]*spanIn{}
	for _, entry := range b.reading.mathReferences {
		references[entry.occurrence] = entry.content
	}
	seenReferences := map[any]bool{}
	formulas := map[string]int64{}
	for _, occurrence := range occurrences {
		formulas[occurrence.ID] = occurrence.Formula
	}
	for _, occurrence := range occurrences {
		id, formulaID := occurrence.ID, occurrence.Formula
		if b.reading.nestedMath[id] || b.continued[id] {
			continue
		}
		payload := onePayload(definitions, formulaID)
		if continuation := b.continuations[id]; len(continuation) > 0 {
			payload = joinedMultline(definitions, formulas, payload, continuation)
			for _, row := range continuation {
				references[id] = append(references[id], references[row]...)
			}
		}
		children := []string{}
		for _, row := range rows[id] {
			rowID := b.uid("row", row.id)
			node := b.store(rowID, "math_row", []string{}, row.id)
			node.Index, node.Tag, node.HasTag, node.MathMLPath = new(row.index), clonePtr(row.tag), true, new(row.mathmlPath)
			children = append(children, rowID)
		}
		payload = mathml.ClearStrayMultlineLabels(payload)
		formula, _ := mathml.SplitEquationTag(payload, b.reading.taggedFormulas[strconv.FormatInt(formulaID, 10)])
		if b.displayed[id] && !strings.Contains(formula, "display=") {
			formula = strings.Replace(formula, "<math", "<math display=\"block\"", 1)
		}
		mapped := b.mappedMathML(mathml.UnescapeTextQuotes(mathml.LetterIdentifiers(mathml.CollapseHbar(formula))))
		content := b.buildMathReferences(references[id], seenReferences)
		node := b.store(b.uid("math", id), "math", children, id)
		node.MathML, node.Tex = &mapped, map[string]any{"status": "unavailable"}
		if len(content) > 0 {
			node.Content = content
		}
	}
}

var sha256Hex = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
