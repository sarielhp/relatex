package pdfpaint

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/paintmodel"
)

// NativeRuleInput is one native rule of a rich table fragment.
type NativeRuleInput struct {
	RectSP   [4]float64
	Color    string
	HasOwner bool
	HasSlot  bool
}

// NativeCellBox is one cell's horizontal span in a rich table row.
type NativeCellBox struct {
	Left, Width float64
}

// NativeRowInput is one row of a rich table fragment for exclusive coverage checks.
type NativeRowInput struct {
	OriginSP      [2]float64
	Height, Depth float64
	Cells         []NativeCellBox
}

// NativeFragment is one page fragment of a rich table grid.
type NativeFragment struct {
	Page   int64
	Glyphs []paintmodel.NativeGlyphInput
	Rules  []NativeRuleInput
	Rows   []NativeRowInput
}

type richFragmentEntry struct {
	id       string
	fragment NativeFragment
}

type expectedRichGlyph struct {
	glyph paintmodel.ExpectedGlyph
	table string
	ink   string
}

type expectedRichRule struct {
	table string
	rect  [4]float64
	ink   string
}

// GlyphBinding is one native glyph's index and its observed PDF glyph.
type GlyphBinding struct {
	Native int64
	PDF    paintmodel.ObservedGlyph
}

// RuleBinding is one native rule's index and its observed PDF rule.
type RuleBinding struct {
	Native int64
	PDF    ObservedRule
}

// FragmentMatch is the verified geometry result for one rich table fragment on a page.
type FragmentMatch struct {
	Glyphs            int64          `json:"glyphs"`
	Rules             int64          `json:"rules"`
	OriginBP          [2]float64     `json:"origin_bp"`
	PositionModel     string         `json:"position_model"`
	MaximumErrorBP    float64        `json:"maximum_error_bp"`
	MaximumResidualBP float64        `json:"maximum_residual_bp"`
	GlyphBindings     []GlyphBinding `json:"glyph_bindings"`
	RuleBindings      []RuleBinding  `json:"rule_bindings"`
}

// richGeometry is PDFRichTableGeometry with the luatex-horizontal-tj-1 position model (the
// only one the capture uses): a single translation binds all table fragments on a page to
// independent PDF glyphs and rules. Repeated or identical neighboring tables cannot borrow
// ink.
type richGeometry struct {
	fragments []richFragmentEntry
	inventory *inventory
	byText    *omap.Map[[2]string, []paintmodel.ObservedGlyph]
	glyphs    []expectedRichGlyph
	rules     []expectedRichRule
	// inks are each table's inks (paintmodel.Inks): every atom bound to the table paints the ink its cell or rule has.
	inks map[string]*paintmodel.Inks
}

func newRichGeometry(fragments []richFragmentEntry, paint *inventory, fonts paintmodel.FontProof, inks map[string]*paintmodel.Inks) (*richGeometry, error) {
	g := &richGeometry{
		fragments: fragments,
		inventory: paint,
		byText:    omap.New[[2]string, []paintmodel.ObservedGlyph](),
		inks:      inks,
	}
	for _, glyph := range paint.glyphs {
		key := [2]string{glyph.Text, glyph.Font}
		list, _ := g.byText.Get(key)
		g.byText.Set(key, append(list, glyph))
	}
	for _, entry := range fragments {
		tableInk := g.inks[entry.id]
		for _, glyph := range entry.fragment.Glyphs {
			native, err := paintmodel.ProjectGlyph(glyph, fonts)
			if err != nil {
				return nil, err
			}
			g.glyphs = append(g.glyphs, expectedRichGlyph{
				glyph: native,
				table: entry.id,
				ink:   tableInk.Glyph(glyph),
			})
		}
	}
	for _, entry := range fragments {
		tableInk := g.inks[entry.id]
		for _, rule := range entry.fragment.Rules {
			g.rules = append(g.rules, expectedRichRule{
				table: entry.id,
				rect:  paintmodel.NativeRect(rule.RectSP),
				ink:   tableInk.Rule(rule.Color, rule.HasOwner, rule.HasSlot),
			})
		}
	}
	return g, nil
}

func (g *richGeometry) paintFor(glyph paintmodel.ExpectedGlyph) []paintmodel.ObservedGlyph {
	list, _ := g.byText.Get([2]string{glyph.Text, glyph.Font})
	return list
}

func (g *richGeometry) verify() map[string]FragmentMatch {
	if len(g.glyphs) == 0 && len(g.rules) == 0 {
		fail("Native table fragments contain no visible paint")
	}
	var found map[string]FragmentMatch
	matches := 0
	for _, origin := range g.origins() {
		if result, ok := g.tryMatch(origin); ok {
			found = result
			matches++
		}
	}
	if matches != 1 {
		fail("PDF table paint has missing or ambiguous native geometry")
	}
	return found
}

