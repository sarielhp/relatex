package reviewpage

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

// captionDocument: an outer figure float "outer" with a caption block and a sub-float "inner" with its own caption,
// a figure float "bare" holding no picture, and a caption block inside a table float.
func captionDocument() map[string]any {
	node := func(kind string, children ...any) map[string]any {
		return map[string]any{"type": kind, "children": children}
	}
	return map[string]any{"nodes": map[string]any{
		"outer": node("figure_float", "outer-cap", "inner"), "outer-cap": node("float_caption", "outer-cap-p"), "outer-cap-p": node("paragraph"),
		"inner": node("figure_float", "inner-cap"), "inner-cap": node("float_caption", "inner-cap-p"), "inner-cap-p": node("paragraph"),
		"bare": node("figure_float", "bare-cap"), "bare-cap": node("float_caption", "bare-cap-p"), "bare-cap-p": node("paragraph"),
		"table": node("table_float", "table-cap"), "table-cap": node("float_caption", "table-cap-p"), "table-cap-p": node("paragraph"),
	}}
}

// A caption finds its figures through the float its block sits in, never through its text: an outer caption also
// shows its sub-floats' pictures, and a caption whose float has no picture says so instead of showing another one.
func TestCaptionImagesAreFoundByFloat(t *testing.T) {
	doc := captionDocument()
	paper := Paper{Doc: doc, Output: "/out"}
	figures := []*figdesc.Figure{
		{File: "figs/a.svg", Floats: []string{"inner", "outer"}},
		{File: "figs/b.svg", Floats: []string{"outer"}},
		{File: "figs/c.svg", Floats: []string{"elsewhere"}},
	}
	index := newFloatIndex(doc)
	cases := []struct {
		block, float string
		want         []string
		reason       bool
	}{
		{"outer-cap-p", "figure_float", []string{"/out/figs/a.svg", "/out/figs/b.svg"}, false},
		{"inner-cap-p", "figure_float", []string{"/out/figs/a.svg"}, false},
		{"bare-cap-p", "figure_float", nil, true},
		{"table-cap-p", "table_float", nil, true},
		{"missing", "figure_float", nil, true},
		{"", "figure_float", nil, true},
	}
	for _, c := range cases {
		files, why := captionImages(paper, index, figures, map[string]any{"block": c.block, "float": c.float, "text": "Figure 1: red"})
		got := []string{}
		for _, file := range files {
			got = append(got, filepath.ToSlash(filepath.Join(paper.Output, file.File)))
		}
		if len(c.want) != len(got) || (len(got) > 0 && !slices.Equal(got, c.want)) || (why != "") != c.reason {
			t.Errorf("block %q: files %v reason %q, want %v (reason %v)", c.block, got, why, c.want, c.reason)
		}
	}
	if files, why := captionImages(Paper{}, nil, figures, map[string]any{"block": "outer-cap-p"}); files != nil || why == "" {
		t.Errorf("without an export: %v %q", files, why)
	}
}
