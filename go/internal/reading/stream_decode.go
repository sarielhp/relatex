package reading

import (
	"fmt"
	"maps"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/language"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
	"github.com/sarielhp/relatex/internal/structure"
	"github.com/sarielhp/relatex/internal/textstyle"
)

// DecodeStream reads the collector records needed by the reading pass.
func DecodeStream(records []map[string]any) (_ *StreamInput, err error) {
	// The construct and language catalogs still reject malformed collector records through stagefail.
	defer stagefail.Recover(&err)
	headingNumbers, pageFacts, err := readPrintedNumbers(records)
	if err != nil {
		return nil, err
	}
	in := &StreamInput{
		records:        records,
		ExternalLinks:  map[int64]*ExternalLink{},
		HeadingNumbers: headingNumbers,
		PageFacts:      pageFacts,
		ContextBoxes:   structure.ContextBoxes(records),
		roleFacts:      map[string][]*DiagnosticRecord{},
	}
	if len(records) > 0 {
		h := records[0]
		in.Header = StreamHeader{
			Protocol: toS(h["protocol"]), Adapter: toS(h["adapter"]),
			Retained: stream.Retained(h), Notes01: stream.Enabled(h, "notes-0.1"),
			Printed01: stream.Enabled(h, "printed-0.1"), Roles01: stream.Enabled(h, "roles-0.1"),
			PageTotals01: stream.Enabled(h, "page-totals-0.1"),
		}
		if err := in.readCatalogs(records); err != nil {
			return nil, err
		}
		last := records[len(records)-1]
		in.End = EndRecord{Seq: last["seq"], Pages: last["pages"]}
	}
	kerns := &textKerns{quads: map[int64]int64{}, widths: map[int64]map[int64]int64{}}
	for _, row := range records {
		kerns.observe(row)
		if err := decodeStreamRecord(row, in); err != nil {
			return nil, err
		}
	}
	in.ThinSpaces = make(map[KernSlot]ThinSpaceCandidate)
	for _, candidate := range in.FlowCandidates {
		kerns.candidates(candidate, in.ThinSpaces)
	}
	bindLeadingLabels(in)
	dropCancelledPunctuationSpaces(in)
	in.structure, in.structureErr = structure.DecodeStreamInput(records)
	return in, nil
}

// bindCandidateText attaches the candidate text emitted right after a flow candidate
// when the candidate counted every text item of the box.
func bindCandidateText(in *StreamInput, row map[string]any) {
	if len(in.FlowCandidates) == 0 {
		return
	}
	last := in.FlowCandidates[len(in.FlowCandidates)-1]
	seq, hasSeq := row["seq"].(int64)
	flowSeq, hasFlowSeq := last.Seq.(int64)
	glyphs, hasGlyphs := row["glyphs"].(int64)
	group, _ := row["group"].(string)
	text, hasText := row["text"].(string)
	if !hasSeq || !hasFlowSeq || !hasGlyphs || !hasText || seq != flowSeq+1 ||
		group != last.Group || !equalValues(row["entity"], last.Entity) ||
		glyphs != countTextItems(last.Items) {
		return
	}
	last.candidate, last.hasCandidate = text, true
}

func readPrintedNumbers(records []map[string]any) (map[string]evidence.Printed, map[string]evidence.Printed, error) {
	facts, err := evidence.ReadPrintedFacts(records)
	if err != nil {
		return nil, nil, err
	}
	return evidence.ObservedFactsTyped(true, facts, "heading_number"), evidence.ObservedFactsTyped(true, facts, "page_number"), nil
}

func (in *StreamInput) readCatalogs(records []map[string]any) error {
	tag := language.Read(records).Main["tag"]
	mainTag, ok := tag.(string)
	if !ok {
		return stagefail.Failure{Message: fmt.Sprintf("expected a string, got %T", tag)}
	}
	in.MainLanguageTag = mainTag
	styles, err := textstyle.DecodeCatalog(records)
	if err != nil {
		return err
	}
	in.styles = newStyleCatalog(styles)
	in.media = &readingMedia{graphics: media.NewGraphics(records), rendered: media.NewRendered(records)}
	for id, lm := range links.Catalog(records) {
		u, hasU := lm["unsupported"]
		in.ExternalLinks[id] = &ExternalLink{Seq: lm["seq"], Link: lm["link"], Href: lm["href"], Unsupported: u, HasUnsupported: hasU}
	}
	return nil
}

