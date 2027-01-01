package papersource

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/mathml"
)

// The slashes of negations (\not), read off the printed page. TeX prints a slash without width over the sign it negates.
// A formula that loses the slash says the opposite, so every slash the glyph map has in a formula must be on the same
// sign in its MathML; one that is not is an error.

const (
	// combiningSlash is the slash's character in the glyph map.
	combiningSlash = "\u0338"
	// slashCentre is how far the middle of the slash's ink is from its origin, in em: to the right in TeX's own fonts,
	// to the left in an OpenType font, whose slash is a combining mark.
	slashCentre = 0.39
	// slashMiss is how far beside a sign's box that middle may be, in em: the bar of \mid is narrower than the slash.
	slashMiss = 0.25
	// rootSign opens what stands under it: a plain slash on it is that of a tightened fraction, 1/\!\!\sqrt{x} (books/0003).
	rootSign = "√"
	// slashHeight is the height and depth of the slash's glyph, in em.
	slashHeight = 0.9
)

// builtSigns are the signs TeX sets from two glyphs into or over each other: \models, the kernel's \cong, \mapsto and the long arrows.
var builtSigns = map[string]string{"|=": "⊨", "∼=": "≅", "↦→": "↦", "=⇒": "⟹", "⇐=": "⟸", "⇐⇒": "⟺", "−→": "⟶", "←−": "⟵", "←→": "⟷"}

// pieceOverlap is how far in em the glyphs of such a sign reach into each other at least: a third of \joinrel's 3 mu. Two
// signs side by side touch.
const pieceOverlap = 0.05

// shippedSlashes are the signs a formula's glyphs show with a slash: printed over the sign ("" when it is over none), or
// as one glyph with it. plain says of each plain slash which sign it is on. unclear are the signs a plain slash is only partly on.
type shippedSlashes struct {
	over, whole, unclear []string
	plain                []mathml.SlashSide
}

// slashReader reads the slashes of a glyph map page.
type slashReader struct {
	page glyphMapPage
	x, y []int64
}

func newSlashReader(page glyphMapPage) slashReader {
	r := slashReader{page: page}
	var x, y int64
	g := page.Glyphs
	for at := range min(len(g.Text), len(g.DX), len(g.DY), len(g.Formula), len(g.Font), len(g.Char), len(g.Flags)) {
		x, y = x+g.DX[at], y+g.DY[at]
		r.x, r.y = append(r.x, x), append(r.y, y)
	}
	return r
}

// add notes each formula of the page with its slashes; a formula inside a picture is not the document's, and a
// saved box TeX sets again has no glyphs of its own.
func (r slashReader) add(formulas map[int64]*shippedSlashes) {
	g := r.page.Glyphs
	for at := range r.x {
		formula := g.Formula[at]
		if formula == 0 || at < len(g.Picture) && g.Picture[at] != 0 || at < len(g.Copy) && g.Copy[at] != 0 {
			continue
		}
		shipped := formulas[formula]
		if shipped == nil {
			shipped = &shippedSlashes{}
			formulas[formula] = shipped
		}
		if g.Text[at] == combiningSlash {
			shipped.over = append(shipped.over, r.printed(at+1, r.sign(at)))
		} else if g.Text[at] == "/" {
			after, before := r.overprinted(at, at+1), r.overprinted(at, at-1)
			after.sign, before.sign = r.printed(at+1, after.sign), r.printed(at-1, before.sign)
			shipped.addPlain(after, before)
		} else if signs := mathml.StruckSigns(g.Text[at]); len(signs) > 0 {
			shipped.whole = append(shipped.whole, r.printed(at, plainSign(signs[0])))
		}
	}
}

// addPlain notes a plain slash with how it lies to the sign after it and to the one before it.
func (p *shippedSlashes) addPlain(after, before overprint) {
	side := mathml.SlashBeside
	switch {
	case after.struck:
		side = mathml.SlashOnNext
		p.over = append(p.over, after.sign)
	case before.struck:
		side = mathml.SlashOnPrevious
		p.over = append(p.over, before.sign)
	case after.sign != "" || before.sign != "":
		p.unclear = append(p.unclear, cmp.Or(after.sign, before.sign))
	}
	p.plain = append(p.plain, side)
}