// tryMatch is match(origin) rescue Failure nil.
func (g *richGeometry) tryMatch(origin [2]float64) (result map[string]FragmentMatch, ok bool) {
	defer rescueFailure(&ok)
	return g.match(origin), true
}

func (g *richGeometry) origins() [][2]float64 {
	result := [][2]float64{}
	add := func(origin [2]float64) {
		if slices.Contains(result, origin) {
			return
		}
		result = append(result, origin)
	}
	if len(g.glyphs) > 0 {
		anchor := g.glyphs[0].glyph
		for _, item := range g.glyphs[1:] {
			if len(g.paintFor(item.glyph)) < len(g.paintFor(anchor)) {
				anchor = item.glyph
			}
		}
		for _, glyph := range g.paintFor(anchor) {
			if paintmodel.PrecisionIdentity(anchor, glyph) {
				add([2]float64{glyph.Baseline[0] - anchor.Baseline[0], glyph.Baseline[1] - anchor.Baseline[1]})
			}
		}
		return result
	}
	anchor := g.rules[0].rect
	for _, rule := range g.inventory.rules {
		if sameExtent(anchor[:], rule.Rect[:]) {
			add([2]float64{rule.Rect[0] - anchor[0], rule.Rect[1] - anchor[1]})
		}
	}
	return result
}

func sameExtent(first, second []float64) bool {
	return math.Abs((first[2]-first[0])-(second[2]-second[0])) <= paintmodel.RichToleranceBP &&
		math.Abs((first[3]-first[1])-(second[3]-second[1])) <= paintmodel.RichToleranceBP
}

func (g *richGeometry) match(origin [2]float64) map[string]FragmentMatch {
	usedGlyphs, usedRules := map[string]bool{}, map[string]bool{}
	matches := make(map[string]*fragmentMeasurements, len(g.fragments))
	for _, entry := range g.fragments {
		matches[entry.id] = &fragmentMeasurements{}
	}
	for _, glyph := range g.glyphs {
		g.matchGlyph(glyph, origin, usedGlyphs, matches[glyph.table])
	}
	for _, rule := range g.rules {
		g.matchRule(rule, origin, usedRules, matches[rule.table])
	}
	g.verifyExclusiveCoverage(origin, usedGlyphs, usedRules)
	result := make(map[string]FragmentMatch, len(matches))
	for id, match := range matches {
		result[id] = match.proof(origin)
	}
	return result
}

func (g *richGeometry) matchGlyph(item expectedRichGlyph, origin [2]float64, used map[string]bool, match *fragmentMeasurements) {
	var matched paintmodel.ObservedGlyph
	count := 0
	for _, observed := range g.paintFor(item.glyph) {
		if !used[observed.ID] && paintmodel.PrecisionIdentity(item.glyph, observed) &&
			paintmodel.PrecisionMatch(item.glyph, observed, origin) &&
			math.Abs(item.glyph.Width-observed.Width) <= paintmodel.RichAdvanceTolerance {
			matched = observed
			count++
		}
	}
	if count != 1 {
		fail("Native table glyph has no unique PDF binding")
	}
	if !g.inked(matched.ID, matched.Safe, item.ink) {
		fail("Unsupported table text paint or clipping")
	}
	used[matched.ID] = true
	raw, residual := paintmodel.PrecisionErrors(item.glyph, matched, origin)
	match.glyphs = append(match.glyphs, GlyphBinding{Native: int64(len(match.glyphs)), PDF: matched})
	match.addErrors(raw, residual)
}

// inked reports whether a bound PDF atom is admissible paint in the ink its native glyph or rule has.
func (g *richGeometry) inked(id string, safe bool, ink string) bool {
	return safe && g.inventory.inks[id] == ink
}

func within(first, second []float64, tolerance float64) bool {
	for index := range first {
		if math.Abs(first[index]-second[index]) > tolerance {
			return false
		}
	}
	return true
}

func (g *richGeometry) matchRule(rule expectedRichRule, origin [2]float64, used map[string]bool, match *fragmentMeasurements) {
	target := paintmodel.Translated(rule.rect[:], origin)
	matches := []ObservedRule{}
	for _, observed := range g.inventory.rules {
		if !used[observed.ID] && within(target, observed.Rect[:], paintmodel.RuleToleranceBP) {
			matches = append(matches, observed)
		}
	}
	if len(matches) != 1 && !g.coincidentRules(rule, target, matches) {
		fail("Native table rule has no unique PDF binding")
	}
	matched := matches[0]
	if !g.inked(matched.ID, matched.Safe, rule.ink) {
		fail("Unsupported table rule paint or clipping")
	}
	used[matched.ID] = true
	errors := make([]float64, len(target))
	for index := range target {
		errors[index] = math.Abs(target[index] - matched.Rect[index])
	}
	match.rules = append(match.rules, RuleBinding{Native: int64(len(match.rules)), PDF: matched})
	match.addErrors(errors, errors)
}

