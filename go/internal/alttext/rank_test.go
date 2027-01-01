package alttext

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/figdesc"
)

const (
	wrongTrend = `{"issue":"misleading","quote":"rises","reason":"The line falls from 9 to 4.","action":"Correct the direction."}`
	unclear    = `{"issue":"clarity","quote":"this","reason":"Two series could be meant.","action":"Name the series."}`
	adequate   = `{"issue":"adequate","quote":"","reason":"The essential comparison is present.","action":""}`
)

func qualityFixture(t *testing.T, keys ...string) (QualityReview, []*figdesc.Figure, *figdesc.Sidecar) {
	t.Helper()
	q := QualityReview{Product: t.TempDir(), Cache: t.TempDir(), Endpoint: "local", Model: "critic", Limit: 10}
	path := filepath.Join(q.Product, "shown.png")
	if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	sidecar := &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}, Approval: figdesc.Approval{Upload: true}}
	var figures []*figdesc.Figure
	for _, key := range keys {
		figures = append(figures, &figdesc.Figure{File: "shown.png", Key: key, DisplaySHA256: command.FileDigest(path), SHA256: "original", IDs: []string{key}})
		sidecar.Entries[key] = &figdesc.Entry{Key: key, Alt: "See this chart.", Long: "Both series.", Details: "The blue line rises.", Provenance: figdesc.Author}
	}
	return q, figures, sidecar
}

func TestRankPrioritizesReaderImpactWithoutApproving(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "a", "b", "c", "d", "e", "f", "g", "h", "i")
	q.Cache = ""
	delete(sidecar.Entries, "c")
	sidecar.Entries["d"].Decorative = true
	sidecar.Entries["e"].SHA256 = "original#p3"
	sidecar.Entries["f"].Provenance = figdesc.Model
	figs[5].Places = []figdesc.Place{{File: "chapter.tex", Line: 43}}
	before, _ := json.Marshal(sidecar)
	q.Assess = func(prompt, _ string, f *figdesc.Figure) (string, error) {
		if !strings.Contains(prompt, "The blue line rises.") {
			t.Error("omitted details")
		}
		switch f.Key {
		case "a", "b":
			return unclear, nil
		case "f":
			return wrongTrend, nil
		case "g":
			return adequate, nil
		case "h":
			return `{"issue":"uncertain","reason":"Axis labels too small.","quote":"","action":"Check the labels."}`, nil
		case "i":
			return `{"issue":"omission","quote":"","reason":"Missing peak.","action":"Mention the peak."}`, nil
		default:
			t.Fatalf("unexpected upload %s", f.Key)
			return "", nil
		}
	}
	if got := q.Rank(figs, sidecar); got.Requests != 0 || got.Ranked != 2 {
		t.Fatalf("offline %+v", got)
	}
	q.AllowUpload = true
	got := q.Rank(figs, sidecar)
	if got.Requests != 6 || got.Ranked != 6 || got.Failed != 0 {
		t.Fatalf("result %+v", got)
	}
	for i, key := range []string{"c", "f", "e", "i", "a", "b", "h", "g", "d"} {
		row := got.Rows[i]
		if row.Key != key || (i < 6 && row.Rank != i+1) || (i >= 6 && row.Rank != 0) {
			t.Errorf("row %d: %+v", i, row)
		}
	}
	if got.Rows[1].Location != "chapter.tex:43" || got.Rows[1].Provenance != "model" {
		t.Errorf("missing source %+v", got.Rows[1])
	}
	after, _ := json.Marshal(sidecar)
	if string(before) != string(after) {
		t.Fatal("review modified the author's decisions")
	}
}

func TestRankFilterPreservesDocumentPositions(t *testing.T) {
	q, figures, sidecar := qualityFixture(t, "first", "chart", "middle", "chart")
	q.FigureKey, q.AllowUpload = "chart", true
	q.Assess = func(_, _ string, f *figdesc.Figure) (string, error) {
		if f.Key != "chart" {
			t.Errorf("unselected figure sent: %s", f.Key)
		}
		return unclear, nil
	}
	result := q.Rank(figures, sidecar)
	if len(result.Rows) != 2 || result.Rows[0].Position != 2 || result.Rows[1].Position != 4 {
		t.Fatalf("positions changed: %+v", result)
	}
	page := RankingPage(result, figures, q.Product, q.Product, q.Model)
	if !strings.Contains(page, `Only figure <bdi>chart</bdi>`) || !strings.Contains(page, `href="#item-4"`) || strings.Contains(page, `id="item-1"`) {
		t.Errorf("wrong filtered links: %s", page)
	}
}

