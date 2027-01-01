package frontpage

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

var (
	decorationSources = []string{"acmart-copyright", "latex-outputpage", "background"}
	decorationSpace   = rx(`[ \t\n\v\f\r\x{00ad}]`)
)

// StyleItem is one typed glyph item handed to a TypedStyles catalog.
type StyleItem struct {
	Text     string
	Space    string
	StyleID  int64
	HasStyle bool
}

// DecorationRun is one styled or math text run in a page decoration.
type DecorationRun struct {
	Text     string
	Style    *stylemodel.Style
	HasStyle bool
	Math     bool
	Invalid  bool
}

// TypedStyles is the typed style catalog interface used by decorationsOf.
type TypedStyles interface {
	Has(font int64) bool
	RunsTyped(items []StyleItem) ([]DecorationRun, error)
}

// DecorationGlyph is one excluded_page_decoration diagnostic record.
type DecorationGlyph struct {
	Seq          int64
	Page         int64
	Candidate    int64
	Position     int64
	Source       string
	Text         string
	StyleID      int64
	HasStyle     bool
	StyleIsInt   bool
	Math         bool
	HasChar      bool
	HasText      bool
	HasCandidate bool
	HasPosition  bool
	// Owner and Slot name the flow item that printed the glyph.
	Owner, Slot int64
}

// DecorationCandidate is one candidate record referenced by decoration glyphs.
type DecorationCandidate struct {
	Candidate int64
	Text      string
	HasText   bool
	Glyphs    int64
	HasGlyphs bool
}

// FontDeclaration is one declared font record from the collector stream.
type FontDeclaration struct {
	Font int64
	Seq  int64
}

// Decoration is one typed page decoration row.
type Decoration struct {
	ID        string
	Page      int64
	Source    string
	Candidate int64
	Glyphs    int64
	Text      string
	Runs      []DecorationRun
	HasRuns   bool
	Links     []DecorationLink
	Images    []DecorationImage
	Invalid   bool
}

// decorationRows splits decoration glyphs into kept (owned) and unowned rows.
func decorationRows(glyphs []DecorationGlyph) (kept, unowned []DecorationGlyph) {
	for _, row := range glyphs {
		if !row.HasChar && !row.HasText {
			continue
		}
		if row.HasCandidate && row.HasPosition && row.HasText {
			kept = append(kept, row)
		} else {
			unowned = append(unowned, row)
		}
	}
	return kept, unowned
}

// decorationsOf types the kept decoration glyphs into one Decoration per (page, source, candidate).
func decorationsOf(inputSHA256 string, candidates []DecorationCandidate, fonts []FontDeclaration, rows []DecorationGlyph, targets map[itemPlace]itemLink,
	newStyles func() (TypedStyles, error)) ([]Decoration, error) {
	byCandidate := map[int64][]DecorationCandidate{}
	for _, cand := range candidates {
		byCandidate[cand.Candidate] = append(byCandidate[cand.Candidate], cand)
	}
	styles, err := decorationStylesTyped(fonts, rows, newStyles)
	if err != nil {
		return nil, err
	}
	type decKey struct {
		page      int64
		source    string
		candidate int64
	}
	type sibKey struct {
		source    string
		candidate int64
	}
	groups := omap.New[decKey, []DecorationGlyph]()
	siblings := map[sibKey][]DecorationGlyph{}
	for _, row := range rows {
		dk := decKey{row.Page, row.Source, row.Candidate}
		sk := sibKey{row.Source, row.Candidate}
		siblings[sk] = append(siblings[sk], row)
		observed, _ := groups.Get(dk)
		groups.Set(dk, append(observed, row))
	}
	result := make([]Decoration, 0, groups.Len())
	var buildErr error
	groups.Each(func(key decKey, observed []DecorationGlyph) {
		if buildErr != nil {
			return
		}
		dec, err := buildDecoration(inputSHA256, key.page, key.source, key.candidate, observed, siblings[sibKey{key.source, key.candidate}], byCandidate, styles)
		if err != nil {
			buildErr = err
			return
		}
		dec.Links = decorationLinks(dec.Text, observed, targets)
		result = append(result, dec)
	})
	return result, buildErr
}

