package paperdoc

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"golang.org/x/text/unicode/norm"
)

// mathControl is PaperDocument::MATH_CONTROLS.
func mathControl(character rune) bool {
	return character <= 0x08 || character == 0x0B || character == 0x0C || (character >= 0x0E && character <= 0x1F) ||
		(character >= 0x7F && character <= 0x9F)
}

// presentationForm: shaped Arabic glyphs map to presentation forms; text keeps the letters
// they show.
func presentationForm(character rune) bool {
	return (character >= 0xFB50 && character <= 0xFDFF) || (character >= 0xFE70 && character <= 0xFEFE)
}

func mathChildren(content []*Span) []string {
	children := []string{}
	for _, span := range deepSpans(content) {
		if span.Type == "math" {
			children = append(children, textOf(span.Node))
		}
	}
	return children
}

func (b *builder) buildSpan(span *spanIn) *Span {
	result := b.buildUnstyledSpan(span)
	if span.hasStyle {
		validateStyleTyped(span.style)
		result.Style = span.style.clone()
	}
	if result.Type != "rule" {
		result.Color = clonePtr(span.color)
	}
	result.Lang = clonePtr(span.lang)
	if result.Type == "text" {
		result.GlyphName, result.Decoration, result.Script, result.LineBreak = clonePtr(span.glyphName), clonePtr(span.decoration), clonePtr(span.script), span.lineBreak
	}
	if b.citations != nil {
		result.Citation, result.CitationLink, result.BibliographyEntry = clonePtr(span.citation), clonePtr(span.citationLink), clonePtr(span.entry)
	}
	if span.externalLink != nil {
		result.ExternalLink = new(b.uid("external_link", *span.externalLink))
	}
	return result
}

var replacements = strings.NewReplacer(unmapped, "\ufffd", painted, "")

func normalizedText(text string) string {
	text = replacements.Replace(text)
	if !strings.ContainsFunc(text, presentationForm) {
		return text
	}
	var builder strings.Builder
	for _, character := range text {
		if presentationForm(character) {
			builder.WriteString(norm.NFKC.String(string(character)))
		} else {
			builder.WriteRune(character)
		}
	}
	return builder.String()
}

func (b *builder) buildUnstyledSpan(span *spanIn) *Span {
	switch span.kind {
	case "text":
		return &Span{Type: "text", Text: new(normalizedText(textOf(span.text)))}
	case "table_grid":
		return b.buildGrid(span)
	case "image":
		return b.buildImage(span)
	case "symbol":
		return b.buildSymbol(span)
	case "rule":
		return span.rule.clone()
	case "math":
		if span.display {
			b.displayed[span.occurrence] = true
		}
		math := &Span{Type: "math", Node: new(b.uid("math", span.occurrence))}
		if span.link != nil {
			math.LinkLabel, math.LinkTarget = clonePtr(span.link.target), new(b.referenceTarget(textOf(span.link.target), span.link.resolved))
		}
		return math
	case "reference":
		if span.resolved.unresolved() {
			return &Span{Type: "text", Text: clonePtr(span.text)}
		}
		return &Span{Type: "reference", Text: clonePtr(span.text), Label: clonePtr(span.target), Target: new(b.referenceTarget(textOf(span.target), span.resolved))}
	case "note_reference":
		return &Span{Type: "note_reference", Text: clonePtr(span.text), Target: new(b.uid("note", *span.note)),
			Callsite: new(b.uid("callsite", span.id))}
	}
	fail("Unsupported paper inline content")
	return nil
}

// EndOfProof is the name of a QED mark: the symbol span's aria-label and the alt text of an image mark.
const EndOfProof = "End of proof"

