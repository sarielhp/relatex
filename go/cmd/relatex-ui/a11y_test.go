package main

import (
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

func fakeRelatex(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "relatex")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func doA11yReq(a *app, method, path, body string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("X-Relatex-Token", a.token)
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	return rec
}

func waitPhase(t *testing.T, a *app, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for a.phase() != want {
		if time.Now().After(deadline) {
			t.Fatalf("phase = %q, want %q", a.phase(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitNotRunning(t *testing.T, r *cmdRunner) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if running, _ := r.status(); !running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("runner still running")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestImagePages(t *testing.T) {
	html := `<img id="early" src="e.svg">
<hr id="page-1" role="doc-pagebreak">
<img src="a.svg" id="fig-a" alt="A">
<hr id="page-99">
<img id="fig-b" src="b.svg">
<hr role="doc-pagebreak" class="x" id="page-3-2">
<img alt="C" src="c.svg" id="fig-c"><svg id="tikz-1" data-kind="image" viewBox="0 0 1 1"><svg height="7" id="inner"></svg></svg>
<hr id="page-10" role="doc-pagebreak">
<img src="d.svg" id="fig-d">`
	path := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	pages := imagePages(path)
	want := map[string]int{"early": 1, "fig-a": 1, "fig-b": 1, "fig-c": 3, "tikz-1": 3, "fig-d": 10}
	if len(pages) != len(want) {
		t.Fatalf("pages = %v, want %v", pages, want)
	}
	for id, page := range want {
		if pages[id] != page {
			t.Fatalf("page of %s = %d, want %d (%v)", id, pages[id], page, pages)
		}
	}
	if missing := imagePages(filepath.Join(t.TempDir(), "absent.html")); len(missing) != 0 {
		t.Fatalf("missing file pages = %v, want empty", missing)
	}
}

func TestTOMLBasicStringEscapes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", `"plain"`},
		{`say "hi"`, `"say \"hi\""`},
		{`back\slash`, `"back\\slash"`},
		{"line1\nline2", `"line1\nline2"`},
		{"a\tb\rc\bd\fe", `"a\tb\rc\bd\fe"`},
		{"café ☃", `"café ☃"`},
		{"\x01\x7f", `"\u0001\u007F"`},
	}
	for _, tc := range cases {
		if got := tomlBasicString(tc.in); got != tc.want {
			t.Fatalf("tomlBasicString(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestReviewFileRoundTrip(t *testing.T) {
	figure := a11ySaveFigure{
		Key: "plot-1", Alt: "A \"rising\" curve\nsecond line", Long: "Short\tlong",
		Details: "Détails ☃ \\ end", ShownAlt: "shown alt", SHA256: "deadbeef", ReviewID: "reviewed-view", Approve: true,
	}
	content := renderReviewFile([]a11ySaveFigure{figure}, "2026-12-10")
	for _, want := range []string{"[review]", `saved = "2026-12-10"`, `[figs."plot-1"]`} {
		if !strings.Contains(content, want) {
			t.Fatalf("review file lacks %q:\n%s", want, content)
		}
	}
	path := filepath.Join(t.TempDir(), "alt-review.toml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	decisions, err := figdesc.ReadReview(path)
	if err != nil {
		t.Fatal(err)
	}
	want := figdesc.Decision{Key: "plot-1", Alt: figure.Alt, Long: figure.Long, Details: figure.Details,
		Shown: "shown alt", SHA256: "deadbeef", ReviewID: "reviewed-view"}
	if len(decisions) != 1 || decisions[0] != want {
		t.Fatalf("decisions = %+v, want %+v", decisions, want)
	}
}

func TestA11ySaveWritesOnlyApproved(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "echo \"run $@\"\nexit 0")
	body := `{"figures":[
		{"key":"fig1","alt":"One \"quoted\" alt","long":"L1","details":"","shown_alt":"old","shown_long":"","shown_details":"","sha256":"sha1","approve":true},
		{"key":"fig2","alt":"Two","shown_alt":"","sha256":"sha2","approve":false}]}`
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/save", body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("save status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	waitPhase(t, a, "done")
	path := filepath.Join(a.paperDir, "relatex", "alt-review.toml")
	decisions, err := figdesc.ReadReview(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 1 || decisions[0].Key != "fig1" || decisions[0].Alt != `One "quoted" alt` || decisions[0].SHA256 != "sha1" {
		t.Fatalf("decisions = %+v", decisions)
	}
}

func TestA11ySaveStopsBeforeCertifyingARefusedReview(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, `case " $* " in
	*" --strict "*) echo "Review changed. Check figure a." ; exit 1 ;;
	esac
	echo unexpected > certified`)
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/save", `{"figures":[{"key":"a","alt":"A map.","approve":true}]}`)
	if rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body.String())
	}
	waitNotRunning(t, a.runner)
	if a.phase() != "failed" {
		t.Fatalf("expected import failure, got %s", a.phase())
	}
	if _, err := os.Stat(filepath.Join(a.paperDir, "certified")); !os.IsNotExist(err) {
		t.Fatalf("ran certification despite refusal: %v", err)
	}
}

// Decisions that no other file has are kept when a new review is saved over them; those already taken in are not (code review 25).
func TestSavingAReviewKeepsEarlierDecisions(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "exit 1")
	path := filepath.Join(a.paperDir, "relatex", "alt-review.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	earlier := "[review]\n[figs.plot]\nalt = \"A map.\"\n"
	if err := os.WriteFile(path, []byte(earlier), 0o644); err != nil {
		t.Fatal(err)
	}
	save := func(body string) {
		t.Helper()
		if rec := doA11yReq(a, http.MethodPost, "/api/a11y/save", body); rec.Code != http.StatusAccepted {
			t.Fatal(rec.Body.String())
		}
		waitNotRunning(t, a.runner)
	}
	kept := func() []string {
		found, err := filepath.Glob(filepath.Join(filepath.Dir(path), "alt-review-earlier-*.toml"))
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	save(`{"figures":[]}`)
	files := kept()
	if len(files) != 1 {
		t.Fatalf("kept %v", files)
	}
	if data, err := os.ReadFile(files[0]); err != nil || string(data) != earlier {
		t.Fatalf("kept %q, %v", data, err)
	}
	figure := `{"figures":[{"key":"plot","alt":"A map.","approve":true}]}`
	save(figure)
	save(figure)
	if files := kept(); len(files) != 1 {
		t.Errorf("a review without anything new was kept: %v", files)
	}
	if err := os.WriteFile(filepath.Join(a.paperDir, "relatex", "alt.toml"), []byte("[figs.plot]\nalt = \"A map.\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	save(`{"figures":[]}`)
	if files := kept(); len(files) != 1 {
		t.Errorf("a review whose decisions were taken in was kept: %v", files)
	}
}

// A line longer than any buffer is shown in pieces and the command ends (code review 25).
func TestAVeryLongLineOfOutputDoesNotStopTheRunner(t *testing.T) {
	r := newCmdRunner()
	ended := make(chan int, 1)
	go func() {
		lines, _ := r.execOne(context.Background(), t.TempDir(), "sh", []string{"-c", "head -c 3000000 /dev/zero | tr '\\0' x; echo; echo end"})
		ended <- len(lines)
	}()
	select {
	case count := <-ended:
		if count < 2 {
			t.Errorf("%d lines", count)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the command never ended")
	}
}

func TestA11ySaveRejectsBadKey(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "exit 0")
	body := `{"figures":[{"key":"../bad","alt":"x","approve":true}]}`
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/save", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad key status = %d, want 400", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(a.paperDir, "relatex", "alt-review.toml")); !os.IsNotExist(err) {
		t.Fatalf("review file written despite bad key (err=%v)", err)
	}
	if running, _ := a.runner.status(); running {
		t.Fatal("chain started despite bad key")
	}
}

func TestA11ySaveBusyIs409(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "echo started\nsleep 3\nexit 0")
	if _, err := a.runner.start(context.Background(), a.paperDir, a.relatexBin, []string{"slow"}); err != nil {
		t.Fatal(err)
	}
	defer a.runner.cancel()
	body := `{"figures":[{"key":"fig1","alt":"x","approve":true}]}`
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/save", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("busy save status = %d, want 409", rec.Code)
	}
	a.runner.cancel()
	waitNotRunning(t, a.runner)
}

func chainDone(t *testing.T, r *cmdRunner, fake string, steps []chainStep) bool {
	t.Helper()
	done := make(chan bool, 1)
	if err := r.startChain(context.Background(), t.TempDir(), fake, steps, func(ok bool) { done <- ok }); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-done:
		return ok
	case <-time.After(5 * time.Second):
		t.Fatal("chain did not finish")
		return false
	}
}

func TestChainSoftFailureContinues(t *testing.T) {
	fake := fakeRelatex(t, "echo \"run $@\"\ncase \"$*\" in *FAILME*) exit 3;; esac\nexit 0")
	r := newCmdRunner()
	steps := []chainStep{
		{Name: "one", Args: []string{"one"}},
		{Name: "two", Args: []string{"FAILME"}, Soft: true},
		{Name: "three", Args: []string{"three"}},
	}
	if !chainDone(t, r, fake, steps) {
		t.Fatal("done(false) for chain with only a soft failure")
	}
	outcomes, current := r.chainSnapshot()
	if current != "" || len(outcomes) != 3 {
		t.Fatalf("outcomes=%+v current=%q", outcomes, current)
	}
	if !outcomes[0].OK || outcomes[1].OK || outcomes[1].Error == "" || !outcomes[2].OK {
		t.Fatalf("outcomes = %+v", outcomes)
	}
	if !strings.Contains(strings.Join(outcomes[2].Lines, "\n"), "three") {
		t.Fatalf("step three lines = %v", outcomes[2].Lines)
	}
}

func TestChainHardFailureStops(t *testing.T) {
	fake := fakeRelatex(t, "echo \"run $@\"\ncase \"$*\" in *FAILME*) exit 3;; esac\nexit 0")
	r := newCmdRunner()
	steps := []chainStep{
		{Name: "one", Args: []string{"one"}},
		{Name: "two", Args: []string{"FAILME"}},
		{Name: "three", Args: []string{"three"}},
	}
	if chainDone(t, r, fake, steps) {
		t.Fatal("done(true) for chain with a hard failure")
	}
	outcomes, _ := r.chainSnapshot()
	if len(outcomes) != 3 || !outcomes[0].OK || outcomes[1].OK || outcomes[1].Error == "" {
		t.Fatalf("outcomes = %+v", outcomes)
	}
	if outcomes[2].OK || outcomes[2].Error != "" || len(outcomes[2].Lines) != 0 {
		t.Fatalf("step three ran despite hard failure: %+v", outcomes[2])
	}
}

func TestA11yPrepareSoftDraftFailureReachesReview(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "echo \"run $@\"\ncase \"$*\" in *draft*) echo \"upload approval missing\"; exit 1;; esac\nexit 0")
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/prepare", `{"allow_upload":true}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("prepare status = %d: %s", rec.Code, rec.Body.String())
	}
	waitPhase(t, a, "review")
	rec = doA11yReq(a, http.MethodGet, "/api/a11y/status", "")
	var st a11yStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Phase != "review" || st.Step != "" || len(st.Steps) != 2 || !st.Steps[0].OK {
		t.Fatalf("status = %+v", st)
	}
	if !strings.Contains(st.DraftError, "upload approval missing") {
		t.Fatalf("draft_error = %q, steps = %+v", st.DraftError, st.Steps)
	}
}

func TestA11yPrepareHardFailureIsFailed(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "echo \"run $@\"\ncase \"$*\" in *--html*) echo \"build broke\"; exit 2;; esac\nexit 0")
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/prepare", "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("prepare status = %d: %s", rec.Code, rec.Body.String())
	}
	waitPhase(t, a, "failed")
	st := a.a11yStatusSnapshot()
	if len(st.Steps) != 2 || st.Steps[0].OK || len(st.Steps[1].Lines) != 0 {
		t.Fatalf("status = %+v", st)
	}
}

