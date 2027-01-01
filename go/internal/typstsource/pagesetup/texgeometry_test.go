package pagesetup

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestDerivePageSetupUsesTeXTagsLeftAndFlagsWithShortLayout(t *testing.T) {
	// One short equation page: box heuristic has fewer than 3 tags, but TeX recorded tags_left=true.
	page := eqPage(eqWord("The", 134, 150, 100, 1))
	tTrue, fBool := true, false
	colSep := int64(18 * 65536)
	doc := &paperdoc.Document{PageGeometry: &paperdoc.PageGeometry{
		TagsLeft: &tTrue, TwoColumn: &tTrue, TwoSide: &tTrue, ColumnSepSP: &colSep, Beamer: &fBool,
	}}
	setup := DerivePageSetup(doc, LayoutData{First: []LayoutPage{page}})
	if !setup.TagsLeft {
		t.Error("expected TagsLeft from TeX PageGeometry on short document")
	}
	if setup.Columns != 2 || !setup.TwoSided {
		t.Errorf("Columns=%d TwoSided=%v, want 2 and true", setup.Columns, setup.TwoSided)
	}
	if math.Abs(setup.Gutter-17.9) > 0.2 {
		t.Errorf("Gutter = %v, want ~17.9bp from 18pt columnsep", setup.Gutter)
	}
}

func TestDerivePageSetupSynthesizesGeometryWithoutLayout(t *testing.T) {
	letterW, letterH := int64(40258437), int64(52099153) // 614.295pt x 794.97pt in sp
	textW, textH := int64(30785863), int64(42626580)     // 469.755pt x 650.43pt in sp
	odd, top, headH, headS := int64(0), int64(0), int64(12*65536), int64(25*65536)
	parIndent, baseSkip, norm := int64(15*65536), int64(12*65536), int64(10*65536)
	tTrue := true
	doc := &paperdoc.Document{PageGeometry: &paperdoc.PageGeometry{
		PaperWidthSP: &letterW, PaperHeightSP: &letterH,
		TextWidthSP: &textW, TextHeightSP: &textH,
		OddSideMarginSP: &odd, TopMarginSP: &top, HeadHeightSP: &headH, HeadSepSP: &headS,
		ParIndentSP: &parIndent, BaselineSkipSP: &baseSkip, NormalSizeSP: &norm, TagsLeft: &tTrue,
	}}
	setup := DerivePageSetup(doc, LayoutData{})
	if !setup.Derived || !setup.TagsLeft {
		t.Fatalf("setup = %+v, want Derived and TagsLeft", setup)
	}
	if math.Abs(setup.Width-612.0) > 0.5 || math.Abs(setup.Height-792.0) > 0.5 {
		t.Errorf("page = %vx%v, want ~612x792", setup.Width, setup.Height)
	}
	if math.Abs(setup.Left-72.0) > 0.5 || math.Abs(setup.TextWidthPt()-468.0) > 1.0 {
		t.Errorf("left=%v textwidth=%v, want ~72 and ~468", setup.Left, setup.TextWidthPt())
	}
	if math.Abs(setup.TextSize-10.0) > 0.1 || math.Abs(setup.Pitch-12.0) > 0.2 || math.Abs(setup.Indent-15.0) > 0.2 {
		t.Errorf("text=%v pitch=%v indent=%v", setup.TextSize, setup.Pitch, setup.Indent)
	}
}

func TestBeamerFlagOverridesTwoColumnHeuristic(t *testing.T) {
	tTrue := true
	setup := applyTeXGeometry(PageSetup{Columns: 2, Gutter: 12, HalfColumn: true, TwoSided: true},
		&paperdoc.PageGeometry{Beamer: &tTrue, TwoColumn: &tTrue}, true, true)
	if setup.Columns != 1 || setup.Gutter != 0 || setup.HalfColumn || setup.TwoSided {
		t.Errorf("beamer setup = %+v, want 1 col, 0 gutter, no HalfColumn/TwoSided", setup)
	}
}