func TestRankContinuePastFailure(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "missing", "chart", "chart", "other", "chart", "chart")
	delete(sidecar.Entries, "missing")
	for i, f := range figs {
		f.Caption = fmt.Sprint(i + 1)
	}
	var calls []string
	q.Assess = func(_, _ string, f *figdesc.Figure) (string, error) {
		calls = append(calls, f.Caption)
		if f.Caption == "3" {
			return "invalid", nil
		}
		return unclear, nil
	}
	q.AllowUpload, q.Limit, q.FigureKey = true, 2, "chart"
	first := q.Rank(figs, sidecar)
	if first.Failed != 1 || first.NextOccurrence != 5 || first.Requests != 2 {
		t.Fatal(first)
	}
	q.StartAt, q.Limit = first.NextOccurrence, 1
	second := q.Rank(figs, sidecar)
	if second.Cached != 1 || second.Ranked != 2 || second.NextOccurrence != 6 || second.Rows[2].Position != 3 || second.Rows[2].Issue != "pending" {
		t.Fatal(second)
	}
	q.StartAt, q.FigureKey = second.NextOccurrence, ""
	last := q.Rank(figs, sidecar)
	if last.Cached != 2 || last.Ranked != 4 || last.NextOccurrence != 0 || last.Rows[0].Issue != "missing" || len(last.Rows) != 6 {
		t.Fatal(last)
	}
	q.StartAt, q.AllowUpload = 3, false
	offline := q.Rank(figs, sidecar)
	if offline.NextOccurrence != 0 || offline.Cached != 3 || offline.Requests != 0 || strings.Join(calls, ",") != "2,3,5,6" {
		t.Fatal(calls, offline)
	}
}

