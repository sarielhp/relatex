package html

import (
	"strings"
	"testing"
)

func TestEquationNumberStylesheet(t *testing.T) {
	st := func(id int64, name, series, shape string, size int64) map[string]any {
		return map[string]any{"source": "nfss-font-id", "font_id": id, "font_name": name, "encoding": "T1", "family": "ptm", "series": series, "shape": shape, "size_sp": size, "generic": "serif"}
	}
	node := func(id, typ, text string, style map[string]any) map[string]any {
		return map[string]any{"id": id, "type": typ, "content": []any{map[string]any{"type": "text", "text": text, "style": style}}}
	}
	doc := map[string]any{"root": "doc", "main_block_order": []any{"h1", "p1", "p2"}, "fonts": map[string]any{"items": []any{
		map[string]any{"font_id": int64(16), "font_name": "ptmr8t", "generic": "serif", "families": []any{"TeX Gyre Termes", "Times"}},
		map[string]any{"font_id": int64(12), "font_name": "cmr8", "generic": "serif", "families": []any{"Latin Modern Roman"}},
	}}}
	p := testPaper(doc, map[string]any{"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"h1", "p1", "p2"}},
		"h1": node("h1", "heading", "Title", st(20, "ptmb8t", "b", "n", 943718)),
		"p1": node("p1", "paragraph", "Body prose.", st(16, "ptmr8t", "m", "n", 655360)),
		"p2": node("p2", "paragraph", "Small note.", st(12, "cmr8", "m", "n", 524288))})
	p.base = 655360
	for _, want := range []string{
		`mtd[intent=":equation-label"], mtd[data-intent=":equation-label"] { font-family: "TeX Gyre Termes", Times, serif; font-size: 1rem; font-weight: 400; font-style: normal; font-kerning: normal; }`,
		`mtd[intent=":equation-label"] .tag-formula, mtd[data-intent=":equation-label"] .tag-formula, :is(mtd[intent=":equation-label"], mtd[data-intent=":equation-label"]) > mtext ~ :is(mi, mo, mfrac, msub, msup, msubsup, mover, munder, munderover, msqrt, mroot, mtable) { font-family: "Latin Modern Math", "STIX Two Math", math; }`,
		`mtd[intent=":equation-label"]:last-child, mtd[data-intent=":equation-label"]:last-child { padding-inline-end: 0 !important; }`,
		`mtd[intent=":equation-label"]:first-child, mtd[data-intent=":equation-label"]:first-child { padding-inline-start: 0 !important; }`,
		`mtable[style*="width:100%"] > mtr > mtd[intent=":equation-label"], mtable[style*="width:100%"] > mtr > mtd[data-intent=":equation-label"] { width: 1px; }`,
	} {
		if !strings.Contains(p.stylesheet(), want) {
			t.Errorf("stylesheet missing %s", want)
		}
	}
	linkedDoc := map[string]any{"root": "doc", "main_block_order": []any{"p1", "p2"}, "fonts": map[string]any{"items": []any{
		map[string]any{"font_id": int64(1), "font_name": "LM10", "generic": "serif", "css_family": "ltd-regular", "families": []any{"Latin Modern Roman"}, "file": map[string]any{"name": "lm.otf", "format": "opentype"}},
		map[string]any{"font_id": int64(2), "font_name": "LM10It", "generic": "serif", "css_family": "ltd-italic", "families": []any{"Latin Modern Roman"}, "file": map[string]any{"name": "lm-it.otf", "format": "opentype"}},
	}}}
	lp := testPaper(linkedDoc, map[string]any{"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"p1", "p2"}},
		"p1": node("p1", "paragraph", strings.Repeat("Italic theorem. ", 10), st(2, "LM10It", "m", "it", 655360)),
		"p2": node("p2", "paragraph", "(1)", st(1, "LM10", "m", "n", 655360))})
	lp.base = 655360
	if !strings.Contains(lp.stylesheet(), `font-family: ltd-regular, "Latin Modern Roman", serif;`) {
		t.Errorf("linked upright body font not chosen")
	}
	if !strings.Contains(testPaper(nil, map[string]any{}).stylesheet(), `mtd[intent=":equation-label"], mtd[data-intent=":equation-label"] { font-family: Georgia, serif;`) {
		t.Errorf("fallback body font missing")
	}
}

