package paperdoc

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/links"
)

// Decorative images relatex infers (decision 111), conservatively: only marks that show nothing a
// description could say. An image the source or the author already describes keeps that, and the
// author's sidecar replaces the inference.
const (
	// invisibleSP: an image at most 2 pt on both sides shows nothing (an empty picture's crop).
	invisibleSP = 2 * 65_536
	// ornamentSP: a drawn picture at most 6 pt on both sides, repeated, is a mark such as a
	// theme's item bullet (beamer's ball bullets are pgf shadings).
	ornamentSP = 6 * 65_536
	// ornamentRepeats: how often the same drawn mark must recur.
	ornamentRepeats = 3
	// ruleThinSP: a drawn rule's shorter side is at most 2 bp. The source crops a drawn picture to whole
	// big points, so a 2 pt line is boxed at 2 bp (2.007 pt).
	ruleThinSP = 2 * 65_782
	// barThinSP: a drawn bar of a theme (a frame's title rule or progress bar) is at most 4 bp thick.
	barThinSP = 4 * 65_782
	// barLongSP: a bar is at least 100 pt long, so no inline sparkline or bullet is one.
	barLongSP = 100 * 65_536
	// barRepeats: how often a bar of one size must recur in the document.
	barRepeats = 3
	// rowToleranceSP: the marks of a row differ by at most 1.5 pt in each side (the navigation dot of the
	// current frame is drawn a point narrower than the others).
	rowToleranceSP = 98_304
	// ruleLongSP: its longer side is at least 20 pt; a shorter thin mark is a dot or a bullet.
	ruleLongSP = 20 * 65_536
	// Grouped is the provenance of a silent picture whose figure is described by its first one (decision 256).
	Grouped = "group"
	// Inferred is the provenance of a decorative mark relatex inferred.
	Inferred = "inferred"
)

// InferDecorative marks decorative images with inferred provenance, including the generated
// ORCID logo whose enclosing link supplies its name. It returns how many it marked.
func InferDecorative(nodes map[string]*Node) int {
	images := []*Span{}
	for _, node := range nodes {
		images = append(images, spansOfType(node.Content, "image")...)
	}
	repeats := map[string]int{}
	bars := map[[2]int64]int{}
	for _, image := range images {
		repeats[textOf(image.Asset)]++
		if bar(image) {
			bars[barSize(image)]++
		}
	}
	rows := ornamentRows(nodes)
	marked := 0
	for _, image := range images {
		if hasImageAlternative(image) {
			continue
		}
		asset, id := textOf(image.Asset), textOf(image.ID)
		if decorativeMark(image, bars[barSize(image)] >= barRepeats, repeats[asset] >= ornamentRepeats || rows[id]) {
			image.Decorative, image.AltProvenance = new(true), new(Inferred)
			marked++
		}
	}
	return marked
}

func decorativeMark(image *Span, repeatedBar, repeatedOrnament bool) bool {
	// A linked image is named by its link and was never inferred decorative, except the generated ORCID
	// logo, which shows nothing its link does not say.
	if image.ExternalLink != nil {
		return textOf(image.Source) == links.OrcidSource
	}
	return invisible(image) || rule(image) || bar(image) && repeatedBar || ornament(image) && repeatedOrnament
}

// ornamentRows are the ids of the tiny drawn marks that stand in a row of at least ornamentRepeats marks
// of about one size (within rowToleranceSP), next to each other in a paragraph with at most spaces between
// them: a theme's navigation dots, where the current frame's dot is drawn once (so not repeated) and a point
// narrower, but sits among its neighbours.
func ornamentRows(nodes map[string]*Node) map[string]bool {
	rows := map[string]bool{}
	for _, node := range nodes {
		ornamentNodeRuns(node.Content, rows)
	}
	return rows
}

