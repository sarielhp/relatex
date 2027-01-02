package papersource

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/sourcefonts"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func TestDocumentAssemblyRefusesMissingReadingAndInvalidDocument(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	_, err := paperdoc.BuildFromInspection(nil, paperdoc.BuildInput{Root: root})
	exactRefusal(t, err, `Incomplete paper reading: key not found: "reading"`, false)
	err = paperdoc.Check(&paperdoc.Document{}, root)
	mustHavePrefix(t, err, "Schema")
}

func TestCropsAndPictureTextReturnMalformedEvidence(t *testing.T) {
	_, err := assets.ReadCrops(nil, "", nil, nil)
	exactRefusal(t, err, `key not found: "blocks"`, true)
	err = assets.AddPictureText("", nil, nil, nil, assets.PrintedLinks{}, nil)
	exactRefusal(t, err, `key not found: "assets"`, true)
}

// The ordinary PDF a picture citation's links are read from: an unresolvable artifact is
// declared (only when cropped pictures exist), not swallowed, and yields no path.
func TestOrdinaryPDFDeclaresAnUnresolvableArtifact(t *testing.T) {
	codes := map[string]any{"figure.citation_link_lost": map[string]any{"level": "warning"}}
	source := &Source{adapter: "external", job: "paper", crops: map[string][]byte{"rendered/x.pdf": {}},
		diagnostics: diagnostics.New(map[string]any{"codes": codes}, nil, false)}
	if got := source.ordinaryPDF(); got != "" {
		t.Fatalf("ordinaryPDF = %q, want empty", got)
	}
	entries := source.diagnostics.Entries()
	if len(entries) != 1 || entries[0].(map[string]any)["code"] != "figure.citation_link_lost" {
		t.Fatalf("want one link.unsupported diagnostic, got %v", entries)
	}
	if message := entries[0].(map[string]any)["message"].(string); !strings.Contains(message, "ordinary PDF could not be read") {
		t.Fatalf("diagnostic does not name the refusal: %s", message)
	}
	source.crops = nil
	if got := source.ordinaryPDF(); got != "" || len(source.diagnostics.Entries()) != 1 {
		t.Fatalf("without pictures the loss is not declared: %q %v", got, source.diagnostics.Entries())
	}
	resolved := sourceWithPDF(t)
	resolved.diagnostics = diagnostics.New(map[string]any{"codes": codes}, nil, false)
	if got := resolved.ordinaryPDF(); !strings.HasSuffix(got, "external/output/paper.pdf") || len(resolved.diagnostics.Entries()) != 0 {
		t.Fatalf("resolved ordinary PDF = %q, diagnostics %v", got, resolved.diagnostics.Entries())
	}
}

func TestMediaInventoryReturnsArtifactRefusal(t *testing.T) {
	rejected := errors.New("unreadable image evidence")
	for _, placed := range []bool{false, true} {
		image := map[string]any{"type": "image", "sha256": "sha", "filename": "fig.png"}
		if placed {
			image["placement"] = map[string]any{}
		}
		raw := map[string]any{
			"blocks": []any{map[string]any{"content": []any{image}}},
			"notes":  map[string]any{"notes": []any{}},
		}
		_, err := assets.ReadInventory(raw, func(name string) ([]byte, error) {
			if name != "fig.png" {
				return nil, errors.New("unexpected file " + name)
			}
			return nil, rejected
		})
		if !errors.Is(err, rejected) {
			t.Fatalf("placed %t: got %v, want %v", placed, err, rejected)
		}
	}
}

func TestPaintAndFontAdaptersReturnRefusals(t *testing.T) {
	t.Run("table reading", func(t *testing.T) {
		_, err := bindTablePaint("../../..", "", reading.ReportRecord{}, &paperdoc.Document{})
		exactRefusal(t, err, `key not found: "blocks"`, true)
	})
	t.Run("table capture", func(t *testing.T) {
		_, err := pdfpaint.CaptureTableEntries("", []pdfpaint.TableEntry{{Page: 1}, {Page: 1}})
		exactRefusal(t, err, "Ambiguous PDF ownership: multiple tables on one page", false)
	})
	t.Run("text proof", func(t *testing.T) {
		source := sourceWithPDF(t)
		blockScratch(t)
		_, err := source.readTextPaint(&paperdoc.Document{})
		mustHavePrefix(t, err, "mkdir ")
	})
	t.Run("source fonts", func(t *testing.T) {
		source := sourceWithPDF(t)
		doc := &paperdoc.Document{BlockOrder: []string{"absent"}, Nodes: map[string]*paperdoc.Node{}}
		_, err := source.readSourceFonts(sourcefonts.SourceRecords(nil), doc)
		exactRefusal(t, err, `key not found: "absent"`, true)
	})
}

