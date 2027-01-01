package reading

import (
	"fmt"
	"maps"
	"slices"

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

// recordView centralizes safe, typed access to one collector stream record at the decode boundary.
type recordView struct {
	data map[string]any
}

func newRecordView(data map[string]any) recordView { return recordView{data: data} }

func (v recordView) get(key string) any               { return v.data[key] }
func (v recordView) lookup(key string) (any, bool)    { val, ok := v.data[key]; return val, ok }
func (v recordView) str(key string) string            { return toS(v.data[key]) }
func (v recordView) optStr(key string) (string, bool) { s, ok := v.data[key].(string); return s, ok }
func (v recordView) optInt(key string) (int64, bool)  { n, ok := v.data[key].(int64); return n, ok }
func (v recordView) flag(key string) bool             { return truthy(v.data[key]) }
func (v recordView) list(key string) ([]any, bool)    { l, ok := v.data[key].([]any); return l, ok }

func (v recordView) sub(key string) (recordView, bool) {
	m, ok := v.data[key].(map[string]any)
	return recordView{data: m}, ok
}

func (v recordView) reqInt(key string) (int64, error) {
	return requiredField[int64](v.data, key, "an integer")
}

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
		tasks:          readTaskHomes(records),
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
		last := newRecordView(records[len(records)-1])
		in.End = EndRecord{Seq: last.get("seq"), Pages: last.get("pages")}
	}
	kerns := &textKerns{quads: map[int64]int64{}, widths: map[int64]map[int64]int64{}, wide: map[KernSlot]wideGap{}, entries: map[int64]bool{}}
	for _, row := range records {
		observeKernRecord(newRecordView(row), kerns)
		if err := decodeStreamRecord(row, in); err != nil {
			return nil, err
		}
	}
	in.ThinSpaces = make(map[KernSlot]ThinSpaceCandidate)
	for _, candidate := range in.FlowCandidates {
		kerns.candidates(candidate, in.ThinSpaces)
	}
	bindLeadingLabels(in)
	kerns.widenAll(in.FlowCandidates)
	in.structure, in.structureErr = structure.DecodeStreamInput(records)
	return in, nil
}

