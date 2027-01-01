// Package exportwriter is BundleExport: one export format of a payload written into a new
// directory with its export.json report, as the relatex command line writes it. Reports keep
// their key order (they are printed); export.json is canonical.
package exportwriter

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sarielhp/relatex/internal/browser"
	"github.com/sarielhp/relatex/internal/bundle"
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/html"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/semantic"
	// The recorded kernel crossing stays until the protected architecture ratchet shrinks it; the
	// resource root travels through the writer's resourceRoot.
	_ "github.com/sarielhp/relatex/internal/sourcefonts"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource"
)

// Formats is BundleExport::FORMATS.
var Formats = []string{"json", "json.gz", "html", "markdown", "typst", "typst-source", "pdf", "epub", "pdf-ua"}

// Writer is BundleExport.new(payload, allow_fallback:, compile_typst:). Part returns a payload
// member (document, layout, source_map, losses, capabilities), read when first used.
type Writer struct {
	Part          func(key string) any
	AllowFallback string
	CompileTypst  bool
	// Root is the repository root the resources are read from.
	Root string
	// EPUB names and pins the EPUB package: its file stem, source digest, date and claim.
	EPUB epub.Options
	// Pages are where the print PDF's pages begin (papersource.PageList): the web page marks each
	// (epub.MarkWebPages), as the EPUB package does; none for a bundle read back.
	Pages []epub.PageMark
	// Chapters are the pages a book's parts and chapters begin on, where the json formats cut the
	// layout into part files (decision 087); none for a paper or a bundle read back.
	Chapters []int64
	// Tagged writes the tagged PDF (pdf-ua, decision 097) into a directory and returns its report: a
	// LuaLaTeX build of the sources, which only the conversion has; nil where there are none.
	Tagged func(directory string) ojson.Object
	// Bibliography is the typst-source writer's bibliography inputs (decision 172); nil writes literal
	// entries (a bundle read back).
	Bibliography *typstsource.Bibliography
	// GlyphOwners is the directory holding the build's glyph owners (glyphowner.File): the typst-source writer
	// breaks a display where LaTeX broke it across pages; "" when there are none.
	GlyphOwners string
	// Accessible is an accessibility conversion (decision 112): its pages, the web page and the EPUB's, open
	// with the skip link and the status notice; a standard conversion's carry neither (html.RenderAccessible).
	Accessible bool
}

func fail(format string, args ...any) { panic(fmt.Errorf(format, args...)) }

func asMap(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		fail("expected an object, got %T", value)
	}
	return m
}

func (w *Writer) payload() map[string]any {
	return map[string]any{"document": w.Part("document"), "layout": w.Part("layout"), "source_map": w.Part("source_map"),
		"losses": w.Part("losses"), "capabilities": w.Part("capabilities")}
}

// Write is BundleExport#write: one format into a new directory, with its export.json, or an
// export-failure.json and the failure.
func (w *Writer) Write(format, directory string) ojson.Object {
	defer exportFailure(format, directory)
	if !slices.Contains(Formats, format) {
		fail("Unknown export format")
	}
	if _, err := os.Lstat(directory); err == nil {
		fail("Export directory already exists")
	}
	check(os.MkdirAll(directory, 0o755))
	report := w.render(format, directory)
	report = append(report, ojson.Pair{"format", format}, ojson.Pair{"qualified", false},
		ojson.Pair{"validation", "Generation complete; independent per-input acceptance is separate"})
	writeJSONFile(filepath.Join(directory, "export.json"), report.Plain())
	return report
}

func exportFailure(format, directory string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	message := fmt.Sprint(recovered)
	if err, ok := recovered.(error); ok {
		message = err.Error()
	}
	if info, err := os.Stat(directory); err == nil && info.IsDir() {
		writeJSONFile(filepath.Join(directory, "export-failure.json"), map[string]any{"format": format, "error": message})
	}
	panic(recovered)
}

