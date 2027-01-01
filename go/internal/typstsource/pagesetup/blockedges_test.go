package pagesetup

import "testing"

// edgePage is a page of 30 justified lines from 72 to 504, the last of a paragraph short, with displays
// lines running out to 540.
func edgePage(number, displays int) LayoutPage {
	page := LayoutPage{Width: 612, Height: 792, Number: number}
	for row := range 30 {
		y, right := 100+float64(row)*18, 504.0
		if row%5 == 4 {
			right = 300
		}
		if row < displays {
			right = 540
		}
		page.Boxes = append(page.Boxes, [4]float64{72, y, 200, y + 9}, [4]float64{205, y, right, y + 9})
	}
	return page
}

func TestBlockEndsWhereItsLinesEnd(t *testing.T) {
	pages := []LayoutPage{}
	for number := 1; number <= 6; number++ {
		pages = append(pages, edgePage(number, 3))
	}
	if setup, ok := SetupFromPages(pages); !ok || setup.Left != 72 || setup.Right != 612-504 {
		t.Errorf("setup = %+v, want the sides 72 and 108 that the lines share, not the displays' 72", setup)
	}
}

func TestSharedEdgeNeedsManyLines(t *testing.T) {
	if edge, ok := sharedEdge([]float64{540, 504, 504.2, 504, 503.8, 504, 504.1, 300, 310, 320, 500}, 6); !ok || edge != 504.2 {
		t.Errorf("shared edge = %v, %v, want 504.2", edge, ok)
	}
	if edge, ok := sharedEdge([]float64{540, 504, 504, 504, 400, 390, 380, 370}, 6); ok {
		t.Errorf("shared edge = %v of three lines, want none", edge)
	}
}

// Of 26 lines six make an edge at the right, where only justified text lines up; at the left, where the six
// lines of a list do, they do not.
func TestSixLinesMakeTheRightEdgeOfAShortPage(t *testing.T) {
	page := LayoutPage{Width: 612, Height: 792, Number: 1}
	for row := range 26 {
		y, left, right := 100+float64(row)*18, 60+float64(row)*2, 300+float64(row)*7
		if row < 6 {
			right = 540 - float64(row)*3
		}
		if row >= 20 {
			left, right = 113, 504
		}
		page.Boxes = append(page.Boxes, [4]float64{left, y, right, y + 9})
	}
	if left, right := pageSides(page, 60, 540); left != 60 || right != 504 {
		t.Errorf("sides = %v, %v, want 60 and 504", left, right)
	}
}

// A block set off the page's middle stands when most pages have it, and falls back when they differ.
func TestOffCentreBlockNeedsSteadyPages(t *testing.T) {
	pageOf := func(number int, left float64) LayoutPage {
		page := edgePage(number, 0)
		for index := range page.Boxes {
			page.Boxes[index][0] += left - 72
			page.Boxes[index][2] += left - 72
		}
		return page
	}
	setupOf := func(lefts ...float64) PageSetup {
		pages := []LayoutPage{}
		for index, left := range lefts {
			pages = append(pages, pageOf(index+1, left))
		}
		setup, _ := SetupFromPages(pages)
		return setup
	}
	if setup := setupOf(60, 40, 40, 40, 40); setup.Left != 40 || setup.Right != 140 {
		t.Errorf("setup = %+v, want the pages' own sides 40 and 140", setup)
	}
	if setup := setupOf(32, 35, 40, 40, 48, 45); setup.Left != DefaultMarginPt {
		t.Errorf("setup = %+v, want the default sides for pages that differ", setup)
	}
}