func TestHasLayoutClampsOverstatedBottomMarginToTeXTextHeight(t *testing.T) {
	// Case 20261213-t66-supertab-overflow: letter paper with 0.6in (43.2bp) margins,
	// where the sampled column broke early so observed bottom was 121.97pt.
	letterW, letterH := int64(40258437), int64(52099153)
	textH := int64(46415553)
	topM, headH, headS := int64(-4319318), int64(786432), int64(1638400)
	pg := &paperdoc.PageGeometry{
		PaperWidthSP: &letterW, PaperHeightSP: &letterH,
		TopMarginSP: &topM, HeadHeightSP: &headH, HeadSepSP: &headS,
		TextHeightSP: &textH,
	}
	derived := PageSetup{Width: 612, Height: 792, Left: 43.48, Right: 64.64, Top: 46.36, Bottom: 121.97, Columns: 2, Derived: true}
	got := applyTeXGeometry(derived, pg, true, true)
	if math.Abs(got.Bottom-43.2) > 0.1 {
		t.Errorf("Bottom = %.2f, want ~43.20 from TeX textheight", got.Bottom)
	}
	if got.Top != 46.36 || got.Left != 43.48 || got.Right != 64.64 {
		t.Errorf("other margins changed: %+v", got)
	}

	// Never raises a tighter observed bottom margin.
	tight := derived
	tight.Bottom = 38.0
	if got := applyTeXGeometry(tight, pg, true, true); got.Bottom != 38.0 {
		t.Errorf("tight Bottom = %.2f, want unchanged 38.00", got.Bottom)
	}

	// Skips slides and mismatched paper sizes.
	tTrue := true
	beamer := *pg
	beamer.Beamer = &tTrue
	if got := applyTeXGeometry(derived, &beamer, true, true); got.Bottom != 121.97 {
		t.Errorf("beamer Bottom = %.2f, want unchanged 121.97", got.Bottom)
	}
	slide := PageSetup{Width: 362.83, Height: 272.13, Top: 20, Bottom: 60, Derived: true}
	if got := applyTeXGeometry(slide, pg, true, true); got.Bottom != 60 {
		t.Errorf("slide Bottom = %.2f, want unchanged 60", got.Bottom)
	}
	wide := derived
	wide.Width = 595.28
	if got := applyTeXGeometry(wide, pg, true, true); got.Bottom != 121.97 {
		t.Errorf("mismatched paper Bottom = %.2f, want unchanged 121.97", got.Bottom)
	}
}

// TestTeXSidesReplaceAnExtentFarInside: a deck of short frames derives a right margin many times TeX's.
func TestTeXSidesReplaceAnExtentFarInside(t *testing.T) {
	beamer, side, width := true, int64(-4018667), int64(22432669)
	geometry := &paperdoc.PageGeometry{Beamer: &beamer, OddSideMarginSP: &side, TextWidthSP: &width}
	for _, c := range []struct{ right, want float64 }{{63.78, 10.91}, {20, 20}} {
		setup := PageSetup{Width: 362.83, Height: 272.13, Left: 9.8, Right: c.right}
		applyTeXSlideSides(&setup, geometry)
		if setup.Left != 9.8 || math.Abs(setup.Right-c.want) > 0.05 {
			t.Errorf("right %v: margins %v %v, want 9.8 %v", c.right, setup.Left, setup.Right, c.want)
		}
	}
}

// A twoside document with equal odd and even margins sets every page's column alike (papers5/1213): only margins
// that differ make Typst's inside and outside.
func TestEqualSideMarginsAreOneSided(t *testing.T) {
	two := true
	for _, c := range []struct {
		name      string
		odd, even *int64
		want      bool
	}{
		{"equal", new(int64(94775)), new(int64(94775)), false},
		{"differing", new(int64(94775)), new(int64(3000000)), true},
		{"unrecorded", nil, nil, true},
	} {
		setup := PageSetup{}
		applyColumnAndSideFlags(&setup, &paperdoc.PageGeometry{TwoSide: &two, OddSideMarginSP: c.odd, EvenSideMarginSP: c.even})
		if setup.TwoSided != c.want {
			t.Errorf("%s: TwoSided = %v, want %v", c.name, setup.TwoSided, c.want)
		}
	}
}

// The indent TeX recorded counts, not the one measured from the words: that was the indent of a list in every deck and in books.
func TestTheRecordedParagraphIndentCounts(t *testing.T) {
	for _, recorded := range []int64{0, 18 * 65536} {
		setup := applyTeXGeometry(PageSetup{Indent: 30.5}, &paperdoc.PageGeometry{ParIndentSP: &recorded}, true, true)
		if want := float64(recorded) / 65781.76; math.Abs(setup.Indent-want) > 0.1 {
			t.Errorf("indent %v, want %v", setup.Indent, want)
		}
	}
	if setup := applyTeXGeometry(PageSetup{Indent: 12}, &paperdoc.PageGeometry{}, true, true); setup.Indent != 12 {
		t.Errorf("without a record: %v", setup.Indent)
	}
}