func TestNumbersStandAtTheSideOfTheClass(t *testing.T) {
	for _, left := range []bool{true, false} {
		doc := map[string]any{"root": "doc", "main_block_order": []any{}, "page_geometry": map[string]any{"tags_left": left}}
		p := testPaper(doc, map[string]any{"doc": map[string]any{"id": "doc", "type": "document", "children": []any{}}})
		if got := strings.Contains(p.equationNumberCSS(), "container-type"); got != left {
			t.Errorf("tags at the left %v: rule for them %v", left, got)
		}
	}
}

// Behind numbers at the left the rows of a class with fleqn begin at the left too, and are not moved to the middle.
func TestRowsBehindNumbersAtTheLeft(t *testing.T) {
	for _, fleqn := range []bool{true, false} {
		geometry := map[string]any{"tags_left": true}
		if fleqn {
			geometry["display_indent_sp"] = int64(1638400)
		}
		css := testPaper(map[string]any{"root": "doc", "main_block_order": []any{}, "page_geometry": geometry}, map[string]any{"doc": map[string]any{"id": "doc", "type": "document", "children": []any{}}}).leftNumberCSS()
		if middle := strings.Contains(css, "50cqw - var(--row) / 2"); middle == fleqn {
			t.Errorf("fleqn %v: rows in the middle %v", fleqn, middle)
		}
	}
}

func TestRowsBeginWhereTheClassSetsDisplays(t *testing.T) {
	for _, one := range []struct {
		name     string
		geometry map[string]any
		want     []string
		absent   []string
	}{
		{"in the middle", map[string]any{"tags_left": false}, nil, []string{"align", "eqnarray", "gather", "text"}},
		{"amsmath with fleqn", map[string]any{"display_indent_sp": int64(1638400)}, []string{`"align"]) { --at: calc(max(var(--before, 0rem), 1.575rem - var(--left) / 8)`, `"gather"] > mtr > mtd[columnalign="center"] { text-align: left !important; padding-inline-start: var(--indent, 2.500rem)`}, []string{"eqnarray"}},
		{"rows without a number", map[string]any{"display_indent_sp": int64(1638400)}, []string{`mtable[class^="align"]:not([style*="width:100%"])) { width: max-content; margin-inline: 1.300rem auto; }`, `mtable[class^="gather"]:not([style*="width:100%"])) { width: max-content; margin-inline: -0.8rem auto; }`}, nil},
		{"iopart", map[string]any{"eqnarray_indent_sp": int64(4718592)}, []string{`"eqnarray"]) { --at: calc(max(var(--before, 0rem), 6.275rem - var(--left) / 8)`}, []string{"align", "gather"}},
		{"at the margin", map[string]any{"eqnarray_indent_sp": int64(0)}, []string{`"eqnarray"]) { --at: calc(max(var(--before, 0rem), -0.925rem - var(--left) / 8)`}, nil},
	} {
		p := testPaper(map[string]any{"root": "doc", "main_block_order": []any{}, "page_geometry": one.geometry}, map[string]any{"doc": map[string]any{"id": "doc", "type": "document", "children": []any{}}})
		p.base = 655360
		css := p.leftDisplaysCSS()
		for _, want := range one.want {
			if !strings.Contains(css, want) {
				t.Errorf("%s: %q is not in %q", one.name, want, css)
			}
		}
		for _, absent := range one.absent {
			if strings.Contains(css, `"`+absent+`"`) {
				t.Errorf("%s: a rule for %s in %q", one.name, absent, css)
			}
		}
	}
}