// sign is the sign the slash at a place strikes: the formula's next glyph, when the slash is on it.
func (r slashReader) sign(at int) string {
	g, next := r.page.Glyphs, at+1
	if next >= len(r.x) || g.Formula[next] != g.Formula[at] || (g.Flags[at]^g.Flags[next])&unknownPosition != 0 {
		return ""
	}
	slash := r.size(at)
	em := float64(slash[1]+slash[2]) / slashHeight
	if em <= 0 {
		return ""
	}
	centre := float64(slashCentre * em)
	if g.Text[at] == string(rune(g.Char[at])) {
		centre = -centre
	}
	sign, width := r.signAt(next, em)
	if r.dotted(next) {
		next, sign, width = next+1, "≐", r.size(next + 1)[0]
	}
	half := float64(float64(width) / 2)
	left, below := r.step(at, next)
	beside := math.Abs(centre-left-half) - half
	if beside > slashMiss*em || math.Abs(below) > em/2 {
		return ""
	}
	return sign
}

// dotted is whether the sign of \doteq begins at a place: a dot over the equals sign after it.
func (r slashReader) dotted(at int) bool {
	g, base := r.page.Glyphs, at+1
	if base >= len(r.x) || g.Text[at] != "." || g.Text[base] != "=" || g.Formula[base] != g.Formula[at] {
		return false
	}
	right, below := r.step(at, base)
	return right <= 0 && below > 0
}

// A plain slash strikes a sign when their middles are at most overprintMiss apart, in em (\slashed moves the slash by a tenth of the
// sign), or its middle is at least overprintInside from the sides of the sign (\rlap{/}D). It is unclear up to
// overprintNear, or while its middle is within the sign: a kern of two \! may tighten a fraction or strike the letter.
// A fraction tightened by one \! is neither.
const (
	overprintMiss   = 0.12
	overprintInside = 0.09
	overprintNear   = 0.2
	// The foot and the head of the slash's line in its box, in parts of the width.
	slashFoot, slashHead = 0.11, 0.89
)

// overprint is the sign a plain slash prints on, "" for one beside it. struck is false when the slash is only partly on it.
type overprint struct {
	sign   string
	struck bool
}

// overprinted is how a plain slash lies to the glyph at next, the one after or before it: \slashed prints the sign and the slash on one
// middle, and so do the kernel's \notin and MnSymbol's negations; \rlap{/}D and E\!\!\!\!/ print it on another part of the sign.
func (r slashReader) overprinted(at, next int) overprint {
	g := r.page.Glyphs
	if next < 0 || next >= len(r.x) || g.Formula[next] != g.Formula[at] || (g.Flags[at]^g.Flags[next])&unknownPosition != 0 {
		return overprint{}
	}
	slash := r.size(at)
	em := float64(slash[1] + slash[2])
	sign, width := r.signAt(next, em)
	left, below := r.step(at, next)
	if sign == "/" || sign == rootSign || width <= 0 || math.Abs(below) > em/2 {
		return overprint{}
	}
	middle := float64(float64(slash[0])/2) - left
	apart, inside := math.Abs(middle-float64(float64(width)/2)), min(middle, float64(width)-middle)
	switch {
	case !crosses(slash, r.size(next), left, below, float64(width)):
		return overprint{}
	case apart <= float64(overprintMiss*em) || inside >= float64(overprintInside*em):
		return overprint{sign: sign, struck: true}
	case apart <= float64(overprintNear*em) || inside >= 0:
		return overprint{sign: sign}
	}
	return overprint{}
}

// crosses reports whether the slanted line of a slash is on a sign of the given width, left and below of the slash, at half the
// sign's height. The line of a fraction passes beside a small raised letter whose box it overlaps (the i of {}^{h\nu_i}/_{kT}).
func crosses(slash, sign [3]int64, left, below, width float64) bool {
	tall := float64(slash[1] + slash[2])
	if tall <= 0 || sign[1]+sign[2] <= 0 {
		return true
	}
	above := float64(slash[2]) - below + float64(float64(sign[1]-sign[2])/2)
	line := float64(float64(slash[0])*(slashFoot+float64((slashHead-slashFoot)*float64(above/tall)))) - left
	return line >= 0 && line <= width
}

