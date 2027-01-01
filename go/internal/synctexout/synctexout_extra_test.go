package synctexout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/sourcemap"
)

// extraSources is a Sources resolver over one source directory: names translate to the directory,
// optionally overridden, and the manifest's files are those Publish was given.
type extraSources struct {
	root       string
	translated map[string]string
	build      map[string]bool
}

func (s *extraSources) Resolve(name string) string {
	return filepath.Join(s.root, filepath.FromSlash(name))
}

func (s *extraSources) Translate(path, relativeTo string) string {
	if found, ok := s.translated[path]; ok {
		return found
	}
	return filepath.Join(relativeTo, filepath.FromSlash(path))
}

func (s *extraSources) Relative(name string) string { return name }

func (s *extraSources) AuthorBuildProduct(name, _ string) bool { return s.build[name] }

// extraSynctex is a minimal valid native SyncTeX stream naming main.tex.
const extraSynctex = "SyncTeX Version:1\nInput:1:main.tex\nContent:\n{1\n}\nCount:1\nPostamble:\n"

func extraWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPublishNativePackagesSourcesBesideThePDF(t *testing.T) {
	root := t.TempDir()
	source, output := filepath.Join(root, "src"), filepath.Join(root, "out")
	extraWrite(t, filepath.Join(source, "main.tex"), "source")
	extraWrite(t, filepath.Join(output, "paper.pdf"), "%PDF")
	extraWrite(t, filepath.Join(output, "paper.synctex"), extraSynctex)
	options := Options{PDF: filepath.Join(output, "paper.pdf"), SourceDirectory: source,
		SourceFiles: []SourceFile{{Path: "main.tex", SHA256: command.FileDigest(filepath.Join(source, "main.tex"))},
			{Path: "sub", Directory: true}},
		Sources:   func(root string, _ map[string]string) Sources { return &extraSources{root: root} },
		Directory: output, Mode: "native"}
	result := Publish(options)
	if result.Get("mode") != "native" || result.Get("pdf") != "paper.pdf" {
		t.Fatalf("report %v", result)
	}
	for _, name := range []string{"paper.synctex.gz", "paper.native.raw.synctex", "synchronization.json",
		filepath.Join("sources", "main.tex")} {
		if _, err := os.Stat(filepath.Join(output, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSynctexFileReadsRetargetsAndWrites(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "paper.synctex")
	extraWrite(t, path, extraSynctex)
	file := ReadSynctex(path)
	retargeted := file.Retarget(func(_ int64, name string) string { return "sources/" + name })
	plain := filepath.Join(directory, "out.synctex")
	report := retargeted.Write(plain)
	if report.Get("file") != "out.synctex" || report.Get("input_records") != int64(1) {
		t.Fatalf("report %v", report)
	}
	if got := string(joinLines(ReadSynctex(plain))); got != "SyncTeX Version:1\nInput:1:sources/main.tex\nContent:\n{1\n}\nCount:1\nPostamble:\n" {
		t.Fatalf("written %q", got)
	}
	compressed := filepath.Join(directory, "out.synctex.gz")
	retargeted.Write(compressed)
	if string(joinLines(ReadSynctex(compressed))) != string(joinLines(retargeted)) {
		t.Fatal("the compressed file reads back unchanged")
	}
	if message, _ := failure(func() { retargeted.Write(plain) }); message != "SyncTeX destination already exists" {
		t.Fatalf("a second write: %q", message)
	}
}

func TestPublishWordModeWritesTheWordFile(t *testing.T) {
	root := t.TempDir()
	source, output := filepath.Join(root, "src"), filepath.Join(root, "out")
	extraWrite(t, filepath.Join(source, "main.tex"), "source")
	extraWrite(t, filepath.Join(output, "paper.pdf"), "%PDF")
	extraWrite(t, filepath.Join(output, "paper.synctex"), extraSynctex)
	decoded, err := sourcemap.Decode(testMap(nil, true))
	if err != nil {
		t.Fatal(err)
	}
	result := Publish(Options{PDF: filepath.Join(output, "paper.pdf"), SourceDirectory: source,
		SourceFiles: []SourceFile{{Path: "main.tex", SHA256: command.FileDigest(filepath.Join(source, "main.tex"))}},
		Sources:     func(root string, _ map[string]string) Sources { return &extraSources{root: root} },
		Directory:   output, Place: filepath.Join(root, "product"), Mode: "word", SourceMap: decoded})
	word, _ := result.Get("word").(Ordered)
	if word == nil || word.Get("file") != "paper.synctex.gz" {
		t.Fatalf("report %v", result)
	}
	// The files are made in a stage and stand in the product: the sources are named there.
	if text := string(joinLines(ReadSynctex(filepath.Join(output, "paper.synctex.gz")))); !strings.Contains(text, "/product/sources/main.tex\n") {
		t.Errorf("the file names no packaged source of the product:\n%s", text)
	}
	if message, _ := failure(func() {
		d := &delivery{}
		d.word(Options{}, filepath.Join(output, "none.synctex.gz"))
	}); message != "Word SyncTeX requires source synchronization" {
		t.Fatalf("word without a source map: %q", message)
	}
}

func TestDeliveryNamesAndPackagesGeneratedAndExternalSources(t *testing.T) {
	root := t.TempDir()
	source, output := filepath.Join(root, "src"), filepath.Join(root, "out")
	extraWrite(t, filepath.Join(source, "main.tex"), "source")
	extraWrite(t, filepath.Join(output, "paper.aux"), "aux")
	d := &delivery{pdf: filepath.Join(output, "paper.pdf"), source: source, directory: output, place: output,
		files: map[string]string{"main.tex": "digest"}, entries: []any{},
		resolver: &extraSources{root: source, translated: map[string]string{"paper.aux": filepath.Join(output, "paper.aux")}}}
	if got := d.absoluteSource(7, "paper.aux"); got != filepath.ToSlash(filepath.Join(output, "sources", "_generated",
		command.FileDigest(filepath.Join(output, "paper.aux"))[:16]+"-paper.aux")) {
		t.Fatalf("generated name %q", got)
	}
	if len(d.entries) != 1 || d.entries[0].(Ordered).Get("role") != "generated" {
		t.Fatalf("entries %v", d.entries)
	}
	if got := d.absoluteSource(8, "/elsewhere/other.tex"); got != "" {
		t.Fatalf("external name %q", got)
	}
	if entry := d.entries[len(d.entries)-1].(Ordered); entry.Get("role") != "external" || entry.Get("native_path") != "/elsewhere/other.tex" {
		t.Fatalf("external entry %v", entry)
	}
	if got := d.sourceName("main.tex"); got != filepath.ToSlash(filepath.Join(output, "sources", "main.tex")) {
		t.Fatalf("packaged name %q", got)
	}
	d.original = root
	extraWrite(t, filepath.Join(root, "main.tex"), "author")
	if got := d.sourceName("main.tex"); got != filepath.ToSlash(filepath.Join(root, "main.tex")) {
		t.Fatalf("author name %q", got)
	}
}

func TestWordRecordsUseEachLettersBoxesAndOrigins(t *testing.T) {
	line := int64(4)
	w := &wordSynctex{tagOf: map[string]int{"main.tex": 1}, inputName: func(name string) string { return name }}
	word := sourcemap.Word{Page: 1, Baseline: []float64{0, 10}, Letters: []sourcemap.Letter{
		{Text: "a", Boxes: [][]float64{{1, 2, 3, 9}}, Origins: []sourcemap.Origin{{File: "main.tex", Line: line}}},
		{Text: "b", Boxes: [][]float64{{4, 2, 6, 9}}, Origins: []sourcemap.Origin{{File: "unknown.tex", Line: 1}}},
	}}
	records := w.wordRecords(&word)
	if w.mapped != 1 || w.unmapped != 0 || w.boxCount != 1 {
		t.Fatalf("mapped %d unmapped %d boxes %d", w.mapped, w.unmapped, w.boxCount)
	}
	if got := string(records[0]); !strings.HasPrefix(got, "(1,4:") {
		t.Fatalf("first record %q", got)
	}
	unknown := sourcemap.Word{Page: 1, Baseline: []float64{0, 10}, Letters: []sourcemap.Letter{
		{Text: "c", Boxes: [][]float64{{1, 2, 3, 9}}, Origins: []sourcemap.Origin{{File: "unknown.tex", Line: 1}}}}}
	if w.wordRecords(&unknown); w.unmapped != 1 {
		t.Fatalf("a word whose letters have no known source is unmapped: %d", w.unmapped)
	}
}

func TestSynctexHelpersAndFailures(t *testing.T) {
	if extname("a/paper.synctex.gz") != ".gz" || hexSum([]byte("a")) !=
		"ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb" {
		t.Fatal("extname or hexSum differs")
	}
	if string(marshal(map[string]any{"b": int64(1), "a": int64(2)})) != `{"a":2,"b":1}` {
		t.Fatalf("marshal %s", marshal(map[string]any{"b": int64(1), "a": int64(2)}))
	}
	if message, _ := failure(func() { marshal(func() {}) }); message == "" {
		t.Fatal("an unmarshalable value must fail")
	}
	path := filepath.Join(t.TempDir(), "report.json")
	writeJSON(path, Ordered{{"ok", true}})
	if data, err := os.ReadFile(path); err != nil || string(data) != "{\n  \"ok\": true\n}\n" {
		t.Fatalf("writeJSON %q %v", data, err)
	}
	if body := corpusAttempt(func() { writeJSON(filepath.Join(path, "inside.json"), Ordered{}) }); body == "" {
		t.Fatal("writing below a file must fail")
	}
	if got := Difference(filepath.Join(t.TempDir(), "a.pdf"), filepath.Join(t.TempDir(), "b.pdf")); got != "" {
		t.Fatalf("unreadable PDFs: %q", got)
	}
}

func TestNewSynctexFileRefusesMalformedStreams(t *testing.T) {
	cases := map[string]string{
		"version":    "SyncTeX Version:2\nContent:\nCount:1\nPostamble:\n",
		"incomplete": "SyncTeX Version:1\nInput:1:a.tex\nContent:\n",
		"input":      "SyncTeX Version:1\nInput:notanumber:a.tex\nContent:\nCount:1\nPostamble:\n",
		"conflict":   "SyncTeX Version:1\nInput:1:a.tex\nInput:1:b.tex\nContent:\nCount:1\nPostamble:\n",
		"anchor":     "SyncTeX Version:1\nContent:\n!7\nCount:1\nPostamble:\n",
	}
	for name, data := range cases {
		if message := corpusAttempt(func() { NewSynctexFile([]byte(data)) }); message == "" {
			t.Errorf("%s: accepted a malformed stream", name)
		}
	}
	if lines := splitLines([]byte("a\nb")); len(lines) != 2 || string(lines[1]) != "b" {
		t.Fatalf("splitLines %q", lines)
	}
}