func TestRankCacheTracksTheActualReview(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "chart")
	q.AllowUpload = true
	q.Assess = func(string, string, *figdesc.Figure) (string, error) { return wrongTrend, nil }
	if got := q.Rank(figs, sidecar); got.Requests != 1 || got.Unsaved != 0 {
		t.Fatal(got)
	}
	q.AllowUpload = false
	if got := q.Rank(figs, sidecar); got.Cached != 1 || got.Requests != 0 || got.Rows[0].Quote != "rises" {
		t.Fatal(got)
	}
	for _, change := range []func(*QualityReview, *figdesc.Figure, *figdesc.Entry){
		func(q *QualityReview, _ *figdesc.Figure, _ *figdesc.Entry) { q.Model = "other" },
		func(q *QualityReview, _ *figdesc.Figure, _ *figdesc.Entry) { q.Endpoint = "other" },
		func(_ *QualityReview, f *figdesc.Figure, _ *figdesc.Entry) { f.Caption = "Another caption" },
		func(_ *QualityReview, f *figdesc.Figure, _ *figdesc.Entry) { f.Context = "Other paragraph" },
		func(_ *QualityReview, f *figdesc.Figure, _ *figdesc.Entry) { f.Turns = 1 },
		func(_ *QualityReview, f *figdesc.Figure, _ *figdesc.Entry) { f.Page = 3 },
		func(_ *QualityReview, f *figdesc.Figure, _ *figdesc.Entry) { f.Box = []float64{0.005, 0, 100, 100} },
		func(_ *QualityReview, _ *figdesc.Figure, e *figdesc.Entry) { e.Details += " Another line rises." },
		func(_ *QualityReview, _ *figdesc.Figure, e *figdesc.Entry) { e.Long = "Reworded." },
		func(_ *QualityReview, _ *figdesc.Figure, e *figdesc.Entry) { e.Alt = "Reworded." },
	} {
		other, f, e := q, *figs[0], *sidecar.Entries["chart"]
		change(&other, &f, &e)
		result := other.Rank([]*figdesc.Figure{&f}, &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{"chart": &e}})
		if result.Rows[0].Issue != "pending" || result.Cached != 0 {
			t.Fatal("stale finding", result)
		}
	}
	if err := os.WriteFile(filepath.Join(q.Product, "shown.png"), []byte("new picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	q.AllowUpload = true
	if got := q.Rank(figs, sidecar); got.Cached+got.Requests != 0 || got.Rows[0].Issue != "unavailable" {
		t.Fatal(got)
	}
}

func TestRankSeparatesRepeatedSourceDescriptions(t *testing.T) {
	doc := figureDocument()
	a, b := span(doc, "p2"), span(doc, "p5")
	b["asset"], b["source"] = a["asset"], a["source"]
	a["alt"], a["alt_provenance"] = "First use", figdesc.Source
	b["alt"], b["alt_provenance"] = "Second use", figdesc.SourceMacro
	figs := figdesc.Occurrences("../../..", doc)
	if len(figs) != 2 || figs[0].Key != "disk" || figs[1].Key != "disk" || figs[0].Caption == figs[1].Caption {
		t.Fatal(figs)
	}
	if grouped := figdesc.Figures("../../..", doc); len(grouped) != 1 || len(grouped[0].IDs) != 2 {
		t.Fatal(grouped)
	}
	q, _, sidecar := qualityFixture(t, "disk")
	entry := sidecar.Entries["disk"]
	entry.Provenance = figdesc.Model
	rows := q.Rank(figs, sidecar).Rows
	if rows[0].Alt != "First use" || rows[1].Alt != "Second use" {
		t.Fatal(rows)
	}
	entry.Provenance = figdesc.Author
	rows = q.Rank(figs, sidecar).Rows
	if rows[0].Alt != "First use" || rows[1].Alt != entry.Alt {
		t.Fatal(rows)
	}
}

func TestRankDoesNotLinkAnotherOccurrenceWithIdenticalWording(t *testing.T) {
	doc := figureDocument()
	a, b := span(doc, "p2"), span(doc, "p5")
	b["asset"], b["source"] = a["asset"], a["source"]
	b["alt"], b["alt_provenance"] = "Map", figdesc.Source
	q, _, sidecar := qualityFixture(t, "disk")
	entry := &figdesc.Entry{Key: "disk", Alt: "Map", Provenance: figdesc.Author}
	sidecar.Entries["disk"] = entry
	occurrences := figdesc.Occurrences("../../..", doc)
	group := figdesc.Figures("../../..", doc)[0]
	target := ReviewID(group, entry)
	rows := q.Rank(occurrences, sidecar).Rows
	if target == "" || rows[0].Alt != rows[1].Alt || rows[0].ReviewID != target || rows[1].ReviewID == target {
		t.Fatalf("ambiguous review link: %+v", rows)
	}
	if rows[1].PlacementID != "" {
		t.Fatal("identical protected source text inherited a link to a shared field")
	}
	for _, change := range []func(*figdesc.Figure){
		func(f *figdesc.Figure) { f.Turns++ },
		func(f *figdesc.Figure) { f.Caption += " revised" },
		func(f *figdesc.Figure) { f.Context += " new reference" },
		func(f *figdesc.Figure) { f.DisplaySHA256 += " new display" },
	} {
		changed := *group
		change(&changed)
		if ReviewID(&changed, entry) == target {
			t.Error("reused approval after a change to the picture or context")
		}
	}
	entry.Provenance, entry.SHA256 = figdesc.Model, "old"
	stale := q.Rank(occurrences[:1], sidecar).Rows[0]
	if stale.Issue != "stale" || stale.Alt != "" || stale.ReviewID != ReviewID(group, entry) {
		t.Fatalf("stale review target: %+v", stale)
	}
	entry.Alt = "Different draft"
	if stale.ReviewID == ReviewID(group, entry) {
		t.Error("changed draft retained a stale review link")
	}
}

func TestRankRefusesUnsupportedFindings(t *testing.T) {
	for _, answer := range []string{wrongTrend + "{}", "good", `{"issue":"adequate","reason":"ok"}`,
		strings.Replace(wrongTrend, "rises", "falls", 1), strings.Replace(wrongTrend, "rises", "", 1),
		strings.Replace(wrongTrend, "misleading", "missing", 1), strings.Replace(wrongTrend, "Correct the direction.", "", 1),
		strings.Replace(wrongTrend, "rises", `rises\u001b`, 1), strings.Replace(adequate, `"quote":""`, `"quote":null`, 1),
		strings.Replace(adequate, "{", `{"issue":"misleading",`, 1), strings.Replace(adequate, "{", `{"rank":1,`, 1)} {
		if _, ok := parseFinding(answer, Priority{Alt: "It rises"}); ok {
			t.Error(answer)
		}
	}
}

func TestRankVisionUsesDisplayAndCapsRequests(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "first", "next", "last")
	q.AllowUpload, q.Limit = true, 2
	sample := image.NewRGBA(image.Rect(0, 0, 2, 1))
	sample.Set(0, 0, color.Black)
	sample.Set(1, 0, color.White)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, sample); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(q.Product, "shown.png")
	if err := os.WriteFile(path, append(encoded.Bytes(), "secret thumbnail"...), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range figs {
		f.Turns = 3
		f.DisplaySHA256 = command.FileDigest(path)
	}
	figs[0].Caption = "See the change"
	figs[1].Context = "Referenced below"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer fake" || !strings.Contains(string(body), base64.StdEncoding.EncodeToString(encoded.Bytes())) ||
			!strings.Contains(string(body), `"model":"critic"`) {
			t.Error("unexpected request")
		}
		if calls == 1 {
			if !strings.Contains(string(body), "See the change") {
				t.Error("no caption")
			}
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
			return
		}
		if !strings.Contains(string(body), "Referenced below") {
			t.Error("no context")
		}
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, wrongTrend)
	}))
	defer server.Close()
	q.Endpoint = server.URL
	q.Assess = VisionReviewer(server.Client(), q.Endpoint, q.Model, "fake")
	result := q.Rank(figs, sidecar)
	if calls != 2 || result.Requests != 2 || result.Failed != 1 || result.Ranked != 1 || result.Rows[0].Key != "next" || result.Rows[2].Issue != "pending" {
		t.Fatal(calls, result)
	}
}