func observeKernRecord(row recordView, kerns *textKerns) {
	switch {
	case row.get("kind") == "font" && row.get("type") == "source":
		font, ok := row.optInt("font")
		params, hasParams := row.sub("parameters")
		if ok && hasParams {
			if quad, measured := params.optInt("quad"); measured {
				kerns.observeFont(font, quad)
			}
		}
	case row.get("kind") == "slot_fact" && row.get("type") == "kern":
		owner, hasOwner := row.optInt("owner")
		slot, hasSlot := row.optInt("slot")
		if hasOwner && hasSlot {
			width, _ := row.optInt("width")
			kerns.observeKern(owner, slot, width)
		}
	case row.get("kind") == "slot_fact" && row.get("type") == "wide_space":
		kerns.observeWide(row)
	case row.get("kind") == "range" && row.get("range") == "contents":
		kerns.observeContents(row)
	}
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

func decodeStreamRecord(raw map[string]any, in *StreamInput) error {
	row := newRecordView(raw)
	rawKind, ok := row.lookup("kind")
	if !ok {
		return missingField("kind")
	}
	kind := toS(rawKind)
	if _, ok := typedDiagnosticCode(kind, row.str("type")); ok {
		diagnostic := decodeDiagnosticRecord(row)
		in.Diagnostics = append(in.Diagnostics, diagnostic)
		if row.get("kind") == "role" && row.get("type") == "fact" && diagnostic.Profile != nil {
			role, _ := row.optStr("role")
			in.roleFacts[role] = append(in.roleFacts[role], diagnostic)
		}
		return nil
	}
	return decodeStreamKind(kind, row, in)
}

// decodeStreamKind appends a row of the named kind, when the kind carries records.
func decodeStreamKind(kind string, row recordView, in *StreamInput) error {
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
		in.FlowOccurrences = append(in.FlowOccurrences, FlowOccurrence{Seq: row.get("seq"), Owner: row.get("owner"), First: first, Last: last, Page: row.get("page")})
	case "math_occurrence":
		first, last, err := decodeRange(row)
		if err != nil {
			return err
		}
		in.MathOccurrences = append(in.MathOccurrences, MathOccurrenceRecord{Formula: row.get("formula"), Fragment: row.get("fragment"), First: first, Last: last})
	case "reference":
		in.References = append(in.References, &ReferenceRecord{Seq: row.get("seq"), Reference: row.get("reference"), Target: row.get("target"), Selector: row.str("selector")})
	case "math_candidate":
		in.Formulas = append(in.Formulas, &FormulaCandidate{Seq: row.get("seq"), Formula: row.get("formula"), Entity: row.get("entity"), Display: row.flag("display")})
	case "math_fragment":
		nodes, err := row.reqInt("nodes")
		if err != nil {
			return err
		}
		in.Fragments = append(in.Fragments, &MathFragment{Fragment: row.get("fragment"), Nodes: nodes})
	case "math":
		src, _ := row.sub("source")
		env, _ := src.optStr("environment")
		in.Maths = append(in.Maths, MathRecord{Formula: row.get("formula"), Entity: row.get("entity"), MathML: row.str("mathml"), SourceEnv: env, SourceLine: src.get("line")})
	case "symbol_candidate":
		in.Symbols = append(in.Symbols, &SymbolCandidate{Seq: row.get("seq"), Symbol: row.get("symbol"), Name: row.get("name")})
	case "context":
		in.Contexts = append(in.Contexts, ContextRecord{Seq: row.get("seq"), Entity: row.get("entity"), Parent: row.get("parent"), Role: row.str("role")})
	case "label":
		in.Labels = append(in.Labels, decodeLabelRecord(row))
	case "diagnostic":
		in.Diagnostics = append(in.Diagnostics, decodeDiagnosticRecord(row))
	case "slot_fact":
		slot, has := row.lookup("slot")
		in.SlotFacts = append(in.SlotFacts, SlotFactRecord{Owner: row.get("owner"), Slot: slot, HasSlot: has, Type: row.str("type"), NextOwner: row.get("next_owner")})
	case "flow_row":
		indent, ok := row.optInt("indent")
		if !ok {
			return fieldTypeError(row.get("indent"), "an integer")
		}
		in.FlowRows = append(in.FlowRows, FlowRowRecord{Owner: row.get("owner"), Slot: row.get("slot"), Indent: indent})
	case "page":
		if row.get("type") == "number" {
			in.PageNumbers = append(in.PageNumbers, decodePageNumber(row))
		}
	case "heading":
		if row.get("type") == "context" {
			in.HeadingContexts = append(in.HeadingContexts, HeadingContextRecord{Seq: row.get("seq"), Entity: row.get("entity"), Counter: row.str("counter"), RunIn: row.flag("runin")})
		}
	case "theorem":
		if row.get("type") == "context" {
			title, _ := row.optStr("title")
			in.TheoremContexts = append(in.TheoremContexts, TheoremContextRecord{Seq: row.get("seq"), Entity: row.get("entity"), Source: row.str("source"), Title: title})
		}
	case "candidate":
		in.Candidates = append(in.Candidates, CandidateRecord{Entity: row.get("entity"), Text: row.str("text")})
	case "rich_table":
		switch row.get("type") {
		case "presence":
			in.RichTablePresences = append(in.RichTablePresences, RichTablePresenceRecord{Table: row.get("table"), Page: row.get("page")})
		case "caption":
			in.RichTableCaptions = append(in.RichTableCaptions, RichTableCaptionRecord{Seq: row.get("seq"), Source: row.str("source"), Table: row.get("table"), Cell: row.get("cell"), Anchor: row.get("anchor")})
		}
	}
	return nil
}

