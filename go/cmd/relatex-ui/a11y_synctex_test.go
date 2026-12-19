package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
)

func synctexFixture(t *testing.T) (string, synctexIndex) {
	t.Helper()
	dir := t.TempDir()
	for _, rel := range []string{"paper.tex", "sub/sub.tex"} {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	main := filepath.Join(dir, "paper.tex")
	sub := filepath.Join(dir, "sub", "sub.tex")
	content := fmt.Sprintf("SyncTeX Version:1\nInput:1:%s\nInput:2:%s\n{2\n[1,18:0,0\n(1,19:0,0\ng2,7:0,0\nx2,8:0,0\n}2\n{3\n[1,12:0,0\nInput:2:%s\nk2,9:0,0\nh1,13:0,0\n}3\n{5\n[1,12:0,0\n}5\nPostamble:\n", main, sub, sub)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "paper.synctex.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, synctexPages(path)
}

func TestSynctexPagesIndexAndPageLookup(t *testing.T) {
	dir, index := synctexFixture(t)
	cases := []struct {
		file string
		line int
		want int
	}{
		{"paper.tex", 18, 2}, {"paper.tex", 19, 2}, {"sub/sub.tex", 7, 2}, {"sub/sub.tex", 8, 2},
		{"paper.tex", 12, 3}, {"sub/sub.tex", 9, 3}, {"paper.tex", 13, 3},
		{"paper.tex", 777, 0}, {"nope.tex", 18, 0},
	}
	for _, tc := range cases {
		if got := index.page(dir, tc.file, tc.line, 0); got != tc.want {
			t.Fatalf("page(%q, %d) = %d, want %d", tc.file, tc.line, got, tc.want)
		}
	}
	missing := synctexPages(filepath.Join(dir, "missing.synctex.gz"))
	if len(missing) != 0 || missing.page(dir, "paper.tex", 18, 0) != 0 {
		t.Fatalf("missing file index = %v, want empty", missing)
	}
}

func TestFigurePlaceSynctexBeatsHTMLAndFallsBack(t *testing.T) {
	dir, index := synctexFixture(t)
	fig := &figdesc.Figure{Key: "plot", File: "figs/plot.svg", SHA256: "abc", IDs: []string{"im1", "im2"}, Places: []figdesc.Place{{File: "paper.tex", Line: 12}, {File: "paper.tex", Line: 77}}}
	sidecar := &figdesc.Sidecar{Entries: map[string]*figdesc.Entry{}}
	out := buildA11yFigures([]*figdesc.Figure{fig}, sidecar, "", map[string]int{"im1": 9, "im2": 4}, index, dir)
	if len(out) != 1 || len(out[0].Places) != 2 || out[0].Places[0].Page != 3 || out[0].Places[1].Page != 4 {
		t.Fatalf("places = %+v, want synctex 3 over HTML 9, then HTML fallback 4", out[0].Places)
	}
}

func TestA11yChainStepsUseSynctexNative(t *testing.T) {
	a := testApp(t)
	a.outputDir = filepath.Join(t.TempDir(), "out")
	wantBuild := []string{a.target, "--html", "--synctex-native", "-o", a.outputDir}
	if got := a.prepareSteps(false)[0].Args; !slices.Equal(got, wantBuild) {
		t.Fatalf("prepare build args = %v, want %v", got, wantBuild)
	}
	wantCertify := []string{a.target, "--accessible", "--synctex-native", "-o", a.outputDir}
	if got := a.finishSteps()[1].Args; !slices.Equal(got, wantCertify) {
		t.Fatalf("certify args = %v, want %v", got, wantCertify)
	}
}

func TestA11yPrepareStepsScratchOutputWithoutOutputDir(t *testing.T) {
	a := testApp(t)
	scratch := filepath.Join(filepath.Dir(a.productDir()), "a11y-prepare")
	wantBuild := []string{a.target, "--html", "--synctex-native", "-o", scratch}
	if got := a.prepareSteps(false)[0].Args; !slices.Equal(got, wantBuild) {
		t.Fatalf("prepare build args without -o = %v, want %v", got, wantBuild)
	}
	wantCertify := []string{a.target, "--accessible", "--synctex-native"}
	if got := a.finishSteps()[1].Args; !slices.Equal(got, wantCertify) {
		t.Fatalf("certify args without -o = %v, want %v", got, wantCertify)
	}
	a.outputDir = filepath.Join(t.TempDir(), "out")
	wantBuild = []string{a.target, "--html", "--synctex-native", "-o", a.outputDir}
	if got := a.prepareSteps(false)[0].Args; !slices.Equal(got, wantBuild) {
		t.Fatalf("prepare build args with -o = %v, want %v", got, wantBuild)
	}
	wantCertify = []string{a.target, "--accessible", "--synctex-native", "-o", a.outputDir}
	if got := a.finishSteps()[1].Args; !slices.Equal(got, wantCertify) {
		t.Fatalf("certify args with -o = %v, want %v", got, wantCertify)
	}
}

func TestRepeatedFigureFromOneSourceLine(t *testing.T) {
	dir, index := synctexFixture(t)
	line := figdesc.Place{File: "paper.tex", Line: 12}
	first := &figdesc.Figure{Key: "plot", IDs: []string{"im1"}, Places: []figdesc.Place{line}}
	second := &figdesc.Figure{Key: "plot", IDs: []string{"im2"}, Places: []figdesc.Place{line}}
	pages := map[string]int{"im1": 3, "im2": 5}
	places := func() []a11yPlace {
		group := figdesc.GroupFigures([]*figdesc.Figure{first, second})[0]
		return a11yPlaces(group, pages, index, dir)
	}
	if got := places(); len(got) != 2 || got[0].Page != 3 || got[1].Page != 5 {
		t.Errorf("second placement lost its printed page: %+v", got)
	}
	first.Places = nil
	if got := places(); got[0].File != "" || got[1].File != line.File || got[1].Page != 5 {
		t.Errorf("lost or shifted known source location: %+v", got)
	}
	pages["im2"] = 8
	if got := places(); got[1].Page != 3 {
		t.Errorf("unverified page displaced the SyncTeX location: %+v", got)
	}
}
