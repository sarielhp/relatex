package papersource

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

func (s *Source) loadAndInspectStream(stage PassStage, pass int, tree []printtree.Entity, glyphs printtree.Glyphs) (*StreamInspection, error) {
	path, err := s.artifactPath(s.streamPath)
	if err != nil {
		return nil, err
	}
	loaded, err := stream.Load(path, s.Root, map[string]any{"exit": stage.Exit, "timeout": stage.Timeout})
	if err != nil {
		if failure, ok := errors.AsType[stagefail.Failure](err); ok {
			return nil, failure
		}
		return nil, systemError{err}
	}
	command.Trace("reconcile: stream loaded")
	if err = s.refuseIncludedPDFOnly(loaded.Records); err != nil {
		return nil, err
	}
	if err = s.writeSlashes(loaded.Records); err != nil {
		return nil, err
	}
	header := loaded.Header()
	if header["adapter"] != s.adapter || header["input"] != s.inputSHA || !canonjson.Equal(header["pass"], int64(pass)) {
		return nil, failuref("Paper stream identity mismatch")
	}
	if stream.Enabled(header, "page-totals-0.1") {
		if err = s.countPages(); err != nil {
			return nil, err
		}
	}
	command.Trace("reconcile: pages counted")
	var proofAny any
	if s.pageCountProof != nil {
		proofAny = s.pageCountProof.Raw
	}
	read, err := s.readStream(loaded.Records, tree, glyphs, reading.DecodePageProof(proofAny))
	if err != nil {
		return nil, err
	}
	shadows, err := collectPrintedShadows(read.input, read.published)
	if err != nil {
		return nil, err
	}
	inspection := read.record.Map()
	sha, _ := canonjson.Digest(inspection)
	view, err := decodeReadingView(read.published)
	if err != nil {
		return nil, err
	}
	shown := withWordsBehind(withoutCodeNumbers(loaded.Records, read.input), read.behind)
	owners, err := decodeOwnerStreamRecords(shown)
	if err != nil {
		return nil, err
	}
	return &StreamInspection{
		Header:        decodeStreamHeader(header),
		Tree:          read.tree,
		Reading:       view,
		SlotBlocks:    read.slots,
		FlowBlocks:    read.flows,
		Occurrences:   viewMathOccurrences(read.record.mathRetention.Occurrences),
		OwnerStream:   owners,
		PageLabels:    read.input.PrintedPages(),
		LabelAnchors:  labelAnchors(read.input.Labels),
		Shadows:       shadows,
		TitleNotes:    decodeTitleNoteMarks(loaded.Records),
		RoleTitle:     read.input.RoleFacts("title"),
		RoleAbstract:  read.input.RoleFacts("abstract"),
		InspectionSHA: sha,
		record:        read.record,
		records:       shown,
		contextBoxes:  read.input.ContextBoxes,
	}, nil
}

func (s *Source) countPages() error {
	saved, err := s.readArtifact(s.adapter + "/output/physical-page-count/proof.json")
	if err != nil {
		return err
	}
	scratch, err := command.ReadScratch("page-count-consumer-")
	if err != nil {
		return err
	}
	pdf, err := s.pdf()
	if err != nil {
		return err
	}
	proof, err := countAndVerifyPages(pdf, filepath.Join(scratch, "count"), saved)
	if err != nil {
		return err
	}
	s.pageCountProof = proof
	return nil
}

func countAndVerifyPages(pdf, output string, savedBytes []byte) (*PageCountProof, error) {
	saved, err := decodeJSONObject(savedBytes)
	if err != nil {
		return nil, err
	}
	proof, err := assets.ReadPageCount(pdf, output)
	if err != nil {
		return nil, err
	}
	return verifyPageProof(saved, proof)
}

func verifyPageProof(saved, proof map[string]any) (*PageCountProof, error) {
	for _, key := range []string{"pages", "pdf_sha256", "helper"} {
		_, inProof := proof[key]
		_, inSaved := saved[key]
		if inProof != inSaved || !canonjson.Equal(proof[key], saved[key]) {
			return nil, failuref("Independent producer/consumer PDF page counts differ")
		}
	}
	pages, _ := proof["pages"].(int64)
	return &PageCountProof{Pages: pages, Raw: proof}, nil
}