func check(err error) {
	if err == nil {
		return
	}
	if _, ok := errors.AsType[stagefail.Failure](err); ok {
		panic(err)
	}
	fail("%v", err)
}

func writeJSONFile(path string, value any) { check(canonjson.WriteFile(path, value)) }
func writeText(path, text string)          { check(os.WriteFile(path, []byte(text), 0o644)) }

func (w *Writer) render(format, directory string) ojson.Object {
	document := asMap(w.Part("document"))
	switch format {
	case "html":
		writeText(filepath.Join(directory, "index.html"), epub.MarkWebPages(html.RenderAccessible(document, w.Root, w.Accessible), w.Pages))
		html.WriteImageFiles(w.Root, document, directory)
		check(fontmodel.WriteFiles(document, directory))
		mathexport.WritePageFonts(document, directory, w.Root)
		html.WritePreviewScript(directory, w.Root)
		return ojson.Object{{"status", "success"}, {"file", "index.html"}, {"losses", []any{}}}
	case "json", "json.gz":
		name := "document." + format
		storage := bundle.WriteBook(w.Root, filepath.Join(directory, name), w.payload(), w.Chapters)
		return ojson.Object{{"status", "success"}, {"file", name}, {"losses", []any{}},
			{"storage", Ordered(storage, "sha256", "bytes", "expanded_bytes")}}
	case "markdown", "typst":
		return w.semantic(format, document, directory)
	case "epub":
		options := w.EPUB
		options.Root = w.Root
		options.Page = w.readingPage
		return epub.Write(document, directory, options)
	case "pdf-ua":
		if w.Tagged == nil {
			fail("The tagged PDF needs the sources: convert them, not a bundle")
		}
		return w.Tagged(directory)
	case "typst-source":
		layout, _ := w.Part("layout").(map[string]any)
		writer, losses := typstsource.WriteWithLayout(document, layout, w.GlyphOwners, directory, w.Root, w.Bibliography)
		bibliography, styled := writer["bibliography"]
		delete(writer, "bibliography")
		oneColumn, narrowed := writer["one_column"]
		delete(writer, "one_column")
		heads, left := writer["heads_left_out"]
		delete(writer, "heads_left_out")
		system, systemFont := writer["system_font"]
		delete(writer, "system_font")
		result := ojson.Object{{"status", status(losses)}, {"file", "main.typ"}, {"losses", orderedLosses(losses)},
			{"writer", Ordered(writer, "labels", "frozen_references", "unexpressed_citations", "losses", "collapsed_displays")}}
		if narrowed {
			result = append(result, ojson.Pair{"one_column", Ordered(asMap(oneColumn), "displays", "widest_pt", "needed_pt", "column_pt", "width_pt", "reason")})
		}
		if left {
			result = append(result, ojson.Pair{"heads_left_out", Ordered(asMap(heads), "pages", "reason")})
		}
		flags := []string{"--ignore-system-fonts"}
		if systemFont {
			result = append(result, ojson.Pair{"system_font", Ordered(asMap(system), "characters", "reason")})
			flags = nil
		}
		if styled {
			result = append(result, ojson.Pair{"bibliography", Ordered(asMap(bibliography), "status", "reason", "processor", "names", "path", "style", "databases", "entries", "differing")})
		}
		if w.CompileTypst {
			result = append(result, ojson.Pair{"compilation", compileTypst(directory, "main.typ", "main.pdf", flags...)})
		}
		return result
	}
	layout, _ := w.Part("layout").(map[string]any)
	report := Ordered(bundle.Reconstruct(layout, directory), "file", "pages", "helper_sha256", "source_pdf_sha256", "fidelity", "losses")
	for index, pair := range report {
		if pair.Key() == "losses" {
			list, ok := pair.Value().([]any)
			if !ok {
				fail("expected an array, got %T", pair.Value())
			}
			report[index] = ojson.Pair{"losses", orderedLosses(list)}
		}
	}
	return report.Set("status", "degraded")
}