func TestA11yDraftEndpointFlags(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "echo \"run $@\"\nexit 0")
	rec := doA11yReq(a, http.MethodPost, "/api/a11y/draft", `{"allow_upload":true,"redraft":true}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("draft status = %d: %s", rec.Code, rec.Body.String())
	}
	waitPhase(t, a, "review")
	cmd := a.a11yStatusSnapshot().Steps[0].Command
	if !strings.Contains(cmd, "alt draft") || !strings.Contains(cmd, "--allow-upload") || !strings.Contains(cmd, "--redraft") {
		t.Fatalf("draft command = %q", cmd)
	}
}

func TestHandleIndexNextRedirect(t *testing.T) {
	a := testApp(t)
	cases := []struct{ next, want string }{
		{"a11y", "/a11y"}, {"", "/"}, {"evil", "/"}, {"/guide", "/"},
	}
	for _, tc := range cases {
		url := "/?token=" + a.token
		if tc.next != "" {
			url += "&next=" + tc.next
		}
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rec := httptest.NewRecorder()
		a.routes().ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != tc.want {
			t.Fatalf("next=%q: status=%d location=%q, want 303 %s", tc.next, rec.Code, rec.Header().Get("Location"), tc.want)
		}
		if tc.next == "a11y" && len(rec.Result().Cookies()) == 0 {
			t.Fatal("next=a11y redirect set no cookie")
		}
	}
}

func a11yProductApp(t *testing.T) (*app, string) {
	t.Helper()
	a := testApp(t)
	prod := t.TempDir()
	a.outputDir = prod
	if err := os.WriteFile(filepath.Join(prod, "document.json.gz"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return a, prod
}

func TestA11yPDFRoutes(t *testing.T) {
	a, prod := a11yProductApp(t)
	if err := os.WriteFile(filepath.Join(prod, "paper.pdf"), []byte("%PDF-paper"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "paper-tagged.pdf"), []byte("%PDF-tagged"), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/a11y/paper.pdf": "%PDF-paper", "/a11y/tagged.pdf": "%PDF-tagged"} {
		rec := doA11yReq(a, http.MethodGet, path, "")
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Fatalf("%s: status=%d body=%q", path, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/pdf") {
			t.Fatalf("%s content-type = %q", path, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("%s cache-control = %q", path, cc)
		}
	}
	empty, _ := a11yProductApp(t)
	if rec := doA11yReq(empty, http.MethodGet, "/a11y/paper.pdf", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing paper.pdf status = %d, want 404", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/a11y/paper.pdf", nil)
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated paper.pdf status = %d, want 403", rec.Code)
	}
}

func TestA11yResultValidatedOnlyWhenVeraPassed(t *testing.T) {
	a, prod := a11yProductApp(t)
	if err := os.MkdirAll(filepath.Join(prod, "pdf-ua"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "accessibility.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeExport := func(vera string) {
		report := `{"status":"conforming","verapdf":{"status":"` + vera + `"},"losses":[{},{}]}`
		if err := os.WriteFile(filepath.Join(prod, "pdf-ua", "export.json"), []byte(report), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeExport("passed")
	result := a.computeA11yResult()
	if !result.Validated || result.Status != "conforming" || result.VeraPDFStatus != "passed" || result.Losses != 2 || !result.HasAccessibility {
		t.Fatalf("result = %+v", result)
	}
	writeExport("failed")
	if result := a.computeA11yResult(); result.Validated {
		t.Fatalf("validated with veraPDF failed: %+v", result)
	}
}

func TestFindHTMLDirPrefersProduct(t *testing.T) {
	a := testApp(t)
	out := t.TempDir()
	prod := t.TempDir()
	for _, dir := range []string{out, prod} {
		htmlDir := filepath.Join(dir, "html")
		if err := os.MkdirAll(htmlDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(htmlDir, "index.html"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.findHTMLDir(out, prod); got != filepath.Join(prod, "html") {
		t.Fatalf("findHTMLDir with both = %q, want product html", got)
	}
	if err := os.Remove(filepath.Join(prod, "html", "index.html")); err != nil {
		t.Fatal(err)
	}
	if got := a.findHTMLDir(out, prod); got != filepath.Join(out, "html") {
		t.Fatalf("findHTMLDir with only out = %q, want out html", got)
	}
	if err := os.Remove(filepath.Join(out, "html", "index.html")); err != nil {
		t.Fatal(err)
	}
	if got := a.findHTMLDir(out, prod); got != "" {
		t.Fatalf("findHTMLDir with neither = %q, want empty", got)
	}
}

func TestA11yResultOpenItemsAndClaim(t *testing.T) {
	a, prod := a11yProductApp(t)
	accessibility := `{"claim":"some claim","open_items":[{"count":2,"criterion":"1.1.1","id":"image_alternatives","source":"structural"}]}`
	if err := os.WriteFile(filepath.Join(prod, "accessibility.json"), []byte(accessibility), 0o644); err != nil {
		t.Fatal(err)
	}
	result := a.computeA11yResult()
	wantItems := []a11yOpenItem{{ID: "image_alternatives", Criterion: "1.1.1", Count: 2, Source: "structural"}}
	if !slices.Equal(result.OpenItems, wantItems) {
		t.Fatalf("open_items = %+v, want %+v", result.OpenItems, wantItems)
	}
	if string(result.Claim) != `"some claim"` {
		t.Fatalf("claim = %s, want raw %q", result.Claim, `"some claim"`)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"open_items":[{"id":"image_alternatives","criterion":"1.1.1","count":2,"source":"structural"}]`) {
		t.Fatalf("marshaled result lacks open_items: %s", encoded)
	}
	err = os.Remove(filepath.Join(prod, "accessibility.json"))
	if err != nil {
		t.Fatal(err)
	}
	result = a.computeA11yResult()
	if result.OpenItems == nil || len(result.OpenItems) != 0 {
		t.Fatalf("open_items without file = %+v, want empty non-nil", result.OpenItems)
	}
	if result.Claim != nil {
		t.Fatalf("claim without file = %s, want nil (null)", result.Claim)
	}
	encoded, err = json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"open_items":[]`) || !strings.Contains(string(encoded), `"claim":null`) {
		t.Fatalf("marshaled result without file = %s, want empty open_items and null claim", encoded)
	}
	err = os.WriteFile(filepath.Join(prod, "accessibility.json"), []byte(`{"claim":{"verdict":"x"}}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	result = a.computeA11yResult()
	if string(result.Claim) != `{"verdict":"x"}` || len(result.OpenItems) != 0 {
		t.Fatalf("raw object claim = %s open_items=%+v", result.Claim, result.OpenItems)
	}
}