type streamReading struct {
	input     *reading.StreamInput
	tree      []printtree.Entity // with the listings the reading adds (numberedcode.go)
	published reading.ReportRecord
	record    inspectionRecord
	slots     map[reading.SlotKey]string
	flows     map[reading.SlotKey]string
	behind    map[reading.SlotKey]bool // the words printed behind code (behindcode.go)
}

func (s *Source) readStream(records []map[string]any, tree []printtree.Entity, glyphs printtree.Glyphs,
	proof *reading.PageProof) (*streamReading, error) {
	var retention evidence.MathReportResult
	var input *reading.StreamInput
	var observed *reading.Evidence
	var citations *evidence.CitationReportResult
	var semantics evidence.SemanticReportResult
	var citationFailure string
	var behind map[reading.SlotKey]bool
	err := runStreamInspectors(
		func() error {
			var err error
			retention, err = evidence.MathReport(records)
			return err
		},
		func() error {
			var err error
			citations, citationFailure, err = readCitationEvidence(records)
			return err
		},
		func() error {
			var err error
			semantics, err = evidence.SemanticReport(records)
			return err
		},
		func() error {
			var err error
			input, err = reading.DecodeStream(records)
			if err != nil {
				return err
			}
			input.Root = s.Root
			if overlayErr := s.overlayPictures(input); overlayErr != nil {
				return overlayErr
			}
			if thinErr := s.bindThinSpaces(input.ThinSpaces); thinErr != nil {
				return thinErr
			}
			if fillErr := s.closeFills(input.FlowCandidates); fillErr != nil {
				return fillErr
			}
			if anchorErr := s.loadTableAnchors(input); anchorErr != nil {
				return anchorErr
			}
			s.loadAnchorPages(input)
			if tabErr := s.bindTabbingLines(input, records, tree); tabErr != nil {
				return tabErr
			}
			s.bindItemLabels(input)
			typed := bindTypedLines(input, records)
			if behind, err = s.bindWordsBehindCode(input, records, tree); err != nil {
				return err
			}
			if codeErr := s.bindCodeIndents(input, records, tree, behind); codeErr != nil {
				return codeErr
			}
			indentTypedLines(input, typed, records, tree)
			if tree, err = s.bindNumberedCode(input, records, tree); err != nil {
				return err
			}
			observed, err = reading.New(input, tree, proof, s.areas)
			return err
		},
	)
	if err != nil {
		return nil, err
	}
	retained := reading.RetentionFromEvidence(retention)
	typedReport, err := observed.Retain(retained).Glyphs(glyphs).Report()
	if err != nil {
		return nil, err
	}
	published := typedReport.Record()
	result := inspectionRecord{
		math: filterRecordKind(records, "math"), mathRetention: &retention,
		reading: published, semantics: semantics,
		collectorDiagnostics: filterRecordKind(records, "diagnostic"),
		typedRecords:         filterTypedRecords(records), citations: citations,
		citationFailure: citationFailure, externalLinks: stream.Enabled(records[0], "external-links-0.1"),
	}
	slots := observed.SlotBlocks()
	if err := observed.AdoptNoteCalls(slots, published); err != nil {
		return nil, err
	}
	return &streamReading{input: input, tree: tree, published: published, record: result, slots: slots, flows: observed.FlowBlocks(typedReport), behind: behind}, nil
}

func readCitationEvidence(records []map[string]any) (*evidence.CitationReportResult, string, error) {
	report, err := evidence.CitationReport(records)
	if err == nil {
		return &report, "", nil
	}
	var failure stagefail.Failure
	if errors.As(err, &failure) && !failure.Lookup {
		return nil, failure.Message, nil
	}
	return nil, "", err
}

// inspectionRecord carries the inspector results until the paperdoc JSON boundary.
type inspectionRecord struct {
	math                 []any
	mathRetention        *evidence.MathReportResult
	reading              reading.ReportRecord
	semantics            evidence.SemanticReportResult
	collectorDiagnostics []any
	typedRecords         []any
	citations            *evidence.CitationReportResult
	citationFailure      string
	externalLinks        bool
}