func TestRankWithholdsDeletedDescriptions(t *testing.T) {
	for _, provenance := range []string{figdesc.Author, figdesc.Model, figdesc.Reviewed, figdesc.Sampled} {
		doc := figureDocument()
		imageSpan := span(doc, "p2")
		imageSpan["alt"], imageSpan["alt_provenance"] = "Deleted text", provenance
		f := figdesc.Occurrences("../../..", doc)[0]
		for _, entry := range []*figdesc.Entry{nil, {Alt: "", Key: "disk", Long: "Left over"}} {
			text, _, _ := f.ReviewText(entry)
			if text.Alt != "" || text.Long != "" {
				t.Fatal("stale export exposed withdrawn text", text)
			}
		}
	}
}

func TestRankAndExportApplyPerOccurrence(t *testing.T) {
	for _, source := range []string{"p2", "p5"} {
		doc := figureDocument()
		a, b := span(doc, "p2"), span(doc, "p5")
		b["asset"], b["source"] = a["asset"], a["source"]
		a["alt"], a["alt_provenance"] = "Macro", figdesc.SourceMacro
		b["alt"], b["alt_provenance"] = "Macro", figdesc.SourceMacro
		s := span(doc, source)
		s["alt"], s["alt_provenance"] = "Direct", figdesc.Source
		q, _, sidecar := qualityFixture(t, "disk")
		rows := q.Rank(figdesc.Occurrences("../../..", doc), sidecar).Rows
		summary := figdesc.Apply("../../..", doc, sidecar)
		if summary.Source != 1 || summary.Author != 1 || summary.Applied != 1 || s["alt"] != "Direct" || rows[0].Alt != a["alt"] || rows[1].Alt != b["alt"] {
			t.Fatalf("source on %s: ranked %+v, exported %+v %+v, counts %+v", source, rows, a, b, summary)
		}
	}
}

func TestRankRepeatedFileKeepsOneDraftDiagnostic(t *testing.T) {
	doc := figureDocument()
	a, b := span(doc, "p2"), span(doc, "p5")
	b["asset"], b["source"] = a["asset"], a["source"]
	_, _, sidecar := qualityFixture(t, "disk")
	sidecar.Entries["disk"].Provenance = figdesc.Model
	got := figdesc.Apply("../../..", doc, sidecar)
	if got.Applied != 2 || len(got.Drafts) != 1 || got.Drafts[0] != "disk" {
		t.Fatal(got)
	}
}

func TestRankingPageHasDistinctTargetsAndEscapesReviewText(t *testing.T) {
	q, figures, sidecar := qualityFixture(t, "plot#1", "plot#1")
	q.Limit, q.AllowUpload = 1, true
	figures[0].Caption = "Later trend."
	figures[1].Caption = "Earlier trend."
	q.Assess = func(_, _ string, _ *figdesc.Figure) (string, error) {
		return strings.Replace(wrongTrend, "Correct the direction.", "<script>bad()</script>", 1), nil
	}
	result := q.Rank(figures, sidecar)
	page := RankingPage(result, figures, q.Product, q.Product, "a & b")
	for _, text := range []string{`id="priority-1" href="#item-1"`, `href="#priority-1">Back to priority list · item 1</a>`, `id="item-1" tabindex="-1"`, `id="item-2" tabindex="-1"`,
		`--start-at 2`, `href="#other"`, `href="#priorities"`, `src="shown.png"`, `&lt;script&gt;bad()&lt;/script&gt;`,
		"Earlier trend.", "Later trend.", "The blue line rises.", "a &amp; b", "Found in Details"} {
		if !strings.Contains(page, text) {
			t.Errorf("missing %q", text)
		}
	}
	if strings.Contains(page, "<script") || strings.Count(page, `id="item-1"`) != 1 {
		t.Error("unsafe or ambiguous page")
	}
	if err := os.WriteFile(filepath.Join(q.Product, "shown.png"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(RankingPage(result, figures, q.Product, q.Product, ""), "<img") {
		t.Fatal("changed file shown")
	}
}

func TestVisiblePixelsOnlyOnBothVisionPaths(t *testing.T) {
	// The optional external inspector may be missing. Neither path may
	// depend on it to remove hidden RGB values, alpha or file metadata.
	t.Setenv("PATH", t.TempDir())
	picture := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 255})
	picture.SetNRGBA(1, 0, color.NRGBA{A: 255})
	picture.SetNRGBA(2, 0, color.NRGBA{B: 255, A: 128})
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "chart.png")
	if err := os.WriteFile(path, append(data.Bytes(), "private text"...), 0o600); err != nil {
		t.Fatal(err)
	}
	figure := &figdesc.Figure{DisplaySHA256: command.FileDigest(path)}
	for name, prepare := range map[string]func() ([]any, error){
		"rank":     func() ([]any, error) { return reviewContent("review", path, figure) },
		"describe": func() ([]any, error) { return buildMessageContent("describe", path, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			parts, err := prepare()
			if err != nil {
				t.Fatal(err)
			}
			url := parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
			if err != nil || bytes.Contains(raw, []byte("private text")) {
				t.Errorf("invalid PNG or private metadata in upload: %v", err)
			}
			got, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range []color.NRGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {127, 127, 255, 255}} {
				if c := color.NRGBAModel.Convert(got.At(i, 0)); c != want {
					t.Errorf("pixel %d = %v, want %v", i, c, want)
				}
			}
		})
	}
}

