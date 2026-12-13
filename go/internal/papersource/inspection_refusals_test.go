package papersource

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestDocumentKeepsVerifiedPagesAfterRefusal(t *testing.T) {
	source, helper := pageCountSource(t)
	document, err := source.Document()
	if err != nil {
		t.Fatal(err)
	}
	pages := source.PageList(document, nil)
	if len(pages.Pages) != 3 || pages.Pages[1].Node == "" || pages.Pages[2].Node != "" {
		t.Fatalf("want the last reading block on page 2 and an empty page 3, got %+v", pages)
	}
	provenance, err := source.Provenance()
	if err != nil {
		t.Fatal(err)
	}
	if provenance.PDFPageCount == nil {
		t.Fatal("first inspection has no PDF page-count proof")
	}
	diagnostics := source.diagnostics.Entries()

	t.Setenv("RELATEX_PDFINFO", writeTestExecutable(t, helper+"-other", pdfinfoFixture))
	_, err = source.Document()
	exactRefusal(t, err, "Independent producer/consumer PDF page counts differ", false)
	if got := source.PageList(document, nil); !reflect.DeepEqual(got, pages) {
		t.Errorf("page list changed after refusal: %+v", got)
	}
	after, err := source.Provenance()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after.PDFPageCount, provenance.PDFPageCount) {
		t.Errorf("PDF page-count proof changed after refusal: %v", after.PDFPageCount)
	}
	if got := source.diagnostics.Entries(); !reflect.DeepEqual(got, diagnostics) {
		t.Errorf("diagnostics changed after refusal: %v", got)
	}

	// A later refusal, after assembly has updated the inspection, must also leave it intact.
	t.Setenv("RELATEX_PDFINFO", helper)
	source.engine = filepath.Join(t.TempDir(), "missing-engine")
	_, err = source.Document()
	mustHavePrefix(t, err, "Missing engine: ")
	after, err = source.Provenance()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, provenance) {
		t.Error("provenance changed after assembly was refused")
	}
	if got := source.diagnostics.Entries(); !reflect.DeepEqual(got, diagnostics) {
		t.Errorf("diagnostics changed after assembly was refused: %v", got)
	}
}

func TestMissingPDFInfoIsReturned(t *testing.T) {
	source, _ := pageCountSource(t)
	t.Setenv("RELATEX_PDFINFO", filepath.Join(t.TempDir(), "pdfinfo"))
	const message = "Missing recorded system helper: pdfinfo"
	t.Run("Document", func(t *testing.T) {
		document, err := source.Document()
		if document != nil || err == nil || err.Error() != message {
			t.Fatalf("Document = %v, %v, want %q", document, err, message)
		}
		_, err = source.Provenance()
		exactRefusal(t, err, "Paper stream must be inspected first", false)
	})
	t.Run("Reconcile", func(t *testing.T) {
		out := t.TempDir()
		result, err := Reconcile(source.Root, source.directory, out, Options{Engine: source.engine, Areas: source.areas})
		if result != (ReconcileResult{}) || err == nil || err.Error() != message {
			t.Fatalf("Reconcile = %v, %v, want %q", result, err, message)
		}
		entries, err := os.ReadDir(out)
		if err != nil || len(entries) != 0 {
			t.Fatalf("output after refusal = %v, %v", entries, err)
		}
	})
}

func TestProvenanceReturnsUnreadableConsumerDirectory(t *testing.T) {
	source, _ := pageCountSource(t)
	if _, err := source.Document(); err != nil {
		t.Fatal(err)
	}
	source.Root = t.TempDir()
	writeAssemblyFixture(t, filepath.Join(source.Root, "VERSION"), []byte("test"))
	private := filepath.Join(source.Root, "test", "private")
	if err := os.MkdirAll(private, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(private, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(private, 0o700); err != nil {
			t.Error(err)
		}
	})
	if _, err := os.ReadDir(private); err == nil {
		t.Skip("test requires a user subject to directory permissions")
	}
	_, err := source.Provenance()
	var pathErr *fs.PathError
	if !errors.Is(err, fs.ErrPermission) || !errors.As(err, &pathErr) || pathErr.Path != private {
		t.Fatalf("Provenance error = %v, want a permission error for %s", err, private)
	}
	if err := os.Chmod(private, 0o700); err != nil {
		t.Fatal(err)
	}
	if provenance, err := source.Provenance(); err != nil || provenance.PDFPageCount == nil {
		t.Fatalf("Provenance retry = %+v, %v", provenance, err)
	}
}

const pdfinfoFixture = `#!/bin/sh
if [ "$1" = "-v" ]; then
	printf 'pdfinfo version test\n' >&2
else
	printf 'Pages: 3\n'
fi
`