// ornamentNodeRuns collects the ids of one node's runs of same-size ornaments into rows.
func ornamentNodeRuns(spans []*Span, rows map[string]bool) {
	run := []*Span{}
	for _, span := range spans {
		text := textOf(span.Text)
		switch {
		case span.Type == "text" && strings.TrimSpace(text) == "":
		case span.Type == "image" && ornament(span):
			if len(run) > 0 && !sameSize(run[0], span) {
				markOrnamentRun(run, rows)
				run = run[:0]
			}
			run = append(run, span)
		default:
			markOrnamentRun(run, rows)
			run = run[:0]
		}
	}
	markOrnamentRun(run, rows)
}

// markOrnamentRun marks a run's ids when it holds enough marks.
func markOrnamentRun(run []*Span, rows map[string]bool) {
	if len(run) < ornamentRepeats {
		return
	}
	for _, image := range run {
		if id := textOf(image.ID); id != "" {
			rows[id] = true
		}
	}
}

// sameSize: the two marks' sides agree to within rowToleranceSP.
func sameSize(a, b *Span) bool {
	near := func(x, y int64) bool { return x-y <= rowToleranceSP && y-x <= rowToleranceSP }
	return near(intOr(a.WidthSP), intOr(b.WidthSP)) && near(intOr(a.HeightSP), intOr(b.HeightSP))
}

func hasImageAlternative(image *Span) bool {
	return image.Alt != nil || image.Decorative != nil || image.LongDescription != nil
}

func within(image *Span, limit int64) bool {
	return image.WidthSP != nil && image.HeightSP != nil && *image.WidthSP <= limit && *image.HeightSP <= limit
}

func invisible(image *Span) bool { return within(image, invisibleSP) }

// ornament: a picture the source draws (rendered from the PDF), not a file the author included.
func ornament(image *Span) bool {
	return drawn(image) && within(image, ornamentSP)
}

// rule: a drawn line thinner than 2 pt and at least 20 pt long, which shows nothing a
// description could say. A short thin mark is a dot (invisible or a bullet), not a rule.
func rule(image *Span) bool {
	if !drawn(image) || image.WidthSP == nil || image.HeightSP == nil {
		return false
	}
	width, height := *image.WidthSP, *image.HeightSP
	short, long := width, height
	if height < width {
		short, long = height, width
	}
	return short <= ruleThinSP && long >= ruleLongSP
}

// bar: a drawn line at most 4 bp thick and 100 pt long: a theme's frame rule or progress bar when it
// recurs at one size (barRepeats). A progress bar shows a fraction the page already gives as its
// heading and position.
func bar(image *Span) bool {
	if !drawn(image) {
		return false
	}
	width, height := intOr(image.WidthSP), intOr(image.HeightSP)
	short, long := min(width, height), max(width, height)
	return short > 0 && short <= barThinSP && long >= barLongSP
}

// barSize is the picture's width and height in sp rounded to tenths of a point, so that bars of one
// size share a key.
func barSize(image *Span) [2]int64 {
	const tenth = 6_554
	width, height := intOr(image.WidthSP), intOr(image.HeightSP)
	return [2]int64{(width + tenth/2) / tenth, (height + tenth/2) / tenth}
}

// drawn: the source rendered the picture from the PDF, rather than including a file.
func drawn(image *Span) bool {
	return strings.HasPrefix(textOf(image.Source), "rendered/")
}

func validateDescribed(span *Span, long, details bool, provenance string) {
	if span.Alt == nil || strings.TrimSpace(*span.Alt) == "" || !slices.Contains([]string{"author", "model", "reviewed", "sampled", "source", "source_macro", Inferred}, provenance) {
		fail("Invalid figure description")
	}
	if long && (span.LongDescription == nil || strings.TrimSpace(*span.LongDescription) == "") {
		fail("Invalid figure description")
	}
	if !long && details {
		fail("Invalid figure description")
	}
	if details && (span.DescriptionDetails == nil || strings.TrimSpace(*span.DescriptionDetails) == "") {
		fail("Invalid figure description")
	}
}

func validateDecorative(span *Span, provenance string) {
	if span.Decorative == nil || !*span.Decorative || !slices.Contains([]string{"author", "source", Inferred, Grouped}, provenance) {
		fail("Invalid figure description")
	}
}