func TestRankAssessesRepeatedPanelsSeparately(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "disk", "disk")
	for i, f := range figs {
		f.IDs = []string{fmt.Sprintf("picture-%d", i)}
		f.Caption = "Measurement before and after."
		f.Panel = figdesc.Panel{InFigure: true, Count: 2, Index: i + 1, RowSize: 2, Column: i + 1}
	}
	figs[0].Panel.Subcaption = "(a) Before"
	figs[1].Panel.RowText = "After treatment"
	q.AllowUpload = true
	q.Assess = func(prompt, _ string, f *figdesc.Figure) (string, error) {
		if f.Panel.Index == 1 {
			if !strings.Contains(prompt, "(a) Before") {
				t.Error("first subcaption missing")
			}
			return adequate, nil
		}
		if !strings.Contains(prompt, "After treatment") {
			t.Error("second row context missing")
		}
		return wrongTrend, nil
	}
	result := q.Rank(figs, sidecar)
	if result.Requests != 2 || result.Ranked != 1 || result.Rows[0].Position != 2 {
		t.Errorf("panel assessments conflated: %+v", result)
	}
	group := figdesc.GroupFigures(figs)[0]
	entry := sidecar.Entries["disk"]
	link := result.Rows[0].PlacementID
	if link == "" || link != ReviewID(group, entry)+":"+ReviewID(figs[1], entry) || link != PlacementIDs(group, entry)[1] {
		t.Errorf("second panel has no exact shared target: %+v", result.Rows[0])
	}
	page := RankingPage(result, figs, q.Product, q.Product, q.Model)
	for _, want := range []string{"Picture 1 of 2 in reading order", "(a) Before", "Picture 2 of 2 in reading order", "Group text · After treatment"} {
		if !strings.Contains(page, want) {
			t.Errorf("report missing %q", want)
		}
	}
	q.AllowUpload = false
	if offline := q.Rank(figs, sidecar); offline.Cached != 2 {
		t.Errorf("expected two cached assessments: %+v", offline)
	}
	before := ReviewID(figs[0], sidecar.Entries["disk"])
	figs[0].Panel.Subcaption = "(a) A later date"
	after := q.Rank(figs, sidecar)
	if link == after.Rows[0].PlacementID {
		t.Error("link survived a change to the first panel")
	}
	if before == ReviewID(figs[0], sidecar.Entries["disk"]) || after.Cached != 1 || after.Rows[1].Issue != "pending" {
		t.Errorf("changed panel retained a stale decision or verdict: %+v", after)
	}
}

func TestRankDoesNotLinkAMismatchedPlacement(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "disk", "disk")
	figs[1].IDs = []string{"other"}
	entry := sidecar.Entries["disk"]
	entry.Provenance, entry.SHA256, entry.View = figdesc.Model, "original", "whole"
	figs[1].Page = 2
	row := q.Rank(figs, sidecar).Rows[0]
	if row.Position != 2 || row.Issue != "stale" || row.PlacementID != "" || row.Action != sourceCorrection {
		t.Fatalf("wrong page offered the shared form: %+v", row)
	}
	group := figdesc.GroupFigures(figs)[0]
	var outcome Outcome
	if !(&Drafter{}).preexisting(group, nil, &outcome) || len(outcome.Failed) != 1 {
		t.Fatalf("would request a draft that could not be approved: %+v", outcome)
	}
	if page := ReviewPage([]*figdesc.Figure{group}, &figdesc.Sidecar{}); strings.Contains(page, "<fieldset") || !strings.Contains(page, sourceCorrection) {
		t.Fatal("mixed views offered a single decision for a new description")
	}
	if !strings.Contains(PlacementDescriptions(group, entry)[1], "Check this use separately") {
		t.Fatal("assumed that a withheld draft was shared")
	}
	figs[1].Page, figs[1].Turns = 1, 1
	if PlacementIDs(figdesc.GroupFigures(figs)[0], entry)[1] != "" {
		t.Fatal("rotated picture linked to a different view")
	}
	entry.Provenance, entry.SHA256 = figdesc.Reviewed, "earlier"
	if page := ReviewPage(figdesc.GroupFigures(figs), sidecar); !strings.Contains(page, sourceCorrection) {
		t.Fatal("missing correction for a stale repeated picture")
	}
}

