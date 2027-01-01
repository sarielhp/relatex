package paperdoc

// The typed paper document (architecture step F2): the structure document.json holds, as Go types. paperdoc builds
// it from the typed reading (input.go) and writes it as document.json's object once, with Map. A field another
// package owns (the assets, an image's placement, a formula's TeX records) stays a map; a key the
// model does not know, or a value of an unexpected type, is kept in Extra, so Map(FromMap(m)) is m for every
// document (TestModelRoundTrip reads real ones).

import (
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

// Document is document.json.
type Document struct {
	SchemaVersion, Profile, Status string
	Qualified                      bool
	Identity                       Identity
	Root                           string
	Nodes                          map[string]*Node
	MainBlockOrder, NoteOrder      []string
	BlockOrder                     []string
	Labels                         map[string]*Label
	UnverifiedRequirements         []string
	Metadata                       *Metadata
	// Owned by other packages: assets (mediamodel), language, citations (the citation graph, ValidateCitations),
	// external links (extlinks), index (bookindex).
	Assets              *mediamodel.Inventory
	Language, Citations map[string]any
	ExternalLinks       *extlinks.Graph
	Index               *bookindex.Graph
	Frontmatter         *frontpage.Frontmatter
	PageDecorations     []frontpage.Decoration
	PageGeometry        *PageGeometry
	PageNumbers         map[int64]string
	RoleLayout          []frontpage.RoleLayoutPage
	// Extra holds additional JSON fields, including front matter read from stored records.
	Extra map[string]any
}

// Identity is the document's input identity.
type Identity struct {
	ID          *string
	InputSHA256 string
	Extra       map[string]any
}

// Label is a verified \label: the node it names and the number it prints.
type Label struct {
	Target, Status string
	Number         *string
	// Counter is the LaTeX counter the label was set under, "" when TeX recorded none.
	Counter string
	Extra   map[string]any
}

// Provenance is where a node came from in the inspection.
type Provenance struct {
	InspectionKey, SourceHint string
}

// NoteLabel is a note's printed mark: its text, the block that prints it and, for a mark set as a formula, its
// math node.
type NoteLabel struct {
	Text, Block string
	Math        *string
	Style       *Style
}

// Callsite is where a note is called.
type Callsite struct{ ID, Block string }

// Marker is a list item's drawn marker (decision 127).
type Marker struct {
	Shape string
	Color *string
	Extra map[string]any
}

// Semantics is the author's construct the collector saw for an entity: a heading's level and printed number, a
// theorem's environment, a caption's printed head, a run-in heading's title spans.
type Semantics struct {
	Kind, Environment, Counter, BeamerBlock *string
	Title, PrintedHead, PrintedNumber       *string
	Placement                               *string
	Entity, Level, CounterRegister          *int64
	TitleSpans, WidthSP, HeightSP           *int64
	Numbered, Runin, Starred                *bool
	NoteKind                                NoteKind
	HeadingParts                            *HeadingParts
	CaptionParts                            *CaptionParts
	// Panels are a float's subfigure panels (semantics.panels).
	Panels []PanelRef
	Extra  map[string]any
}

// Node is one document node (paper-document-node.schema.json): a structure, a block, a formula, a formula row, a
// note, a float, a cell block or a page total.
type Node struct {
	ID, Type   string
	Children   []string
	Provenance Provenance
	// Content is the node's inline spans; nil when the node has none (a structure).
	Content []*Span
	// Range is a cell block's span range.
	Range []int64
	// Caption and List: a cell block's caption and list.
	Caption *int64
	List    *string
	// Continues names the node of the first part of a block a heading interrupted.
	Continues *string
	Align     *string
	// RuleAfter: a horizontal dividing rule printed in the PDF after this block (ruleafter.go).
	RuleAfter *RuleAfter
	// Beside: this paragraph is a box printed to the right of the block before it (papersource/authorrow.go).
	Beside bool
	// Close: this paragraph is printed on the line right behind the one before it (papersource/closelines.go).
	Close bool
	// Panel: the box with a ground or a frame this block is printed in (panel.go).
	Panel *Panel
	// HangMilliEm: the hanging indent of an entry of the references, in thousandths of an em (papersource/referencehang.go).
	HangMilliEm *int64
	// TextSizeSP: the size a formula was printed in, where the words beside it have two sizes (papersource/formulasize.go).
	TextSizeSP *int64
	// ProgramLines: a paragraph of an algorithm, where TeX set each of its lines (programlines.go).
	ProgramLines []ProgramLine
	MathML       *string
	MathMLPath   *string
	RoleMark     bool
	// MathColors are a formula's colours, each on the outermost element whose ink has it; nil for a black formula.
	MathColors []mathml.Ink
	// MathGrounds are the colours behind the cells of a formula's arrays; nil when none is painted.
	MathGrounds []mathml.Ink
	// ArrayRows are the rooms of the rows of a formula's arrays, as TeX printed them; nil when the formula has none that was read.
	ArrayRows []mathml.ArrayRow
	// FrameSizes are the printed sizes of a formula's framed boxes in small print; nil when it has none.
	FrameSizes []mathml.FrameSize
	// MathMLFormer is a built formula in the form of earlier exports (mathml.RewriteAsBefore), "" when it is the same;
	// papersource keeps it in the document's math_former.
	MathMLFormer string
	// Index and Tag: a formula row's (Tag may be null: HasTag).
	Index  *int64
	Tag    *string
	HasTag bool
	// Number and SourceParent: a note's.
	Number       *string
	SourceParent *int64
	Labels       []NoteLabel
	Callsites    []Callsite
	HasNote      bool
	// A document page total's count, anchor, label and PDF.
	Count       *int64
	Anchor      *string
	SourceLabel *string
	PDFSHA256   *string
	Marker      *Marker
	ItemLabel   *ItemLabel
	Semantics   *Semantics
	// Tex and FormulaTeX are authormath's and formulatex's records.
	Tex, FormulaTeX map[string]any
	Extra           map[string]any
}

// Style is a text span's font (stylemodel).
type Style struct {
	Source, FontName, Encoding, Family *string
	Series, Shape, Generic             *string
	FontID, SizeSP                     *int64
	Extra                              map[string]any
}

// Span is one inline item: text, math, reference, note_reference, rule, table_grid, image or symbol.
type Span struct {
	Type string
	Text *string
	// Node is a math span's formula; LinkLabel and LinkTarget a formula inside a \hyperref text.
	Node                  *string
	LinkLabel, LinkTarget *string
	// Label, Target and Callsite: a reference's label and node, a note reference's note and call.
	Label, Target, Callsite *string
	ID                      *string
	// Use numbers a reference printed in several spans (linked formulas among them).
	Use *int64
	// Grid is a table_grid's grid.
	Grid *Grid
	Name *string
	// Image is a symbol's image mark.
	Image *Span
	// An image's asset, size, placement and source; a rule's size and margins.
	Asset                                   *string
	WidthSP, HeightSP, DepthSP              *int64
	MarginLeftSP, MarginRightSP, SourceLine *int64
	Placement                               map[string]any
	Source, SourceFile                      *string
	// An image's text alternative (decision 096).
	Alt, AltProvenance, LongDescription, DescriptionDetails *string
	Decorative                                              *bool
	// Presentation.
	Style                              *Style
	Color, Lang, GlyphName, Decoration *string
	Script                             *string
	LineBreak                          bool
	// BoxEnd: the line's end is that of a box printed beside the next (papersource/authorboxes.go).
	BoxEnd                                    bool
	Citation, CitationLink, BibliographyEntry *int64
	ExternalLink                              *string
	Extra                                     map[string]any
}

// fields reads a JSON object into typed fields; what it does not take stays in rest.
type fields struct{ rest map[string]any }

func newFields(m map[string]any) *fields { return &fields{rest: maps.Clone(m)} }

// take is the key's value when it has type T (and removes the key), else nil.
func take[T any](f *fields, key string) *T {
	value, ok := f.rest[key].(T)
	if !ok {
		return nil
	}
	delete(f.rest, key)
	return &value
}

func (f *fields) str(key string) string {
	if value := take[string](f, key); value != nil {
		return *value
	}
	return ""
}

func (f *fields) obj(key string) map[string]any {
	if value := take[map[string]any](f, key); value != nil {
		return *value
	}
	return nil
}

// sliceOf takes a typed list (nil, and the key stays, when any element is not of type T).
func sliceOf[T any](f *fields, key string) []T {
	list, ok := f.rest[key].([]any)
	if !ok {
		return nil
	}
	result := make([]T, len(list))
	for index, item := range list {
		value, matched := item.(T)
		if !matched {
			return nil
		}
		result[index] = value
	}
	delete(f.rest, key)
	return result
}

// strings takes a list of strings (nil, and the key stays, when it is not one).
func (f *fields) strings(key string) []string { return sliceOf[string](f, key) }

// ints takes a list of integers (nil, and the key stays, when it is not one).
func (f *fields) ints(key string) []int64 { return sliceOf[int64](f, key) }

func (f *fields) extra() map[string]any {
	if len(f.rest) == 0 {
		return nil
	}
	return cloneRecord(f.rest)
}

// set writes an optional field when it is present.
func set[T any](m map[string]any, key string, value *T) {
	if value != nil {
		m[key] = *value
	}
}

func setObj(m map[string]any, key string, value map[string]any) {
	if value != nil {
		m[key] = value
	}
}

func withExtra(m map[string]any, extra map[string]any) map[string]any {
	maps.Copy(m, extra)
	return m
}

func anyList[T any](values []T) []any {
	result := make([]any, len(values))
	for index, value := range values {
		result[index] = value
	}
	return result
}

// FromMap reads document.json's object.
func FromMap(data map[string]any) *Document {
	f := newFields(data)
	doc := &Document{SchemaVersion: f.str("schema_version"), Profile: f.str("profile"), Status: f.str("status"), Root: f.str("root"),
		Assets: readStoredAssets(f), Language: cloneRecord(f.obj("language")), Citations: cloneRecord(f.obj("citations")),
		ExternalLinks: readStoredExternalLinks(f), MainBlockOrder: f.strings("main_block_order"),
		NoteOrder: f.strings("note_order"), BlockOrder: f.strings("block_order"), UnverifiedRequirements: f.strings("unverified_requirements")}
	if raw := f.obj("metadata"); raw != nil {
		meta := newFields(raw)
		pdfTitle := take[string](meta, "pdf_title")
		title := ""
		if pdfTitle != nil {
			title = *pdfTitle
		}
		doc.Metadata = &Metadata{Status: take[string](meta, "status"), SourcePageTotal: take[string](meta, "source_page_total"), PDFTitle: title, Extra: meta.extra()}
	}
	if qualified := take[bool](f, "qualified"); qualified != nil {
		doc.Qualified = *qualified
	}
	if identity := f.obj("identity"); identity != nil {
		doc.Identity = identityFromMap(identity)
	}
	if nodes := f.obj("nodes"); nodes != nil {
		doc.Nodes = make(map[string]*Node, len(nodes))
		for id, value := range nodes {
			doc.Nodes[id] = NodeFromMap(asMap(value))
		}
	}
	if labels := f.obj("labels"); labels != nil {
		doc.Labels = make(map[string]*Label, len(labels))
		for name, value := range labels {
			doc.Labels[name] = labelFromMap(asMap(value))
		}
	}
	doc.Index = readStoredIndex(f)
	if geom := f.obj("page_geometry"); geom != nil {
		doc.PageGeometry = PageGeometryFromMap(geom)
	}
	if raw, ok := f.rest["page_numbers"].(map[string]any); ok {
		if pages, valid := pageNumbersFromMap(raw); valid {
			doc.PageNumbers = pages
			delete(f.rest, "page_numbers")
		}
	}
	if raw, ok := f.rest["role_layout"]; ok {
		if pages, valid := frontpage.DecodeRoleLayoutJSON(raw); valid {
			doc.RoleLayout = pages
			delete(f.rest, "role_layout")
		}
	}
	doc.Extra = f.extra()
	return doc
}

func labelFromMap(m map[string]any) *Label {
	g := newFields(m)
	label := &Label{Target: g.str("target"), Status: g.str("status"), Counter: g.str("counter")}
	if value, present := g.rest["number"]; present && value == nil {
		delete(g.rest, "number")
	} else {
		label.Number = take[string](g, "number")
	}
	label.Extra = g.extra()
	return label
}

// Map is the document as document.json's object: the one output boundary.
func (doc *Document) Map() map[string]any {
	m := map[string]any{"schema_version": doc.SchemaVersion, "profile": doc.Profile, "status": doc.Status, "qualified": doc.Qualified,
		"root": doc.Root, "main_block_order": anyList(doc.MainBlockOrder), "note_order": anyList(doc.NoteOrder),
		"block_order": anyList(doc.BlockOrder), "unverified_requirements": anyList(doc.UnverifiedRequirements)}
	identity := map[string]any{"input_sha256": doc.Identity.InputSHA256}
	set(identity, "id", doc.Identity.ID)
	m["identity"] = withExtra(identity, doc.Identity.Extra)
	nodes := make(map[string]any, len(doc.Nodes))
	for id, node := range doc.Nodes {
		nodes[id] = node.Map()
	}
	m["nodes"] = nodes
	labels := make(map[string]any, len(doc.Labels))
	for name, label := range doc.Labels {
		entry := map[string]any{"target": label.Target, "status": label.Status, "number": nil}
		set(entry, "number", label.Number)
		if label.Counter != "" {
			entry["counter"] = label.Counter
		}
		labels[name] = withExtra(entry, label.Extra)
	}
	m["labels"] = labels
	if doc.Metadata != nil {
		m["metadata"] = doc.Metadata.record()
	}
	setObj(m, "assets", doc.Assets.Map())
	setObj(m, "language", doc.Language)
	setObj(m, "citations", doc.Citations)
	setObj(m, "external_links", doc.ExternalLinks.Record())
	setObj(m, "index", doc.Index.Record())
	if doc.Frontmatter != nil {
		m["frontmatter"] = doc.Frontmatter.Map()
	}
	if doc.PageDecorations != nil {
		m["page_decorations"] = frontpage.EncodeDecorations(doc.PageDecorations)
	}
	if doc.PageGeometry != nil {
		m["page_geometry"] = doc.PageGeometry.Map()
	}
	if len(doc.PageNumbers) > 0 {
		m["page_numbers"] = pageNumbersToMap(doc.PageNumbers)
	}
	if len(doc.RoleLayout) > 0 {
		m["role_layout"] = frontpage.EncodeRoleLayout(doc.RoleLayout)
	}
	return withExtra(m, doc.Extra)
}

// NodeFromMap reads one node.
func NodeFromMap(m map[string]any) *Node {
	f := newFields(m)
	node := &Node{ID: f.str("id"), Type: f.str("type"), Children: f.strings("children"), Caption: take[int64](f, "caption"),
		List: take[string](f, "list"), Continues: take[string](f, "continues"), Align: take[string](f, "align"), HangMilliEm: take[int64](f, "hang_milli_em"), TextSizeSP: take[int64](f, "text_size_sp"),
		MathML: take[string](f, "mathml"), MathMLPath: take[string](f, "mathml_path"), Index: take[int64](f, "index"),
		Number: take[string](f, "number"), SourceParent: take[int64](f, "source_parent"), Count: take[int64](f, "count"),
		Anchor: take[string](f, "anchor"), SourceLabel: take[string](f, "source_label"), PDFSHA256: take[string](f, "pdf_sha256"),
		Tex: cloneRecord(f.obj("tex")), FormulaTeX: cloneRecord(f.obj("formula_tex")), Range: f.ints("range"), ProgramLines: programLinesFromMap(f)}
	if provenance, ok := f.rest["provenance"].(map[string]any); ok && sameKeys(provenance, []string{"inspection_key", "source_hint"}) {
		key, keyOK := provenance["inspection_key"].(string)
		hint, hintOK := provenance["source_hint"].(string)
		if keyOK && hintOK {
			node.Provenance = Provenance{InspectionKey: key, SourceHint: hint}
			delete(f.rest, "provenance")
		}
	}
	if tag, ok := f.rest["tag"]; ok {
		if text, isText := tag.(string); isText || tag == nil {
			node.HasTag = true
			if isText {
				node.Tag = &text
			}
			delete(f.rest, "tag")
		}
	}
	if content, ok := f.rest["content"].([]any); ok {
		node.Content = spansFromList(content)
		delete(f.rest, "content")
	}
	if marker := f.obj("marker"); marker != nil {
		node.Marker = markerFromMap(marker)
	}
	node.readItemLabel(f)
	if semantics := f.obj("semantics"); semantics != nil {
		node.Semantics = SemanticsFromMap(semantics)
	}
	if roleMark, ok := f.rest["role_mark"].(bool); ok && roleMark {
		node.RoleMark = true
		delete(f.rest, "role_mark")
	}
	node.readMathInks(f)
	node.readArrayRows(f)
	node.readFrameSizes(f)
	node.readRuleAfter(f)
	node.Beside = take[bool](f, "beside") != nil
	node.Close = take[bool](f, "close") != nil
	node.readPanel(f)
	node.readNote(f)
	node.Extra = f.extra()
	return node
}

func markerFromMap(m map[string]any) *Marker {
	g := newFields(m)
	marker := &Marker{Shape: g.str("shape"), Color: take[string](g, "color")}
	marker.Extra = g.extra()
	return marker
}

// Map serializes the item marker back to a map.
func (marker *Marker) Map() map[string]any {
	m := map[string]any{"shape": marker.Shape}
	set(m, "color", marker.Color)
	return withExtra(m, marker.Extra)
}

// SemanticsFromMap reads an entity's semantics.
func SemanticsFromMap(m map[string]any) *Semantics {
	g := newFields(m)
	semantics := &Semantics{Kind: take[string](g, "kind"), Environment: take[string](g, "environment"), Counter: take[string](g, "counter"),
		BeamerBlock: take[string](g, "beamer_block"), Title: take[string](g, "title"), PrintedHead: take[string](g, "printed_head"),
		PrintedNumber: take[string](g, "printed_number"), Entity: take[int64](g, "entity"), Level: take[int64](g, "level"),
		CounterRegister: take[int64](g, "counter_register"), TitleSpans: take[int64](g, "title_spans"),
		WidthSP:  take[int64](g, "width_sp"),
		HeightSP: take[int64](g, "height_sp"), Placement: take[string](g, "placement"),
		Numbered: take[bool](g, "numbered"), Runin: take[bool](g, "runin"), Starred: take[bool](g, "starred")}
	if rawKind := g.obj("heading_parts"); rawKind != nil {
		semantics.HeadingParts = HeadingPartsFromMap(rawKind)
	}
	if rawCap := g.obj("caption_parts"); rawCap != nil {
		semantics.CaptionParts = CaptionPartsFromMap(rawCap)
	}
	if noteKind := take[string](g, "note_kind"); noteKind != nil && NoteKind(*noteKind).Valid() {
		semantics.NoteKind = NoteKind(*noteKind)
	}
	if raw, ok := g.rest["panels"]; ok {
		semantics.Panels = PanelRefsFromMap(raw)
		delete(g.rest, "panels")
	}
	semantics.Extra = g.extra()
	return semantics
}

// Map is the semantics as its JSON object.
func (s *Semantics) Map() map[string]any {
	m := map[string]any{}
	set(m, "kind", s.Kind)
	set(m, "environment", s.Environment)
	set(m, "counter", s.Counter)
	set(m, "beamer_block", s.BeamerBlock)
	set(m, "title", s.Title)
	set(m, "printed_head", s.PrintedHead)
	set(m, "printed_number", s.PrintedNumber)
	set(m, "entity", s.Entity)
	set(m, "level", s.Level)
	set(m, "counter_register", s.CounterRegister)
	set(m, "title_spans", s.TitleSpans)
	set(m, "width_sp", s.WidthSP)
	set(m, "height_sp", s.HeightSP)
	set(m, "placement", s.Placement)
	set(m, "numbered", s.Numbered)
	set(m, "runin", s.Runin)
	set(m, "starred", s.Starred)
	if s.NoteKind != "" {
		m["note_kind"] = string(s.NoteKind)
	}
	if s.HeadingParts != nil {
		m["heading_parts"] = s.HeadingParts.Map()
	}
	if s.CaptionParts != nil {
		m["caption_parts"] = s.CaptionParts.Map()
	}
	if len(s.Panels) > 0 {
		m["panels"] = PanelRefsMap(s.Panels)
	}
	return withExtra(m, s.Extra)
}

// KindIs reports whether the semantics are of one of the kinds.
func (s *Semantics) KindIs(kinds ...string) bool {
	if s == nil || s.Kind == nil {
		return false
	}
	return slices.Contains(kinds, *s.Kind)
}

// readNote takes a note's labels and callsites when both have the shape the model knows.
func (node *Node) readNote(f *fields) {
	labels, labelsOK := f.rest["labels"].([]any)
	callsites, callsitesOK := f.rest["callsites"].([]any)
	if !labelsOK || !callsitesOK {
		return
	}
	typedLabels := make([]NoteLabel, 0, len(labels))
	for _, value := range labels {
		g := newFields(asMap(value))
		label := NoteLabel{Text: g.str("text"), Block: g.str("block"), Math: take[string](g, "math")}
		if style := g.obj("style"); style != nil {
			label.Style = StyleFromMap(style)
		}
		if len(g.rest) != 0 {
			return
		}
		typedLabels = append(typedLabels, label)
	}
	typedCallsites := make([]Callsite, 0, len(callsites))
	for _, value := range callsites {
		g := newFields(asMap(value))
		callsite := Callsite{ID: g.str("id"), Block: g.str("block")}
		if len(g.rest) != 0 {
			return
		}
		typedCallsites = append(typedCallsites, callsite)
	}
	node.Labels, node.Callsites, node.HasNote = typedLabels, typedCallsites, true
	delete(f.rest, "labels")
	delete(f.rest, "callsites")
}

// Map is the node as its JSON object.
func (node *Node) Map() map[string]any {
	m := map[string]any{"id": node.ID, "type": node.Type, "children": anyList(node.Children),
		"provenance": map[string]any{"inspection_key": node.Provenance.InspectionKey, "source_hint": node.Provenance.SourceHint}}
	if node.Content != nil {
		m["content"] = spansToList(node.Content)
	}
	if node.Range != nil {
		m["range"] = anyList(node.Range)
	}
	if node.HasTag {
		m["tag"] = nil
		set(m, "tag", node.Tag)
	}
	if node.HasNote {
		m["labels"], m["callsites"] = noteLabelList(node.Labels), callsiteList(node.Callsites)
	}
	if node.Marker != nil {
		m["marker"] = node.Marker.Map()
	}
	if node.ItemLabel != nil {
		m["item_label"] = node.ItemLabel.Map()
	}
	if node.Semantics != nil {
		m["semantics"] = node.Semantics.Map()
	}
	set(m, "caption", node.Caption)
	set(m, "list", node.List)
	set(m, "continues", node.Continues)
	set(m, "align", node.Align)
	setTrue(m, "beside", node.Beside)
	setTrue(m, "close", node.Close)
	if node.Panel != nil {
		m["panel"] = node.Panel.Map()
	}
	if node.RuleAfter != nil {
		m["rule_after"] = node.RuleAfter.Map()
	}
	set(m, "hang_milli_em", node.HangMilliEm)
	set(m, "text_size_sp", node.TextSizeSP)
	if len(node.ProgramLines) > 0 {
		m["program_lines"] = programLineList(node.ProgramLines)
	}
	set(m, "mathml", node.MathML)
	set(m, "mathml_path", node.MathMLPath)
	if node.RoleMark {
		m["role_mark"] = true
	}
	if node.MathColors != nil {
		m["math_colors"] = mathColorList(node.MathColors)
	}
	if node.MathGrounds != nil {
		m["math_grounds"] = mathColorList(node.MathGrounds)
	}
	if node.ArrayRows != nil {
		m["array_rows"] = arrayRowList(node.ArrayRows)
	}
	if node.FrameSizes != nil {
		m["frame_sizes"] = frameSizeList(node.FrameSizes)
	}
	set(m, "index", node.Index)
	set(m, "number", node.Number)
	set(m, "source_parent", node.SourceParent)
	set(m, "count", node.Count)
	set(m, "anchor", node.Anchor)
	set(m, "source_label", node.SourceLabel)
	set(m, "pdf_sha256", node.PDFSHA256)
	setObj(m, "tex", node.Tex)
	setObj(m, "formula_tex", node.FormulaTeX)
	return withExtra(m, node.Extra)
}

// setTrue writes a mark that a node has or has not.
func setTrue(m map[string]any, key string, marked bool) {
	if marked {
		m[key] = true
	}
}

func noteLabelList(labels []NoteLabel) []any {
	result := make([]any, len(labels))
	for index, label := range labels {
		entry := map[string]any{"text": label.Text, "block": label.Block}
		set(entry, "math", label.Math)
		if label.Style != nil {
			entry["style"] = label.Style.Map()
		}
		result[index] = entry
	}
	return result
}

func callsiteList(callsites []Callsite) []any {
	result := make([]any, len(callsites))
	for index, callsite := range callsites {
		result[index] = map[string]any{"id": callsite.ID, "block": callsite.Block}
	}
	return result
}

// StyleFromMap reads a span's style.
func StyleFromMap(m map[string]any) *Style {
	g := newFields(m)
	style := &Style{Source: take[string](g, "source"), FontName: take[string](g, "font_name"), Encoding: take[string](g, "encoding"),
		Family: take[string](g, "family"), Series: take[string](g, "series"), Shape: take[string](g, "shape"),
		Generic: take[string](g, "generic"), FontID: take[int64](g, "font_id"), SizeSP: take[int64](g, "size_sp")}
	style.Extra = g.extra()
	return style
}

// Map is the style as its JSON object.
func (s *Style) Map() map[string]any {
	m := map[string]any{}
	set(m, "source", s.Source)
	set(m, "font_name", s.FontName)
	set(m, "encoding", s.Encoding)
	set(m, "family", s.Family)
	set(m, "series", s.Series)
	set(m, "shape", s.Shape)
	set(m, "generic", s.Generic)
	set(m, "font_id", s.FontID)
	set(m, "size_sp", s.SizeSP)
	return withExtra(m, s.Extra)
}

func spansFromList(values []any) []*Span {
	spans := make([]*Span, len(values))
	for index, value := range values {
		spans[index] = SpanFromMap(asMap(value))
	}
	return spans
}

func spansToList(spans []*Span) []any {
	values := make([]any, len(spans))
	for index, span := range spans {
		values[index] = span.Map()
	}
	return values
}

// SpanFromMap reads one inline item.
func SpanFromMap(m map[string]any) *Span {
	f := newFields(m)
	span := &Span{Type: f.str("type"), Text: take[string](f, "text"), Node: take[string](f, "node"),
		LinkLabel: take[string](f, "link_label"), LinkTarget: take[string](f, "link_target"), Label: take[string](f, "label"),
		Target: take[string](f, "target"), Callsite: take[string](f, "callsite"), ID: take[string](f, "id"),
		Name: take[string](f, "name"), Asset: take[string](f, "asset"), WidthSP: take[int64](f, "width_sp"),
		HeightSP: take[int64](f, "height_sp"), DepthSP: take[int64](f, "depth_sp"), MarginLeftSP: take[int64](f, "margin_left_sp"),
		MarginRightSP: take[int64](f, "margin_right_sp"), SourceLine: take[int64](f, "source_line"), Placement: cloneRecord(f.obj("placement")),
		Source: take[string](f, "source"), SourceFile: take[string](f, "source_file"), Alt: take[string](f, "alt"),
		AltProvenance: take[string](f, "alt_provenance"), LongDescription: take[string](f, "long_description"),
		DescriptionDetails: take[string](f, "description_details"), Decorative: take[bool](f, "decorative"),
		Color: take[string](f, "color"), Lang: take[string](f, "lang"), GlyphName: take[string](f, "glyph_name"),
		Decoration: take[string](f, "decoration"), Script: take[string](f, "script"), Citation: take[int64](f, "citation"),
		CitationLink: take[int64](f, "citation_link"), BibliographyEntry: take[int64](f, "bibliography_entry"),
		ExternalLink: take[string](f, "external_link"), Use: take[int64](f, "use")}
	if style := f.obj("style"); style != nil {
		span.Style = StyleFromMap(style)
	}
	if grid := f.obj("grid"); grid != nil {
		span.Grid = GridFromMap(grid)
	}
	if image := f.obj("image"); image != nil {
		span.Image = SpanFromMap(image)
	}
	if f.rest["line_break"] == true {
		span.LineBreak = true
		delete(f.rest, "line_break")
	}
	span.BoxEnd = take[bool](f, "box_end") != nil
	span.Extra = f.extra()
	return span
}

// Map is the span as its JSON object.
func (span *Span) Map() map[string]any {
	m := map[string]any{"type": span.Type}
	if span.Image != nil {
		m["image"] = span.Image.Map()
	}
	if span.Grid != nil {
		m["grid"] = span.Grid.Map()
	}
	if span.Style != nil {
		m["style"] = span.Style.Map()
	}
	if span.LineBreak {
		m["line_break"] = true
	}
	if span.BoxEnd {
		m["box_end"] = true
	}
	for key, value := range map[string]*string{"text": span.Text, "node": span.Node, "link_label": span.LinkLabel,
		"link_target": span.LinkTarget, "label": span.Label, "target": span.Target, "callsite": span.Callsite, "id": span.ID,
		"name": span.Name, "asset": span.Asset, "source": span.Source, "source_file": span.SourceFile, "alt": span.Alt,
		"alt_provenance": span.AltProvenance, "long_description": span.LongDescription,
		"description_details": span.DescriptionDetails, "color": span.Color, "lang": span.Lang, "glyph_name": span.GlyphName,
		"decoration": span.Decoration, "script": span.Script, "external_link": span.ExternalLink} {
		set(m, key, value)
	}
	for key, value := range map[string]*int64{"width_sp": span.WidthSP, "height_sp": span.HeightSP, "depth_sp": span.DepthSP,
		"margin_left_sp": span.MarginLeftSP, "margin_right_sp": span.MarginRightSP, "source_line": span.SourceLine,
		"citation": span.Citation, "citation_link": span.CitationLink, "bibliography_entry": span.BibliographyEntry, "use": span.Use} {
		set(m, key, value)
	}
	set(m, "decorative", span.Decorative)
	setObj(m, "placement", span.Placement)
	return withExtra(m, span.Extra)
}