func decodeStreamRecord(row map[string]any, in *StreamInput) error {
	rawKind, ok := row["kind"]
	if !ok {
		return missingField("kind")
	}
	kind := toS(rawKind)
	if _, ok := typedDiagnosticCode(kind, toS(row["type"])); ok {
		diagnostic := decodeDiagnosticRecord(row)
		in.Diagnostics = append(in.Diagnostics, diagnostic)
		if row["kind"] == "role" && row["type"] == "fact" && diagnostic.Profile != nil {
			role, _ := row["role"].(string)
			in.roleFacts[role] = append(in.roleFacts[role], diagnostic)
		}
		return nil
	}
	return decodeStreamKind(kind, row, in)
}

// decodeStreamKind appends a row of the named kind, when the kind carries records.
func decodeStreamKind(kind string, row map[string]any, in *StreamInput) error {
	switch kind {
	case "flow_candidate":
		candidate, err := decodeFlowCandidate(row)
		if err != nil {
			return err
		}
		in.FlowCandidates = append(in.FlowCandidates, candidate)
	case "flow_occurrence":
		first, last, err := decodeRange(row)
		if err != nil {
			return err
		}
		in.FlowOccurrences = append(in.FlowOccurrences, FlowOccurrence{Seq: row["seq"], Owner: row["owner"], First: first, Last: last, Page: row["page"]})
	case "math_occurrence":
		first, last, err := decodeRange(row)
		if err != nil {
			return err
		}
		in.MathOccurrences = append(in.MathOccurrences, MathOccurrenceRecord{Formula: row["formula"], Fragment: row["fragment"], First: first, Last: last})
	case "reference":
		in.References = append(in.References, &ReferenceRecord{Seq: row["seq"], Reference: row["reference"], Target: row["target"], Selector: toS(row["selector"])})
	case "math_candidate":
		in.Formulas = append(in.Formulas, &FormulaCandidate{Seq: row["seq"], Formula: row["formula"], Display: truthy(row["display"])})
	case "math_fragment":
		nodes, err := requiredField[int64](row, "nodes", "an integer")
		if err != nil {
			return err
		}
		in.Fragments = append(in.Fragments, &MathFragment{Fragment: row["fragment"], Nodes: nodes})
	case "math":
		src, _ := row["source"].(map[string]any)
		env, _ := src["environment"].(string)
		in.Maths = append(in.Maths, MathRecord{Formula: row["formula"], Entity: row["entity"], MathML: toS(row["mathml"]), SourceEnv: env, SourceLine: src["line"]})
	case "symbol_candidate":
		in.Symbols = append(in.Symbols, &SymbolCandidate{Seq: row["seq"], Symbol: row["symbol"], Name: row["name"]})
	case "context":
		in.Contexts = append(in.Contexts, ContextRecord{Seq: row["seq"], Entity: row["entity"], Parent: row["parent"], Role: toS(row["role"])})
	case "label":
		in.Labels = append(in.Labels, decodeLabelRecord(row))
	case "diagnostic":
		in.Diagnostics = append(in.Diagnostics, decodeDiagnosticRecord(row))
	case "slot_fact":
		slot, has := row["slot"]
		in.SlotFacts = append(in.SlotFacts, SlotFactRecord{Owner: row["owner"], Slot: slot, HasSlot: has, Type: toS(row["type"]), NextOwner: row["next_owner"]})
	case "flow_row":
		indent, ok := row["indent"].(int64)
		if !ok {
			return fieldTypeError(row["indent"], "an integer")
		}
		in.FlowRows = append(in.FlowRows, FlowRowRecord{Owner: row["owner"], Slot: row["slot"], Indent: indent})
	case "page":
		if row["type"] == "number" {
			in.PageNumbers = append(in.PageNumbers, decodePageNumber(row))
		}
	case "heading":
		if row["type"] == "context" {
			in.HeadingContexts = append(in.HeadingContexts, HeadingContextRecord{Entity: row["entity"], Counter: toS(row["counter"]), RunIn: truthy(row["runin"])})
		}
	case "theorem":
		if row["type"] == "context" {
			title, _ := row["title"].(string)
			in.TheoremContexts = append(in.TheoremContexts, TheoremContextRecord{Seq: row["seq"], Entity: row["entity"], Source: toS(row["source"]), Title: title})
		}
	case "candidate":
		in.Candidates = append(in.Candidates, CandidateRecord{Entity: row["entity"], Text: toS(row["text"])})
		bindCandidateText(in, row)
	case "rich_table":
		switch row["type"] {
		case "presence":
			in.RichTablePresences = append(in.RichTablePresences, RichTablePresenceRecord{Table: row["table"], Page: row["page"]})
		case "caption":
			in.RichTableCaptions = append(in.RichTableCaptions, RichTableCaptionRecord{Seq: row["seq"], Source: toS(row["source"]), Table: row["table"], Cell: row["cell"], Anchor: row["anchor"]})
		}
	}
	return nil
}

