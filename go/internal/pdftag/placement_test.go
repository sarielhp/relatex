package pdftag

import "testing"

func TestPagesByDistanceVisitsEveryPageOnce(t *testing.T) {
	pages := []*prepared{{number: 1}, {number: 2}, {number: 3}, {number: 4}}
	got := pagesByDistance(pages, 1)
	if len(got) != 4 || got[0].number != 1 || got[1].number != 2 || got[2].number != 3 || got[3].number != 4 {
		t.Fatalf("pagesByDistance(4, 1) = %v, want [1 2 3 4]", pageNumbers(got))
	}
	mid := pagesByDistance(pages, 2)
	if len(mid) != 4 || mid[0].number != 2 || mid[1].number != 1 || mid[2].number != 3 || mid[3].number != 4 {
		t.Fatalf("pagesByDistance(4, 2) = %v, want [2 1 3 4]", pageNumbers(mid))
	}
}

func pageNumbers(pages []*prepared) []int {
	nums := make([]int, len(pages))
	for i, p := range pages {
		nums[i] = p.number
	}
	return nums
}

func TestClaimPrefersClosestMatchAndClippedFormBox(t *testing.T) {
	page := &prepared{
		number:  1,
		objects: map[int]string{},
		items: []item{
			{kind: kindObject, xobject: "Image", size: [2]float64{20.8, 10.6}},
			{kind: kindObject, xobject: "Image", size: [2]float64{20.0, 10.0}},
			{kind: kindObject, xobject: "Form", size: [2]float64{100.0, 100.0}, box: bounds{10, 20, 40, 35}, boxed: true},
		},
	}
	if idx, ok := page.claim([2]float64{20, 10}); !ok || idx != 1 {
		t.Fatalf("claim exact = (%d, %v), want (1, true)", idx, ok)
	}
	if idx, ok := page.claim([2]float64{30, 15}); !ok || idx != 2 {
		t.Fatalf("claim clipped Form = (%d, %v), want (2, true)", idx, ok)
	}
}

func TestFormGlyphsAppliesFormMatrixAndClip(t *testing.T) {
	const ref = "10 0 R"
	file := &pdfFile{
		objects: qpdfObjects{},
		patch:   qpdfObjects{objectKey(ref): testStream(nil)},
	}
	dict := pdfDict{
		"/Subtype": pdfStringValue("/Form"),
		"/Matrix":  pdfArray{pdfNumber("2"), pdfNumber("0"), pdfNumber("0"), pdfNumber("2"), pdfNumber("5"), pdfNumber("7")},
		"/BBox":    pdfArray{pdfNumber("0"), pdfNumber("0"), pdfNumber("10"), pdfNumber("10")},
	}
	in := newInterpreter(file, pdfDict{})
	in.state.ctm = matrix{1, 0, 0, 1, 10, 20}
	in.state.clip = bounds{1, 2, 30, 40}
	in.state.clipped = true
	inner, err := in.formGlyphs(ref, dict)
	if err != nil {
		t.Fatal(err)
	}
	wantCTM := matrix{2, 0, 0, 2, 15, 27}
	if inner.state.ctm != wantCTM {
		t.Fatalf("inner CTM = %v, want %v", inner.state.ctm, wantCTM)
	}
	if !inner.state.clipped || inner.state.clip != in.state.clip {
		t.Fatalf("inner clip = (%v, %v), want (%v, true)", inner.state.clip, inner.state.clipped, in.state.clip)
	}
}