func TestPaintKeepsTheExistingDegradation(t *testing.T) {
	codes := map[string]any{
		"table.paint_unverified": map[string]any{"level": "alert"},
		"text.paint_unverified":  map[string]any{"level": "alert"},
	}
	source := &Source{adapter: "external", job: "paper", diagnostics: diagnostics.New(map[string]any{"codes": codes}, nil, false)}
	doc := &paperdoc.Document{Extra: map[string]any{"table_paint": true, "text_paint": true}}
	if err := source.captureTablePaint(reading.ReportRecord{}, doc); err != nil {
		t.Fatal(err)
	}
	if err := source.captureSourceFontRecords(nil, doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Extra) != 0 || len(source.diagnostics.Entries()) != 2 {
		t.Fatalf("extras %v, diagnostics %v", doc.Extra, source.diagnostics.Entries())
	}
	for _, entry := range source.diagnostics.Entries() {
		if message := entry.(map[string]any)["message"].(string); !strings.Contains(message, "Uninventoried artifact: external/output/paper.pdf") {
			t.Fatalf("diagnostic lost the refusal: %s", message)
		}
	}
}

func TestAuthorMathReturnsChangedSource(t *testing.T) {
	root := t.TempDir()
	writeAssemblyFixture(t, filepath.Join(root, "input", "files", "paper.tex"), []byte("changed"))
	source := &Source{directory: root, manifest: map[string]string{"input/files/paper.tex": "different"}}
	math := "<math><mi>x</mi></math>"
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"formula": {ID: "formula", Type: "math", MathML: &math, Provenance: paperdoc.Provenance{InspectionKey: "occurrence"}},
	}}
	mathSource := map[string]any{"file": "paper.tex", "line": int64(1), "end_line": int64(1)}
	inspection := inspectionRecord{
		math: []any{map[string]any{"formula": int64(1), "entity": int64(1), "source": mathSource}},
		mathRetention: &evidence.MathReportResult{
			Occurrences: []evidence.MathOccurrenceResult{{ID: "occurrence", Formula: 1}},
		},
		collectorDiagnostics: []any{},
	}
	_, err := applyAuthorMath("", inspection, document, source.sourceFile, "", "")
	exactRefusal(t, err, "Changed artifact: input/files/paper.tex", false)
}

func TestAuthorAndDerivedMathReturnRefusedEvidence(t *testing.T) {
	_, err := applyAuthorMath("", inspectionRecord{}, &paperdoc.Document{}, nil, "", "")
	exactRefusal(t, err, `key not found: "occurrences"`, true)
	blockScratch(t)
	doc := &paperdoc.Document{}
	err = (&Source{engine: "lualatex"}).formulaTeX(doc)
	mustHavePrefix(t, err, "mkdir ")
	err = (&Source{engine: "lualatex"}).authorMathSource(inspectionRecord{}, doc)
	mustHavePrefix(t, err, "mkdir ")
}

func TestFrontMatterAdaptersReturnRefusals(t *testing.T) {
	math := "<math>"
	doc := documentOf(map[string]*paperdoc.Node{"b": block("paragraph", "$1"), "m1": {MathML: &math}}, "b")
	if _, err := titleNoteMark(nil, doc, "b"); err == nil {
		t.Fatal("invalid MathML was accepted")
	}
	doc.ExternalLinks = nil
	doc.Extra = map[string]any{"external_links": map[string]any{"items": []any{}}}
	_, err := frontMailtos(doc, nil)
	exactRefusal(t, err, "expected an object, got []interface {}", false)
	record := &frontRecord{Frontmatter: frontpage.Frontmatter{Authors: []frontpage.Author{{Emails: []string{"invalid"}}}}}
	if err = record.relink("../../..", doc); err == nil {
		t.Fatal("invalid email declaration was accepted")
	}
	err = frontpage.CheckNew(map[string]any{"frontmatter": map[string]any{frontpage.LegacySourceKey: true}})
	exactRefusal(t, err, "A new front matter record carries the retired source reader's abstract_source", false)
}

func TestGlyphReaderKeepsArtifactFailureThroughTableMembership(t *testing.T) {
	const stream = "external/output/pass-1.jsonl"
	const name = stream + ".glyphs.jsonl"
	root := t.TempDir()
	writeAssemblyFixture(t, filepath.Join(root, name), []byte("changed"))
	source := &Source{directory: root, streamPath: stream, manifest: map[string]string{name: "different"}}
	_, err := tables.ReadMembership(true, []printtree.Entity{{ID: 1}}, source.glyphMap())
	exactRefusal(t, err, "Changed artifact: "+name, false)
	_, err = tables.ReadMembership(true, []printtree.Entity{{ID: 1}}, func() ([]printtree.Leaf, error) {
		return nil, errors.New("bad glyph")
	})
	exactRefusal(t, err, "Invalid glyph map: bad glyph", false)
}

