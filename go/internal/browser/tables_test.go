package browser

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func tableDocument(ids ...string) map[string]any {
	nodes := map[string]any{}
	for _, id := range ids {
		nodes["n-"+id] = map[string]any{"content": []any{map[string]any{"type": "table_grid", "id": id}}}
	}
	return map[string]any{"nodes": nodes}
}

// A parsed document holds its nodes in key order; the page lists its tables in reading order,
// so each is matched to its span by id.
func TestTableSpansAreFoundByIDWhateverTheNodeOrder(t *testing.T) {
	spans, byID := tableSpans(readPaper("../../..", tableDocument("b", "a", "c")))
	if spans != 3 || len(byID) != 3 {
		t.Fatalf("spans %d, by id %d, want 3", spans, len(byID))
	}
	for _, id := range []string{"c", "a", "b"} {
		if byID[id].id != id {
			t.Errorf("span %q not found by its id", id)
		}
	}
}

// A cell the browser sets shorter than its native height is a recorded loss, not a stop.
func TestReportListsShrunkCells(t *testing.T) {
	cells := []shrunkCell{{"a", 143.462, 143.4375}}
	document := decoded(t, `{"nodes":{},"labels":{},"note_order":[],"block_order":[],"unverified_requirements":[{"name":"x"}],"assets":{"status":null}}`).Plain()
	inventory := readDOM(decoded(t, `{"blocks":[],"math":[]}`).Plain())
	v := report(inventory, readPaper("../../..", document), cells)
	cells[0].table = "mutated"
	delete(fetchMap(document, "assets"), "status")
	withoutStatus := report(inventory, readPaper("../../..", document), nil).Record()
	if got := generate(withoutStatus["assets"]); got != `{"count":0}` {
		t.Fatalf("absent asset status: %s", got)
	}
	asMap(fetchList(document, "unverified_requirements")[0])["name"] = false
	v.session = Session{"Chrome", "local", 2}
	first := v.Record()
	asMap(fetchList(first, "unverified_requirements")[0])["name"] = true
	want := `{"assets":{"count":0,"status":null},"blocks":0,"browser":"Chrome","browser_attempts":2,` +
		`"browser_endpoint":"local","browser_sandbox":true,"dom_status":"verified","ferrum":"0.18.0","labels":0,"math":0,"notes":0,"offline":true,` +
		`"qualified":false,"references":0,"rows":0,"scope":"DOM retention and browser rendering only","shrunk_cells":[{"browser_px":143.4375,"native_px":143.462,"table":"a"}],` +
		`"status":"diagnostic","unverified_requirements":[{"name":"x"}]}`
	record := v.Record()
	if got := string(ojson.Marshal(record)); got != want || string(ojson.Marshal(decoded(t, got))) != want || record["blocks"] != int64(0) {
		t.Fatalf("verification record: %s", got)
	}
	if got := generate(unmeasured("timeout").Record()); got != `{"reason":"timeout","status":"unmeasured"}` {
		t.Fatalf("accessibility measurement record: %s", got)
	}
}

func TestPublicVerificationRefusals(t *testing.T) {
	dir := t.TempDir()
	var fatal *Fatal
	if _, _, err := CheckPaper("", dir, nil); !errors.Is(err, os.ErrNotExist) || errors.As(err, &fatal) {
		t.Fatalf("missing HTML: %v", err)
	}
	for _, tc := range []struct {
		doc, message string
		lookup       bool
	}{
		{`{}`, `key not found: "nodes"`, true},
		{`{"nodes":null}`, "expected an object, got <nil>", false},
		{`{"nodes":{},"block_order":[],"assets":{}}`, "Browser check pages do not join into the page: a split book's check needs its frame and at least one part", false},
	} {
		_, _, err := CheckBook("", dir, decoded(t, tc.doc).Plain(), Book{})
		var refusal stagefail.Failure
		if !errors.As(err, &fatal) || !errors.As(err, &refusal) || refusal.Lookup != tc.lookup || err.Error() != tc.message {
			t.Errorf("document %s: %#v", tc.doc, err)
		}
	}
}