// step is how far right of and below the glyph at from the one at to is, along the line the first is set on: the places of text turned
// or scaled (sidewaystable, \scalebox) are the page's, the glyphs' sizes the font's.
func (r slashReader) step(from, to int) (right, below float64) {
	right, below = float64(r.x[to]-r.x[from]), float64(r.y[to]-r.y[from])
	matrix, _ := r.page.Matrices[strconv.Itoa(from+1)].([]any)
	if len(matrix) != 4 {
		return right, below
	}
	a, b, c, d := numberOf(matrix[0]), numberOf(matrix[1]), numberOf(matrix[2]), numberOf(matrix[3])
	size := float64(a*d) - float64(b*c)
	if size == 0 {
		return right, below
	}
	return (float64(d*right) + float64(c*below)) / size, (float64(a*below) + float64(b*right)) / size
}

// printed is a sign as it looks at a place of the page: in a \reflectbox it is the mirrored one, which the formula has too (decision 231).
func (r slashReader) printed(at int, sign string) string {
	matrix, _ := r.page.Matrices[strconv.Itoa(at+1)].([]any)
	if len(matrix) == 4 && numberOf(matrix[0]) == -1 && numberOf(matrix[1]) == 0 && numberOf(matrix[2]) == 0 && numberOf(matrix[3]) == 1 {
		return mathml.Mirrored(sign)
	}
	return sign
}

// signAt is the sign that begins with a glyph, and its width.
func (r slashReader) signAt(at int, em float64) (string, int64) {
	g, width := r.page.Glyphs, r.size(at)[0]
	if at+1 < len(r.x) && g.Formula[at+1] == g.Formula[at] {
		built := builtSigns[g.Text[at]+g.Text[at+1]]
		// The bar of \mapsto has no width: its arrow begins where it does.
		if step, _ := r.step(at, at+1); built != "" && (float64(width)-step > pieceOverlap*em || width == 0 && step == 0) {
			return built, max(width, int64(step)+r.size(at + 1)[0])
		}
	}
	return plainSign(g.Text[at]), width
}

// size is a glyph's width, height and depth, 0 when the page has none.
func (r slashReader) size(at int) [3]int64 {
	size := [3]int64{}
	copy(size[:], r.page.Metrics[fmt.Sprintf("%d:%d", r.page.Glyphs.Font[at], r.page.Glyphs.Char[at])])
	return size
}

// plainSign is a sign without its alphabet: the glyph map has the letters of TeX's own fonts as plain letters.
func plainSign(text string) string { return norm.NFKC.String(text) }

// shippedSlashes reads the slashes of every formula the final pass prints.
func (s *Source) shippedSlashes() (map[int64]*shippedSlashes, error) {
	formulas := map[int64]*shippedSlashes{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		newSlashReader(page).add(formulas)
		return true, nil
	})
	return formulas, err
}

// writeSlashes writes the slashes the collector's formulas have lost and declares the formulas whose slashes are not
// those of the printed page.
func (s *Source) writeSlashes(records []map[string]any) error {
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	if _, ok := s.manifest[artifacts.Canonical(s.streamPath)]; !ok {
		return nil
	}
	formulas, err := s.shippedSlashes()
	if err != nil || len(formulas) == 0 {
		return err
	}
	places := formulaPlaces(records)
	for _, record := range records {
		if record["kind"] != "math" {
			continue
		}
		formula, _ := record["formula"].(int64)
		shipped := formulas[formula]
		if shipped == nil {
			continue
		}
		lost := shipped.unclear
		if !writeFormulaSlashes(record, *shipped) {
			lost = slices.Concat(shipped.over, lost)
		} else if len(lost) == 0 {
			continue
		}
		s.declareLostSlash(record, places[formula], lost)
	}
	return nil
}