func decodePageNumber(row map[string]any) PageNumberRecord {
	page, isPage := row["page"].(int64)
	text, isText := row["printed"].(string)
	return PageNumberRecord{Page: page, IsPage: isPage, Printed: text, IsText: isText}
}

// RoleFacts returns the collector's profiled facts for a role.
func (in *StreamInput) RoleFacts(role string) []*DiagnosticRecord {
	return in.roleFacts[role]
}

// PrintedPages maps each shipped page to its printed number.
func (in *StreamInput) PrintedPages() map[int64]string {
	return PrintedPagesTyped(in.PageNumbers, in.PageFacts)
}

func decodeRange(row map[string]any) (int64, int64, error) {
	first, err := requiredField[int64](row, "first", "an integer")
	if err != nil {
		return 0, 0, err
	}
	last, err := requiredField[int64](row, "last", "an integer")
	return first, last, err
}

func requiredField[T any](row map[string]any, key, expected string) (T, error) {
	value, present := row[key]
	field, ok := value.(T)
	if !present {
		return field, missingField(key)
	}
	if !ok {
		return field, fieldTypeError(value, expected)
	}
	return field, nil
}

func fieldTypeError(value any, expected string) error {
	return stagefail.Failure{Message: fmt.Sprintf("expected %s, got %T", expected, value)}
}

func decodeFlowCandidate(row map[string]any) (*FlowCandidate, error) {
	fc := &FlowCandidate{
		Seq: row["seq"], Owner: row["owner"], Entity: row["entity"],
		Group: toS(row["group"]), Role: toS(row["role"]), ItemLabel: truthy(row["item_label"]),
	}
	_, fc.HasSeq = row["seq"]
	fc.BoxEntity, fc.HasBox = row["box_entity"].(int64)
	rawItems, _ := row["items"].([]any)
	fc.Items = make([]*FlowItem, len(rawItems))
	for i, val := range rawItems {
		item, ok := val.(map[string]any)
		if !ok {
			return nil, fieldTypeError(val, "an object")
		}
		fc.Items[i] = decodeFlowItem(item)
	}
	return fc, nil
}

func decodeFlowItem(m map[string]any) *FlowItem {
	it := &FlowItem{
		Type: toS(m["type"]), Reference: m["reference"], NoteMark: m["note_mark"], NoteNumber: m["note_number"],
		RunInTitle: truthy(m["runin_title"]), Tag: truthy(m["tag"]),
		Table: m["table"], TableCell: m["table_cell"], Formula: m["formula"], Fragment: m["fragment"],
		Position: m["position"], Symbol: m["symbol"], Height: m["height"], Depth: m["depth"],
		Rules: m["rules"], Graphic: m["graphic"], Citation: decodeCitation(m),
	}
	it.Text, it.HasText = m["text"].(string)
	it.Space, it.HasSpace = m["space"].(string)
	it.Style, it.HasStyle = m["style"]
	it.SpaceStyle, it.HasSpaceStyle = m["space_style"]
	it.Font, it.HasFont = m["font"].(int64)
	it.GlyphName, it.HasGlyphName = m["glyph_name"].(string)
	it.Decoration, it.HasDecoration = m["decoration"].(string)
	it.Script, it.HasScript = m["script"].(string)
	it.ExternalLinkRaw, it.HasExternalLink = m["external_link"]
	it.ExternalLink, _ = it.ExternalLinkRaw.(int64)
	it.TagStyle, it.HasTagStyle = m["tag_style"].(int64)
	it.ItemMarker, it.HasItemMarker = m["item_marker"].(string)
	it.Width, it.HasWidth = m["width"]
	_, it.HasGraphic = m["graphic"]
	_, it.HasDepth = m["depth"]
	if it.Type == "image" {
		image := media.DecodeImageItem(m)
		it.Image = &image
	} else if nested, ok := m["image"].(map[string]any); ok {
		image := media.DecodeImageItem(nested)
		it.Image = &image
	}
	return it
}

func decodeCitation(m map[string]any) Citation {
	var c Citation
	c.Citation, c.HasCitation = m["citation"]
	c.CitationLink, c.HasCitationLink = m["citation_link"]
	c.BibliographyEntry, c.HasBibEntry = m["bibliography_entry"]
	return c
}

func decodeLabelRecord(row map[string]any) *LabelRecord {
	l := &LabelRecord{
		Seq: row["seq"], Name: row["name"], Anchor: toS(row["anchor"]), Counter: toS(row["counter"]),
		Entity: row["entity"], TargetEntity: row["target_entity"], Formula: row["formula"],
		MathEnvironment: toS(row["math_environment"]), MathRow: row["math_row"],
		Enclosing: truthy(row["enclosing"]), Printed: decodePrintedField(row, true), Raw: row,
	}
	l.Number, l.HasNumber = row["number"].(string)
	l.Title, l.HasTitle = row["title"].(string)
	if th, ok := canonjson.AsNumber(row["tree_heading"]); ok {
		l.TreeHeading, l.HasTreeHeading = int64(th), true
	}
	return l
}