func TestAuthorHintsRefuseNonObjectContract(t *testing.T) {
	root := t.TempDir()
	writeAssemblyFixture(t, filepath.Join(root, "schemas", "relatex-hints.schema.json"), []byte("null"))
	source := &Source{Root: root, hints: func(string, string) ([]authorhints.Source, error) {
		return nil, errors.New("unexpected hint read")
	}}
	_, err := source.authorHints()
	exactRefusal(t, err, "expected an object, got <nil>", false)
}

func sourceWithPDF(t *testing.T) *Source {
	t.Helper()
	root := t.TempDir()
	const name = "external/output/paper.pdf"
	pdf := []byte("test PDF")
	writeAssemblyFixture(t, filepath.Join(root, name), pdf)
	return &Source{directory: root, adapter: "external", job: "paper", manifest: map[string]string{name: digest(pdf)}}
}

func blockScratch(t *testing.T) {
	t.Helper()
	occupied := filepath.Join(t.TempDir(), "file")
	writeAssemblyFixture(t, occupied, nil)
	t.Setenv("RELATEX_RUNS_DIR", occupied)
}

func writeAssemblyFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFrontLinkProjectionReturnsUnsafeHref(t *testing.T) {
	declarations := []frontpage.LinkDeclaration{{Href: "javascript:alert(1)", Text: "unsafe"}}
	_, err := (&paperdoc.Document{}).ProjectFrontpageLinks("../../..", declarations)
	if err == nil || err.Error() != "Unsupported external link scheme or target" {
		t.Fatalf("unexpected refusal %v", err)
	}
}

func TestDecorationsReturnUnverifiedStyleEvidence(t *testing.T) {
	records := noticeRecords()
	records = append([]map[string]any{{"kind": "header"}}, records...)
	records[2]["style"] = int64(1)
	records = append(records, map[string]any{"kind": "font", "type": "declared", "font": int64(1), "seq": int64(2)})
	_, _, err := buildMarkedFrontRecord(records, "sha", "", "", nil)
	exactRefusal(t, err, "Font declarations without text-style extension", false)
}

func TestAssemblyReturnsContractReadErrors(t *testing.T) {
	source, _ := pageCountSource(t)
	document, err := source.Document()
	if err != nil {
		t.Fatal(err)
	}
	missingRoot := t.TempDir()
	t.Run("font profile", func(t *testing.T) {
		previousRoot := source.Root
		t.Cleanup(func() { source.Root = previousRoot })
		source.Root = missingRoot
		// Reach the font profile after a style has been found in the reading.
		name := "fixture font"
		span := document.Nodes[document.MainBlockOrder[0]].Content[0]
		span.Style = &paperdoc.Style{FontName: &name}
		defer func() { span.Style = nil }()
		_, err := source.readSourceFonts(nil, document)
		mustHavePrefix(t, err, "sourcefonts: open ")
	})
	t.Run("font schema", func(t *testing.T) {
		setDocumentExtra(document, "fonts", map[string]any{})
		defer deleteDocumentExtra(document, "fonts")
		if err := fontmodel.Validate(document.Map(), missingRoot); err == nil {
			t.Fatal("missing font schema was accepted")
		} else {
			mustHavePrefix(t, err, "fontmodel: open ")
		}
	})
	t.Run("table grid schema", func(t *testing.T) {
		_, err := tablemodel.ReadClassicGrid(missingRoot, nil)
		mustHavePrefix(t, err, "tables: read contract: ")
	})
	t.Run("table paint schema", func(t *testing.T) {
		partialRoot := t.TempDir()
		schemasDir := filepath.Join(partialRoot, "schemas")
		if err := os.Mkdir(schemasDir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"paper-document.schema.json", "paper-document-node.schema.json", "paper-citations.schema.json"} {
			data, err := os.ReadFile(filepath.Join(source.Root, "schemas", name))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(schemasDir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		sha := digest(nil)
		setDocumentExtra(document, "table_paint", map[string]any{
			"status": "native_paint_verified", "qualified": false, "pdf_sha256": sha, "helper_sha256": sha, "tables": []any{},
		})
		defer deleteDocumentExtra(document, "table_paint")
		mustHavePrefix(t, paperdoc.Check(document, partialRoot), "pdfpaint: read contract: ")
	})
}