func decodePageNumber(row recordView) PageNumberRecord {
	page, isPage := row.optInt("page")
	text, isText := row.optStr("printed")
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

func decodeRange(row recordView) (int64, int64, error) {
	first, err := row.reqInt("first")
	if err != nil {
		return 0, 0, err
	}
	last, err := row.reqInt("last")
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

func decodeFlowCandidate(row recordView) (*FlowCandidate, error) {
	fc := &FlowCandidate{
		Seq: row.get("seq"), Owner: row.get("owner"), Entity: row.get("entity"),
		Group: row.str("group"), Role: row.str("role"), ItemLabel: row.flag("item_label"),
	}
	_, fc.HasSeq = row.lookup("seq")
	fc.BoxEntity, fc.HasBox = row.optInt("box_entity")
	rawItems, _ := row.list("items")
	fc.Items = make([]*FlowItem, len(rawItems))
	for i, val := range rawItems {
		item, ok := val.(map[string]any)
		if !ok {
			return nil, fieldTypeError(val, "an object")
		}
		fc.Items[i] = decodeFlowItem(newRecordView(item))
	}
	return fc, nil
}

func decodeFlowItem(m recordView) *FlowItem {
	it := &FlowItem{
		Type: m.str("type"), Reference: m.get("reference"), NoteMark: m.get("note_mark"), NoteNumber: m.get("note_number"),
		RunInTitle: m.flag("runin_title"), Tag: m.flag("tag"),
		Table: m.get("table"), TableCell: m.get("table_cell"), Formula: m.get("formula"), Fragment: m.get("fragment"),
		Position: m.get("position"), Symbol: m.get("symbol"), Height: m.get("height"), Depth: m.get("depth"),
		Rules: m.get("rules"), Graphic: m.get("graphic"), Citation: decodeCitation(m),
	}
	it.Text, it.HasText = m.optStr("text")
	it.Text = composedLetter(it.Text)
	it.Space, it.HasSpace = m.optStr("space")
	it.Style, it.HasStyle = m.lookup("style")
	it.SpaceStyle, it.HasSpaceStyle = m.lookup("space_style")
	it.Font, it.HasFont = m.optInt("font")
	it.GlyphName, it.HasGlyphName = m.optStr("glyph_name")
	it.Decoration, it.HasDecoration = m.optStr("decoration")
	it.Script, it.HasScript = m.optStr("script")
	it.ExternalLinkRaw, it.HasExternalLink = m.lookup("external_link")
	it.ExternalLink, _ = it.ExternalLinkRaw.(int64)
	it.TagStyle, it.HasTagStyle = m.optInt("tag_style")
	it.ItemMarker, it.HasItemMarker = m.optStr("item_marker")
	it.Width, it.HasWidth = m.lookup("width")
	_, it.HasGraphic = m.lookup("graphic")
	_, it.HasDepth = m.lookup("depth")
	if it.Type == "image" {
		image := media.DecodeImageItem(m.data)
		it.Image = &image
	} else if nested, ok := m.sub("image"); ok {
		image := media.DecodeImageItem(nested.data)
		it.Image = &image
	}
	return it
}

func decodeCitation(m recordView) Citation {
	var c Citation
	c.Citation, c.HasCitation = m.lookup("citation")
	c.CitationLink, c.HasCitationLink = m.lookup("citation_link")
	c.BibliographyEntry, c.HasBibEntry = m.lookup("bibliography_entry")
	return c
}

func decodeLabelRecord(row recordView) *LabelRecord {
	l := &LabelRecord{
		Seq: row.get("seq"), Name: row.get("name"), Anchor: row.str("anchor"), Counter: row.str("counter"),
		Entity: row.get("entity"), TargetEntity: row.get("target_entity"), Formula: row.get("formula"),
		MathEnvironment: row.str("math_environment"), MathRow: row.get("math_row"),
		Enclosing: row.flag("enclosing"), Printed: decodePrintedField(row, true), Raw: row.data,
	}
	l.Number, l.HasNumber = row.optStr("number")
	l.Title, l.HasTitle = row.optStr("title")
	if th, ok := canonjson.AsNumber(row.get("tree_heading")); ok {
		l.TreeHeading, l.HasTreeHeading = int64(th), true
	}
	return l
}

func decodePrintedField(row recordView, folded bool) *PrintedValue {
	pm, ok := row.sub("printed")
	if !ok {
		return nil
	}
	pv := &PrintedValue{Unobserved: pm.str("unobserved"), Raw: pm.data}
	if folded {
		if printed, obs := evidence.ObservedPrinted(row.data); obs {
			pv.Text, pv.Observed = printed.Text, true
		}
		return pv
	}
	if txt, obs := pm.optStr("text"); obs {
		pv.Text, pv.Observed = txt, true
	}
	return pv
}

func decodeDiagnosticRecord(row recordView) *DiagnosticRecord {
	code, raw := row.str("code"), row.data
	if tc, ok := typedDiagnosticCode(row.str("kind"), row.str("type")); ok {
		code = tc
		if code == "unsupported_document_page_total" || code == "unsupported_external_alignment" {
			raw = maps.Clone(row.data)
			raw["code"] = code
		}
	}
	d := &DiagnosticRecord{
		Seq: row.get("seq"), Code: code, Source: row.str("source"), Entity: row.get("entity"), Parent: row.get("parent"),
		Category: row.str("category"), Environment: row.str("environment"), Owner: row.get("owner"), Slot: row.get("slot"),
		Color: row.str("color"), RawColor: row.get("color"), Language: row.str("language"), Space: row.str("space"),
		Width: row.get("width"), Height: row.get("height"), Depth: row.get("depth"), MarginLeft: row.get("margin_left"), MarginRight: row.get("margin_right"),
		Table: row.get("table"), Cell: row.get("cell"), Anchor: row.get("anchor"), Entry: row.get("entry"),
		Number: row.str("number"), Key: row.get("key"), Role: row.str("role"), Profile: row.get("profile"),
		Printed: decodePrintedField(row, code == "note_mark" || code == "note_body"), PackageSHA256: row.str("package_sha256"),
		Label: row.get("label"), Total: row.get("total"), Cached: row.get("cached"), Shipouts: row.get("shipouts"), Raw: raw,
	}
	d.Numbered, d.HasNumbered = row.lookup("numbered")
	d.Float, d.HasFloat = row.lookup("float")
	if fields, known := scopeFields[code]; known {
		d.ValidScopeKeys = validScopeKeys(row.data, fields, code)
	}
	d.ValidPageTotalKeys = code == "document_page_total" && sameKeys(row.data, pageTotalFields)
	if list, ok := row.list("spans"); ok {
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
	v := newRecordView(m)
	p := &PageProof{Present: true, ValidKeys: sameKeys(m, []string{"helper", "pages", "pdf_sha256", "stage"}), Pages: v.get("pages")}
	p.PDFSHA256, p.HasPDFSHA256 = v.optStr("pdf_sha256")
	if st, ok := v.sub("stage"); ok {
		p.HasStage, p.StageExit, p.StageTimeout = true, st.get("exit"), st.get("timeout")
	}
	if h, ok := v.sub("helper"); ok {
		p.HasHelper, p.HelperValidKeys, p.HelperAllStrings = true, sameKeys(h.data, []string{"path", "realpath", "sha256", "version"}), true
		for _, val := range h.data {
			txt, isS := val.(string)
			p.HelperAllStrings = p.HelperAllStrings && isS && txt != ""
		}
		p.HelperSHA256, _ = h.optStr("sha256")
		p.HelperVersion, _ = h.optStr("version")
	}
	return p
}

func validScopeKeys(row map[string]any, required []string, code string) bool {
	if code != "float_context" {
		return sameKeys(row, required)
	}
	for _, name := range required {
		if _, ok := row[name]; !ok {
			return false
		}
	}
	for key, val := range row {
		if slices.Contains(required, key) {
			continue
		}
		if key != "starred" {
			return false
		}
		if _, ok := val.(bool); !ok {
			return false
		}
	}
	return true
}
