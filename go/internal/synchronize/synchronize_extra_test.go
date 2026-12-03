package synchronize

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func encode(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func pageLine(t *testing.T, number int64, width, height float64, table rawGlyphTable, extras map[string]json.RawMessage) []byte {
	t.Helper()
	page := map[string]any{
		"page": number, "width": width, "height": height,
		"glyphs":  json.RawMessage(encode(t, table)),
		"metrics": extras["metrics"], "matrices": extras["matrices"], "fonts": extras["fonts"],
	}
	return encode(t, page)
}

func TestGlyphMapReadsWordsBoxesAndFlags(t *testing.T) {
	dir := t.TempDir()
	table := rawGlyphTable{
		Text: []string{"hello", "world"}, Font: []int64{0, 0}, Char: []int64{65, 66},
		DX: []int64{0, 1000}, DY: []int64{0, 0}, EX: []int64{0, 0},
		Tag: []int64{1, 1}, Before: []int64{1, 2}, After: []int64{1, 2},
		ATag: []int64{1, 1}, Formula: []int64{0, 0}, Flags: []int64{boundary | unknown, boundary | lineEnd},
	}
	extras := map[string]json.RawMessage{
		"metrics":  json.RawMessage(`{"0:65":[100,50,10],"0:66":[120,60,12]}`),
		"matrices": json.RawMessage(`{"2":[1,0,0,1]}`),
		"fonts":    json.RawMessage(`{}`),
	}
	path := writeFile(t, dir, "main.glyphs", pageLine(t, 1, 612, 792, table, extras))
	m, err := readGlyphMap(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.pages) != 1 || len(m.words) != 2 {
		t.Fatalf("pages=%d words=%d", len(m.pages), len(m.words))
	}
	if sizes := m.pageSizes(); len(sizes) != 1 || sizes[0].Width == 0 || sizes[0].Height == 0 {
		t.Fatalf("page sizes %+v", sizes)
	}
	first, second := m.words[0], m.words[1]
	if first.text() != "hello" || first.unknown() != true || first.baseline()[0] != 0 {
		t.Errorf("first word %q unknown=%v baseline=%v", first.text(), first.unknown(), first.baseline())
	}
	if second.lineEnd() != true || second.tag() != 1 || second.before() != 2 || second.after() != 2 {
		t.Errorf("second word flags lineEnd=%v tag=%d before=%d after=%d", second.lineEnd(), second.tag(), second.before(), second.after())
	}
	if box := second.box(); box[0] >= box[2] || box[1] >= box[3] {
		t.Errorf("box %v is not a rectangle", box)
	}
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestSynctexInputsReadsPlainAndGzip(t *testing.T) {
	dir := t.TempDir()
	const content = "SyncTeX Version:1\nInput:1:main.tex\nInput:2:sections/intro.tex\n"
	plain := writeFile(t, dir, "main.synctex", []byte(content))
	compressed := writeFile(t, dir, "main.synctex.gz", gzipBytes(t, []byte(content)))
	for _, path := range []string{plain, compressed} {
		inputs, err := synctexInputs(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		name, ok := inputs.Get(2)
		if !ok || name != "sections/intro.tex" {
			t.Errorf("%s: tag 2 = %q, %v", path, name, ok)
		}
	}
	if _, err := synctexInputs(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing SyncTeX data was accepted")
	}
}

const captureSource = "hello world hyphenation\n\\section{hidden}\nplain\n$E$\n\\printbibliography\n"

func captureFixture(t *testing.T) TypedOptions {
	t.Helper()
	dir := t.TempDir()
	tex := []byte(captureSource)
	writeFile(t, dir, "main.tex", tex)
	pdf := writeFile(t, dir, "main.pdf", []byte("%PDF-1.4\n"))
	synctex := writeFile(t, dir, "main.synctex.gz", gzipBytes(t, []byte("Input:1:main.tex\nInput:2:main.bbl\n")))
	stream := writeFile(t, dir, "stream.json", encode(t, map[string]any{
		"kind": "math", "formula": 7,
		"source": map[string]any{"file": "main.tex", "line": 4, "end_line": 4},
	}))
	table := rawGlyphTable{
		Text:    []string{"hello", "world.", "hyphen", "-", "ation", "qqq", "zzz", "E", "bibliography"},
		Font:    []int64{0, 0, 0, 0, 0, 0, 0, 0, 0},
		Char:    []int64{65, 65, 65, 65, 65, 65, 65, 69, 65},
		DX:      []int64{0, 0, 0, 0, 0, 0, 0, 0, 0},
		DY:      []int64{0, 0, 0, 0, 0, 0, 0, 0, 0},
		EX:      []int64{0, 0, 0, 0, 0, 0, 0, 0, 0},
		Tag:     []int64{1, 1, 1, 1, 1, 1, 1, 1, 2},
		Before:  []int64{1, 1, 1, 1, 1, 2, 3, 4, 5},
		After:   []int64{1, 1, 1, 1, 2, 2, 3, 4, 5},
		ATag:    []int64{1, 1, 1, 1, 1, 1, 1, 1, 2},
		Formula: []int64{0, 0, 0, 0, 0, 0, 0, 7, 0},
		Flags:   []int64{boundary | unknown, boundary, 0, boundary | lineEnd, boundary, boundary, boundary, boundary, boundary},
	}
	extras := map[string]json.RawMessage{
		"metrics":  json.RawMessage(`{"0:65":[100,50,10],"0:69":[100,50,10]}`),
		"matrices": json.RawMessage(`{"2":[1,0,0,1]}`),
		"fonts":    json.RawMessage(`{"0":{"name":"cmmi10"}}`),
	}
	glyphs := writeFile(t, dir, "main.glyphs", pageLine(t, 1, 612, 792, table, extras))
	sha := fmt.Sprintf("%x", sha256.Sum256(tex))
	return TypedOptions{
		GlyphMap: glyphs, PDF: pdf, Synctex: synctex, Stream: stream,
		SourceDirectory: dir, SourceFiles: []SourceFileInput{{Path: "main.tex", SHA256: sha}},
		Prefixes: map[string]string{},
	}
}

func TestCaptureTypedAlignsWordsMathAndGeneratedSources(t *testing.T) {
	res, err := CaptureTyped(captureFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if res.SchemaVersion != Schema || res.PDFSHA256 == "" || len(res.Pages) != 1 {
		t.Fatalf("result header %+v", res)
	}
	if entry, ok := res.Sources["main.tex"]; !ok || !entry.HasText || entry.Encoding != "UTF-8" {
		t.Errorf("catalog entry %+v", entry)
	}
	byID := map[string]*WordRecord{}
	for _, word := range res.Words {
		byID[word.ID] = word
	}
	checks := []struct {
		id, precision string
	}{
		{"g1-0", "exact"}, {"g1-1", "line"}, {"g1-2", "exact"}, {"g1-4", "exact"},
		{"g1-5", "macro"}, {"g1-6", "line"}, {"g1-7", "math"}, {"g1-8", "macro"},
	}
	for _, check := range checks {
		word := byID[check.id]
		if word == nil {
			t.Fatalf("word %s missing", check.id)
		}
		if word.SourcePrecision != check.precision || len(word.Origins) != 1 || word.Origins[0].File != "main.tex" {
			t.Errorf("%s = %q %+v, want %q on main.tex", check.id, word.SourcePrecision, word.Origins, check.precision)
		}
	}
	if !byID["g1-0"].TransformUnknown {
		t.Error("unknown flag was dropped")
	}
	if byID["g1-2"].Continues != "g1-4" {
		t.Errorf("hyphen continues %q, want g1-4", byID["g1-2"].Continues)
	}
	if len(res.LogicalWords) != 1 || len(res.LogicalWords[0].WordIDs) != 2 {
		t.Fatalf("logical words %+v", res.LogicalWords)
	}
	if _, err := res.Map(); err != nil {
		t.Fatalf("export: %v", err)
	}
}

func TestCaptureBoundaryWrapperAcceptsSourceFiles(t *testing.T) {
	options := captureFixture(t)
	files := make([]any, 0, 2)
	files = append(files, map[string]any{"directory": true})
	for _, entry := range options.SourceFiles {
		files = append(files, map[string]any{"directory": false, "path": entry.Path, "sha256": entry.SHA256})
	}
	got := Capture(Options{
		GlyphMap: options.GlyphMap, PDF: options.PDF, Synctex: options.Synctex,
		Stream: options.Stream, SourceDirectory: options.SourceDirectory,
		SourceFiles: files, Prefixes: options.Prefixes,
	})
	if got["schema_version"] != Schema {
		t.Errorf("schema %v", got["schema_version"])
	}
}

func TestFormulaSourcesReportsAnUnreadableStream(t *testing.T) {
	c := &capture{stream: filepath.Join(t.TempDir(), "absent.jsonl")}
	if _, err := c.formulaSources(); err == nil {
		t.Fatal("a stream that cannot be read was skipped")
	}
}
