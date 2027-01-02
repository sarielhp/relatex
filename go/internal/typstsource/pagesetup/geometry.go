package pagesetup

import (
	"math"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Body-page selection, text-block extents, column gutters, sanity checks and Typst page lines.

// layoutFirstPage is the first page the body walk visits, so a slide-sized page can be
// told before its sample size is chosen.
func layoutFirstPage(data LayoutData, mainStart int) (LayoutPage, bool) {
	var first LayoutPage
	found := false
	data.eachPage(mainStart, 1, func(page LayoutPage) bool { first, found = page, true; return true })
	return first, found
}

// bodyPages is the derivation's page sample: a slide deck's every frame (the layout check
// reads the whole deck's median column), and for a paper the full pages among the first six,
// skipping the first when a later page is full (a title page sets its matter full-width even
// in a two-column class). A sparse page (a short paper's last page) holds few words in the
// middle of the block and would pull the extent in, so full means at least half the median
// page's word boxes. Half the median, not half the fullest: one dense table page
// (papers6/0744's sixth, with twice the words of its neighbours) must not make every body
// page "sparse" and leave the derivation reading that page alone. At most five pages are
// read across, which is ample for an extent and a coverage profile and keeps a long part
// cheap.
const bodyWindow = 6 // existing body sample size (pages): an extent and a coverage profile, bounded

func bodyPages(pages []LayoutPage) []LayoutPage {
	if len(pages) == 0 {
		return nil
	}
	if SlideSized(pages[0].Width, pages[0].Height) {
		return slideBodyPages(pages)
	}
	considered := pages[:min(len(pages), bodyWindow)]
	counts := []float64{}
	for _, page := range considered {
		if page.Width == pages[0].Width && len(page.Boxes) > 0 {
			counts = append(counts, float64(len(page.Boxes)))
		}
	}
	threshold := median(counts) / 2
	full := []int{}
	for index, page := range considered {
		if page.Width == pages[0].Width && threshold > 0 && float64(len(page.Boxes)) >= threshold {
			full = append(full, index)
		}
	}
	if len(full) > 1 && full[0] == 0 {
		full = full[1:]
	}
	body := make([]LayoutPage, 0, len(full))
	for _, index := range full {
		page := considered[index]
		if page.Number == 0 {
			page.Number = index + 1
		}
		body = append(body, page)
	}
	return body
}

// slideBodyPages keeps every frame holding body words: a sparse frame is part of the
// deck's layout, not a short paper's last page, and the column is the median of all frames.
// A word box reaching outside its page is a measurement artefact of an embedded page,
// not part of the slide's text block, and is left out.
func slideBodyPages(pages []LayoutPage) []LayoutPage {
	body := make([]LayoutPage, 0, len(pages))
	for index, page := range pages {
		if page.Width != pages[0].Width || len(page.Boxes) == 0 {
			continue
		}
		boxes := make([][4]float64, 0, len(page.Boxes))
		for _, box := range page.Boxes {
			if box[0] >= 0 && box[1] >= 0 && box[2] <= page.Width && box[3] <= page.Height {
				boxes = append(boxes, box)
			}
		}
		if len(boxes) == 0 {
			continue
		}
		page.Boxes = boxes
		if page.Number == 0 {
			page.Number = index + 1
		}
		body = append(body, page)
	}
	return body
}

// eachPage visits the pages numbered mainStart onward, reading stored parts one at a
// time (each dropped after its pages are visited); limit bounds the visited pages, 0 for
// no bound.
func (d LayoutData) eachPage(mainStart, limit int, visit func(LayoutPage) bool) {
	walk := &pageWalk{mainStart: max(mainStart, 1), limit: limit, visit: visit}
	if len(d.parts) == 0 {
		walk.take(d.First, 1)
		return
	}
	for index, value := range d.parts {
		part, _ := value.(map[string]any)
		first := int(num(part["first_page"]))
		if index == 0 && len(d.First) > 0 {
			if walk.take(d.First, first) {
				return
			}
		} else if pages, ok := readLayoutPart(d.directory, partFileOf(value)); ok && walk.take(pages, first) {
			return
		}
	}
}

// pageWalk is eachPage's visit state: the pages before mainStart are skipped, and the walk
// stops when visit says so or limit pages were visited.
type pageWalk struct {
	mainStart, limit, seen int
	visit                  func(LayoutPage) bool
}

// take visits one part's pages, numbered from first when a page records no number; true
// stops the walk.
func (w *pageWalk) take(pages []LayoutPage, first int) bool {
	first = max(first, 1)
	for at, page := range pages {
		if page.Number == 0 {
			page.Number = first + at
		}
		if page.Number < w.mainStart {
			continue
		}
		w.seen++
		if w.visit(page) || w.limit > 0 && w.seen >= w.limit {
			return true
		}
	}
	return false
}

// blockExtent collects the sample pages' word boxes with each page's x extent: the
// median extent over pages is the text block's sides, and the boxes feed the column
// coverage profile and the top/bottom percentiles.
func blockExtent(body []LayoutPage, width float64) (numbers []int, minsX, maxsX, ys0, ys1 []float64) {
	for index, page := range body {
		if len(page.Boxes) == 0 || page.Width != width {
			continue
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, box := range page.Boxes {
			lo = min(lo, box[0])
			hi = max(hi, box[2])
			ys0 = append(ys0, box[1])
			ys1 = append(ys1, box[3])
		}
		if !math.IsInf(lo, 1) {
			if !SlideSized(page.Width, page.Height) {
				lo, hi = pageSides(page, lo, hi)
			}
			numbers = append(numbers, pageNumberOf(page, index))
			minsX = append(minsX, lo)
			maxsX = append(maxsX, hi)
		}
	}
	return numbers, minsX, maxsX, ys0, ys1
}

// parityExtent is the median left and right extent of the pages of one parity.
func parityExtent(numbers []int, mins, maxs []float64, parity int) (left, right float64, ok bool) {
	var lefts, rights []float64
	for index, number := range numbers {
		if number%2 == parity {
			lefts, rights = append(lefts, mins[index]), append(rights, maxs[index])
		}
	}
	if len(lefts) == 0 {
		return 0, 0, false
	}
	return median(lefts), median(rights), true
}

// halfColumnBlock recognizes a two-column text block whose sampled body pages use only
// its left column (a short article whose text ends before the right column starts). The
// observed words fill the left column to about half of a symmetric block, so the right
// margin is symmetric with the measured left margin and the gutter is what the two
// columns leave between them. A genuinely short one-column body does not reach half a
// symmetric block and is still refused.
func halfColumnBlock(body []LayoutPage, width, left, right float64) (newRight, gutter float64, ok bool) {
	if left < minDerivedMarginPt {
		return 0, 0, false
	}
	newRight = width - left
	full := newRight - left
	if full <= 0 {
		return 0, 0, false
	}
	ratio := full / width
	if ratio < minTextWidthRatio || ratio > maxTextWidthRatio {
		return 0, 0, false
	}
	column := right - left
	half := float64(full / 2)
	if column <= 0 || math.Abs(column-half) > 0.1*half {
		return 0, 0, false
	}
	boxes := 0
	for _, page := range body {
		boxes += len(page.Boxes)
	}
	if boxes < minHalfColumnBoxes {
		return 0, 0, false
	}
	return newRight, math.Max(0, full-2*column), true
}

// minHalfColumnBoxes is the fewest word boxes a half-column sample needs: a few words
// placed on the left of a short page can end near the half width without forming a column.
const minHalfColumnBoxes = 20

// SetupFromPages derives the page block from layout pages. It needs at least one
// page with words; the size is the first page's (a turned page later in the part does
// not change the paper's page).
func SetupFromPages(pages []LayoutPage) (PageSetup, bool) {
	if len(pages) == 0 || pages[0].Width <= 0 || pages[0].Height <= 0 {
		return PageSetup{}, false
	}
	body := bodyPages(pages)
	numbers, minsX, maxsX, ys0, ys1 := blockExtent(body, pages[0].Width)
	if len(minsX) == 0 {
		return PageSetup{}, false
	}
	left, right := median(minsX), median(maxsX)
	twoSided := false
	// Two-sided when both parities' block shifts the same way by more than the tag slack.
	// A slide-sized page is one-sided with its recorded column: sparse frames differ in
	// content from page to page, not in layout parity.
	if !SlideSized(pages[0].Width, pages[0].Height) {
		if oddL, oddR, ok := parityExtent(numbers, minsX, maxsX, 1); ok {
			if evenL, evenR, ok := parityExtent(numbers, minsX, maxsX, 0); ok &&
				math.Abs(((evenL-oddL)+(evenR-oddR))/2) > eqTagLeftSlackPt {
				twoSided = true
				left = median([]float64{oddL, pages[0].Width - evenR})
				right = pages[0].Width - median([]float64{evenL, pages[0].Width - oddR})
			}
		}
	}
	textWidth := right - left
	if textWidth <= 0 {
		return PageSetup{}, false
	}
	// The block's top and bottom: percentiles, so a running head above the block and a
	// page number below it (a few words a page) do not stretch it.
	top := percentile(ys0, 0.02)
	bottomEdge := percentile(ys1, 0.98)
	halfColumns, halfGutter := false, 0.0
	if textWidth < pages[0].Width*0.4 && !twoSided && !SlideSized(pages[0].Width, pages[0].Height) {
		if inferredRight, gutter, ok := halfColumnBlock(body, pages[0].Width, left, right); ok {
			right = inferredRight
			textWidth = right - left
			halfColumns, halfGutter = true, gutter
		}
	}
	if textWidth < pages[0].Width*0.4 {
		return PageSetup{}, false
	}
	setup := PageSetup{Width: pages[0].Width, Height: pages[0].Height,
		Left: left, Right: pages[0].Width - right,
		Top: top, Bottom: pages[0].Height - bottomEdge,
		Columns: 1, TextSize: DefaultTextSizePt, Derived: true, TwoSided: twoSided}
	if halfColumns {
		setup.Columns = 2
		setup.Gutter = halfGutter
		setup.HalfColumn = true
	} else if gutter, centre, ok := columnGutter(body, left, textWidth); ok {
		// The gutter must sit near the middle for equal columns: a dip at a quarter of
		// the width is a wide unbreakable word's gap, not a column boundary.
		if centre > 0.3 && centre < 0.7 {
			setup.Columns = 2
			setup.Gutter = gutter
		}
	}
	setup.steadySides = steadySides(minsX, maxsX, left, right)
	setup = SanePageSetup(setup)
	return setup, true
}

// Sanity limits for a derived page block (a measurement from a few pages can be thrown off
// by a title page, a landscape table or a one-line page). Slide-sized pages are exempt.
const (
	minDerivedMarginPt = 30.0
	minMarginRatio     = 0.05
	minTextWidthRatio  = 0.45
	maxTextWidthRatio  = 0.9 // two-column classes on A4 set 0.85-0.88 of the page width
	maxMarginRatio     = 2.0
	// maxVerticalMarginRatio bounds a derived top or bottom margin: a sample led by a title
	// page or a top figure overstates it (a book's recorded 14% top stays).
	maxVerticalMarginRatio = 0.25
)

// leastMargin is the smallest margin that is believed: 30pt, and on a small page a twentieth of it (books/0014: 360pt wide, its margins 29.9pt).
func leastMargin(size float64) float64 { return min(minDerivedMarginPt, minMarginRatio*size) }

// SlideSized is a small landscape page (a Beamer or a hand-made slide): its text block is
// a few lines, not a body, and its margins are small by design.
func SlideSized(width, height float64) bool {
	return width < 500 && width > height
}

// SanePageSetup applies the sanity guard to a derived setup. A slide-sized page keeps
// its recorded side margins (a Beamer frame body column is asymmetric), is set in one
// column and one-sided, and a bottom over a quarter of the page takes the top. Any other
// page whose margins are under leastMargin, whose text width is outside 0.45-0.9 of the page
// width, or whose side margins differ by more than 2x (unless most pages have them:
// steadySides), falls back to the default margins (the page size, which comes from the page
// itself, and the columns, which come from the gutter, stay); a single margin under it falls back to the default alone, and so does
// a top or bottom margin over a quarter of the page height.
func SanePageSetup(setup PageSetup) PageSetup {
	if SlideSized(setup.Width, setup.Height) {
		setup.Columns, setup.Gutter = 1, 0
		setup.TwoSided = false
		// A frame with a few lines leaves its lower page empty: a bottom margin over a
		// quarter of the page is the frame's short body, not the block; the top stands for it.
		if setup.Bottom > maxVerticalMarginRatio*setup.Height {
			setup.Bottom = setup.Top
		}
		return setup
	}
	ratio := setup.TextWidthPt() / setup.Width
	low, high := math.Min(setup.Left, setup.Right), math.Max(setup.Left, setup.Right)
	if ratio < minTextWidthRatio || ratio > maxTextWidthRatio || (high > maxMarginRatio*low && !setup.steadySides) {
		setup.Left, setup.Right = DefaultMarginPt, DefaultMarginPt
		setup.Fallback = true
	}
	if setup.Left < leastMargin(setup.Width) {
		setup.Left = DefaultMarginPt
		setup.Fallback = true
	}
	if setup.Right < leastMargin(setup.Width) {
		setup.Right = DefaultMarginPt
		setup.Fallback = true
	}
	if setup.Top < leastMargin(setup.Height) || setup.Top > maxVerticalMarginRatio*setup.Height {
		setup.Top = DefaultMarginPt
		setup.Fallback = true
	}
	if setup.Bottom < leastMargin(setup.Height) || setup.Bottom > maxVerticalMarginRatio*setup.Height {
		setup.Bottom = DefaultMarginPt
		setup.Fallback = true
	}
	setup.TwoSided = setup.TwoSided && !setup.Fallback
	return setup
}

// minColumnWords is the fewest word boxes a body page holds for a two-column reading: a
// slide or a title page holds a few dozen words, and its sparse profile dips everywhere.
const minColumnWords = 150

// pageDip is one body page's least-crossed x (from the block's left edge) in the middle
// half of the text width, and that bucket's coverage against the page's median there.
type pageDip struct {
	at    int
	ratio float64
	page  LayoutPage
}

// columnGutter reads a two-column gutter off the words' x-coverage profile over the text
// width, page by page: at a gutter almost nothing crosses but a wide float's caption, so
// the page's least-crossed bucket (smoothed over 5pt) sits under a fifth of its median
// coverage in the middle half; in a one-column block every x is crossed by about one word
// per line and the least bucket stays near the median. Pages are judged one by one and the
// lower quartile decides, because a wide float or a landscape-table page crosses the
// gutter on a page of its own and would hide it in a pooled profile (papers5/1187,
// papers6/0740, papers/0209). The gutter's width is read from the columns' edges around
// the dip on the pages that show it; the centre is returned as a fraction of the text
// width.
func columnGutter(body []LayoutPage, left, textWidth float64) (gutterPt, centre float64, ok bool) {
	width := int(math.Round(textWidth))
	if width < 60 {
		return 0, 0, false
	}
	dips := []pageDip{}
	for _, page := range body {
		if len(page.Boxes) >= minColumnWords {
			dips = append(dips, pageDipOf(page, left, width))
		}
	}
	ratios := make([]float64, 0, len(dips))
	for _, dip := range dips {
		ratios = append(ratios, dip.ratio)
	}
	if len(ratios) == 0 || percentile(ratios, 0.25) > 0.2 {
		return 0, 0, false
	}
	boxes := [][4]float64{}
	ats := []float64{}
	for _, dip := range dips {
		if dip.ratio <= 0.2 {
			boxes = append(boxes, dip.page.Boxes...)
			ats = append(ats, float64(dip.at))
		}
	}
	at := median(ats)
	if edge, fraction, found := gutterEdges(boxes, left+at, left, textWidth); found {
		return edge, fraction, true
	}
	return defaultGutterPt, at / textWidth, true
}

// pageDipOf is the page's least-crossed bucket in the middle half and its ratio to the
// median coverage there (2 when the page has no coverage in the middle).
func pageDipOf(page LayoutPage, left float64, width int) pageDip {
	smooth := coverageProfile(page.Boxes, left, width)
	lo, hi := width/4, width*3/4
	middle := make([]float64, 0, hi-lo)
	least := lo
	for x := lo; x <= hi; x++ {
		middle = append(middle, smooth[x])
		if smooth[x] < smooth[least] {
			least = x
		}
	}
	medianCoverage := median(middle)
	if medianCoverage <= 0 {
		return pageDip{at: least, ratio: 2, page: page}
	}
	ratio := smooth[least] / medianCoverage
	if ratio <= 0.2 && lowRunWidth(smooth, least, 0.2*medianCoverage) <= 2*coverageRadius+1 {
		// The dip is no wider than the smoothing window: a contents page's dot leaders
		// leave a word-sized gap along every entry line, not a column gutter.
		return pageDip{at: least, ratio: 2, page: page}
	}
	return pageDip{at: least, ratio: ratio, page: page}
}

// coverageRadius is the half-width in points (1pt buckets) of the coverage profile's
// smoothing window.
const coverageRadius = 2

// lowRunWidth is the number of consecutive buckets around at spanning no more than limit.
func lowRunWidth(smooth []float64, at int, limit float64) int {
	run := 1
	for x := at - 1; x >= 0 && smooth[x] <= limit; x-- {
		run++
	}
	for x := at + 1; x < len(smooth) && smooth[x] <= limit; x++ {
		run++
	}
	return run
}

// coverageProfile is the words' x-coverage over the text width (1pt buckets from the
// block's left edge), smoothed over 2*coverageRadius+1 points so one word's edge does not
// spike a bucket.
func coverageProfile(boxes [][4]float64, left float64, width int) []float64 {
	coverage := make([]int, width+1)
	for _, box := range boxes {
		x0 := max(int(math.Floor(box[0]-left)), 0)
		x1 := min(int(math.Ceil(box[2]-left)), width)
		for x := x0; x < x1; x++ {
			coverage[x]++
		}
	}
	smooth := make([]float64, len(coverage))
	for x := range coverage {
		total, count := 0.0, 0
		for k := x - coverageRadius; k <= x+coverageRadius; k++ {
			if k >= 0 && k < len(coverage) {
				total += float64(coverage[k])
				count++
			}
		}
		smooth[x] = total / float64(count)
	}
	return smooth
}

// gutterEdges is the gutter's width from the columns' edges themselves: the rightmost
// word box wholly left of the dip and the leftmost wholly right of it (a wide float's
// caption crosses the dip and is on neither side). The dip run alone understates the
// gutter by the smoothing window and the ink slack at both edges.
func gutterEdges(boxes [][4]float64, centre, left, textWidth float64) (gutterPt, fraction float64, found bool) {
	leftEdge, rightEdge := math.Inf(-1), math.Inf(1)
	for _, box := range boxes {
		if box[2] <= centre+2 {
			leftEdge = max(leftEdge, box[2])
		}
		if box[0] >= centre-2 {
			rightEdge = min(rightEdge, box[0])
		}
	}
	if math.IsInf(leftEdge, -1) || math.IsInf(rightEdge, 1) || rightEdge <= leftEdge {
		return 0, 0, false
	}
	gutterPt = math.Min(36, math.Max(10, rightEdge-leftEdge))
	return gutterPt, (leftEdge+rightEdge)/2/textWidth - left/textWidth, true
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// percentile is a sorted copy's p-quantile (nearest rank); p in [0, 1].
func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	index := int(p * float64(len(sorted)-1))
	return sorted[index]
}

// OneColumnNote opens the comment above the #set page of a paper whose two columns became one (PageSetup.Note); the
// Typst checks read it as the declaration of that change.
const OneColumnNote = "// One column: "

// PageLines are the #set page (and, for two columns, #set columns) lines for the setup.
// Recorded page furniture (furniture.go) rides on the #set page line as header/footer.
func (s PageSetup) PageLines() []string {
	sides := "left: " + text.FormatPoints(s.Left) + ", right: " + text.FormatPoints(s.Right)
	if s.TwoSided {
		sides = "inside: " + text.FormatPoints(s.Left) + ", outside: " + text.FormatPoints(s.Right)
	}
	margin := "(" + sides + ", top: " + text.FormatPoints(s.Top) + ", bottom: " + text.FormatPoints(s.Bottom) + ")"
	args := ", margin: " + margin + ", columns: " + itoa(s.Columns)
	header, footer := s.headerExpr, s.footerExpr
	if s.Heads.Live() {
		header, footer = s.Heads.header, s.Heads.footer
	}
	if header != "" {
		args += ", header: " + header
	}
	if footer != "" {
		args += ", footer: " + footer
	}
	line := "#set page(width: " + text.FormatPoints(s.Width) + ", height: " + text.FormatPoints(s.Height) + args + ")"
	lines := []string{}
	if s.Note != "" {
		lines = append(lines, OneColumnNote+s.Note+".")
	}
	if definitions := s.Heads.definitions(); definitions != "" {
		lines = append(lines, definitions)
	}
	lines = append(lines, line)
	if s.Columns > 1 {
		lines = append(lines, "#set columns(gutter: "+text.FormatPoints(s.Gutter)+")")
	}
	return lines
}

// Tail is the last part of a two-column paper that its author set in one column (\onecolumn).
type Tail struct {
	First string   // its first block, a child of the document's root or of a section; "" for a paper without one
	Rest  []string // its printed blocks, the first one included
	Page  int      // LaTeX's page it begins
}

// OneColumnTail opens the comment above the #set page of the last part in one column; the acceptance checks read it.
const OneColumnTail = "// One column from here, as LaTeX's from page "

// Lines set the page of the part before its first block: Typst begins a page there, as \onecolumn does.
func (t Tail) Lines() string {
	return OneColumnTail + itoa(t.Page) + ".\n#set page(columns: 1)"
}

// InOneColumn is the page with one column between the same margins. What was read from the two columns to tell a float
// of one from a float across both (its caption's place) goes with them: every float has the one column.
func (s PageSetup) InOneColumn() PageSetup {
	s.Columns, s.Gutter, s.HalfColumn, s.Tail = 1, 0, false, Tail{}
	s.WideHeads, s.ColumnHeads, s.LeftHeads, s.RightHeads = "", "", "", ""
	return s
}

func itoa(number int) string {
	if number == 0 {
		return "0"
	}
	digits := []byte{}
	for number > 0 {
		digits = append([]byte{byte('0' + number%10)}, digits...)
		number /= 10
	}
	return string(digits)
}

// TextLine is the #set text the setup carries: the document's language when known,
// its normalsize always.
func (s PageSetup) TextLine(languagePresent bool, languageSource, languageTag string) string {
	args := []string{}
	if languagePresent && languageSource != "default" {
		args = append(args, text.TypstLanguage(languageTag))
	}
	if s.TextSize > 0 {
		args = append(args, "size: "+text.FormatPoints(s.TextSize))
	}
	if len(args) == 0 {
		return ""
	}
	return "#set text(" + strings.Join(args, ", ") + ")"
}

// MiniContainerWidth is the width mini panels pack into: the column width in a two-column
// setup (a column float's panels would overflow the column at the full text width), else
// the text width.
func (s PageSetup) MiniContainerWidth(wide bool) float64 {
	if s.Columns > 1 && !wide {
		return s.ColumnWidthPt()
	}
	return s.TextWidthOrDefault()
}