func (r inspectionRecord) Map() map[string]any {
	var retention map[string]any
	if r.mathRetention != nil {
		retention = r.mathRetention.Map()
	}
	reading := r.reading.Map()
	out := map[string]any{
		"math": r.math, "math_retention": retention, "reading": reading, "semantics": r.semantics.Map(),
		"diagnostics": collectStreamDiagnostics(r.collectorDiagnostics, retention, reading), "typed_records": r.typedRecords,
	}
	if r.citations != nil && !r.citations.Unavailable && r.citations.Status != "unavailable" {
		out["citation_retention"] = r.citations.Map()
	}
	if r.citationFailure != "" {
		out["citation_degraded"] = r.citationFailure
	}
	if r.externalLinks {
		out["external_link_collection"] = "hyperref-execution-1"
	}
	return out
}

func filterRecordKind(records []map[string]any, kind string) []any {
	result := []any{}
	for _, record := range records {
		if record["kind"] == kind {
			result = append(result, record)
		}
	}
	return result
}

var typedRecordKinds = []string{"caption", "float", "equation", "language", "slot_fact", "page", "external_link", "formula", "graphic", "index", "note", "role", "role_layout", "glyph", "alignment", "frame"}

func filterTypedRecords(records []map[string]any) []any {
	result := []any{}
	for _, record := range records {
		if kind, _ := record["kind"].(string); slices.Contains(typedRecordKinds, kind) {
			result = append(result, record)
		}
	}
	return result
}

func collectStreamDiagnostics(collector []any, retention, report map[string]any) []any {
	math, _ := retention["diagnostics"].([]any)
	reading, _ := report["diagnostics"].([]any)
	var issues []any
	if collector != nil {
		issues = make([]any, 0, len(collector)+len(math)+len(reading))
	}
	issues = append(issues, collector...)
	issues = append(issues, math...)
	issues = append(issues, reading...)
	return issues
}

func decodeStreamHeader(header map[string]any) StreamHeader {
	adapter, _ := header["adapter"].(string)
	input, _ := header["input"].(string)
	pass, hasPass := header["pass"].(int64)
	return StreamHeader{
		Adapter: adapter, Input: input, Pass: pass, HasPass: hasPass,
		HasPageTotals: stream.Enabled(header, "page-totals-0.1"),
		HasExtLinks:   stream.Enabled(header, "external-links-0.1"),
		HasRoles:      stream.Enabled(header, "roles-0.1"),
		HasPrinted:    stream.Enabled(header, "printed-0.1"),
	}
}

func decodeReadingView(report reading.ReportRecord) (ReadingView, error) {
	m := report.Map()
	rv := ReadingView{Blocks: decodeReadingBlocks(m["blocks"]), Structure: decodeStructureIDs(m["structure"])}
	if notes, ok := m["notes"].(map[string]any); ok {
		for _, item := range rawSlice(notes["notes"]) {
			entry, _ := item.(map[string]any)
			if entry == nil {
				continue
			}
			id, _ := entry["id"].(int64)
			rv.Notes = append(rv.Notes, ReadingNoteView{
				ID: id, Blocks: decodeReadingBlocks(entry["blocks"]), Structure: decodeStructureIDs(entry["structure"]),
			})
		}
	}
	for _, item := range rawSlice(m["math_continuations"]) {
		entry, _ := item.(map[string]any)
		if entry == nil {
			continue
		}
		continuation, err := decodeContinuation(entry)
		if err != nil {
			return ReadingView{}, err
		}
		rv.MathContinuations = append(rv.MathContinuations, continuation)
	}
	return rv, nil
}

func decodeContinuation(entry map[string]any) (MathContinuationView, error) {
	rows, err := requiredField[[]any](entry, "rows", "an array")
	if err != nil {
		return MathContinuationView{}, err
	}
	var ids []string
	for _, row := range rows {
		id, ok := row.(string)
		if !ok {
			return MathContinuationView{}, failuref("expected a string, got %T", row)
		}
		ids = append(ids, id)
	}
	occurrence, err := requiredField[string](entry, "occurrence", "a string")
	if err != nil {
		return MathContinuationView{}, err
	}
	return MathContinuationView{Occurrence: occurrence, Rows: ids}, nil
}

func decodeReadingBlocks(raw any) []ReadingBlockView {
	list := rawSlice(raw)
	out := make([]ReadingBlockView, 0, len(list))
	for _, value := range list {
		block, _ := value.(map[string]any)
		if block == nil {
			continue
		}
		id, _ := block["id"].(string)
		entity, _ := block["entity"].(int64)
		var pages []int64
		for _, p := range rawSlice(block["pages"]) {
			if n, ok := p.(int64); ok {
				pages = append(pages, n)
			}
		}
		out = append(out, ReadingBlockView{ID: id, Entity: entity, Pages: pages})
	}
	return out
}

