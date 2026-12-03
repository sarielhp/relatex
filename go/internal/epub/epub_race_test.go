package epub

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

const raceEpubPage = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"/><title>Race</title></head>` +
	`<body><main><div id="root" data-structure="document" class="document">` +
	`<section id="s1"><h2 id="h1">One</h2><p id="p1">See <a href="#h1">one</a>.</p>` +
	`<p id="p2"><img src="figs/plot.svg" alt="Plot"/></p></section></div></main></body></html>`

const raceFigure = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 0H10V10H0Z"/></svg>`

// raceDocument is a structurally empty document: no reading blocks, so no figure is looked up.
func raceDocument() map[string]any {
	return map[string]any{
		"nodes":       map[string]any{},
		"block_order": []any{},
		"assets":      map[string]any{"items": map[string]any{}},
	}
}

func epubFailure(run func()) (message string) {
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if recovered != nil && !ok {
			panic(recovered)
		}
		message = failure.Message
	}()
	run()
	return ""
}

func readZipEntry(reader *zip.ReadCloser, name string) ([]byte, error) {
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		stream, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = stream.Close() }()
		return io.ReadAll(stream)
	}
	return nil, os.ErrNotExist
}

func TestConcurrentPackaging(t *testing.T) {
	root := t.TempDir()
	const workers = 6
	var wait sync.WaitGroup
	for index := range workers {
		wait.Go(func() {
			directory := filepath.Join(root, strconv.Itoa(index))
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Errorf("mkdir: %v", err)
				return
			}
			page := func(_ map[string]any, staging string) string {
				if err := os.MkdirAll(filepath.Join(staging, "figs"), 0o755); err != nil {
					t.Errorf("mkdir figs: %v", err)
					return raceEpubPage
				}
				if err := os.WriteFile(filepath.Join(staging, "figs", "plot.svg"), []byte(raceFigure), 0o644); err != nil {
					t.Errorf("write figure: %v", err)
				}
				return raceEpubPage
			}
			report := Write(raceDocument(), directory, Options{Name: "race", Page: page})
			if report.Get("status") != "success" || report.Get("content_documents") != int64(1) {
				t.Errorf("report = %v", report)
				return
			}
			path := filepath.Join(directory, "race.epub")
			reader, err := zip.OpenReader(path)
			if err != nil {
				t.Errorf("open package: %v", err)
				return
			}
			defer func() {
				if closeErr := reader.Close(); closeErr != nil {
					t.Errorf("close package: %v", closeErr)
				}
			}()
			present := map[string]bool{}
			for _, file := range reader.File {
				present[file.Name] = true
			}
			for _, want := range []string{"mimetype", "META-INF/container.xml", "EPUB/package.opf",
				"EPUB/nav.xhtml", "EPUB/index.xhtml", "EPUB/figs/plot.svg"} {
				if !present[want] {
					t.Errorf("package misses %q: %v", want, present)
				}
			}
			if len(reader.File) == 0 || reader.File[0].Name != "mimetype" {
				t.Errorf("first package entry = %v", reader.File)
			}
			nav, err := readZipEntry(reader, "EPUB/nav.xhtml")
			if err != nil || !strings.Contains(string(nav), "<nav") {
				t.Errorf("navigation: %q, %v", nav, err)
			}
			opf, err := readZipEntry(reader, "EPUB/package.opf")
			if err != nil || !strings.Contains(string(opf), `version="3.0"`) {
				t.Errorf("package document: %q, %v", opf, err)
			}
		})
	}
	wait.Wait()
}

func TestMalformedPagesAreRefused(t *testing.T) {
	cases := map[string]string{
		"EPUB: the page has no <html> element":   "<p>no page</p>",
		"EPUB: the page has no <head> or <body>": "<html><body/></html>",
	}
	for want, source := range cases {
		got := epubFailure(func() {
			Write(raceDocument(), t.TempDir(), Options{Page: func(map[string]any, string) string { return source }})
		})
		if got != want {
			t.Errorf("Write(%q) failure = %q, want %q", source, got, want)
		}
	}
}

func TestMissingFigureReferenceStillPackages(t *testing.T) {
	directory := t.TempDir()
	page := func(map[string]any, string) string {
		return strings.Replace(raceEpubPage, "figs/plot.svg", "figs/absent.svg", 1)
	}
	report := Write(raceDocument(), directory, Options{Name: "missing", Page: page})
	if report.Get("status") != "success" {
		t.Fatalf("report = %v", report)
	}
	reader, err := zip.OpenReader(filepath.Join(directory, "missing.epub"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	for _, file := range reader.File {
		if file.Name == "EPUB/figs/absent.svg" {
			t.Fatal("a figure that was never written was packaged")
		}
	}
}
