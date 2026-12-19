package paperdoc

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

func TestPageGeometryRoundTripAndSchema(t *testing.T) {
	pw, ph := int64(39010530), int64(51982297)
	tw, th := int64(30670848), int64(42598400)
	col, sep := int64(14800000), int64(1070848)
	indent, skip, bs, size := int64(655360), int64(0), int64(786432), int64(655360)
	tBool, fBool := true, false
	identity := Identity{ID: new("test"), InputSHA256: strings.Repeat("a", 64)}
	rootID := (&builder{identity: identity}).uid("main", int64(0))
	doc := &Document{
		SchemaVersion: "paper-0.1", Profile: "paper-reading-diagnostic-v1", Status: "diagnostic", Qualified: false,
		Identity: identity,
		Root:     rootID, Metadata: &Metadata{Status: new("unavailable")},
		Nodes: map[string]*Node{rootID: {
			ID: rootID, Type: "document", Children: []string{},
			Provenance: Provenance{InspectionKey: "context:0", SourceHint: "unavailable"},
		}},
		MainBlockOrder: []string{}, NoteOrder: []string{}, BlockOrder: []string{},
		Labels: map[string]*Label{}, UnverifiedRequirements: slices.Clone(gapsTyped),
		Assets: &mediamodel.Inventory{Status: "unverified"},
		PageGeometry: &PageGeometry{
			PaperWidthSP: &pw, PaperHeightSP: &ph, TextWidthSP: &tw, TextHeightSP: &th,
			ColumnWidthSP: &col, ColumnSepSP: &sep, ParIndentSP: &indent, ParSkipSP: &skip,
			BaselineSkipSP: &bs, NormalSizeSP: &size, TwoColumn: &tBool, TwoSide: &fBool,
			TagsLeft: &tBool, Beamer: &fBool,
		},
	}
	root := filepath.Join("..", "..", "..")
	if err := Check(doc, root); err != nil {
		t.Fatalf("schema check failed: %v", err)
	}
	round := FromMap(doc.Map())
	if round.PageGeometry == nil || *round.PageGeometry.PaperWidthSP != pw ||
		!*round.PageGeometry.TagsLeft || !*round.PageGeometry.TwoColumn || *round.PageGeometry.Beamer {
		t.Fatalf("round-trip PageGeometry mismatch: %+v", round.PageGeometry)
	}
}

func TestDecodePageGeometryFromTypedRows(t *testing.T) {
	rows := []map[string]any{
		{"kind": "page", "type": "total", "source": "totpages-2.00"},
		{"kind": "page", "type": "geometry", "source": "latex-page-geometry",
			"paper_width_sp": int64(40258437), "top_skip_sp": int64(655360),
			"array_rule_width_sp": int64(26214), "double_rule_sep_sp": int64(131072),
			"tab_col_sep_sp": int64(393216), "fbox_rule_sp": int64(26214),
			"fbox_sep_sp": int64(196608), "head_rule_width_sp": int64(52429),
			"foot_rule_width_sp": int64(32768), "heavy_rule_width_sp": int64(52429),
			"light_rule_width_sp": int64(32768), "cmidrule_width_sp": int64(19661),
			"tags_left": true, "beamer": false},
		{"kind": "page", "type": "geometry_delta", "source": "latex-page-geometry",
			"page": int64(3), "text_width_sp": int64(18945147), "text_height_sp": int64(28417720),
			"two_column": true},
		{"kind": "frame", "type": "begin", "frame": int64(1), "page": int64(0), "section_page": false},
		{"kind": "frame", "type": "begin", "frame": int64(2), "page": int64(0), "section_page": false},
		{"kind": "frame", "type": "begin", "frame": int64(2), "page": int64(0), "section_page": true},
		{"kind": "frame", "type": "begin", "frame": int64(3), "page": int64(0), "section_page": false},
		{"kind": "frame", "type": "page", "frame": int64(3), "page": int64(0), "entity": int64(1)},
		{"kind": "frame", "type": "begin", "frame": int64(4), "page": int64(0), "section_page": false},
	}
	geom := decodePageGeometry(rows)
	if geom == nil || geom.PaperWidthSP == nil || *geom.PaperWidthSP != 40258437 ||
		geom.TagsLeft == nil || !*geom.TagsLeft || geom.Beamer == nil || *geom.Beamer {
		t.Fatalf("decodePageGeometry = %+v", geom)
	}
	if geom.TopSkipSP == nil || *geom.TopSkipSP != 655360 ||
		geom.ArrayRuleWidthSP == nil || *geom.ArrayRuleWidthSP != 26214 ||
		geom.DoubleRuleSepSP == nil || *geom.DoubleRuleSepSP != 131072 ||
		geom.TabColSepSP == nil || *geom.TabColSepSP != 393216 ||
		geom.FBoxRuleSP == nil || *geom.FBoxRuleSP != 26214 ||
		geom.FBoxSepSP == nil || *geom.FBoxSepSP != 196608 ||
		geom.HeadRuleWidthSP == nil || *geom.HeadRuleWidthSP != 52429 ||
		geom.FootRuleWidthSP == nil || *geom.FootRuleWidthSP != 32768 ||
		geom.HeavyRuleWidthSP == nil || *geom.HeavyRuleWidthSP != 52429 ||
		geom.LightRuleWidthSP == nil || *geom.LightRuleWidthSP != 32768 ||
		geom.CmidRuleWidthSP == nil || *geom.CmidRuleWidthSP != 19661 {
		t.Fatalf("passive dimens mismatch: %+v", geom)
	}
	if len(geom.Deltas) != 1 || geom.Deltas[0].Page == nil || *geom.Deltas[0].Page != 3 ||
		geom.Deltas[0].TextWidthSP == nil || *geom.Deltas[0].TextWidthSP != 18945147 ||
		geom.Deltas[0].TwoColumn == nil || !*geom.Deltas[0].TwoColumn {
		t.Fatalf("deltas mismatch: %+v", geom.Deltas)
	}
	if len(geom.BeamerFrames) != 4 || !geom.BeamerFrames[1].SectionPage || geom.BeamerFrames[0].SectionPage ||
		geom.BeamerFrames[2].Entity == nil || *geom.BeamerFrames[2].Entity != 1 {
		t.Fatalf("beamer frames mismatch: %+v", geom.BeamerFrames)
	}
	doc := testMinimalDoc(nil)
	doc.PageGeometry = geom
	root := filepath.Join("..", "..", "..")
	if err := Check(doc, root); err != nil {
		t.Fatalf("schema check failed: %v", err)
	}
	round := FromMap(doc.Map())
	if round.PageGeometry == nil || len(round.PageGeometry.Deltas) != 1 || len(round.PageGeometry.BeamerFrames) != 4 ||
		!round.PageGeometry.BeamerFrames[1].SectionPage || *round.PageGeometry.BeamerFrames[2].Entity != 1 ||
		*round.PageGeometry.TabColSepSP != 393216 {
		t.Fatalf("round-trip PageGeometry mismatch: %+v", round.PageGeometry)
	}
}

func TestDecodePageGeometryLegacyFramesWithoutBegin(t *testing.T) {
	rows := []map[string]any{
		{"kind": "page", "type": "geometry", "source": "latex-page-geometry", "beamer": true},
		{"kind": "frame", "type": "page", "frame": int64(1), "page": int64(0), "entity": int64(1)},
	}
	geom := decodePageGeometry(rows)
	if geom == nil || len(geom.BeamerFrames) != 0 {
		t.Fatalf("legacy probe without frame begin must leave BeamerFrames empty: %+v", geom)
	}
}
