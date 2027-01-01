package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/stream"
	"github.com/sarielhp/relatex/internal/structure"
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/textstyle"
)

func testInput(records []map[string]any) *StreamInput {
	headingNumbers, pageFacts, err := readPrintedNumbers(records)
	if err != nil {
		panic(err)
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
		last := records[len(records)-1]
		in.End = EndRecord{Seq: last["seq"], Pages: last["pages"]}
	}
	for _, row := range records {
		if err := decodeStreamRecord(row, in); err != nil {
			panic(err)
		}
	}
	return in
}

func testEvidence(records []map[string]any, blocks []*Block) *Evidence {
	input := testInput(records)
	e := &Evidence{
		input:           input,
		blocks:          blocks,
		floatTree:       areas.NoFloats{},
		formulaTree:     areas.NoFormulas{},
		listTree:        areas.NoLists{},
		headingTree:     areas.NoHeadings{},
		owners:          omap.New[any, *FlowCandidate](),
		references:      omap.New[any, *ReferenceRecord](),
		formulas:        omap.New[any, *FormulaCandidate](),
		fragments:       omap.New[any, *MathFragment](),
		symbols:         omap.New[any, *SymbolCandidate](),
		symbolShapes:    omap.New[any, []any](),
		parents:         map[any]any{},
		floats:          map[any]bool{},
		bodies:          map[any]any{},
		rulePaint:       map[ruleKey][][]any{},
		textPaint:       map[ruleKey]string{},
		textLanguage:    map[ruleKey]string{},
		mathSpace:       map[ruleKey]string{},
		paragraphStarts: map[ruleKey]lineStart{},
		captionEntities: map[any]bool{},
		paragraphNext:   map[ruleKey]any{},
		rowIndents:      map[ruleKey]int64{},
		origins:         map[*Span]*SpanOrigin{},
		ownerProgress:   omap.New[any, int64](),
		ownerUses:       map[any]int64{},
		targets:         []*Target{},
		lastOwners:      map[partition]any{},
		lastBlocks:      map[partition]*Block{},
		lastKeys:        map[partition]blockKey{},
	}
	for _, row := range input.FlowCandidates {
		if row.Owner != nil {
			e.owners.Set(row.Owner, row)
		}
	}
	for _, row := range input.References {
		if row.Reference != nil {
			e.references.Set(row.Reference, row)
		}
	}
	for _, row := range input.Formulas {
		if row.Formula != nil {
			e.formulas.Set(row.Formula, row)
		}
	}
	for _, row := range input.Fragments {
		if row.Fragment != nil {
			e.fragments.Set(row.Fragment, row)
		}
	}
	for _, row := range input.Symbols {
		if row.Symbol != nil {
			e.symbols.Set(row.Symbol, row)
		}
	}
	for _, ctx := range input.Contexts {
		e.parents[ctx.Entity] = ctx.Parent
	}
	for _, row := range input.FlowRows {
		e.rowIndents[ruleKey{row.Owner, row.Slot}] = row.Indent
	}
	for _, d := range input.Diagnostics {
		e.recordFloatContext(d)
	}
	e.scopes = &scopes{tree: areas.NoFloats{}}
	return e
}

func testCatalog(catalog textstyle.Catalog) *styleCatalog {
	styles := &styleCatalog{values: make(map[int64]*StyleValue, len(catalog))}
	for id, raw := range catalog {
		styles.values[id] = wrapStyle(raw)
	}
	return styles
}

func testOwnerStyles(t *testing.T, records []map[string]any, raw textstyle.Catalog) map[any]*StyleValue {
	t.Helper()
	styles := make(map[int64]stylemodel.Style, len(raw))
	for id, fields := range raw {
		if style, ok := stylemodel.DecodeStyle(fields); ok {
			styles[id] = style
		}
	}
	e := &Evidence{}
	if err := e.inferStyles(records, newStyleCatalog(styles)); err != nil {
		t.Fatal(err)
	}
	return e.ownerStyles
}

func testStyle(raw map[string]any) *StyleValue {
	return wrapStyle(raw)
}

func requireReadingSuccess(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testTargetBlocks(t *testing.T, e *Evidence, label *LabelRecord) []*Block {
	t.Helper()
	blocks, err := e.targetBlocks(label)
	if err != nil {
		t.Fatal(err)
	}
	return blocks
}

func testBlock(m map[string]any) *Block {
	return decodeBlockMap(m)
}

func newTestEvidence(t *testing.T, records []map[string]any, tree []printtree.Entity, retention *MathRetention) *Evidence {
	t.Helper()
	input, err := DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(input, tree, DecodePageProof(nil), testAreas)
	if err != nil {
		t.Fatal(err)
	}
	return e.Retain(retention)
}

func printedPagesFromRecords(records []map[string]any) map[int64]string {
	return testInput(records).PrintedPages()
}

func roleBlocksFromRecords(records []map[string]any, slots map[SlotKey]string, role string) map[string]bool {
	in := testInput(records)
	return RoleBlocksTyped(in.Header.Roles01, in.RoleFacts(role), slots)
}

func labelShadowFromRecords(records []map[string]any) (Shadow, bool) {
	in := testInput(records)
	return ShadowLabelNumbersTyped(in.Header.Printed01, in.Labels)
}

func noteShadowFromRecords(records []map[string]any) (NoteShadow, bool) {
	in := testInput(records)
	return ShadowNoteMarksTyped(in.Header.Printed01, in.Diagnostics)
}

func citationShadowFromRecords(records []map[string]any) (CitationShadow, bool) {
	in := testInput(records)
	return ShadowCitationsTyped(in.Header.Printed01, in.Diagnostics)
}

func captionShadowFromRecords(records, blocks []map[string]any, head func(string) string) (CaptionShadow, bool) {
	in := testInput(records)
	return ShadowCaptionHeadsTyped(in.Header.Printed01, in.Diagnostics, testBlocks(blocks), head)
}

func theoremShadowFromRecords(records, blocks []map[string]any, head func(string, string) string) (TheoremShadow, bool) {
	return ShadowTheoremHeadsTyped(testInput(records), testBlocks(blocks), head)
}

func headingShadowFromRecords(records, blocks []map[string]any, chapter func(string) string) (HeadingShadow, bool) {
	return ShadowHeadingNumbersTyped(testInput(records), testBlocks(blocks), chapter)
}

func pageShadowFromRecords(records []map[string]any) (PageShadow, bool) {
	return ShadowPageNumbersTyped(testInput(records))
}

func testBlocks(records []map[string]any) []*Block {
	blocks := make([]*Block, len(records))
	for i, record := range records {
		blocks[i] = testBlock(record)
	}
	return blocks
}
