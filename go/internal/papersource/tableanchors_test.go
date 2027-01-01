package papersource

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestAuxiliaryAnchorsRequireAnUnrecordedNamedLinkAndAnExactEntry(t *testing.T) {
	s := probeSource(t)
	const output = "external/output/"
	refs := []*reading.ReferenceRecord{
		{Target: "notation:p", Selector: `\hyperref`},
		{Target: "duplicate", Selector: `\hyperref`},
		{Target: "different-name", Selector: `\hyperref`},
		{Target: "mixed", Selector: `\hyperref`},
		{Target: "mixed", Selector: `\@firstoffive`},
		{Target: "recorded", Selector: `\hyperref`},
		{Target: "foreign-anchor", Selector: `\hyperref`},
	}
	input := &reading.StreamInput{References: refs, Labels: []*reading.LabelRecord{{Name: "recorded"}, {Name: "notation:p", Anchor: "section*.5"}}}
	aux := `\relax
\@input{chapter.aux}
\newlabel{duplicate}{{\caption@xref {duplicate}{ on input line 246}}{6}{}{section*.6}{}}
\newlabel{duplicate}{{1}{6}{}{section.1}{}}
\newlabel{different-name}{{\caption@xref {different}{ on input line 247}}{6}{}{section*.7}{}}
\newlabel{mixed}{{\caption@xref {mixed}{ on input line 248}}{6}{}{section*.8}{}}
\newlabel{recorded}{{\caption@xref {recorded}{ on input line 249}}{6}{}{section*.9}{}}
\newlabel{foreign-anchor}{{\caption@xref {foreign-anchor}{ on input line 250}}{6}{}{table.1}{}}
`
	want := map[string]string{"notation:p": "section*.5"}
	putArtifact(t, s, output+"paper.aux", aux)
	putArtifact(t, s, output+"chapter.aux", `\newlabel{notation:p}{{\caption@xref {notation:p}{ on input line 245}}{6}{}{section*.5}{}}`)
	got, err := s.auxiliaryTableAnchors(output, "paper.aux", missingNamedLabels(input))
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("auxiliary anchors = %v (%v), want %v", got, err, want)
	}
}

func TestDuplicateTableLabelInNestedAuxiliaryFile(t *testing.T) {
	s := probeSource(t)
	s.adapter, s.job, s.streamPath = "external", "paper", "stream.jsonl"
	putArtifact(t, s, "external/output/paper.aux", `\newlabel{duplicate}{{\caption@xref {duplicate}{ on input line 246}}{6}{}{section*.6}{}}
\@input{chapters/chapter.aux}
`)
	putArtifact(t, s, "external/output/chapters/chapter.aux", "\\@input{chapters/appendix.aux}\n")
	putArtifact(t, s, "external/output/chapters/appendix.aux", "\\newlabel{duplicate}{{1}{7}{}{section.1}{}}\n")
	putArtifact(t, s, s.streamPath+".glyphs.jsonl", "")
	input := &reading.StreamInput{References: []*reading.ReferenceRecord{{Target: "duplicate", Selector: `\hyperref`}},
		RichTablePresences: []reading.RichTablePresenceRecord{{}}}
	// Once the duplicate is rejected, there are no destinations to read from the PDF.
	if err := s.loadTableAnchors(input); err != nil || len(input.TableAnchors) != 0 {
		t.Fatalf("duplicate label yielded anchors %v and error %v", input.TableAnchors, err)
	}
}

func TestPhantomDestinationRequiresOneTableAtItsPoint(t *testing.T) {
	tables := map[int64]tableBounds{4: {140, 220, 470, 430}, 9: {150, 280, 160, 300}}
	for _, tc := range []struct {
		name string
		x, y float64
		want int64
	}{
		{"on the notation table", 186.479, 311.064, 4},
		{"between tables", 186, 210, 0},
		{"on overlapping tables", 155, 290, 0},
		{"outside the table horizontally", 130, 311, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest := pdfpaint.Destination{Page: 6, X: tc.x, Y: tc.y}
			if got := uniqueTableAt(dest, tables); got != tc.want {
				t.Errorf("table at %+v = %d, want %d", dest, got, tc.want)
			}
		})
	}
}