func buildDecoration(inputSHA256 string, page int64, source string, candidateID int64, observed, siblings []DecorationGlyph, candidates map[int64][]DecorationCandidate, styles TypedStyles) (Decoration, error) {
	rows, ok := candidates[candidateID]
	if !ok {
		return Decoration{}, LookupError{Key: candidateID}
	}
	type candDef struct {
		text      string
		hasText   bool
		glyphs    int64
		hasGlyphs bool
	}
	defs := []candDef{}
	for _, row := range rows {
		d := candDef{row.Text, row.HasText, row.Glyphs, row.HasGlyphs}
		if !slices.Contains(defs, d) {
			defs = append(defs, d)
		}
	}
	if len(defs) != 1 {
		return Decoration{}, failError("Ambiguous page decoration candidate")
	}
	cand := defs[0]
	if !slices.Contains(decorationSources, source) {
		return Decoration{}, failError("Incomplete page decoration glyph coverage")
	}
	positions := make([]int64, len(observed))
	texts := make([]string, len(observed))
	for index, row := range observed {
		positions[index] = row.Position
		texts[index] = row.Text
	}
	text := cand.text
	if int64(len(positions)) != cand.glyphs || !consecutivePositions(positions) {
		var err error
		text, err = spannedTextTyped(text, observed, siblings, cand.glyphs)
		if err != nil {
			return Decoration{}, err
		}
	} else if compactDecoration(strings.Join(texts, "")) != compactDecoration(text) {
		return Decoration{}, failError("Page decoration text differs from observed glyphs")
	}
	id, err := IdentifierTyped(inputSHA256, "page-decoration", []any{page, source, candidateID})
	if err != nil {
		return Decoration{}, err
	}
	dec := Decoration{
		ID: id, Page: page, Source: source, Candidate: candidateID,
		Glyphs: int64(len(positions)), Text: text,
	}
	if styles != nil {
		runs, err := decorationRunsTyped(text, observed, styles)
		if err != nil {
			return Decoration{}, err
		}
		dec.Runs, dec.HasRuns = runs, true
	}
	return dec, nil
}

func consecutivePositions(positions []int64) bool {
	for i, position := range positions {
		if position != int64(i)+1 {
			return false
		}
	}
	return true
}

func decorationStylesTyped(fonts []FontDeclaration, rows []DecorationGlyph, newStyles func() (TypedStyles, error)) (TypedStyles, error) {
	styled := false
	for _, row := range rows {
		if row.HasStyle {
			styled = true
			break
		}
	}
	if !styled {
		return nil, nil
	}
	const incompleteFont = "Incomplete or premature decoration font binding"
	if newStyles == nil {
		return nil, failError(incompleteFont)
	}
	catalog, err := newStyles()
	if err != nil {
		return nil, err
	}
	declarations := map[int64]int64{}
	for _, font := range fonts {
		declarations[font.Font] = font.Seq
	}
	for _, row := range rows {
		if !row.HasStyle && row.Math {
			continue
		}
		if catalog == nil || !row.StyleIsInt || !catalog.Has(row.StyleID) {
			return nil, failError(incompleteFont)
		}
		declared, ok := declarations[row.StyleID]
		if !ok {
			return nil, LookupError{Key: row.StyleID}
		}
		if declared >= row.Seq {
			return nil, failError(incompleteFont)
		}
	}
	return catalog, nil
}

func decorationRunsTyped(text string, observed []DecorationGlyph, styles TypedStyles) ([]DecorationRun, error) {
	characters := []rune(text)
	cursor := 0
	items := []StyleItem{}
	runs := []DecorationRun{}
	for _, glyph := range observed {
		label := []rune(glyph.Text)
		index := runeIndex(characters, label, cursor)
		if index < 0 {
			return nil, failError("Decoration glyph cannot be bound to literal candidate text")
		}
		gap := string(characters[cursor:index])
		if stripSpace(gap) != "" {
			return nil, failError("Decoration glyph binding skipped non-space text")
		}
		cursor = index + len(label)
		if !glyph.HasStyle && glyph.Math {
			shaped, err := styles.RunsTyped(items)
			if err != nil {
				return nil, err
			}
			runs = append(runs, shaped...)
			items = []StyleItem{}
			runs = append(runs, DecorationRun{Text: gap + glyph.Text, Math: true})
			continue
		}
		items = append(items, StyleItem{Text: glyph.Text, Space: gap, StyleID: glyph.StyleID, HasStyle: glyph.HasStyle})
	}
	rest := string(characters[cursor:])
	if stripSpace(rest) != "" {
		return nil, failError("Decoration glyph binding left trailing text")
	}
	shaped, err := styles.RunsTyped(items)
	if err != nil {
		return nil, err
	}
	runs = append(runs, shaped...)
	if rest != "" && len(runs) > 0 {
		runs[len(runs)-1].Text += rest
	}
	return runs, nil
}