func TestRankAndReviewAgreeOnOverrides(t *testing.T) {
	doc := figureDocument()
	picture := span(doc, "p2")
	picture["alt"], picture["alt_provenance"] = "Original", figdesc.SourceMacro
	q, _, sidecar := qualityFixture(t, "disk")
	entry := sidecar.Entries["disk"]
	entry.Alt = "Correction"
	for _, tc := range []struct {
		source, provenance, hash, want, class string
		edit                                  bool
	}{
		{figdesc.SourceMacro, figdesc.Author, "", "Correction", "done", true},
		{figdesc.SourceMacro, figdesc.Reviewed, "", "Correction", "done", true},
		{figdesc.SourceMacro, figdesc.Reviewed, "earlier", "Correction", "stale", false},
		{figdesc.Inferred, figdesc.Author, "", "Correction", "done", true},
		{figdesc.SourceMacro, figdesc.Model, "", "Original", "done", false},
		{figdesc.SourceMacro, figdesc.Sampled, "", "Original", "done", false},
		{figdesc.Source, figdesc.Author, "", "Original", "done", false},
	} {
		picture["alt_provenance"] = tc.source
		figs := figdesc.Occurrences("../../..", doc)[:1]
		entry.Provenance, entry.SHA256 = tc.provenance, tc.hash
		row := q.Rank(figs, sidecar).Rows[0]
		state := States(figs, sidecar)[0]
		got := shown(figs[0], state)
		if row.Alt != tc.want || got.Alt != tc.want || state.Class != tc.class || editable(figs[0], state) != tc.edit {
			t.Errorf("%+v: rank=%q form=%q status=%q editable=%v", tc, row.Alt, got.Alt, state.Class, editable(figs[0], state))
		}
	}
}

func TestQuoteLocationUsesExactDescriptionFieldsOnly(t *testing.T) {
	r := Priority{Alt: "Blue line", Long: "The blue line falls.", Details: "The blue line falls.", Caption: "Other"}
	for quote, want := range map[string]string{
		"": "", "Other": "", "Blue": "Alternative text", "blue": "Short description, Details",
		"line": "Alternative text, Short description, Details", "line The": "",
	} {
		r.Quote = quote
		if got := r.QuoteLocation(); got != want {
			t.Errorf("%q: %q, want %q", quote, got, want)
		}
	}
}

func TestInferredDecorationNeedsNoReviewOrDraft(t *testing.T) {
	doc := figureDocument()
	picture := span(doc, "p2")
	picture["decorative"], picture["alt_provenance"] = true, figdesc.Inferred
	figs := figdesc.Occurrences("../../..", doc)
	q, _, sidecar := qualityFixture(t)
	q.AllowUpload, q.FigureKey = true, "disk"
	got := q.Rank(figs, sidecar)
	state := States(figs, sidecar)[0]
	if got.Rows[0].Issue != "decorative" || got.Requests != 0 || state.Class != "done" ||
		!strings.Contains(state.Label, "decorative") || editable(figs[0], state) {
		t.Errorf("rank and review disagree: %+v %+v", got, state)
	}
	var drafter Drafter
	if !drafter.preexisting(figs[0], nil, &Outcome{}) {
		t.Error("inferred ornament would be uploaded for a draft")
	}
	other := *figs[1]
	other.File, other.Key = figs[0].File, figs[0].Key
	group := figdesc.GroupFigures([]*figdesc.Figure{figs[0], &other})[0]
	if group.DecisionUse() != &other {
		t.Error("ornament hides a later missing description")
	}
	sidecar.Entries["disk"] = &figdesc.Entry{Key: "disk", Alt: "A warning", Provenance: figdesc.Author}
	state = States(figs, sidecar)[0]
	if !editable(figs[0], state) || shown(figs[0], state).Alt != "A warning" || q.Rank(figs, sidecar).Rows[0].Alt != "A warning" {
		t.Errorf("inference suppressed an author correction: %+v", state)
	}
}

func TestRankIndexSeparatesUnassessedPictures(t *testing.T) {
	q, pictures, _ := qualityFixture(t, "waiting", "gone", "error", "uncertain", "checked", "ornament")
	result := Ranking{Unsaved: 1}
	for i, issue := range []string{"pending", "unavailable", "failed", "uncertain", "adequate", "decorative"} {
		result.Rows = append(result.Rows, Priority{Position: i + 1, Key: pictures[i].Key, Finding: Finding{Issue: issue}})
	}
	page := RankingPage(result, pictures, q.Product, q.Product, q.Model)
	for _, fragment := range []string{"Without a conclusive assessment (4)", "Results missing from the local cache · 1",
		`id="check-1" href="#item-1"`, `href="#check-1"`, `id="check-4" href="#item-4"`, `href="#check-4"`} {
		if !strings.Contains(page, fragment) {
			t.Errorf("missing %q", fragment)
		}
	}
	if strings.Count(page, `id="check-`) != 4 || strings.Contains(page, "check-5") || strings.Contains(page, "check-6") {
		t.Error("an adequate or decorative picture was listed for assessment")
	}
	result.Rows = result.Rows[4:]
	result.Unsaved = 0
	page = RankingPage(result, pictures, q.Product, q.Product, q.Model)
	if strings.Contains(page, "<summary") || strings.Contains(page, "missing from the local cache") || strings.Contains(page, "Unassessed figures") {
		t.Error("spurious cache failure or assessment request")
	}
}

