package papersource

import (
	"strings"
	"testing"
)

const (
	pageFull  = `{"page":1,"width":1000,"height":2000,"glyphs":{"text":[]},"images":[[-5,-5,1005,2005]],"pictures":[],"rasters":[]}`
	pageSmall = `{"page":2,"width":1000,"height":2000,"glyphs":{"text":[]},"images":[[100,100,400,400]],"pictures":[],"rasters":[]}`
	pageText  = `{"page":3,"width":1000,"height":2000,"glyphs":{"text":["a"]},"images":[[0,0,1000,2000]],"pictures":[],"rasters":[]}`
)

// A glyph map is the included-PDF-only case when every page is covered by an image and holds no
// glyph; one typeset glyph, one page with only a figure-sized image or an empty map is a paper.
func TestOnlyIncludedPages(t *testing.T) {
	cases := []struct {
		name, lines string
		want        bool
	}{
		{"every page included", pageFull + "\n" + pageFull, true},
		{"a figure-sized image", pageFull + "\n" + pageSmall, false},
		{"a page with text", pageFull + "\n" + pageText, false},
		{"no pages", "", false},
	}
	for _, c := range cases {
		got, err := onlyIncludedPages(strings.NewReader(c.lines))
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}

func TestIncludesPDF(t *testing.T) {
	pdf := []map[string]any{{"kind": "diagnostic", "filename": "Fixture.PDF"}}
	png := []map[string]any{{"kind": "diagnostic", "filename": "fig.png"}}
	if !includesPDF(pdf) || includesPDF(png) || includesPDF(nil) {
		t.Fatal("includesPDF misjudges the records")
	}
}