func TestA11yStatusUploadApproved(t *testing.T) {
	a := testApp(t)
	if a.uploadApproved() {
		t.Fatal("upload approved without a sidecar approval")
	}
	relatexDir := filepath.Join(a.paperDir, "relatex")
	if err := os.MkdirAll(relatexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	approval := "[approval]\nupload = true\napproved = \"2026-01-01\"\ncommand = \"describe\"\n"
	if err := os.WriteFile(filepath.Join(relatexDir, "alt.toml"), []byte(approval), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.uploadApproved() || !a.a11yStatusSnapshot().UploadApproved {
		t.Fatal("recorded approval not reported")
	}
}

func TestStaleFigureHasNoApprovalControl(t *testing.T) {
	figure := &figdesc.Figure{Key: "plot", File: "figs/chart #1.svg", SHA256: "src"}
	entry := &figdesc.Entry{Key: "plot", SHA256: "src", Provenance: figdesc.Model, Alt: "Draft."}
	sidecar := &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{"plot": entry}}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "figs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, figure.File), []byte("picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	current := func() a11yFigure {
		return buildA11yFigures([]*figdesc.Figure{figure}, sidecar, root, nil, nil, "")[0]
	}
	if row := current(); row.Editable || row.StatusClass != "stale" || row.ImageURL != "/figs/chart%20%231.svg" {
		t.Fatalf("legacy view: %+v", row)
	}
	entry.View = "whole"
	if row := current(); !row.Editable || row.StatusClass != "draft" {
		t.Fatalf("matched draft: %+v", row)
	}
	figure.DisplaySHA256 = "other"
	if row := current(); row.Editable || row.ImageURL != "" || row.StatusClass != "stale" {
		t.Fatalf("changed display: %+v", row)
	}
}

func TestReviewCommandsUseSelectedProduct(t *testing.T) {
	a := testApp(t)
	a.outputDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.outputDir, "document.json.gz"), []byte("bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := a.finishSteps()[0].Args
	if !slices.Equal(args[len(args)-2:], []string{"--output", a.productDir()}) {
		t.Fatalf("review import selects a different product: %v", args)
	}
}

func TestBuildA11yFiguresPlacesAndEditable(t *testing.T) {
	plot := &figdesc.Figure{Key: "plot", File: "figs/plot.svg", Caption: "A plot", SHA256: "abc123",
		IDs: []string{"im1", "im2"}, Places: []figdesc.Place{{File: "main.tex", Line: 12}, {File: "ch.tex", Line: 3}}}
	deco := &figdesc.Figure{Key: "deco", File: "figs/deco.svg", SHA256: "def456", IDs: []string{"im3"}}
	sidecar := &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{
		"plot": {Key: "plot", Alt: "Side alt", Long: "Side long", Details: "Side details", Provenance: figdesc.Author},
		"deco": {Key: "deco", Decorative: true, Provenance: figdesc.Author},
	}}
	out := buildA11yFigures([]*figdesc.Figure{plot, deco}, sidecar, "", map[string]int{"im1": 2}, nil, "")
	if len(out) != 2 {
		t.Fatalf("figures = %+v", out)
	}
	first := out[0]
	if first.Key != "plot" || first.Alt != "Side alt" || first.Long != "Side long" || first.SHA256 != plot.Identity() {
		t.Fatalf("first = %+v", first)
	}
	if first.StatusClass != "done" || !first.Editable || len(first.Places) != 2 {
		t.Fatalf("first = %+v", first)
	}
	if first.Places[0] != (a11yPlace{File: "main.tex", Line: 12, Page: 2}) || first.Places[1].Page != 0 {
		t.Fatalf("places = %+v", first.Places)
	}
	if out[1].Editable || out[1].StatusLabel != "decorative" {
		t.Fatalf("decorative figure = %+v", out[1])
	}
	mismatched := &figdesc.Figure{Key: "m", IDs: []string{"a", "b"}, Places: []figdesc.Place{{File: "x.tex", Line: 1}}}
	if places := a11yPlaces(mismatched, nil, nil, ""); places[0].File != "" || places[0].Line != 0 {
		t.Fatalf("mismatched places = %+v", places)
	}
}