func TestRankAdequateDraftStillNeedsApproval(t *testing.T) {
	q, figures, sidecar := qualityFixture(t, "draft", "reviewed", "draft", "obsolete")
	sidecar.Entries["draft"].Provenance = figdesc.Model
	sidecar.Entries["reviewed"].Provenance = figdesc.Reviewed
	sidecar.Entries["obsolete"].Provenance = figdesc.Model
	sidecar.Entries["obsolete"].SHA256 = "old#p2"
	q.AllowUpload = true
	q.Assess = func(string, string, *figdesc.Figure) (string, error) { return adequate, nil }
	result := q.Rank(figures, sidecar)
	page := RankingPage(result, figures, q.Product, q.Product, q.Model)
	if result.Ranked != 1 || result.Unassessed() != 0 || !strings.Contains(page, "Occurrences using an unapproved draft · 2") {
		t.Error("draft status must stay separate from the assessment and stale text")
	}
	for _, id := range []string{"1", "3"} {
		for _, part := range []string{"id=\"draft-" + id + "\"", "href=\"#draft-" + id + "\"", "occurrence " + id + " · adequate · unapproved draft"} {
			if !strings.Contains(page, part) {
				t.Errorf("missing %q", part)
			}
		}
	}
	if strings.Contains(page, "draft-2") || strings.Contains(page, "draft-4") {
		t.Error("listed reviewed or withheld text as an active draft")
	}
}

func TestPartialDescriptionStaysLocalAndChecksTheSavedView(t *testing.T) {
	q, figures, sidecar := qualityFixture(t, "plot")
	entry := sidecar.Entries["plot"]
	entry.Alt = ""
	q.AllowUpload = true
	q.Assess = func(string, string, *figdesc.Figure) (string, error) {
		t.Fatal("sent incomplete text")
		return "", nil
	}
	for _, hash := range []string{"", "original", "old"} {
		entry.SHA256, entry.View = hash, "whole"
		row := q.Rank(figures, sidecar).Rows[0]
		state := States(figures, sidecar)[0]
		page := ReviewPage(figures, sidecar)
		if hash == "old" {
			if row.Issue != "stale" || !strings.Contains(row.Action, "alt set") || state.Class != "stale" ||
				editable(figures[0], state) || !strings.Contains(page, "alt set plot --alt") {
				t.Errorf("obsolete partial text: %+v %+v", row, state)
			}
		} else if row.Issue != "missing" || !editable(figures[0], state) || !strings.Contains(page, entry.Details) {
			t.Errorf("cannot complete partial entry: %+v %+v", row, state)
		}
	}
}

func TestRankedPlacementShowsCurrentReading(t *testing.T) {
	doc := figureDocument()
	a, b := span(doc, "p2"), span(doc, "p5")
	b["asset"], b["source"] = a["asset"], a["source"]
	q, _, sidecar := qualityFixture(t, "disk")
	entry := sidecar.Entries["disk"]
	entry.Alt = "The line rises."
	for _, tc := range []struct {
		source, provenance string
		override           bool
	}{
		{figdesc.SourceMacro, figdesc.Author, true},
		{figdesc.Inferred, figdesc.Reviewed, true},
		{figdesc.SourceMacro, figdesc.Model, false},
		{figdesc.Source, figdesc.Author, false},
	} {
		b["alt"], b["alt_provenance"] = "The line falls.", tc.source
		entry.Provenance = tc.provenance
		figs := figdesc.Occurrences("../../..", doc)
		group := figdesc.GroupFigures(figs)[0]
		ranked := q.Rank(figs, sidecar)
		page := renderReview([]*figdesc.Figure{group}, States([]*figdesc.Figure{group}, sidecar), &ranked, "")
		_, uses, _ := strings.Cut(page, "Check all 2 uses")
		list, _, _ := strings.Cut(uses, "</ol>")
		if strings.Contains(list, "The line falls.") == tc.override || strings.Contains(list, "id=\"placement-2\"") != tc.override ||
			(tc.override && strings.Count(list, "The line rises.") != 2) {
			t.Errorf("placement disagrees with active text for %+v: %s", tc, list)
		}
	}
}