// coincidentRules: longtable deliberately paints a pair of coincident rules. Their ordered
// occurrences can bind only when the entire equal-paint group has the same native table
// owner and exact cardinality.
func (g *richGeometry) coincidentRules(rule expectedRichRule, target []float64, remaining []ObservedRule) bool {
	if len(remaining) <= 1 {
		return false
	}
	native := 0
	for _, candidate := range g.rules {
		if !within(candidate.rect[:], rule.rect[:], paintmodel.RichToleranceBP) {
			continue
		}
		native++
		if candidate.table != rule.table || !floatsEqual(candidate.rect[:], rule.rect[:]) {
			return false
		}
	}
	if native <= 1 {
		return false
	}
	observed := []ObservedRule{}
	for _, candidate := range g.inventory.rules {
		if within(target, candidate.Rect[:], paintmodel.RuleToleranceBP) {
			observed = append(observed, candidate)
		}
	}
	if len(observed) != native {
		return false
	}
	for _, candidate := range observed[1:] {
		if !floatsEqual(candidate.Rect[:], observed[0].Rect[:]) {
			return false
		}
	}
	return true
}

type fragmentMeasurements struct {
	glyphs        []GlyphBinding
	rules         []RuleBinding
	raw, residual []float64
}

func (m *fragmentMeasurements) addErrors(raw, residual []float64) {
	m.raw = append(m.raw, raw...)
	m.residual = append(m.residual, residual...)
}

func (m *fragmentMeasurements) proof(origin [2]float64) FragmentMatch {
	return FragmentMatch{
		Glyphs: int64(len(m.glyphs)), Rules: int64(len(m.rules)),
		OriginBP: origin, PositionModel: paintmodel.PositionModel,
		MaximumErrorBP: paintmodel.Maximum(m.raw), MaximumResidualBP: paintmodel.Maximum(m.residual),
		GlyphBindings: m.glyphs, RuleBindings: m.rules,
	}
}

func (g *richGeometry) regions(origin [2]float64) [][]float64 {
	result := [][]float64{}
	for _, entry := range g.fragments {
		for _, row := range entry.fragment.Rows {
			start := row.OriginSP
			height := row.Height + row.Depth
			for _, cell := range row.Cells {
				left := start[0] + cell.Left
				box := geometry.Box([]any{left, start[1], left + cell.Width, start[1] + height})
				for index := range box {
					box[index] = geometry.SPToBP(box[index])
				}
				result = append(result, paintmodel.Translated(box, origin))
			}
		}
	}
	return result
}

func inside(p [2]float64, rect []float64) bool {
	return p[0] >= rect[0]-paintmodel.RichToleranceBP && p[0] <= rect[2]+paintmodel.RichToleranceBP &&
		p[1] >= rect[1]-paintmodel.RichToleranceBP && p[1] <= rect[3]+paintmodel.RichToleranceBP
}

func intersects(first, second []float64) bool {
	return first[0] < second[2]-paintmodel.RichToleranceBP && first[2] > second[0]+paintmodel.RichToleranceBP &&
		first[1] < second[3]-paintmodel.RichToleranceBP && first[3] > second[1]+paintmodel.RichToleranceBP
}

func (g *richGeometry) verifyExclusiveCoverage(origin [2]float64, glyphs, rules map[string]bool) {
	bounds := g.regions(origin)
	hit := func(test func([]float64) bool) bool {
		return slices.ContainsFunc(bounds, test)
	}
	for _, glyph := range g.inventory.glyphs {
		if !glyphs[glyph.ID] && hit(func(rect []float64) bool { return inside(glyph.Baseline, rect) }) {
			fail("Unmodeled PDF text in table cells")
		}
	}
	for _, rule := range g.inventory.rules {
		if !rules[rule.ID] && hit(func(rect []float64) bool { return intersects(rule.Rect[:], rect) }) {
			fail("Unmodeled PDF rule in table cells")
		}
	}
	for _, paint := range g.inventory.other {
		if hit(func(rect []float64) bool { return intersects(paint.Rect[:], rect) }) {
			fail("Unsupported PDF image/path in table cells")
		}
	}
}