func (b *builder) buildSymbol(span *spanIn) *Span {
	symbol := &Span{Type: "symbol", Name: clonePtr(span.name)}
	if span.text != nil {
		symbol.Text = new(normalizedText(*span.text))
	}
	if span.image != nil {
		image := b.buildImage(span.image)
		image.LongDescription, image.DescriptionDetails = nil, nil
		image.Alt, image.AltProvenance = new(EndOfProof), new(Inferred)
		symbol.Image = image
	}
	return symbol
}

func (b *builder) buildImage(span *spanIn) *Span {
	asset, ok := b.assets.Items[span.sha256]
	if !ok {
		lookupFail(fmt.Sprintf("key not found: %q", span.sha256))
	}
	image := &Span{Type: "image", ID: new(b.uid("image", span.id)), Asset: new(span.sha256)}
	image.setSize("width_sp", span.widthSP)
	image.setSize("height_sp", span.heightSP)
	if asset["schema_version"] != mediaVersion && span.placement != nil {
		if !simplePlacementMap(span.placement) {
			fail("Legacy PNG adapter cannot erase media transforms")
		}
	} else {
		image.Placement = cloneRecord(span.placement)
		if span.hasDepth {
			image.setSize("depth_sp", span.depthSP)
		}
	}
	if span.filename != nil {
		image.Source = clonePtr(span.filename)
		place, ok := b.alternatives.OriginOf(span.graphicUse)
		if span.isRendered && !ok {
			place, ok = b.alternatives.DrawingOrigin(span.rendered)
		}
		if ok && mediamodel.SafeSourcePath(place.File) && strings.Contains(path.Base(place.File), ".") {
			image.SourceFile, image.SourceLine = new(place.File), new(place.Line)
		}
	}
	if description, ok := b.alternatives.For(span.graphicUse); ok {
		image = describe(image, description)
	} else if span.isRendered {
		if description, ok := b.alternatives.ForPicture(span.rendered); ok {
			image = describe(image, description)
		}
	}
	return image
}

// setSize sets a size field: an integer typed, any other value as it is.
func (s *Span) setSize(key string, value any) {
	number, ok := value.(int64)
	if !ok {
		keepField(&s.Extra, key, value)
		return
	}
	switch key {
	case "width_sp":
		s.WidthSP = &number
	case "height_sp":
		s.HeightSP = &number
	default:
		s.DepthSP = &number
	}
}

// describe gives an image the fields of its source description directly on the typed Span.
func (r resolvedIn) unresolved() bool {
	return r.block == nil && r.row == nil && r.pageTotal == nil
}

func (b *builder) referenceTarget(name string, target resolvedIn) string {
	if target.pageTotal != nil {
		return b.uid("document_page_total", *target.pageTotal)
	}
	if target.row != nil {
		return b.uid("row", *target.row)
	}
	if target.block == nil {
		lookupFail(fmt.Sprintf("key not found: %q", "target_block"))
	}
	return b.cellOrBlock(name, *target.block)
}

func (b *builder) degradeInvisibleMath(math MathRetentionIn) bool {
	for _, row := range math.Diagnostics {
		if row.Code != "math_without_visible_nodes" {
			return false
		}
	}
	for _, row := range math.Diagnostics {
		b.diagnostics.Add("math.nothing_visible", fmt.Sprintf("%d formulas have no visible nodes to verify; they print from their MathML (%s)",
			len(row.Formulas), formulaList(row.Formulas)), nil)
	}
	return true
}

func formulaList(formulas []any) string {
	parts := make([]string, len(formulas))
	for index, formula := range formulas {
		parts[index] = toS(formula)
	}
	return strings.Join(parts, ", ")
}