// writeFormulaSlashes writes the slashes one record's MathML has lost; it reports whether its slashes are then the printed
// ones, and else leaves it as it is.
func writeFormulaSlashes(record map[string]any, shipped shippedSlashes) bool {
	source, _ := record["mathml"].(string)
	if restoreSlashes(record, shipped, mathml.StrikeOverlaid) {
		return true
	}
	_, overlaid := mathml.StrikeOverlaid(source)
	return !overlaid && restoreSlashes(record, shipped, func(source string) (string, bool) { return mathml.StrikeMoved(source, shipped.plain) })
}

// restoreSlashes writes a record's slashes in one of the forms that lose them, when they are then the printed ones.
func restoreSlashes(record map[string]any, shipped shippedSlashes, strike func(string) (string, bool)) bool {
	source, _ := record["mathml"].(string)
	if len(shipped.over) == 0 && !strings.Contains(source, "<munder") && !strings.Contains(source, combiningSlash) {
		return true
	}
	struck, restored := strike(source)
	written, alone, err := mathml.ReadSlashes(struck)
	if err != nil || alone > 0 || !shipped.agree(written, restored) {
		return false
	}
	if !restored {
		return true
	}
	record["mathml"] = struck
	if colored, ok := record["colored"].(string); ok {
		record["colored"], _ = strike(colored)
	}
	return true
}

// agree is whether a formula has a slash on each sign the page prints one over, and where some were restored on no other
// sign.
func (p *shippedSlashes) agree(struck []string, restored bool) bool {
	written, over, whole := map[string]int{}, countSigns(p.over), countSigns(p.whole)
	for _, text := range struck {
		written[plainSign(mathml.StruckSigns(text)[0])]++
	}
	for sign, count := range over {
		if sign == "" || count+whole[sign] > written[sign] {
			return false
		}
	}
	for sign, count := range written {
		if restored && count != over[sign]+whole[sign] {
			return false
		}
	}
	return true
}

// declareLostSlash says which formula has another meaning in the export than on the page, and what to write there. signs are the signs whose
// slash it may lack.
func (s *Source) declareLostSlash(record map[string]any, place string, signs []string) {
	formula, _ := record["mathml"].(string)
	s.diagnostics.Add("math.negation_lost", fmt.Sprintf("a mark TeX prints over a sign (the slash of \\not or \\slashed) is not on that sign in the formula «%s» (%s); "+
		"the export may say the opposite of the paper: use %s", mathml.FormulaText(mathml.Rewrite(formula)), place, slashAdvice(signs)), nil)
}

// recordPlace is where the source of a formula's record is, "" when it has none.
func recordPlace(record map[string]any) string {
	source, _ := record["source"].(map[string]any)
	file, _ := source["file"].(string)
	line, _ := source["line"].(int64)
	if file == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", strings.TrimPrefix(file, "./"), line)
}

// slashAdvice is what the author can write for signs with a slash: a relation has a negated sign, another sign \slashed.
func slashAdvice(signs []string) string {
	isOther := func(sign string) bool { return sign != "" && !mathml.IsRelation(sign) }
	advice := []string{}
	if at := slices.IndexFunc(signs, isOther); at >= 0 {
		advice = append(advice, fmt.Sprintf("\\slashed{%s} of the slashed package", signs[at]))
	}
	if len(advice) == 0 || slices.ContainsFunc(signs, func(sign string) bool { return !isOther(sign) }) {
		advice = append(advice, "a negated sign of its own there (\\nleq, \\nvDash, \\neq)")
	}
	return strings.Join(advice, ", or ")
}

// negatedSign is the sign whose slashed character the document writes for a sign with a slash.
func negatedSign(sign string) string {
	if signs := mathml.StruckSigns(mathml.Struck(sign)); sign != "" && len(signs) > 0 {
		return plainSign(signs[0])
	}
	return ""
}

func countSigns(signs []string) map[string]int {
	counts := map[string]int{}
	for _, sign := range signs {
		counts[negatedSign(sign)]++
	}
	return counts
}