func TestRankRejectsInterruptedReview(t *testing.T) {
	for _, fields := range []string{
		`"finish_reason":"content_filter"`, `"finish_reason":"tool_calls"`, `"finish_reason":"error"`,
		`"finish_reason":"stop"`, `"finish_reason":"length"`,
	} {
		q, figs, sidecar := qualityFixture(t, "plot")
		q.AllowUpload = true
		q.Assess = func(string, string, *figdesc.Figure) (string, error) {
			refusal := ""
			if strings.Contains(fields, "stop") {
				refusal = "request declined"
			}
			body := fmt.Sprintf(`{"choices":[{%s,"message":{"refusal":%q,"content":%q}}]}`, fields, refusal, adequate)
			return parseCompletionAnswer([]byte(body), 1000)
		}
		got := q.Rank(figs, sidecar)
		if got.Failed != 1 || got.Ranked != 0 || got.Rows[0].Issue != "failed" {
			t.Errorf("accepted %s: %+v", fields, got)
		}
		q.AllowUpload = false
		if offline := q.Rank(figs, sidecar); offline.Cached != 0 || offline.Rows[0].Issue != "pending" {
			t.Errorf("reused interrupted review %s", fields)
		}
	}
}

func TestRankEvidenceNeedsVisibleText(t *testing.T) {
	row := Priority{Alt: "It rises\u200b"}
	for _, answer := range []string{
		strings.Replace(wrongTrend, "Correct the direction.", "\u200b", 1),
		strings.Replace(wrongTrend, "rises", "\u200b", 1),
		strings.Replace(adequate, "The essential comparison is present.", "\u2066\u2069", 1),
	} {
		if _, ok := parseFinding(answer, row); ok {
			t.Errorf("accepted invisible evidence: %q", answer)
		}
	}
	if _, ok := parseFinding(strings.Replace(wrongTrend, "Correct the direction.", "می\u200cرود", 1), row); !ok {
		t.Error("rejected a word with a join control")
	}
}

func TestStaleDecisionNeedsFreshAuthorChoice(t *testing.T) {
	q, figs, _ := qualityFixture(t, "plot")
	q.AllowUpload = true
	q.Assess = func(string, string, *figdesc.Figure) (string, error) {
		t.Fatal("sent a stale entry for review")
		return "", nil
	}
	for _, tc := range []struct{ fields, impact string }{
		{`decorative = true`, "decorative"},
		{`provenance = "sampled"`, "sampled"},
	} {
		sidecar, err := figdesc.Parse("[figs.plot]\nsha256 = \"old\"\nalt = \"Old text\"\n" + tc.fields + "\n")
		if err != nil {
			t.Fatal(err)
		}
		row := q.Rank(figs, sidecar).Rows[0]
		if row.Issue != "stale" || !strings.Contains(row.Reason, tc.impact) || !strings.Contains(row.Action, "[figs.plot]") {
			t.Errorf("no replacement guidance for %s: %+v", tc.fields, row)
		}
		page, _ := ProductReviewPage(figs, sidecar, q.Product, q.Product)
		if !strings.Contains(page, "Replace the entire") || strings.Contains(page, "relatex alt set</code>") ||
			strings.Contains(page, "--confirm-view") {
			t.Errorf("impossible repair offered for %s", tc.fields)
		}
	}
}

func TestRankRechecksCachedEvidenceOffline(t *testing.T) {
	q, figs, sidecar := qualityFixture(t, "plot")
	q.AllowUpload = true
	q.Assess = func(string, string, *figdesc.Figure) (string, error) { return wrongTrend, nil }
	if result := q.Rank(figs, sidecar); result.Ranked != 1 || result.Unsaved != 0 {
		t.Fatal(result)
	}
	files, err := filepath.Glob(filepath.Join(q.Cache, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("cache files %v, error %v", files, err)
	}
	invalid := strings.Replace(wrongTrend, "Correct the direction.", "\u200b", 1)
	if err := os.WriteFile(files[0], []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	q.AllowUpload = false
	if got := q.Rank(figs, sidecar); got.Cached+got.Ranked+got.Requests != 0 || got.Rows[0].Issue != "pending" {
		t.Errorf("reused a cached finding with no readable action: %+v", got)
	}
}

func TestRankMissingBeforeReviewingInvisibleText(t *testing.T) {
	q, figs, side := qualityFixture(t, "blank", "decor", "real")
	q.AllowUpload = true
	side.Entries["blank"].Alt = "\u200b\u200f"
	side.Entries["decor"].Alt = "\u2060"
	side.Entries["decor"].Decorative = true
	side.Entries["real"].Alt = "می\u200cرود"
	q.Assess = func(_, _ string, f *figdesc.Figure) (string, error) {
		if f.Key != "real" {
			t.Errorf("sent %q for review", f.Key)
		}
		return adequate, nil
	}
	got := q.Rank(figs, side)
	if got.Requests != 1 || got.Ranked != 1 || got.Rows[0].Issue != "missing" || got.Rows[2].Issue != "decorative" {
		t.Errorf("ranked %d, requests %d, first %s", got.Ranked, got.Requests, got.Rows[0].Issue)
	}
}