func decodeStructureIDs(raw any) []int64 {
	group, _ := raw.(map[string]any)
	if group == nil {
		return nil
	}
	var out []int64
	for _, value := range rawSlice(group["nodes"]) {
		node, _ := value.(map[string]any)
		if id, ok := node["id"].(int64); ok {
			out = append(out, id)
		}
	}
	return out
}

func viewMathOccurrences(occurrences []evidence.MathOccurrenceResult) []MathOccurrence {
	out := make([]MathOccurrence, len(occurrences))
	for i, occ := range occurrences {
		out[i] = MathOccurrence{ID: occ.ID, Formula: occ.Formula, Pages: append([]int64(nil), occ.Pages...)}
	}
	return out
}

func decodeOwnerStreamRecords(records []map[string]any) ([]OwnerStreamRecord, error) {
	out := make([]OwnerStreamRecord, 0, len(records))
	places := formulaPlaces(records)
	for _, record := range records {
		code, _ := record["code"].(string)
		kind, _ := record["kind"].(string)
		if formula, ok := record["formula"].(int64); ok && kind == "math" {
			out = append(out, OwnerStreamRecord{Kind: kind, Formula: formula, Place: places[formula]})
			continue
		}
		if opened, ok := openedContext(record); ok {
			out = append(out, opened)
			continue
		}
		if own, ok := glyphRecord(record); ok {
			out = append(out, own)
			continue
		}
		if kind == "range" {
			id, _ := record["id"].(int64)
			end, _ := record["type"].(string)
			name, _ := record["range"].(string)
			out = append(out, OwnerStreamRecord{Kind: kind, Type: end, Name: name, Owner: id, Behind: record["behind_paragraph"] == true})
			continue
		}
		if code != "excluded_page_decoration" && !(kind == "symbol_candidate" && record["name"] == "qed") && kind != "flow_candidate" {
			continue
		}
		decoded, err := decodeOneOwnerRecord(record, code, kind)
		if err != nil {
			return nil, err
		}
		out = append(out, decoded)
	}
	return out, nil
}

func decodeOneOwnerRecord(record map[string]any, code, kind string) (OwnerStreamRecord, error) {
	recType, _ := record["type"].(string)
	name, _ := record["name"].(string)
	group, _ := record["group"].(string)
	owner, hasOwner := record["owner"].(int64)
	slot, hasSlot := record["slot"].(int64)
	page, hasPage := record["page"].(int64)
	symbol, hasSymbol := record["symbol"].(int64)
	boxEntity, _ := record["box_entity"].(int64)
	context, _ := record["entity"].(int64)
	rawItems := rawSlice(record["items"])
	items := make([]OwnerFlowItem, len(rawItems))
	for i, val := range rawItems {
		im, err := readObject(val)
		if err != nil {
			return OwnerStreamRecord{}, err
		}
		it, _ := im["type"].(string)
		txt, _ := im["text"].(string)
		sym, hasSym := im["symbol"].(int64)
		mark, hasMark := im["note_mark"].(int64)
		formula, _ := im["formula"].(int64)
		position, _ := im["position"].(int64)
		item := OwnerFlowItem{Type: it, Text: txt, Symbol: sym, HasSymbol: hasSym, Tag: im["tag"] == true,
			Formula: formula, Position: position, NoteMark: mark, HasNoteMark: hasMark}
		width, hasWidth := im["width"].(int64)
		height, hasHeight := im["height"].(int64)
		rules, hasRules := im["rules"].(int64)
		if hasWidth && hasHeight && hasRules {
			depth, _ := im["depth"].(int64)
			item.Box = &ownerSymbolBox{Width: width, Height: height, Depth: depth, Rules: rules}
		}
		items[i] = item
	}
	return OwnerStreamRecord{
		Code: code, Kind: kind, Type: recType, Name: name, Group: group,
		Owner: owner, Slot: slot, Page: page, HasOwner: hasOwner, HasSlot: hasSlot, HasPage: hasPage,
		Symbol: symbol, HasSymbol: hasSymbol, BoxEntity: boxEntity, Context: context, Items: items,
	}, nil
}