func decodePrintedField(row map[string]any, folded bool) *PrintedValue {
	pm, ok := row["printed"].(map[string]any)
	if !ok {
		return nil
	}
	pv := &PrintedValue{Unobserved: toS(pm["unobserved"]), Raw: pm}
	if folded {
		if printed, obs := evidence.ObservedPrinted(row); obs {
			pv.Text, pv.Observed = printed.Text, true
		}
		return pv
	}
	if txt, obs := pm["text"].(string); obs {
		pv.Text, pv.Observed = txt, true
	}
	return pv
}

func decodeDiagnosticRecord(row map[string]any) *DiagnosticRecord {
	code, raw := toS(row["code"]), row
	if tc, ok := typedDiagnosticCode(toS(row["kind"]), toS(row["type"])); ok {
		code = tc
		if code == "unsupported_document_page_total" || code == "unsupported_external_alignment" {
			raw = maps.Clone(row)
			raw["code"] = code
		}
	}
	d := &DiagnosticRecord{
		Seq: row["seq"], Code: code, Source: toS(row["source"]), Entity: row["entity"], Parent: row["parent"],
		Category: toS(row["category"]), Environment: toS(row["environment"]), Owner: row["owner"], Slot: row["slot"],
		Color: toS(row["color"]), Language: toS(row["language"]), Space: toS(row["space"]),
		Width: row["width"], Height: row["height"], Depth: row["depth"], MarginLeft: row["margin_left"], MarginRight: row["margin_right"],
		Table: row["table"], Cell: row["cell"], Anchor: row["anchor"], Entry: row["entry"],
		Number: toS(row["number"]), Key: row["key"], Role: toS(row["role"]), Profile: row["profile"],
		Printed: decodePrintedField(row, code == "note_mark" || code == "note_body"), PackageSHA256: toS(row["package_sha256"]),
		Label: row["label"], Total: row["total"], Cached: row["cached"], Shipouts: row["shipouts"], Raw: raw,
	}
	d.Numbered, d.HasNumbered = row["numbered"]
	d.Float, d.HasFloat = row["float"]
	if fields, known := scopeFields[code]; known {
		d.ValidScopeKeys = sameKeys(row, fields)
	}
	d.ValidPageTotalKeys = code == "document_page_total" && sameKeys(row, pageTotalFields)
	if list, ok := row["spans"].([]any); ok {
		for _, val := range list {
			if sm, ok := val.(map[string]any); ok {
				d.Spans = append(d.Spans, RoleSpan{Owner: intOf(sm["owner"]), First: intOf(sm["first"]), Last: intOf(sm["last"])})
			}
		}
	}
	return d
}

// RetentionFromEvidence takes the occurrence identities and fragments used by reading.
func RetentionFromEvidence(report evidence.MathReportResult) *MathRetention {
	ret := &MathRetention{Status: report.Status, Occurrences: make([]RetentionOccurrence, len(report.Occurrences))}
	for i, occ := range report.Occurrences {
		fragments := make([]any, len(occ.Fragments))
		for index, id := range occ.Fragments {
			fragments[index] = id
		}
		ret.Occurrences[i] = RetentionOccurrence{ID: occ.ID, Formula: occ.Formula, Fragments: fragments}
	}
	return ret
}

// DecodePageProof reads the physical page count receipt, keeping the fields used to validate it.
func DecodePageProof(raw any) *PageProof {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return &PageProof{}
	}
	p := &PageProof{Present: true, ValidKeys: sameKeys(m, []string{"helper", "pages", "pdf_sha256", "stage"}), Pages: m["pages"]}
	p.PDFSHA256, p.HasPDFSHA256 = m["pdf_sha256"].(string)
	if st, ok := m["stage"].(map[string]any); ok {
		p.HasStage, p.StageExit, p.StageTimeout = true, st["exit"], st["timeout"]
	}
	if h, ok := m["helper"].(map[string]any); ok {
		p.HasHelper, p.HelperValidKeys, p.HelperAllStrings = true, sameKeys(h, []string{"path", "realpath", "sha256", "version"}), true
		for _, val := range h {
			txt, isS := val.(string)
			p.HelperAllStrings = p.HelperAllStrings && isS && txt != ""
		}
		p.HelperSHA256, _ = h["sha256"].(string)
		p.HelperVersion, _ = h["version"].(string)
	}
	return p
}