func compactDecoration(text string) string {
	return decorationSpace.ReplaceAllLiteralString(nfkc(text), "")
}

func validateDecorationsTyped(decorations []Decoration, doc DocumentView) error {
	seenIDs := map[string]bool{}
	for _, row := range decorations {
		valid := !row.Invalid && nodeID.MatchString(row.ID) &&
			slices.Contains(decorationSources, row.Source) && row.Text != "" &&
			row.Candidate > 0 && row.Glyphs > 0 && row.Page > 0
		if !valid {
			return failError("Invalid retained page decoration")
		}
		wantID, err := IdentifierTyped(doc.InputSHA256, "page-decoration", []any{row.Page, row.Source, row.Candidate})
		if err != nil {
			return err
		}
		if row.ID != wantID {
			return failError("Page-decoration identity binding differs")
		}
		if err := validateNoticeMedia(row); err != nil {
			return err
		}
		if row.HasRuns {
			if err := validateDecorationRunsTyped(row); err != nil {
				return err
			}
		}
		if seenIDs[row.ID] {
			return failError("Colliding page-decoration anchors")
		}
		if _, collides := doc.Nodes[row.ID]; collides {
			return failError("Colliding page-decoration anchors")
		}
		seenIDs[row.ID] = true
	}
	return nil
}

func validateDecorationRunsTyped(row Decoration) error {
	if len(row.Runs) == 0 {
		return failError("Missing styled decoration text")
	}
	var builder strings.Builder
	for _, run := range row.Runs {
		if run.Invalid || run.Text == "" {
			return failError("Invalid styled decoration run")
		}
		if run.Math == run.HasStyle {
			return failError("Invalid styled decoration run")
		}
		if run.HasStyle {
			if run.Style == nil {
				return failError("Invalid observed text font")
			}
			if err := stylemodel.ValidateStyle(*run.Style); err != nil {
				return err
			}
		}
		builder.WriteString(run.Text)
	}
	if builder.String() != row.Text {
		return failError("Styled decoration text differs from candidate")
	}
	return nil
}

func spannedTextTyped(text string, observed, siblings []DecorationGlyph, glyphs int64) (string, error) {
	ordered := slices.Clone(siblings)
	slices.SortStableFunc(ordered, func(a, b DecorationGlyph) int {
		return int(a.Position - b.Position)
	})
	whole := make([]string, len(ordered))
	for index, row := range ordered {
		if row.Position != int64(index+1) {
			return "", failError("Incomplete page decoration glyph coverage")
		}
		whole[index] = row.Text
	}
	if int64(len(ordered)) != glyphs {
		return "", failError("Incomplete page decoration glyph coverage")
	}
	if compactDecoration(strings.Join(whole, "")) != compactDecoration(text) {
		return "", failError("Page decoration text differs from observed glyphs")
	}
	first := observed[0].Position
	for index, row := range observed {
		if row.Position != first+int64(index) {
			return "", failError("Incomplete page decoration glyph coverage")
		}
	}
	characters := []rune(text)
	spans := make([][2]int, 0, len(ordered))
	cursor := 0
	for _, row := range ordered {
		label := []rune(row.Text)
		at := runeIndex(characters, label, cursor)
		if at < 0 {
			return "", failError("Decoration glyph cannot be bound to literal candidate text")
		}
		spans = append(spans, [2]int{at, at + len(label)})
		cursor = at + len(label)
	}
	last := first + int64(len(observed)) - 1
	return string(characters[spans[first-1][0]:spans[last-1][1]]), nil
}