func TestA11yPageServesEmbeddedPage(t *testing.T) {
	a := testApp(t)
	rec := doA11yReq(a, http.MethodGet, "/a11y", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("/a11y status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("/a11y content-type = %q, want text/html; charset=utf-8", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Save and build the tagged PDF") {
		t.Fatal("/a11y page lacks the save button text")
	}
	if strings.Contains(body, "innerHTML") {
		t.Fatal("/a11y page must not use innerHTML")
	}
	for _, want := range []string{`id="sidecar-notice"`, `role="alert"`, "sidecar_error",
		"relatex/alt.toml cannot be read: ", ". Fix the file (it is in the paper directory), then reload this page.",
		"pdfWindow.focus()", "(tally.draft || 0) + (tally.missing || 0) + (tally.stale || 0)",
		"Figures needing attention (", "Check missing descriptions, unreviewed drafts and changed pictures before saving.",
		"No missing descriptions, pending drafts or stale entries reported. Check description accuracy against the figures.",
		"'Open item: '", "' (WCAG '", "result.open_items",
		`id="result-figure-review" class="result-review-warn" role="status"`,
		".result-review-warn{ color:var(--warn); background:var(--warn-bg);",
		"'PDF/UA status: ' + (result.status || 'unknown')"} {
		if !strings.Contains(body, want) {
			t.Fatalf("/a11y page lacks %q", want)
		}
	}
	for _, unwarranted := range []string{"Every figure description has been reviewed or written by a person.", "The PDF passes the machine checks"} {
		if strings.Contains(body, unwarranted) {
			t.Errorf("review makes an unsupported claim: %s", unwarranted)
		}
	}
	if got := strings.Count(body, "<h1"); got != 1 {
		t.Fatalf("/a11y page has %d <h1, want exactly 1", got)
	}
	if got := strings.Count(a11yHTML, "<h1"); got != 1 {
		t.Fatalf("embedded a11y page has %d <h1, want exactly 1", got)
	}
	req := httptest.NewRequest(http.MethodGet, "/a11y", nil)
	unauth := httptest.NewRecorder()
	a.routes().ServeHTTP(unauth, req)
	if unauth.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated /a11y status = %d, want 403", unauth.Code)
	}
	if !strings.Contains(guideHTML, "relatex-ui --accessibility paper.tex [--allow-upload]") {
		t.Fatal("guide lacks the one-command accessibility start")
	}
}

