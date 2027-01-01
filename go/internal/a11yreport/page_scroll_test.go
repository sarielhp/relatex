package a11yreport

import (
	"strings"
	"testing"
)

func TestPageTablesAreLabelledScrollRegions(t *testing.T) {
	withItems := Page(Inputs{Document: reportDocument(), Web: openWeb()})
	assertScrollableTableRegions(t, withItems, 3)
	for _, want := range []string{"overflow-x:auto", ".table-scroll:focus-visible", "main{overflow-wrap:anywhere}"} {
		if !strings.Contains(withItems, want) {
			t.Fatalf("page style is missing %q", want)
		}
	}

	withoutItems := Page(Inputs{Document: reportDocument()})
	assertScrollableTableRegions(t, withoutItems, 2)
	if strings.Contains(withoutItems, `aria-labelledby="open-items-heading"`) {
		t.Fatal("page has a focusable open-items region when there are no open items")
	}
	if !strings.Contains(withoutItems, `id="open-items-heading"`) {
		t.Fatal("open-items heading lost its id")
	}
	if !strings.Contains(withoutItems, "<p>None.</p>") {
		t.Fatal("page should say there are no open items")
	}
}

func assertScrollableTableRegions(t *testing.T, doc string, wantTables int) {
	t.Helper()
	if got := strings.Count(doc, "<table"); got != wantTables {
		t.Fatalf("got %d tables, want %d", got, wantTables)
	}

	seen := map[string]bool{}
	regions := 0
	for offset := 0; ; {
		rel := strings.Index(doc[offset:], `class="table-scroll"`)
		if rel < 0 {
			break
		}
		attrPos := offset + rel
		start := strings.LastIndex(doc[:attrPos], "<div")
		if start < 0 {
			t.Fatalf("table-scroll class is not on a div near offset %d", attrPos)
		}
		endRel := strings.IndexByte(doc[start:], '>')
		if endRel < 0 {
			t.Fatalf("unterminated div at offset %d", start)
		}
		end := start + endRel
		openTag := doc[start : end+1]
		if !strings.Contains(openTag, `role="region"`) {
			t.Fatalf("table wrapper is not a region: %s", openTag)
		}
		if !strings.Contains(openTag, `tabindex="0"`) {
			t.Fatalf("table wrapper is not keyboard focusable: %s", openTag)
		}
		label := scrollRegionAttr(openTag, "aria-labelledby")
		if label == "" {
			t.Fatalf("table wrapper has no aria-labelledby: %s", openTag)
		}
		if seen[label] {
			t.Fatalf("aria-labelledby %q is reused", label)
		}
		seen[label] = true
		if strings.Count(doc, `id="`+label+`"`) != 1 {
			t.Fatalf("aria-labelledby %q does not match exactly one id", label)
		}
		if !strings.Contains(doc, `<h2 id="`+label+`">`) {
			t.Fatalf("aria-labelledby %q does not point to an h2", label)
		}

		bodyStart := end + 1
		bodyEndRel := strings.Index(doc[bodyStart:], "</div>")
		if bodyEndRel < 0 {
			t.Fatalf("unclosed table wrapper for %q", label)
		}
		bodyEnd := bodyStart + bodyEndRel
		region := doc[bodyStart:bodyEnd]
		if strings.Count(region, "<table") != 1 || strings.Count(region, "</table>") != 1 {
			t.Fatalf("region %q must contain exactly one complete table", label)
		}
		if strings.Index(region, "<table") > strings.Index(region, "</table>") {
			t.Fatalf("region %q table is not well ordered", label)
		}
		regions++
		offset = bodyEnd + len("</div>")
	}
	if regions != wantTables {
		t.Fatalf("got %d table regions, want %d", regions, wantTables)
	}
}

func scrollRegionAttr(tag, name string) string {
	prefix := name + `="`
	i := strings.Index(tag, prefix)
	if i < 0 {
		return ""
	}
	rest := tag[i+len(prefix):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return ""
	}
	return rest[:j]
}
