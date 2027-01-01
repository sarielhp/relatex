package papersource

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/epub"
	"github.com/sarielhp/relatex/internal/html"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/semantic"
	"github.com/sarielhp/relatex/internal/typstsource"
)

const frontpageExportStream = `{"seq":1,"kind":"header","protocol":"0.6","collector":"0.6.3","attempt":"unit","pass":2,"input":%q,"engine":"test","adapter":"external","extensions":["notes-0.1","page-totals-0.1","external-math-0.1","roles-0.1"]}
{"seq":2,"kind":"flow_candidate","owner":1,"entity":0,"role":"paragraph","group":"paragraph","items":[{"type":"text","space":"","text":"A Printed Title"}]}
{"seq":3,"kind":"flow_occurrence","owner":1,"first":1,"last":1,"page":1}
{"seq":4,"kind":"flow_candidate","owner":2,"entity":0,"role":"paragraph","group":"paragraph","items":[{"type":"text","space":"","text":"Ada Lovelace"}]}
{"seq":5,"kind":"flow_occurrence","owner":2,"first":1,"last":1,"page":1}
{"seq":6,"kind":"flow_candidate","owner":3,"entity":0,"role":"paragraph","group":"paragraph","items":[{"type":"text","space":"","text":"ada@example.org"}]}
{"seq":7,"kind":"flow_occurrence","owner":3,"first":1,"last":1,"page":1}
{"seq":8,"kind":"flow_candidate","owner":4,"entity":0,"role":"paragraph","group":"paragraph","items":[{"type":"text","space":"","text":"A compact abstract."}]}
{"seq":9,"kind":"flow_occurrence","owner":4,"first":1,"last":1,"page":1}
{"seq":10,"kind":"role","type":"fact","role":"title","profile":"kernel","tap":"maketitle","spans":[{"owner":1,"first":1,"last":1,"inst":1,"call":1}]}
{"seq":11,"kind":"role","type":"fact","role":"authors","profile":"kernel","tap":"maketitle","spans":[{"owner":2,"first":1,"last":1,"inst":1,"call":1}]}
{"seq":12,"kind":"role","type":"fact","role":"email","profile":"kernel","tap":"maketitle","spans":[{"owner":3,"first":1,"last":1,"inst":1,"call":1}]}
{"seq":13,"kind":"role","type":"fact","role":"abstract","profile":"kernel","tap":"abstract","spans":[{"owner":4,"first":1,"last":1,"inst":1,"call":1}]}
{"seq":14,"kind":"end","records":14,"pages":3}
`

func TestExportersReadFrontmatterDirectlyFromSourceDocument(t *testing.T) {
	source, _ := pageCountSourceWithStream(t, frontpageExportStream)
	doc, err := source.Document()
	if err != nil {
		t.Fatal(err)
	}
	if _, raw := doc.Extra["frontmatter"]; raw || doc.Frontmatter == nil || len(doc.Frontmatter.Links) != 1 {
		t.Fatalf("expected typed front matter with one projected link, got %+v", doc.Frontmatter)
	}
	t.Run("HTML", func(t *testing.T) {
		assertExportContains(t, html.RenderDocument(doc, filepath.Join("..", "..", "..")), "<title>A Printed Title</title>",
			`<meta name="author" content="`, "Ada Lovelace",
			`<meta name="description" content="A compact abstract."/>`,
			`<h1 id="`+doc.MainBlockOrder[0]+`" data-block="paragraph" class="paragraph title"`)
	})
	t.Run("EPUB", func(t *testing.T) {
		checkFrontmatterEPUB(t, doc)
	})
	t.Run("semantic", func(t *testing.T) {
		markdown, _, _ := semantic.RenderDocument("markdown", doc, t.TempDir(), source.Root, "", semantic.Borrowed{})
		assertExportContains(t, markdown, "[ada@example.org](mailto:ada@example.org)")
		typst, _, _ := semantic.RenderDocument("typst", doc, t.TempDir(), source.Root, "", semantic.Borrowed{})
		assertExportContains(t, typst, `#link("mailto:ada@example.org")`)
	})
	t.Run("Typst source", func(t *testing.T) {
		dir := t.TempDir()
		typstsource.WriteTyped(doc, dir, source.Root, nil)
		main, err := os.ReadFile(filepath.Join(dir, "main.typ"))
		if err != nil {
			t.Fatal(err)
		}
		assertExportContains(t, string(main), "#align(center, block(above: ltd-room, below: 20pt, text(size: 17pt, strong[A Printed Title])))",
			"#align(center)[Ada Lovelace]", "Ada Lovelace")
	})
}

func checkFrontmatterEPUB(t *testing.T, doc *paperdoc.Document) {
	t.Helper()
	dir := t.TempDir()
	epub.WriteDocument(doc, dir, epub.Options{PageDocument: func(doc *paperdoc.Document, _ string) string {
		return html.RenderDocument(doc, filepath.Join("..", "..", ".."))
	}})
	book, err := zip.OpenReader(filepath.Join(dir, "document.epub"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	opf, err := fs.ReadFile(book, "EPUB/"+epub.PackageName)
	if err != nil {
		t.Fatal(err)
	}
	assertExportContains(t, string(opf), "<dc:title>A Printed Title</dc:title>", "<dc:creator>Ada Lovelace</dc:creator>")
}

func assertExportContains(t *testing.T, output string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(output, fragment) {
			t.Errorf("export missing %q", fragment)
		}
	}
}
