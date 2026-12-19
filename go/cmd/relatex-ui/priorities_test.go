package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const prioritiesPath = "/api/a11y/priorities"

func TestPrioritiesOfflineOnly(t *testing.T) {
	a, product := a11yProductApp(t)
	a.relatexBin = fakeRelatex(t, `printf '%s\n' "$@" >args
echo '{"advisory":true,"allow_upload":false,"ranked":1,"figures":[]}'`)
	unauthorized := httptest.NewRecorder()
	a.routes().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, prioritiesPath, nil))
	if unauthorized.Code != http.StatusForbidden {
		t.Fatalf("missing auth: %d", unauthorized.Code)
	}
	if got := doA11yReq(a, http.MethodGet, prioritiesPath, ""); got.Code != http.StatusMethodNotAllowed {
		t.Fatal(got.Code)
	}
	rec := doA11yReq(a, http.MethodPost, prioritiesPath+"?allow_upload=true", `{"allow_upload":true,"model":"other"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ranked":1`) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("report: %d %s", rec.Code, rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(a.paperDir, "args"))
	want := []string{"alt", "rank", a.paperDir, "--report", "--output", product}
	if err != nil || string(got) != strings.Join(want, "\n")+"\n" {
		t.Fatalf("unexpected rank arguments: %q %v", got, err)
	}
}

func TestPrioritiesIsolateFailureAndRespectBusyRunner(t *testing.T) {
	a := testApp(t)
	a.relatexBin = fakeRelatex(t, "echo private-text")
	if _, err := a.runner.reserve(t.Context(), "another command"); err != nil {
		t.Fatal(err)
	}
	if rec := doA11yReq(a, http.MethodPost, prioritiesPath, ""); rec.Code != http.StatusConflict {
		t.Fatal(rec.Code)
	}
	a.runner.release()
	rec := doA11yReq(a, http.MethodPost, prioritiesPath, "")
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "private-text") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if busy, _ := a.runner.status(); busy {
		t.Fatal("failed report left the runner busy")
	}
}

func TestPrioritiesCanReviewBundleWithoutHTML(t *testing.T) {
	a, product := a11yProductApp(t)
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(product, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("figs/plot.png", "bundle picture")
	const path = "/figs/plot.png"
	if rec := doA11yReq(a, http.MethodGet, path, ""); rec.Code != http.StatusOK || rec.Body.String() != "bundle picture" {
		t.Errorf("bundle display: %d %q", rec.Code, rec.Body.String())
	}
	if rec := doA11yReq(a, http.MethodGet, "/preview/index.html", ""); rec.Code != http.StatusNotFound {
		t.Fatal("picture-only bundle unexpectedly has a preview")
	}
	write("html/index.html", "<title>HTML</title>")
	write("html/figs/plot.png", "exported picture")
	if rec := doA11yReq(a, http.MethodGet, path, ""); rec.Code != http.StatusOK || rec.Body.String() != "exported picture" {
		t.Errorf("HTML display: %d %q", rec.Code, rec.Body.String())
	}
}

func TestPrioritiesPinTheCachedProduct(t *testing.T) {
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	a := testApp(t)
	product := a.productDir()
	if err := os.MkdirAll(filepath.Join(product, "figs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(product, "document.json.gz"), []byte("bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(a.paperDir, "html"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.paperDir, "html", "index.html"), []byte("older export"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := a.reviewProductArgs([]string{"alt", "rank"})
	if len(args) != 4 || args[2] != "--output" || args[3] != product || a.figureDir(a.paperDir, product) != product {
		t.Fatal("review switched products", args)
	}
}
