package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testApp(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	tex := filepath.Join(dir, "paper.tex")
	if err := os.WriteFile(tex, []byte("\\documentclass{article}\\begin{document}hi\\end{document}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &app{
		paperDir:   dir,
		target:     tex,
		relatexBin: "relatex",
		token:      strings.Repeat("0a", 16),
		runner:     newCmdRunner(),
		shutdown:   make(chan struct{}),
	}
}

func TestTokenAuthAndCookieRedirect(t *testing.T) {
	a := testApp(t)
	h := a.routes()

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing token status = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/?token="+a.token, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("token landing status = %d, want 303", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != tokenCookie || cookies[0].Value != a.token {
		t.Fatalf("expected session cookie, got %v", cookies)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Header.Set("X-Relatex-Token", a.token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authorized /api/state status = %d, want 200", rec.Code)
	}
	var st PaperState
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if st.RecommendedStep != 1 {
		t.Fatalf("fresh paper recommended_step = %d, want 1", st.RecommendedStep)
	}
}

func TestBuildArgsWhitelistAndValidation(t *testing.T) {
	a := testApp(t)
	cases := []struct {
		name string
		req  runRequest
		want []string
	}{
		{"build_fast", runRequest{Action: "build_fast"}, []string{a.target, "--html", "--epub", "--pdf-ua"}},
		{"lint", runRequest{Action: "lint"}, []string{"lint", "--accessibility", a.target}},
		{"alt_draft", runRequest{Action: "alt_draft", AllowUpload: true}, []string{"alt", "draft", a.paperDir, "--allow-upload"}},
		{"alt_redraft", runRequest{Action: "alt_draft", AllowUpload: true, Redraft: true}, []string{"alt", "draft", a.paperDir, "--allow-upload", "--redraft"}},
		{"alt_set", runRequest{Action: "alt_set", Key: "fig1", Alt: "A graph"}, []string{"alt", "set", "fig1", a.paperDir, "--alt", "A graph"}},
		{"alt_accept", runRequest{Action: "alt_accept", Key: "fig1"}, []string{"alt", "accept", "fig1", a.paperDir}},
		{"alt_accept_all", runRequest{Action: "alt_accept_all"}, []string{"alt", "accept", "--all", a.paperDir}},
		{"certify", runRequest{Action: "certify"}, []string{a.target, "--accessible"}},
		{"convert", runRequest{Action: "convert", Formats: []string{"--html", "--markdown"}, Split: "none", Synctex: "word", NoCache: true},
			[]string{a.target, "--html", "--markdown", "--split", "none", "--synctex", "--no-cache"}},
		{"doctor_sys", runRequest{Action: "doctor"}, []string{"doctor"}},
		{"doctor_paper", runRequest{Action: "doctor", TargetScope: "paper"}, []string{"doctor", a.target}},
		{"capabilities", runRequest{Action: "capabilities"}, []string{"capabilities"}},
		{"inspect", runRequest{Action: "inspect"}, []string{"inspect", a.target}},
		{"config", runRequest{Action: "config"}, []string{"config", a.paperDir}},
		{"config_init", runRequest{Action: "config_init"}, []string{"config", "--init"}},
		{"config_init_project", runRequest{Action: "config_init_project"}, []string{"config", a.paperDir, "--init-project"}},
		{"bib_clean", runRequest{Action: "bib_clean"}, []string{"bib-clean", a.target}},
	}
	for _, tc := range cases {
		got, err := a.buildArgs(tc.req)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.name, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	invalid := []runRequest{
		{Action: "rm_rf"},
		{Action: "alt_set", Key: "../bad", Alt: "x"},
		{Action: "alt_set", Key: "fig1", Alt: "   "},
		{Action: "alt_accept", Key: "--evil"},
		{Action: "convert", Formats: []string{"--not-a-flag"}},
		{Action: "convert", Split: "invalid"},
	}
	for _, req := range invalid {
		if _, err := a.buildArgs(req); err == nil {
			t.Fatalf("expected error for invalid request %+v", req)
		}
	}
}

func TestShellQuoteAndFormatCommand(t *testing.T) {
	got := formatCommand("relatex", []string{"alt", "set", "fig1", "/tmp/a b", "--alt", "it's a graph"})
	want := "relatex alt set fig1 '/tmp/a b' --alt 'it'\\''s a graph'"
	if got != want {
		t.Fatalf("formatCommand = %q, want %q", got, want)
	}
}

func TestFigsPathTraversalRejected(t *testing.T) {
	a := testApp(t)
	h := a.routes()
	for _, p := range []string{"/figs/../../etc/passwd", "/figs/..%2fsecret", "/figs/"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("X-Relatex-Token", a.token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatalf("path %q unexpectedly returned 200", p)
		}
	}
}

func TestInspectStateReadsAccessibilityAndPDFUA(t *testing.T) {
	a := testApp(t)
	prod := t.TempDir()
	a.outputDir = prod
	if err := os.MkdirAll(filepath.Join(prod, "pdf-ua"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "document.json.gz"), []byte("not-a-gzip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "pdf-ua", "export.json"), []byte(`{"status":"conforming"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prod, "accessibility.json"), []byte(`{"status":"measured","claim":"WCAG 2.1 AA","axe":{"themes":{"light":[],"dark":[]}},"open_items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := a.inspectState()
	if !st.HasBuild || !st.HasPDFUA || !st.HasBrowserCert {
		t.Fatalf("expected build/pdfua/cert flags set: %+v", st)
	}
	if st.WebClaim != "WCAG 2.1 AA" || st.PDFUAStatus != "conforming" || st.RecommendedStep != 5 {
		t.Fatalf("unexpected state: %+v", st)
	}
}

// A page that was measured and has faults, and a tagged PDF that failed, are not certified (code review 25).
func TestAMeasuredReportWithOpenItemsIsNoCertificate(t *testing.T) {
	a := testApp(t)
	prod := t.TempDir()
	a.outputDir = prod
	if err := os.MkdirAll(filepath.Join(prod, "pdf-ua"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"document.json.gz": "x", "pdf-ua/export.json": `{"status":"failed"}`,
		"accessibility.json": `{"status":"measured","claim":null,"axe":{"themes":{"light":[{"id":"color-contrast","count":1}],"dark":[]}},
			"open_items":[{"source":"axe","id":"color-contrast","count":1,"themes":["light"]}]}`,
	} {
		if err := os.WriteFile(filepath.Join(prod, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st := a.inspectState()
	if st.HasBrowserCert || st.HasPDFUA || st.WebOpenItems != 1 || st.AxeViolations != 1 || st.PDFUAStatus != "failed" ||
		!strings.Contains(st.RecommendedReason, "open points") {
		t.Errorf("open points are certified: %+v", st)
	}
	if err := os.WriteFile(filepath.Join(prod, "accessibility.json"), []byte(`{"status":"measured","claim":"WCAG 2.1 AA","open_items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if st := a.inspectState(); st.RecommendedStep != 4 || !strings.Contains(st.RecommendedReason, "tagged PDF did not pass") {
		t.Errorf("a failed tagged PDF: %+v", st)
	}
}

func TestGuideAndIndexRoutesServed(t *testing.T) {
	a := testApp(t)
	h := a.routes()
	for _, route := range []string{"/", "/guide"} {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		req.Header.Set("X-Relatex-Token", a.token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
			t.Fatalf("route %s: status=%d, len=%d", route, rec.Code, rec.Body.Len())
		}
	}
}

func TestProjectConfigGetAndSave(t *testing.T) {
	a := testApp(t)
	h := a.routes()

	req := httptest.NewRequest(http.MethodGet, "/api/config?scope=project", nil)
	req.Header.Set("X-Relatex-Token", a.token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/config status = %d", rec.Code)
	}
	var got configPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Exists {
		t.Fatalf("initial project config = %+v, err=%v", got, err)
	}

	body := strings.NewReader(`{"scope":"project","content":"// test\n{\"jobs\": 4}\n"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/config", body)
	req.Header.Set("X-Relatex-Token", a.token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/config status = %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/config?scope=project", nil)
	req.Header.Set("X-Relatex-Token", a.token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.Exists || !strings.Contains(got.Content, `"jobs": 4`) {
		t.Fatalf("saved project config = %+v, err=%v", got, err)
	}
}

func TestInspectStateLoadsSidecarFiguresAndDescriber(t *testing.T) {
	a := testApp(t)
	relatexDir := filepath.Join(a.paperDir, "relatex")
	if err := os.MkdirAll(relatexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	altTOML := "[figs.intervals]\nalt = \"Two blue points on a line.\"\nlong = \"Detailed description.\"\nprovenance = \"model\"\nmodel = \"qwen3.8-27b\"\ndrafted = \"2026-12-07\"\nrested_on = \"ipe\"\n"
	if err := os.WriteFile(filepath.Join(relatexDir, "alt.toml"), []byte(altTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := "// project config\n{\"alt_text\": {\"command\": [\"describe_figure\"], \"models\": [\"qwen3.8-27b\"], \"uploads\": false}}\n"
	if err := os.WriteFile(filepath.Join(relatexDir, "config.jsonc"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	st := a.inspectState()
	if len(st.Figures) != 1 || st.Figures[0].Key != "intervals" || st.Figures[0].Model != "qwen3.8-27b" || !st.Figures[0].NeedsReview {
		t.Fatalf("unexpected figures: %+v", st.Figures)
	}
	if !st.Describer.Configured || len(st.Describer.Models) != 1 || st.Describer.Models[0] != "qwen3.8-27b" || st.Describer.Uploads {
		t.Fatalf("unexpected describer: %+v", st.Describer)
	}
}

func TestWritesOfAnotherOriginAreRefused(t *testing.T) {
	a := testApp(t)
	for name, test := range map[string]struct {
		origin, site string
		refused      bool
	}{
		"the page itself":                   {"http://localhost:8765", "same-origin", false},
		"another port of this machine":      {"http://localhost:9999", "same-site", true},
		"an old browser, from another port": {"http://localhost:9999", "", true},
		"a page elsewhere":                  {"https://example.org", "cross-site", true},
		"a program that names no origin":    {"", "", false},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/cancel", strings.NewReader("{}"))
		r.Host = "localhost:8765"
		r.AddCookie(&http.Cookie{Name: tokenCookie, Value: a.token})
		if test.origin != "" {
			r.Header.Set("Origin", test.origin)
		}
		if test.site != "" {
			r.Header.Set("Sec-Fetch-Site", test.site)
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if refused := w.Code == http.StatusForbidden; refused != test.refused {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
}

func TestInlineScriptsOfThePaperDoNotRun(t *testing.T) {
	for _, path := range []string{"/preview/index.html", "/figs/a.svg"} {
		policy := doA11yReq(testApp(t), http.MethodGet, path, "").Header().Get("Content-Security-Policy")
		if !strings.Contains(policy, "script-src 'self'") {
			t.Errorf("%s: policy %q", path, policy)
		}
	}
}