func TestValidateTablesRejectsATableTheDocumentDoesNotHold(t *testing.T) {
	inventory := map[string]any{"tables": []any{map[string]any{"id": "zz"}}}
	if got := failure(func() { validateTables(readDOM(inventory), readPaper("../../..", tableDocument("a"))) }); got != "Browser changed native grid markup" {
		t.Errorf("unknown table: %q", got)
	}
}

func TestFallbackSnapshotsCallerAndRendererValues(t *testing.T) {
	number := int64(7)
	nested := []*int64{&number}
	source := map[string]any{"nested": nested}
	f := NewFallback(source, t.TempDir(), "", func(doc map[string]any) string {
		p := doc["nested"].([]*int64)[0]
		if *p != 7 {
			t.Fatalf("render saw %d, want 7", *p)
		}
		*p = 99
		stagefail.LookupFail("formula")
		return ""
	})
	number, source["nested"] = 8, nil
	for range 2 {
		_, err := f.Capture("m")
		var failure stagefail.Failure
		if !errors.As(err, &failure) || !failure.Lookup || err.Error() != `key not found: "formula"` {
			t.Fatalf("capture: %v", err)
		}
	}
}

func TestNonRefusalPanicsPropagate(t *testing.T) {
	for _, value := range []any{errors.New("unexpected error"), &struct{ code int }{17}} {
		t.Run("expired attemptPage", func(t *testing.T) {
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			t.Setenv(stageVariable, "0.001")
			openBrowser := func(Settings) (*connection, error) { return &connection{}, nil }
			defer expectPanicValue(t, value)
			_, _, _ = attemptPage(Settings{}, t.TempDir(), 0, openBrowser, func(browser *connection) int {
				deadline := time.Now().Add(5 * time.Second)
				for browser.stageExpired() == nil {
					if time.Now().After(deadline) {
						t.Fatal("watchdog did not expire")
					}
					time.Sleep(time.Millisecond)
				}
				panic(value)
			})
		})
		t.Run("verification", func(t *testing.T) {
			defer expectPanicValue(t, value)
			var err error
			defer verificationError(&err)
			panic(value)
		})
		t.Run("fallback", func(t *testing.T) {
			f := NewFallback(nil, t.TempDir(), "", func(map[string]any) string { panic(value) })
			defer expectPanicValue(t, value)
			_, _ = f.Capture("m")
		})
	}
}

func expectPanicValue(t *testing.T, want any) {
	t.Helper()
	got := recover()
	if got != want {
		t.Fatalf("recovered %#v, want original panic %#v", got, want)
	}
}

func TestRichTableRequiresExactHeaders(t *testing.T) {
	check := richCheck{headerMap: &htmlkit.TableHeaderMap{Headers: map[string]string{"s": "label-b group-b"}}}
	check.verifyHeaders(readCell(map[string]any{"headers": "label-b group-b"}), "s")
	check.verifyHeaders(readCell(map[string]any{}), "label-b")
	for _, observed := range []map[string]any{{}, {"headers": nil}, {"headers": "label-b group-a"}, {"headers": "label-b"}, {"headers": "group-b label-b"}} {
		msg := failure(func() { check.verifyHeaders(readCell(observed), "s") })
		if !strings.Contains(msg, "header associations for cell s") {
			t.Errorf("accepted wrong headers %v: %s", observed, msg)
		}
	}
}

func TestBrowserMeasuresHeaderTargets(t *testing.T) {
	table := `<table><thead><tr><th id="col" scope="col">Label B</th></tr></thead><tbody><tr><td headers="col">s</td></tr></tbody></table>`
	inventory := script(repositoryRoot(t), "table_inventory.js")
	values := longPage(t, table, inventory, `(document.querySelector('td').setAttribute('headers','other'),`+inventory+`)`)
	for i, want := range []string{"col", "other"} {
		rows := asListVal(asMap(asListVal(values[i])[0])["rows"])
		cell := readCell(asListVal(asMap(rows[1])["cells"])[0])
		if cell.headers.raw != want {
			t.Errorf("headers %v, want %q", cell.headers.raw, want)
		}
	}
}