func (b *builder) verifyRetentionTyped(math MathRetentionIn) {
	rows := b.reading.diagnostics
	reading := b.reading.verified
	if !reading {
		reading = true
		for _, row := range rows {
			_, known := degradable[row.Code]
			reading = reading && known
		}
	}
	mathOK := b.degradeInvisibleMath(math) && math.Status == "verified"
	if !reading || !mathOK {
		all := make([]any, 0, len(rows)+len(math.RawDiags))
		for _, row := range rows {
			all = append(all, map[string]any{"code": row.Code})
		}
		bytes, _ := canonjson.Marshal(append(all, math.RawDiags...))
		fail("Paper retention unresolved: %s", bytes)
	}
	if !b.reading.notesVerified {
		detail, _ := canonjson.Marshal(b.reading.notesDetail)
		fail("Paper reading notes must verify before export: %s", detail)
	}
	for _, row := range rows {
		if !plainTableRule(row, rows) {
			b.degrade(row)
		}
	}
}

func plainTableRule(row DegradationRow, rows []DegradationRow) bool {
	if (row.Code != "unsupported_reading_node" && row.Code != "unclassified_running_rule") || row.Table == nil {
		return false
	}
	for _, other := range rows {
		if other.Code != "unsupported_table_layout" {
			continue
		}
		if other.Table == nil || canonjson.Equal(other.Table, row.Table) {
			return true
		}
	}
	return false
}

func (b *builder) degrade(row DegradationRow) {
	message, location := degradation(row)
	code := degradable[row.Code]
	if code == "" {
		lookupFail(fmt.Sprintf("key not found: %q", row.Code))
	}
	referenced := func() bool {
		return slices.ContainsFunc(b.referencedLabels(), func(label any) bool { return canonjson.Equal(label, row.Label) })
	}
	switch {
	case code == "label.unresolved_owner" && row.Marker != nil && (row.FrontMark || referenced()):
		code = "label.unowned_marker"
	case code == "label.unresolved_owner" && !referenced():
		code = "label.unowned_unreferenced"
	}
	b.diagnostics.Add(code, message, nil, location...)
}

func (b *builder) referencedLabels() []any {
	if b.labelsReady {
		return b.referenced
	}
	spans := []*spanIn{}
	for _, block := range b.allBlocks() {
		spans = append(spans, block.content...)
	}
	for _, entry := range b.reading.mathReferences {
		spans = append(spans, entry.content...)
	}
	b.referenced = []any{}
	for _, span := range deepInput(spans) {
		if span.kind == "reference" {
			b.referenced = append(b.referenced, optionalValue(span.target))
		}
	}
	b.labelsReady = true
	return b.referenced
}

func (b *builder) buildNote(note *noteIn) {
	b.buildStructure(note.structure, note.id, &note.entity)
	for _, block := range note.blocks {
		b.buildBlock(block)
	}
	labels := []NoteLabel{}
	for _, label := range note.labels {
		built := NoteLabel{Text: label.text, Block: b.uid("block", label.block)}
		if label.hasStyle || label.style != nil {
			validateStyleTyped(label.style)
			built.Style = label.style.clone()
		}
		if label.occurrence != nil {
			math := b.uid("math", *label.occurrence)
			built.Math = &math
			owner := b.node(built.Block)
			owner.Children = append([]string{math}, owner.Children...)
		}
		labels = append(labels, built)
	}
	callsites := []Callsite{}
	for _, callsite := range note.callsites {
		callsites = append(callsites, Callsite{ID: b.uid("callsite", callsite.ID), Block: b.uid("block", callsite.Block)})
	}
	node, ok := b.nodes[b.uid("note", note.id)]
	if !ok {
		lookupFail("key not found: note")
	}
	node.Number, node.SourceParent, node.Labels, node.Callsites, node.HasNote = new(note.number), new(note.parent), labels, callsites, true
}

func (b *builder) buildMathReferences(spans []*spanIn, seen map[any]bool) []*Span {
	content := []*Span{}
	for _, span := range spans {
		if seen[span.reference] {
			continue
		}
		seen[span.reference] = true
		built := b.buildSpan(span)
		if built.Type != "reference" {
			continue
		}
		if span.mathTextBox != nil {
			built.Extra = map[string]any{"mtext": *span.mathTextBox}
		}
		content = append(content, built)
	}
	return content
}