func TestParseInterleavedFlagsAfterPaper(t *testing.T) {
	cases := []struct {
		args       []string
		positional []string
		access     bool
		upload     bool
	}{
		{[]string{"--accessibility", "paper.tex", "--allow-upload"}, []string{"paper.tex"}, true, true},
		{[]string{"paper.tex", "--accessibility"}, []string{"paper.tex"}, true, false},
		{[]string{"--allow-upload"}, nil, false, true},
		{[]string{"--", "--odd.tex"}, []string{"--odd.tex"}, false, false},
		{[]string{"a.tex", "b.tex"}, []string{"a.tex", "b.tex"}, false, false},
	}
	for _, c := range cases {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		access := fs.Bool("accessibility", false, "")
		upload := fs.Bool("allow-upload", false, "")
		got, err := parseInterleaved(fs, c.args)
		if err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		if !slices.Equal(got, c.positional) || *access != c.access || *upload != c.upload {
			t.Fatalf("%v: got %v access=%v upload=%v", c.args, got, *access, *upload)
		}
	}
}

func TestFindTaggedPDFPrefersMainFileStem(t *testing.T) {
	a, prod := a11yProductApp(t)
	for _, name := range []string{"another-tagged.pdf", "paper-tagged.pdf"} {
		if err := os.WriteFile(filepath.Join(prod, name), []byte("%PDF"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.findTaggedPDF(); filepath.Base(got) != "paper-tagged.pdf" {
		t.Fatalf("tagged PDF = %q, want paper-tagged.pdf", got)
	}
	if err := os.Remove(filepath.Join(prod, "paper-tagged.pdf")); err != nil {
		t.Fatal(err)
	}
	if got := a.findTaggedPDF(); got != "" {
		t.Fatalf("tagged PDF = %q, want none (another paper's file must not be served)", got)
	}
}

func writeAltToml(t *testing.T, a *app, content string) {
	t.Helper()
	relatexDir := filepath.Join(a.paperDir, "relatex")
	if err := os.MkdirAll(relatexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relatexDir, "alt.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestA11ySidecarErrorInFiguresStatusAndSave(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "exit 0")
	writeAltToml(t, a, "[figs.plot]\nalt = \"One.\"\n\n[figs.plot]\nalt = \"Two.\"\n")
	rec := doA11yReq(a, http.MethodGet, "/api/a11y/figures", "")
	var figuresResp struct {
		Figures      []a11yFigure `json:"figures"`
		SidecarError string       `json:"sidecar_error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &figuresResp); err != nil {
		t.Fatal(err)
	}
	if figuresResp.SidecarError == "" || !strings.Contains(figuresResp.SidecarError, "alt.toml") {
		t.Fatalf("figures sidecar_error = %q", figuresResp.SidecarError)
	}
	rec = doA11yReq(a, http.MethodGet, "/api/a11y/status", "")
	var st a11yStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.SidecarError != figuresResp.SidecarError {
		t.Fatalf("status sidecar_error = %q, want %q", st.SidecarError, figuresResp.SidecarError)
	}
	body := `{"figures":[{"key":"plot","alt":"One.","approve":true}]}`
	rec = doA11yReq(a, http.MethodPost, "/api/a11y/save", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("save status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), figuresResp.SidecarError) {
		t.Fatalf("save body = %q, want sidecar error", rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(a.paperDir, "relatex", "alt-review.toml")); !os.IsNotExist(err) {
		t.Fatalf("review file written despite broken sidecar (err=%v)", err)
	}
	if running, _ := a.runner.status(); running {
		t.Fatal("chain started despite broken sidecar")
	}
	writeAltToml(t, a, "[figs.plot]\nalt = \"One.\"\n")
	rec = doA11yReq(a, http.MethodGet, "/api/a11y/figures", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &figuresResp); err != nil {
		t.Fatal(err)
	}
	if figuresResp.SidecarError != "" || a.a11yStatusSnapshot().SidecarError != "" {
		t.Fatalf("valid sidecar reported error: figures=%q status=%q", figuresResp.SidecarError, a.a11yStatusSnapshot().SidecarError)
	}
}

func TestDesktopCountsInferredDecorationOnce(t *testing.T) {
	data := []byte("mark")
	rep := mediamodel.Encoded(data, "image/png")
	id := rep["sha256"].(string)
	asset := map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": id, "representations": map[string]any{"original": rep}}
	mark := map[string]any{"type": "image", "id": "mark", "asset": id, "source": "bullet.png", "decorative": true, "alt_provenance": figdesc.Inferred}
	doc := map[string]any{"block_order": []any{"p"}, "assets": map[string]any{"items": map[string]any{id: asset}},
		"nodes": map[string]any{"p": map[string]any{"id": "p", "type": "paragraph", "content": []any{mark}}}}
	figures := figdesc.Figures("../../..", doc)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "figs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, figures[0].File), data, 0o600); err != nil {
		t.Fatal(err)
	}
	sidecar := &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}}
	state := buildFigureState(figures[0], sidecar, root)
	var counts FigureCounts
	tallyFigure(&counts, state)
	row := buildA11yFigures(figures, sidecar, root, nil, nil, "")[0]
	if !state.Decorative || state.Provenance != figdesc.Inferred || counts.Missing != 0 || counts.Described != 1 ||
		counts.Source != 0 || row.Editable || row.StatusClass != "done" {
		t.Errorf("inferred ornament: %+v %+v %+v", state, counts, row)
	}
	sidecar.Entries["bullet"] = &figdesc.Entry{Alt: "Author override", Provenance: figdesc.Author}
	if row := buildA11yFigures(figures, sidecar, root, nil, nil, "")[0]; !row.Editable || row.Alt != "Author override" {
		t.Errorf("author correction: %+v", row)
	}
}

func TestCompletePartialDescriptionInReview(t *testing.T) {
	const saved = "[figs.plot]\nlong = \"Red is the control.\"\ndetails = \"Line A rises.\"\n"
	figure := &figdesc.Figure{Key: "plot", File: "figs/plot.png", SHA256: "new", IDs: []string{"im1"}}
	for _, hash := range []string{"", "new", "old"} {
		sidecar, err := figdesc.Parse(saved + "sha256 = \"" + hash + "\"\nview = \"whole\"\n")
		if err != nil {
			t.Fatal(err)
		}
		row := buildA11yFigures([]*figdesc.Figure{figure}, sidecar, "", nil, nil, "")[0]
		if hash == "old" {
			if row.Editable || row.StatusClass != "stale" || !strings.Contains(row.Recovery, "alt set plot --alt") {
				t.Errorf("offered an impossible import: %+v", row)
			}
			continue
		}
		state := buildFigureState(figure, sidecar, "")
		if !state.Missing || !row.Editable || row.StatusClass != "missing" || row.Long != "Red is the control." || row.Details != "Line A rises." {
			t.Errorf("incomplete review: %+v", row)
		}
		decision := figdesc.Decision{Key: row.Key, Alt: "Line chart.", Long: row.Long, Details: row.Details,
			Shown: row.Alt, ShownLong: row.Long, ShownDetails: row.Details, SHA256: row.SHA256}
		changed := decision
		changed.ShownLong = "Earlier text."
		if got, importErr := sidecar.Import([]figdesc.Decision{changed}, "2026-12-19"); importErr != nil || got.Refused["plot"] == "" {
			t.Errorf("unseen change accepted: %+v %v", got, importErr)
		}
		result, err := sidecar.Import([]figdesc.Decision{decision}, "2026-12-19")
		if err != nil || !slices.Equal(result.Edited, []string{"plot"}) || sidecar.Entries["plot"].Details != "Line A rises." || sidecar.Entries["plot"].SHA256 != "new" {
			t.Errorf("import: %+v %v", result, err)
		}
	}
}