// Ordered is a report's keys in Ruby's order: those named first, any others after, sorted.
func Ordered(report map[string]any, keys ...string) ojson.Object {
	result := ojson.Object{}
	rest := maps.Clone(report)
	for _, key := range keys {
		if value, ok := report[key]; ok {
			result = append(result, ojson.Pair{key, value})
			delete(rest, key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(rest)) {
		result = append(result, ojson.Pair{key, report[key]})
	}
	return result
}

// orderedLosses are the losses' entries in the writers' key order.
func orderedLosses(losses []any) []any {
	result := make([]any, len(losses))
	for index, loss := range losses {
		entry, ok := loss.(map[string]any)
		if !ok {
			result[index] = loss
			continue
		}
		result[index] = Ordered(entry, "node", "original", "replacement", "reason", "properties", "evidence_asset")
	}
	return result
}

func status(losses []any) string {
	if len(losses) == 0 {
		return "success"
	}
	return "degraded"
}

func (w *Writer) semantic(format string, document map[string]any, directory string) ojson.Object {
	text, losses, representations := semantic.Render(format, document, directory, w.Root, w.AllowFallback, w.borrowed())
	name := "document.md"
	if format == "typst" {
		name = "document.typ"
	}
	writeText(filepath.Join(directory, name), text)
	if format == "markdown" {
		check(fontmodel.WriteFiles(document, directory))
		mathexport.WriteAccentFont(document, directory, w.Root)
	}
	report := ojson.Object{{"status", status(losses)}, {"file", name}, {"losses", orderedLosses(losses)},
		{"math_representations", representations}}
	if format == "typst" && w.CompileTypst {
		report = append(report, ojson.Pair{"compilation", compileTypst(directory, name, "document.pdf")})
	}
	return report
}

// borrowed are the renderings the Markdown and Typst writers take from the other outputs: the
// browser's formula images (allow_fallback image) and the page's HTML tables.
func (w *Writer) borrowed() semantic.Borrowed {
	return semantic.Borrowed{
		MathImages: func(document map[string]any, directory string) func(string) (map[string]any, error) {
			return browser.NewFallback(document, directory, w.Root, func(doc map[string]any) string {
				return html.Render(doc, w.Root)
			}).Capture
		},
		TableHTML: func(document map[string]any, file func(*paperdoc.Span) string) func(map[string]any) string {
			return html.New(w.Root, document).PixelTables().FigureFiles(file).TableGridSpan
		},
	}
}

// compileTypst is BundleExport#compile_typst: the generated Typst compiled by the typst
// helper, which must not change while it runs.
func compileTypst(directory, name, output string, flags ...string) ojson.Object {
	tool := command.Resolve("typst")
	if tool == "" {
		fail("Typst compiler unavailable; source export remains in the failed attempt")
	}
	hash := command.FileDigest(tool)
	absolute, err := filepath.Abs(directory)
	check(err)
	arguments := append(append([]string{tool, "compile"}, flags...), "--root", absolute, name, output)
	stage := command.Run(arguments, directory, filepath.Join(directory, "typst.log"), 120*time.Second, nil)
	writeJSONFile(filepath.Join(directory, "typst-stage.json"), stage)
	exit, _ := stage["exit"].(int64)
	if stage["exit"] == nil || exit != 0 || stage["timeout"] == true || command.FileDigest(tool) != hash {
		fail("Generated Typst failed compilation")
	}
	return ojson.Object{{"status", "compiled"}, {"helper_sha256", hash}, {"pdf_sha256", command.FileDigest(filepath.Join(directory, output))}}
}

// readingPage writes the reading page's figures, fonts and accent font into directory and
// returns the page (html.Render): the page the EPUB packages (epub.Options.Page).
func (w *Writer) readingPage(document map[string]any, directory string) string {
	html.WriteImageFiles(w.Root, document, directory)
	check(fontmodel.WriteFiles(document, directory))
	mathexport.WritePageFonts(document, directory, w.Root)
	return html.RenderAccessible(document, w.Root, w.Accessible)
}