func pageCountSource(t *testing.T) (*Source, string) {
	t.Helper()
	return pageCountSourceWithStream(t, `{"seq":1,"kind":"header","protocol":"0.6","collector":"0.6.3","attempt":"unit","pass":2,"input":%q,"engine":"test","adapter":"external","extensions":["notes-0.1","page-totals-0.1","external-math-0.1"]}
{"seq":2,"kind":"flow_candidate","owner":1,"entity":0,"role":"paragraph","group":"paragraph","items":[{"type":"text","space":"","text":"Last paragraph."}]}
{"seq":3,"kind":"flow_occurrence","owner":1,"first":1,"last":1,"page":2}
{"seq":4,"kind":"end","records":4,"pages":3}
`)
}

func pageCountSourceWithStream(t *testing.T, stream string) (*Source, string) {
	t.Helper()
	engine, helper := pageCountTestTools(t)
	s := externalBuild(t)
	const tex = "paper source"
	const archive = "paper archive"
	const pdfPath = "external/output/paper.pdf"
	putArtifact(t, s, "input/files/paper.tex", tex)
	putArtifact(t, s, "input/source.zip", archive)
	putArtifact(t, s, "selected-paper.json", fmt.Sprintf(`{"id":"test","selected_main":"paper.tex","zip_sha256":%q}`, digest([]byte(archive))))
	putArtifact(t, s, "probe.json", `{"id":"test","results":{"control":{"passes":2},"external":{"passes":2}},"compatibility":[{"shim":"psfig","cause":"missing"}]}`)
	putArtifact(t, s, "source-manifest.json", "{}")
	putArtifact(t, s, pdfPath, threePagePDF())
	for _, file := range []string{"pass-1-stage.json", "pass-2-stage.json", "pass-1-state.json", "pass-2-state.json", "paper.aux", "pass-2.log", "paper.pdf"} {
		data, err := os.ReadFile(filepath.Join(s.directory, "external/output", file))
		if err != nil {
			t.Fatal(err)
		}
		putArtifact(t, s, "control/output/"+file, string(data))
	}
	putArtifact(t, s, "external/output/pass-2.jsonl", fmt.Sprintf(stream, digest([]byte(tex))))
	realHelper, err := filepath.EvalSymlinks(helper)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := canonjson.Marshal(map[string]any{
		"pages": int64(3), "pdf_sha256": s.manifest[pdfPath],
		"helper": map[string]any{"path": helper, "realpath": realHelper, "sha256": digest([]byte(pdfinfoFixture)), "version": "pdfinfo version test"},
		"stage":  map[string]any{"exit": int64(0), "timeout": false},
	})
	if err != nil {
		t.Fatal(err)
	}
	putArtifact(t, s, "external/output/physical-page-count/proof.json", string(proof))
	writeInventory(t, s)
	diags, err := newStageDiagnostics(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	source, err := New(s.Root, s.directory, Options{Engine: engine, Areas: reading.Areas{Notes: notes.NewTyped}}, diags)
	if err != nil {
		t.Fatal(err)
	}
	return source, helper
}

func pageCountTestTools(t *testing.T) (engine, helper string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fixture tools require /bin/sh")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin", "test")
	engine = writeTestExecutable(t, filepath.Join(bin, "lualatex"), "#!/bin/sh\nprintf 'test engine\\n'\n")
	writeAssemblyFixture(t, filepath.Join(root, "lualatex.fmt"), nil)
	writeAssemblyFixture(t, filepath.Join(root, "pdftex.map"), nil)
	writeTestExecutable(t, filepath.Join(bin, "kpsewhich"), fmt.Sprintf(`#!/bin/sh
case "$1" in
	--version) printf 'test kpsewhich\n' ;;
	-var-value=TEXMFROOT) printf '%%s\n' "%s" ;;
	-engine=luahbtex) printf '%%s\n' "%s/lualatex.fmt" ;;
	--) [ "$2" = pdftex.map ] && printf '%%s\n' "%s/pdftex.map" ;;
esac
`, root, root, root))
	if err := os.Mkdir(filepath.Join(root, "texmf-dist"), 0o700); err != nil {
		t.Fatal(err)
	}
	helper = writeTestExecutable(t, filepath.Join(root, "pdfinfo"), pdfinfoFixture)
	t.Setenv("RELATEX_TEXLIVE", root)
	t.Setenv("RELATEX_PDFINFO", helper)
	t.Setenv("RELATEX_RUNS_DIR", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", t.TempDir())
	// Only the fixture PDF counter is run by this stand-in for Bubblewrap.
	t.Setenv("RELATEX_BWRAP", writeTestExecutable(t, filepath.Join(root, "bwrap"), `#!/bin/sh
while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
[ "$#" -eq 3 ] || exit 1
case "$2" in
	*/pdfinfo|*/pdfinfo-other) exec "$2" "$3" ;;
	*) exit 1 ;;
esac
`))
	return engine, helper
}

func writeTestExecutable(t *testing.T, path, script string) string {
	t.Helper()
	writeAssemblyFixture(t, path, []byte(script))
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func threePagePDF() string {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 /MediaBox [0 0 100 100] >>",
		"<< /Type /Page /Parent 2 0 R >>",
		"<< /Type /Page /Parent 2 0 R >>",
		"<< /Type /Page /Parent 2 0 R >>",
	}
	var pdf strings.Builder
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return pdf.String()
}