func TestIncompleteInnerTablePreventsBindingToOuterTable(t *testing.T) {
	const pt = 65536
	page := glyphMapPage{Metrics: map[string][]int64{"1:65": {10 * pt, 8 * pt, 2 * pt}}}
	glyphs := &page.Glyphs
	glyphs.Text = []string{"A", "A", "A"}
	glyphs.DX, glyphs.DY = []int64{140 * pt, 60 * pt, -40 * pt}, []int64{220 * pt, 40 * pt, -20 * pt}
	glyphs.EX = []int64{0, 0, 0}
	glyphs.Owner, glyphs.Slot = []int64{1, 1, 1}, []int64{1, 1, 2}
	glyphs.Flags, glyphs.Font, glyphs.Char = []int64{0, 0, 0}, []int64{1, 1, 1}, []int64{65, 65, 65}
	owners := map[int64][]*reading.FlowItem{1: {{Table: int64(4)}, {Table: int64(9)}}}
	dest := pdfpaint.Destination{X: 163, Y: 237}
	if got := uniqueTableAt(dest, paintedTableBounds(page, owners)); got != 0 {
		t.Fatalf("overlapping tables yielded table %d", got)
	}
	for _, tc := range []struct {
		name   string
		change func(*glyphMapPage)
	}{
		{"transformed glyph", func(page *glyphMapPage) { page.Matrices = map[string]any{"3": []float64{2, 0, 0, 2}} }},
		{"unknown position", func(page *glyphMapPage) { page.Glyphs.Flags = []int64{0, 0, unknownPosition} }},
		{"missing metric", func(page *glyphMapPage) { page.Glyphs.Char = []int64{65, 65, 66} }},
		{"missing expansion", func(page *glyphMapPage) { page.Glyphs.EX = []int64{0, 0} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			incomplete := page
			tc.change(&incomplete)
			if got := uniqueTableAt(dest, paintedTableBounds(incomplete, owners)); got != 0 {
				t.Errorf("incomplete inner table yielded table %d", got)
			}
		})
	}
}

func TestTableAnchorAtExpandedGlyphEdge(t *testing.T) {
	s := probeSource(t)
	s.streamPath = "stream.jsonl"
	putArtifact(t, s, s.streamPath+".glyphs.jsonl", `{"page":1,"glyphs":{"text":["A"],"dx":[655360],"dy":[655360],
		"ex":[20000],"owner":[1],"slot":[1],"flags":[0],"font":[1],"char":[65]},"metrics":{"1:65":[655360,524288,131072]}}`)
	candidates := []*reading.FlowCandidate{{Owner: int64(1), Items: []*reading.FlowItem{{Table: int64(4)}}}}
	dest := pdfpaint.Destination{Page: 1, X: geometry.SPToBP(20.2 * 65536), Y: geometry.SPToBP(10 * 65536)}
	got, err := s.matchTableAnchors(candidates, map[string]string{"label": "section*.1"}, map[string]pdfpaint.Destination{"section*.1": dest})
	want := reading.TableAnchor{Label: "label", Anchor: "section*.1", Table: 4, Page: 1}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("anchors at expanded edge = %v (%v), want %v", got, err, want)
	}
}

func TestUnreadDestinationsAreDeclared(t *testing.T) {
	s := probeSource(t)
	codes := map[string]any{"destinations.unread": map[string]any{"level": "warning"}}
	s.diagnostics = diagnostics.New(map[string]any{"codes": codes}, nil, false)
	got := s.namedDestinations(filepath.Join(s.directory, "absent.pdf"), map[string]bool{"section*.5": true})
	if len(got) != 0 || len(s.diagnostics.Entries()) != 1 {
		t.Fatalf("destinations = %v with diagnostics %v, want none and one declaration", got, s.diagnostics.Entries())
	}
}
