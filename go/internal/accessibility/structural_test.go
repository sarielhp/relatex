package accessibility

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/htmlkit"
)

func fixtureDocument() map[string]any {
	heading := func(id string, level int64) map[string]any {
		return map[string]any{"id": id, "type": "heading", "children": []any{}, "semantics": map[string]any{"level": level},
			"content": []any{map[string]any{"type": "text", "text": id}}}
	}
	return map[string]any{
		"language":    map[string]any{"tag": "de", "source": "babel", "name": "ngerman"},
		"block_order": []any{"h1", "p1", "h3", "p2", "t1", "d1"},
		"nodes": map[string]any{
			"root": map[string]any{"id": "root", "type": "document", "children": []any{"h1", "p1", "h3", "p2", "f1", "t1"}},
			"h1":   heading("h1", 1),
			"h3":   heading("h3", 3),
			"p1": map[string]any{"id": "p1", "type": "paragraph", "children": []any{}, "content": []any{
				map[string]any{"type": "text", "text": "Hallo"},
				map[string]any{"type": "text", "text": "hello", "lang": "en"},
				map[string]any{"type": "text", "text": "???", "lang": "und", "id": "s1"},
				map[string]any{"type": "math", "node": "m1"}, map[string]any{"type": "math", "node": "m2"}}},
			"m1": map[string]any{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`},
			"m2": map[string]any{"id": "m2", "type": "math", "mathml": `<math alttext="y" xmlns="http://www.w3.org/1998/Math/MathML"><mi>y</mi></math>`},
			"f1": map[string]any{"id": "f1", "type": "figure_float", "children": []any{"p2"}},
			"p2": map[string]any{"id": "p2", "type": "paragraph", "children": []any{}, "content": []any{
				map[string]any{"type": "image", "id": "i1", "asset": "a"},
				map[string]any{"type": "image", "id": "i2", "asset": "b", "alt": "A plot", "alt_provenance": "model"}}},
			"t1": map[string]any{"id": "t1", "type": "table_float", "children": []any{}, "content": []any{
				map[string]any{"type": "table_grid", "id": "g1", "grid": map[string]any{"cells": []any{
					map[string]any{"row": int64(0), "column": int64(0), "content": []any{map[string]any{"type": "image", "id": "i3", "asset": "c", "alt": "x"}}}}}},
				ruledTable()}},
			"d1": map[string]any{"id": "d1", "type": "display_math", "children": []any{}, "content": []any{
				map[string]any{"type": "image", "id": "i4", "asset": "d", "alt": "formula"}}},
		},
	}
}

// ruledTable is a cohort table whose first row a rule sets apart: it has column headers.
func ruledTable() map[string]any {
	file, err := os.Open(filepath.Join("..", "html", "testdata", "ruled-table.json"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = file.Close() }()
	span, err := canonjson.Decode(file)
	if err != nil {
		panic(err)
	}
	return span.(map[string]any)
}

func rowsByCheck(t *testing.T, html string) map[string]map[string]any {
	t.Helper()
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "index.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := Structural("../../..", fixtureDocument(), nil, directory, true)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]map[string]any{}
	for _, value := range rows {
		row := value.(map[string]any)
		result[row["check"].(string)] = row
	}
	return result
}

func TestFormulaAlternativeReportLocatesSilentMath(t *testing.T) {
	rows := rowsByCheck(t, `<html><body><math data-id="other" id="bad" alttext="&#x200b;"><mi>x</mi></math>`+
		`<math id="good" alttext="x &gt; y"><mi>x</mi><mo>&gt;</mo><mi>y</mi></math></body></html>`)
	row := rows["formula_alternatives"]
	if row["status"] != "gap" || row["count"] != int64(1) {
		t.Fatalf("want exactly one silent formula, got %v", row)
	}
	if item := row["items"].([]any)[0].(map[string]any); item["id"] != "bad" {
		t.Errorf("wrong formula location %v", item)
	}
}

func TestStructuralRowsCountTheirGaps(t *testing.T) {
	rows := rowsByCheck(t, `<!DOCTYPE html><html lang="de"><body><h1 id="t">T</h1><h2 id="h1">A</h2><h4 id="h3">B</h4>`+
		`<math id='m1' xmlns='http://www.w3.org/1998/Math/MathML'><mi>x</mi></math><math id="m2" alttext="y"><mi>y</mi></math></body></html>`)
	want := map[string]int64{"language_declared": 0, "language_parts": 1, "image_alternatives": 1, "image_drafts_reviewed": 1, "formula_alternatives": 1,
		"table_headers": 1, "heading_levels": 1, "images_of_text": 1}
	for check, count := range want {
		row := rows[check]
		if row == nil || row["count"] != count {
			t.Errorf("%s: %v, want count %d", check, row, count)
			continue
		}
		if status := map[bool]string{true: "pass", false: "gap"}[count == 0]; row["status"] != status {
			t.Errorf("%s status %v", check, row["status"])
		}
	}
	heading := rows["heading_levels"]["items"].([]any)[0].(map[string]any)
	if heading["id"] != "h3" || heading["level"] != int64(4) || heading["previous"] != int64(2) {
		t.Errorf("heading skip %v", heading)
	}
	kinds := []any{}
	for _, item := range rows["images_of_text"]["items"].([]any) {
		kinds = append(kinds, item.(map[string]any)["kind"])
	}
	// i3 sits beside a real table in its float (decision 080 amendment 1): only the formula image counts.
	if len(kinds) != 1 || kinds[0] != "math" {
		t.Errorf("images of text %v", kinds)
	}
}

// The landmark, group and visual rows read the page as written: a page from before decision 095
// has every gap; a page with the banner, named groups and the stylesheet's rules has none.
func TestLandmarkGroupAndVisualRows(t *testing.T) {
	old := rowsByCheck(t, `<html lang="de"><head><style>:root { --bg: #000000; }</style></head><body><a class="skip-link" href="#main">Skip</a>`+
		`<p role="status">Notice</p><main id="main"><div id="th" data-structure="theorem" class="theorem"></div></main></body></html>`)
	for check, count := range map[string]int64{"landmarks": 1, "named_groups": 1, "focus_visible": 4, "reduced_motion": 1, "forced_colors": 4} {
		if row := old[check]; row["count"] != count || row["status"] != "gap" {
			t.Errorf("%s: %v, want %d gaps", check, row, count)
		}
	}
	if old["non_text_contrast"]["status"] != "gap" {
		t.Errorf("an undeclared palette passed: %v", old["non_text_contrast"])
	}
	current := rowsByCheck(t, `<html lang="de"><body><a class="skip-link" href="#main">Skip</a><header><p role="status">Notice</p>`+
		`<p class="page-links"><a href="#contents">Contents</a></p></header><main id="main">`+
		`<div id="th" data-structure="theorem" class="theorem" role="group" aria-label="Theorem 1"></div></main><nav id="contents"></nav></body></html>`)
	for _, check := range []string{"landmarks", "named_groups"} {
		if current[check]["status"] != "pass" {
			t.Errorf("%s: %v", check, current[check])
		}
	}
	unlinked := rowsByCheck(t, `<body><a class="skip-link" href="#main">Skip</a><header><p role="status">N</p></header><main id="main"></main><nav id="contents"></nav>`)
	if item := unlinked["landmarks"]["items"].([]any)[0].(map[string]any); item["missing"] != "contents" {
		t.Errorf("banner without the contents link: %v", item)
	}
}

// Every page opens with the skip link (always-on WCAG 2.4.1 Bypass Blocks). A standard conversion
// omits the status notice, so its banner is the contents link alone and is required only when the
// page has contents; an accessibility conversion also requires the status notice in the banner.
func TestStandardPageBannerIsTheContentsLink(t *testing.T) {
	skip := `<a class="skip-link" href="#main">Skip to main content</a>`
	linked := `<body>` + skip + `<header><p class="page-links"><a href="#contents">Contents</a></p></header><main id="main"></main><nav id="contents"></nav>`
	if items := bannerItems(linked, false); len(items) != 0 {
		t.Errorf("standard banner with skip link: %v", items)
	}
	if items := bannerItems(linked, true); len(items) != 1 || items[0].Missing != "status" {
		t.Errorf("a page without the status notice passed as accessible: %v", items)
	}
	noSkip := `<body><header><p class="page-links"><a href="#contents">Contents</a></p></header><main id="main"></main><nav id="contents"></nav>`
	if items := bannerItems(noSkip, false); len(items) != 1 || items[0].Missing != "" {
		t.Errorf("a standard page without the skip link passed: %v", items)
	}
	if items := bannerItems(noSkip, true); len(items) != 1 || items[0].Missing != "" {
		t.Errorf("an accessible page without the skip link passed: %v", items)
	}
	if items := bannerItems(`<body>`+skip+`<main id="main"></main>`, false); len(items) != 0 {
		t.Errorf("a page with skip link and no contents needs no banner: %v", items)
	}
	if items := bannerItems(`<body><main id="main"></main>`, false); len(items) != 1 {
		t.Errorf("a page without skip link passed: %v", items)
	}
	if items := bannerItems(`<body>`+skip+`<main id="main"></main><nav id="contents"></nav>`, false); len(items) != 1 {
		t.Errorf("contents without a banner passed: %v", items)
	}
	unlinked := `<body>` + skip + `<header><p>N</p></header><main id="main"></main><nav id="contents"></nav>`
	if items := bannerItems(unlinked, false); len(items) != 1 || items[0].Missing != "contents" {
		t.Errorf("banner without the contents link: %v", items)
	}
}

// A page without a title starts at h2: its first heading is no skip, a later jump is.
func TestHeadingLevelsStartAnywhere(t *testing.T) {
	items := headingItems([]byte(`<h2 id="a">A</h2><h3 id="b">B</h3><h2>C</h2><h4 id="d">D</h4>`))
	if len(items) != 1 || items[0].IDString != "d" {
		t.Fatalf("heading skips %v", items)
	}
}

// A run-in title's role heading counts as a heading of its aria-level.
func TestRuninHeadingsCountAsHeadings(t *testing.T) {
	page := `<h2 id="a">A</h2><p><span class="runin-heading" role="heading" aria-level="3">T.</span> b</p>` +
		`<p><span class="runin-heading" role="heading" aria-level="5">U.</span> c</p>`
	items := headingItems([]byte(page))
	if len(items) != 1 || items[0].Level != int64(5) || items[0].Previous != int64(3) {
		t.Fatalf("heading skips %v", items)
	}
}

func TestPageLanguageMustMatchTheDocument(t *testing.T) {
	rows := rowsByCheck(t, `<html lang="en">`)
	items := rows["language_declared"]["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["problem"] != "page_language" {
		t.Fatalf("language items %v", items)
	}
}

func TestUndeclaredLanguageIsAGap(t *testing.T) {
	document := map[string]any{"language": map[string]any{"tag": "en", "source": "default"}, "block_order": []any{}, "nodes": map[string]any{}}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "index.html"), []byte(`<html lang="en">`), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := Structural("../../..", document, nil, directory, true)
	if err != nil {
		t.Fatal(err)
	}
	if row := rows[0].(map[string]any); row["status"] != "gap" || row["items"].([]any)[0].(map[string]any)["problem"] != "undeclared" {
		t.Fatalf("language row %v", row)
	}
}

func TestReportKeepsTheClaimNullAndListsOpenItems(t *testing.T) {
	violation := func(id string, count int64) any { return map[string]any{"id": id, "count": count} }
	axe := map[string]any{"axe": "4.14.0", "tags": []any{}, "themes": map[string]any{
		"light": []any{violation("image-alt", 2)}, "dark": []any{violation("image-alt", 2), violation("color-contrast", 5)}}}
	structural := []any{map[string]any{"check": "table_headers", "criterion": "1.3.1", "status": "gap", "count": int64(3)},
		map[string]any{"check": "heading_levels", "criterion": "2.4.6", "status": "pass", "count": int64(0)}}
	report := reportRecord(t, "measured", "", axe, structural)
	if _, ok := report["claim"]; !ok || report["claim"] != nil || report["schema_version"] != SchemaVersion {
		t.Fatalf("report %v", report)
	}
	items := report["open_items"].([]any)
	if len(items) != 3 {
		t.Fatalf("open items %v", items)
	}
	first := items[0].(map[string]any)
	if first["id"] != "image-alt" || first["count"] != int64(2) || len(first["themes"].([]any)) != 2 {
		t.Errorf("first item %v", first)
	}
	if third := items[2].(map[string]any); third["source"] != "structural" || third["id"] != "table_headers" {
		t.Errorf("structural item %v", third)
	}
	if nodes, failure := Nodes(axe); nodes != 9 || failure != nil {
		t.Errorf("nodes %d, error %v", nodes, failure)
	}
	if unverified := reportRecord(t, "unverified", "no browser", nil, structural); unverified["reason"] != "no browser" || unverified["axe"] != nil {
		t.Errorf("unverified %v", unverified)
	}
}

func TestReportClaimsOnlyWhenEveryCheckPasses(t *testing.T) {
	clean := map[string]any{"axe": "4.14.0", "tags": []any{}, "themes": map[string]any{"light": []any{}, "dark": []any{}}}
	passing := []any{map[string]any{"check": "image_drafts_reviewed", "criterion": "1.1.1", "status": "pass", "count": int64(0)}}
	if claim := reportRecord(t, "measured", "", clean, passing)["claim"]; claim != htmlkit.WCAGClaim {
		t.Errorf("clean export claims %v", claim)
	}
	drafted := []any{map[string]any{"check": "image_drafts_reviewed", "criterion": "1.1.1", "status": "gap", "count": int64(1)}}
	lightOnly := map[string]any{"axe": "4.14.0", "tags": []any{}, "themes": map[string]any{"light": []any{}}}
	for name, report := range map[string]map[string]any{"draft": reportRecord(t, "measured", "", clean, drafted),
		"one theme": reportRecord(t, "measured", "", lightOnly, passing), "unmeasured": reportRecord(t, "unmeasured", "axe failed", nil, passing),
		"no structural checks": reportRecord(t, "measured", "", clean, []any{})} {
		if report["claim"] != nil {
			t.Errorf("%s: claims %v", name, report["claim"])
		}
	}
}

func reportRecord(t *testing.T, status, reason string, axe map[string]any, rows []any) map[string]any {
	t.Helper()
	report, err := Report(status, reason, axe, rows)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func fixtureWalk(t *testing.T, document, sourceMap map[string]any) *walk {
	t.Helper()
	w, err := newWalkFromMap(document, sourceMap)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestGeneratedNavigationLanguage(t *testing.T) {
	const skip = `<body><a class="skip-link" href="#main" lang="en">Skip to main content</a>`
	const header = `<header lang="en">`
	const status = `<p role="status">Notice</p></header>`
	if gaps := bannerItems(skip+header+status, true); len(gaps) != 0 {
		t.Fatalf("English navigation on a translated page: %v", gaps)
	}
	for _, wrong := range []string{
		skip + "<header>" + status,
		skip + `<header lang="en" hidden>` + status,
		`<body><a class="skip-link" href="#wrong" lang="en">Skip</a>` + header + status,
		`<body><a class="skip-link" href="#main" lang="es">Skip</a>` + header + status,
	} {
		if len(bannerItems(wrong, true)) == 0 {
			t.Errorf("accepted malformed navigation %s", wrong)
		}
	}
}

func TestSkipTargetIsTheMainLandmark(t *testing.T) {
	const lead = `<body><a class="skip-link" href="#main">Skip</a><header><p role="status">Notice</p></header>`
	for _, start := range []string{`<main id="main">`, `<main id="main" tabindex="-1">`} {
		if got := rowsByCheck(t, lead+start+"</main></body>")["landmarks"]; got["status"] != "pass" {
			t.Errorf("valid destination %s: %+v", start, got)
		}
	}
	for _, start := range []string{`<main id="other">`, `<main id="main" hidden>`, `<main id="main" tabindex="0">`} {
		if got := rowsByCheck(t, lead+start+"</main></body>")["landmarks"]; got["status"] != "gap" {
			t.Errorf("accepted invalid destination %s: %+v", start, got)
		}
	}
	for _, href := range []string{"", "#other", "elsewhere.html#main"} {
		if len(bannerItems(`<body><a class="skip-link" href="`+href+`">Skip</a><main id="main"></main></body>`, false)) == 0 {
			t.Errorf("accepted a skip link to %q", href)
		}
	}
}
