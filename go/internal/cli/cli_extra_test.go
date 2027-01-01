package cli

import (
	"encoding/base64"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/bibclean"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/globalconfig"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pipeline"
	"github.com/sarielhp/relatex/internal/sourcemap"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// panics reports whether f stopped with a panic.
func panics(f func()) (p bool) {
	defer func() { p = recover() != nil }()
	f()
	return
}

func object(kv ...any) ojson.Object {
	o := ojson.Object{}
	for i := 0; i < len(kv); i += 2 {
		o = append(o, ojson.Pair{kv[i], kv[i+1]})
	}
	return o
}

const simpleMathML = `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`

func TestCLIHelpers(t *testing.T) {
	if (systemFailure{message: "boom"}).Error() != "boom" || (&exitRequest{}).Error() != "exit" {
		t.Fatal("error messages")
	}
	pathErr := &os.PathError{Op: "open", Path: "/nope", Err: syscall.Errno(2)}
	linkErr := &os.LinkError{Old: "/a", New: "/b", Err: syscall.Errno(2)}
	if systemCall(pathErr).Error() != "No such file or directory @ rb_sysopen - /nope" ||
		systemFailureAt(linkErr, "fn").Error() != "No such file or directory @ fn - (/a, /b)" ||
		systemFailureAt(errors.New("plain"), "fn").Error() != "plain" {
		t.Fatal("system failures")
	}
	m := map[string]any{"s": "text", "m": map[string]any{"k": int64(1)}, "l": []any{int64(1)}, "n": int64(7)}
	if toString(nil) != "" || toString(int64(3)) != "3" || !equalValue(map[string]any{"a": int64(1)}, map[string]any{"a": float64(1)}) || equalValue(int64(1), "1") {
		t.Fatal("values")
	}
	if number, ok := asNumber(int64(3)); !ok || number != 3 {
		t.Fatal("asNumber")
	}
	if requireString(fetchValue(m, "s")) != "text" || fetchMap(m, "m")["k"] != int64(1) || len(fetchList(m, "l")) != 1 ||
		fetchString(m, "s") != "text" || requireInt(fetchValue(m, "n")) != 7 ||
		requireNode(map[string]any{"a": map[string]any{"id": "a"}}, "a")["id"] != "a" {
		t.Fatal("fetch helpers")
	}
	if message, ok := failureMessage(stagefail.Failure{Message: "bad"}); !ok || message != "bad" {
		t.Fatal("failureMessage")
	}
	if message, ok := failureMessage(nil); ok || message != "" {
		t.Fatal("failureMessage nil")
	}
	if message, ok := anyFailureMessage(stagefail.Failure{Message: "look", Lookup: true}); !ok || message != "look" {
		t.Fatal("anyFailureMessage")
	}
	if _, ok := anyFailureMessage("other"); ok {
		t.Fatal("anyFailureMessage other")
	}
	for name, f := range map[string]func(){
		"lookupFail":    func() { lookupFail("missing %s", "k") },
		"failureLookup": func() { failureMessage(stagefail.Failure{Lookup: true}) },
		"requireString": func() { requireString(int64(1)) },
		"requireMap":    func() { requireMap("x") },
		"requireList":   func() { requireList("x") },
		"requireInt":    func() { requireInt("x") },
		"fetchValue":    func() { fetchValue(m, "absent") },
		"requireNode":   func() { requireNode(map[string]any{}, "absent") },
	} {
		if !panics(f) {
			t.Errorf("%s did not panic", name)
		}
	}
}

func TestHumanReports(t *testing.T) {
	if got := validateHuman(object("status", "ok", "nodes", int64(2), "images", int64(1), "fonts", int64(3), "scope", "full")); got != "Bundle ok: 2 nodes, 1 images, 3 fonts\n  scope: full\n" {
		t.Errorf("validateHuman = %q", got)
	}
	if got := inspectHuman(object("result", object("a", int64(1)), "bundle", "doc.json")); got != "Inspected doc.json\n  a: 1\n" {
		t.Errorf("inspectHuman = %q", got)
	}
	if got := syncHuman(object("matches", []any{object("id", "w")}, "direction", "forward", "editor", object("file", "/x"))); got != "1 match for the forward query\n  id=w\n  editor: file=/x\n" {
		t.Errorf("syncHuman = %q", got)
	}
	if got := capabilitiesHuman(object("formats", []any{"html"})); !strings.Contains(got, "formats: html") {
		t.Errorf("capabilitiesHuman = %q", got)
	}
	if got := layersHuman(object("stages", []any{object("layer", "input")})); got != "1 stage:\n  layer=input\n" {
		t.Errorf("layersHuman = %q", got)
	}
	if got := layersHuman(object("status", "success")); got != "status: success\n" {
		t.Errorf("layersHuman plain = %q", got)
	}
	if got := configHuman(object("written", "/c", "files", []any{"/a"}, "settings", object("key", "v"))); got != "Wrote /c\nSettings files: /a\nSettings in force:\n  key: v\n" {
		t.Errorf("configHuman = %q", got)
	}
	if got := altHuman("add")(object("status", "success", "sidecar", "/s", "count", int64(1))); got != "alt add: success\n  sidecar: /s\n  count: 1\n" {
		t.Errorf("altHuman = %q", got)
	}
	if got := tagPDFHuman(object("tagging", object("pdf", "/p"), "standard", "pdfa", "status", "ok")); got != "Tagged /p (pdfa, ok)\n  no diagnostics\n" {
		t.Errorf("tagPDFHuman = %q", got)
	}
	if got := withoutList(object("a", int64(1), "b", int64(2)), "b"); len(got) != 1 || got.Get("a") == nil {
		t.Errorf("withoutList = %#v", got)
	}
}

func TestSyncDecodingAndQueries(t *testing.T) {
	origins := decodeSyncOrigins([]any{map[string]any{"file": "main.tex", "line": int64(3), "precision": "line",
		"end_line": int64(4), "native_column": int64(2), "characters": []any{int64(0), int64(4)}}})
	if len(origins) != 1 || *origins[0].EndLine != 4 || *origins[0].NativeColumn != 2 {
		t.Fatalf("decodeSyncOrigins = %#v", origins)
	}
	plain := decodeSyncGroup(map[string]any{"id": "w", "page": int64(2), "text": "hi", "origins": []any{},
		"boxes": []any{[]any{int64(0), int64(0), int64(10), int64(10)}}})
	fragmented := decodeSyncGroup(map[string]any{"id": "w", "page": int64(2), "text": "hi", "origins": []any{},
		"fragments": []any{map[string]any{"page": int64(2), "boxes": []any{[]any{float64(1), float64(2), float64(3), float64(4)}}}}})
	if plain.fragmented || len(plain.word.Boxes) != 1 || !fragmented.fragmented || len(fragmented.boxesOnPage(2)) != 1 || len(fragmented.boxesOnPage(3)) != 0 {
		t.Errorf("decodeSyncGroup = %#v %#v", plain, fragmented)
	}
	if !panics(func() { decodeSyncBoxes([]any{[]any{"x"}}) }) || !contains([]string{"a", "b"}, "b") || contains([]string{"a"}, "c") {
		t.Error("decodeSyncBoxes or contains")
	}
	origin := sourcemap.Origin{File: "main.tex", Line: 3, Characters: []int64{0, 4}}
	if !overlaps(origin, "main.tex", [2]float64{3, 3}, [2]float64{1, 5}) ||
		overlaps(origin, "other.tex", [2]float64{3, 3}, [2]float64{1, 5}) ||
		overlaps(origin, "main.tex", [2]float64{5, 5}, [2]float64{1, 5}) ||
		!overlaps(sourcemap.Origin{File: "f", Line: 1}, "f", [2]float64{1, 1}, [2]float64{1, 2}) {
		t.Error("overlaps")
	}
	if compare(1, 2, 3, 4) != -1 || compare(3, 2, 1, 4) != 1 || compare(1, 2, 1, 3) != -1 || compare(1, 4, 1, 3) != 1 || compare(1, 2, 1, 2) != 0 {
		t.Error("compare")
	}
	word := syncWord{word: sourcemap.Word{ID: "w", Page: 2, Origins: []sourcemap.Origin{origin}, Boxes: [][]float64{{0, 0, 10, 10}}}}
	if len(forward([]syncWord{word}, query{given: map[string]bool{"file": true, "line": true}, file: "main.tex", line: 3})) != 1 {
		t.Error("forward")
	}
	if len(inverse([]syncWord{word}, query{given: map[string]bool{}, page: 2, horizontal: 5, vertical: 5})) != 1 ||
		len(inverse([]syncWord{word}, query{given: map[string]bool{"file": true}, page: 2, horizontal: 5, vertical: 5})) != 0 {
		t.Error("inverse")
	}
	for name, f := range map[string]func(){
		"lines":  func() { forward([]syncWord{word}, query{given: map[string]bool{}, line: 0}) },
		"column": func() { forward([]syncWord{word}, query{given: map[string]bool{"column": true}, line: 1}) },
		"reversed": func() {
			forward([]syncWord{word}, query{given: map[string]bool{"column": true, "end_column": true}, line: 3, column: 5, endColumn: 2})
		},
		"vector":       func() { contains4([]float64{0, 0, 1}, 0, 0) },
		"nonfinite":    func() { contains4([]float64{0, 0, math.Inf(1), 1}, 0, 0) },
		"reversed box": func() { contains4([]float64{1, 1, 0, 0}, 0, 0) },
	} {
		if !panics(f) {
			t.Errorf("%s did not fail", name)
		}
	}
	if !contains4([]float64{0, 0, 10, 10}, 5, 5) {
		t.Error("contains4")
	}
}

func testInspection() *inspection {
	nodes := map[string]any{
		"n1": map[string]any{"id": "n1", "type": "structure", "children": []any{"n2", "n3"}},
		"n2": map[string]any{"id": "n2", "type": "math", "mathml": simpleMathML},
		"n3": map[string]any{"id": "n3", "type": "block", "content": []any{
			map[string]any{"type": "math", "node": "n2"}, map[string]any{"type": "text", "text": "hi"}}},
	}
	document := map[string]any{"schema_version": "document-1.0", "nodes": nodes, "identity": map[string]any{}}
	sourceMap := map[string]any{"schema_version": "source-map-1.0",
		"words":       []any{map[string]any{"id": "w1", "origins": []any{map[string]any{"file": "main.tex"}}, "characters_to_glyphs": []any{map[string]any{"glyph": "g1"}}}},
		"sources":     map[string]any{"main.tex": map[string]any{"text": "hello", "kind": "tex"}},
		"coordinates": map[string]any{}, "pdf_sha256": "abc"}
	layout := map[string]any{"schema_version": "layout-1.2", "pages": []any{map[string]any{"glyphs": []any{map[string]any{"id": "g1"}}}}}
	return &inspection{path: "/bundle.json", doc: paperdoc.FromMap(document), rawDoc: document, rawNodes: nodes,
		ids: []string{"n1", "n2", "n3"}, payload: map[string]any{"document": document, "layout": layout, "source_map": sourceMap}}
}

func TestInspection(t *testing.T) {
	i := testInspection()
	summary := i.summary()
	if summary.Get("pages") != int64(1) || summary.Get("words") != int64(1) || summary.Get("node_types").(ojson.Object).Get("math") != int64(1) {
		t.Errorf("summary = %#v", summary)
	}
	i.payload["losses"] = []any{"one"}
	if losses := i.summary().Get("losses").([]any); len(losses) != 1 {
		t.Errorf("declared losses = %#v", losses)
	}
	if node, err := i.inspectNode("n2", "html"); err != nil || node.Get("mathematics") == nil {
		t.Errorf("inspectNode math = %#v, %v", node, err)
	}
	if plain, err := i.inspectNode("n1", "all"); err != nil || plain.Get("mathematics") != nil {
		t.Errorf("inspectNode plain = %#v, %v", plain, err)
	}
	if !panics(func() { _, _ = i.inspectNode("absent", "all") }) || len(i.nodeOwners("n2")) != 2 || len(i.inlineUses()) != 2 {
		t.Error("inspectNode owners")
	}
	word := i.inspectWord("w1")
	if word.Get("word") == nil || len(word.Get("fragments").([]any)) != 1 || len(word.Get("glyphs").([]any)) != 1 ||
		word.Get("sources").(ojson.Object).Get("main.tex").(map[string]any)["text"] != nil {
		t.Errorf("inspectWord = %#v", word)
	}
	i.raw = true
	if i.inspectWord("w1").Get("sources").(ojson.Object).Get("main.tex").(map[string]any)["text"] != "hello" {
		t.Error("raw sources")
	}
	i.payload["source_map"].(map[string]any)["schema_version"] = glyphSourceSchema
	if len(i.inspectWord("w1").Get("glyphs").([]any)) != 0 || !panics(func() { i.inspectWord("absent") }) {
		t.Error("source map 2 glyphs")
	}
	delete(i.payload, "source_map")
	if !panics(func() { i.inspectWord("w1") }) {
		t.Error("inspectWord without a source map")
	}
	if !panics(func() { _ = listOr(map[string]any{}, "l")[0] }) {
		t.Error("listOr nil index")
	}
	if occupancyRecord([][]string{{"a", ""}})[0].([]any)[1] != nil {
		t.Error("occupancyRecord")
	}
}

func TestExportAndProductHelpers(t *testing.T) {
	root := t.TempDir()
	if len(randomHex(3)) != 6 {
		t.Error("randomHex")
	}
	if info, err := os.Stat(makeTemporary(root, "attempt-")); err != nil || !info.IsDir() {
		t.Error("makeTemporary")
	}
	for name, body := range map[string]string{"a.txt": "a", "sub/b.txt": "b", ".hidden": "h", ".dir/c.txt": "c"} {
		path := filepath.Join(root, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(fileHashes(root)) != 2 || !panics(func() { readBundle(repositoryRoot(t), filepath.Join(root, "absent.json")) }) {
		t.Error("fileHashes or readBundle")
	}
	outputs := hashes(map[string]any{"a.json": map[string]any{"sha256": "s"}, "b.json": "t"})
	v := &verificationProducts{attempt: "/attempt", stages: map[string]stageReceipt{"engine": {outputs: map[string]string{"probe.json": "sha"}}}, bindings: map[string]string{}}
	v.bind("/a", "1")
	v.bind("/a", "2")
	if outputs["a.json"] != "s" || !strings.Contains(v.stageRoot("engine"), "engine") || !v.stageFile("engine", "probe.json") ||
		v.stageFile("engine", "absent.json") || len(v.bindingOrder) != 1 || v.bindings["/a"] != "2" ||
		!panics(func() { v.stage("missing", "x") }) {
		t.Error("products helpers")
	}
	rows := withoutMathML([]any{ojson.Object{{"mathml", "<m>"}, {"kind", "math"}}})
	if len(rows) != 1 || rows[0].(ojson.Object).Has("mathml") {
		t.Errorf("withoutMathML = %#v", rows)
	}
	if !panics(func() { withoutMathML([]any{"not an object"}) }) {
		t.Error("withoutMathML accepts a non-object row")
	}
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	_ = os.WriteFile(path, []byte(`{"kind":"math","mathml":"m"}`+"\n"+`{"kind":"other"}`+"\n"), 0o644)
	selected := orderedLines(path, func(row ojson.Object) bool { return row.Get("kind") == "math" })
	if len(selected) != 1 || !panics(func() {
		orderedLines(filepath.Join(filepath.Dir(path), "absent"), func(ojson.Object) bool { return true })
	}) {
		t.Errorf("orderedLines = %#v", selected)
	}
	jsonPath := filepath.Join(t.TempDir(), "file.json")
	_ = os.WriteFile(jsonPath, []byte(`{"a":1}`), 0o644)
	badPath := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(badPath, []byte(`{`), 0o644)
	if readJSON(jsonPath)["a"] != int64(1) || !panics(func() { readJSON(badPath) }) {
		t.Error("readJSON")
	}
}

func TestConversionHelpers(t *testing.T) {
	projects := t.TempDir()
	t.Setenv("RELATEX_PROJECTS_DIR", projects)
	if defaultProduct("/out", "/scratch") != filepath.Join("/scratch", "product") ||
		defaultProduct("/out", "") != filepath.Join("/out", "_product") ||
		!reportRequested(&convertOptions{report: new(true)}) || reportRequested(&convertOptions{}) {
		t.Error("defaultProduct")
	}
	input := t.TempDir()
	if got := projectScratch(input); !strings.HasPrefix(got, projects) {
		t.Errorf("projectScratch = %q", got)
	}
	root := t.TempDir()
	if workspacePath(root, ".") != root || workspacePath(root, "sub/file") != filepath.Join(root, "sub", "file") ||
		!panics(func() { workspacePath(root, "../outside") }) {
		t.Error("workspacePath")
	}
	if !within(root, []string{root}) || within(filepath.Join(root, "..", "elsewhere"), []string{root}) ||
		!outputHoldsInput(root, root) || outputHoldsInput(root, t.TempDir()) {
		t.Error("within or outputHoldsInput")
	}
	if friendlySummary(nil, 0) != "" {
		t.Error("friendlySummary nil")
	}
	upToDate = false
	if got := friendlySummary([]string{"/x"}, 0); !strings.HasPrefix(got, "wrote ") {
		t.Errorf("friendlySummary = %q", got)
	}
	upToDate = true
	if got := friendlySummary([]string{"/x"}, 0); !strings.HasPrefix(got, "up to date: ") {
		t.Errorf("friendlySummary = %q", got)
	}
	upToDate = false
	if got := lastProduct(root, ojson.Object{}); !strings.HasPrefix(got, projects) {
		t.Errorf("lastProduct = %q", got)
	}
	if got := union([]any{"a", "b"}, []any{"b", "c"}); len(got) != 3 {
		t.Errorf("union = %#v", got)
	}
	if resumedMain(root, object("main", "main.tex")) != "main.tex" || resumedMain(root, ojson.Object{}) != nil {
		t.Error("resumedMain")
	}
	if resumedInput(t.TempDir(), object("input", input)) != input || !panics(func() { resumedInput(t.TempDir(), ojson.Object{}) }) {
		t.Error("resumedInput")
	}
	options := &convertOptions{}
	checkedStageCache(options, root, []string{root}, true, true)
	if strVal(options.cache) != "off" {
		t.Errorf("checkedStageCache = %#v", options)
	}
	options = &convertOptions{}
	checkedStageCache(options, root, []string{root}, true, false)
	if strVal(options.cache) != filepath.Join(root, "c") {
		t.Errorf("checkedStageCache cached = %#v", options)
	}
	options = &convertOptions{cache: new(filepath.Join(root, "_cache"))}
	checkedStageCache(options, root, []string{root}, false, false)
	if strVal(options.cache) != filepath.Join(root, "_cache") || !panics(func() {
		checkedStageCache(&convertOptions{cache: new("/elsewhere")}, root, []string{root}, false, false)
	}) {
		t.Errorf("checkedStageCache inside = %#v", options)
	}
	settled := false
	retireUnsettled(t.TempDir(), &settled)
	settled = true
	retireUnsettled("", &settled)
	settleProject(t.TempDir(), "off", root, repositoryRoot(t))
}

func TestUncompressed(t *testing.T) {
	previous := messages
	messages = io.Discard
	defer func() { messages = previous }()
	run := func(panicWith any) (recovered any) {
		defer func() { recovered = recover() }()
		func() {
			defer uncompressed()
			if panicWith != nil {
				panic(panicWith)
			}
		}()
		return nil
	}
	if run(nil) != nil || run(stagefail.Failure{Message: "leak"}) != nil || run(systemFailure{message: "disk"}) != nil || run("other") == nil {
		t.Error("uncompressed")
	}
	work := t.TempDir()
	for _, name := range []string{"c-abc123", "conversion-b"} {
		_ = os.Mkdir(filepath.Join(work, name), 0o755)
	}
	if kept := retireAttempts(work, 1); len(kept) != 1 {
		t.Errorf("retireAttempts = %#v", kept)
	}
	if kept := retireAttempts(work, 0); len(kept) != 0 {
		t.Errorf("retireAttempts keep 0 = %#v", kept)
	}
}

func TestProgressAndFailure(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "progress")
	if err != nil {
		t.Fatal(err)
	}
	p := startProgress(out, "paper")
	p.stage("engine", 2, 5)
	p.stage("unknown", 1, 1)
	p.stop()
	_ = out.Close()
	if written, _ := os.ReadFile(out.Name()); !strings.Contains(string(written), "converting paper") {
		t.Errorf("progress = %q", written)
	}
	if inputLabel(filepath.Join("a", "b", "main.tex")) != "main.tex" {
		t.Error("inputLabel")
	}
	previous := conversionHuman
	defer func() { conversionHuman = previous }()
	directory := t.TempDir()
	_ = os.WriteFile(filepath.Join(directory, "run.json"), []byte("{}"), 0o644)
	conversionHuman = &humanRun{attempt: directory}
	if got := humanFailure("Failed\n  at main.tex:3", false); !strings.Contains(got, "Conversion failed") || !strings.Contains(got, "run.json") {
		t.Errorf("humanFailure = %q", got)
	}
}

func TestUserConfigBits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "config.jsonc")
	if got := writeTemplate(path, "// template\n"); got != path {
		t.Fatalf("writeTemplate = %q, want %q", got, path)
	}
	if !panics(func() { writeTemplate(path, "again") }) {
		t.Fatal("writeTemplate replaced an existing file")
	}
	if globalConfigPath() == "" {
		t.Fatal("globalConfigPath is empty")
	}
	for _, c := range []struct {
		text  string
		index int
		want  int
	}{{"a//x\ny", 1, 4}, {"a/*x*/b", 1, 6}, {"a/*x", 1, 4}, {"ab", 1, -1}, {"a/", 1, -1}} {
		if got := globalconfig.CommentEnd([]rune(c.text), c.index); got != c.want {
			t.Errorf("commentEnd(%q) = %d", c.text, got)
		}
	}
	if stripComments("{\"a\":\"//x\",}") != "{\"a\":\"//x\"}" {
		t.Error("stripComments")
	}
	validateMain(ojson.Object{{"ignore", []any{"a.tex"}}}, "f")
	if !panics(func() { validateMain(ojson.Object{{"other", int64(1)}}, "f") }) ||
		!panics(func() { validateMain(ojson.Object{{"ignore", "a.tex"}}, "f") }) {
		t.Error("validateMain")
	}
	merged := mergeSettings(ojson.Object{{"a", ojson.Object{{"x", int64(1)}}}}, ojson.Object{{"a", ojson.Object{{"y", int64(2)}}}})
	if nested := merged.Get("a").(ojson.Object); nested.Get("x") != int64(1) || nested.Get("y") != int64(2) {
		t.Errorf("mergeSettings = %#v", merged)
	}
}

func TestMiscHelpers(t *testing.T) {
	if anyList([]map[string]any{{"figure": "f", "reason": "r"}})[0].(ojson.Object).Get("figure") != "f" ||
		len(nonNil(nil)) != 0 || len(nonNil([]any{"x"})) != 1 || (&funcValue{}).Type() != "string" {
		t.Error("misc lists")
	}
	_ = randomSeed()
	if !strings.HasPrefix(pathExpression(), "/") || !pathPattern.MatchString(" a /tmp/x ") {
		t.Error("pathExpression")
	}
	t.Setenv("NO_COLOR", "1")
	if colourful(nil) || colourful(os.Stderr) {
		t.Error("colourful")
	}
	if got := demoSyncHuman(object("page", "/d/index.html", "words", int64(4), "matched", int64(2), "exact", int64(1),
		"line_only", int64(1), "formulas", int64(2), "formulas_mapped", int64(1))); !strings.Contains(got, "2 of 4 prose words") {
		t.Errorf("demoSyncHuman = %q", got)
	}
	if !panics(func() { altGeometry(repositoryRoot(t), nil, "", "", 1, false) }) || !panics(func() { altGeometry(repositoryRoot(t), nil, filepath.Join(t.TempDir(), "absent.pdf"), "", 1, false) }) {
		t.Error("altGeometry")
	}
	if len(toAnyStrings([]string{"a", "b"})) != 2 {
		t.Error("toAnyStrings")
	}
	for _, reason := range []bibclean.Reason{{Detail: "d", Field: "f"}, {Kind: "k", Name: "n", Field: "f"}, {Detail: "d"}, {Kind: "k", Field: "f"}, {Kind: "k"}} {
		if formatReason(reason) == "" {
			t.Errorf("formatReason(%#v)", reason)
		}
	}
	if missing := missingTeXFiles(""); len(missing) != 1 || missing[0] != "(no lualatex)" {
		t.Errorf("missingTeXFiles = %#v", missing)
	}
}

func TestLayers(t *testing.T) {
	attempt := t.TempDir()
	_ = os.MkdirAll(filepath.Join(attempt, "layers"), 0o755)
	pipelineJSON := `{"stages":[{"layer":"input","status":"complete"},{"layer":"engine","status":"complete"}]}`
	_ = os.WriteFile(filepath.Join(attempt, "layers", "pipeline.json"), []byte(pipelineJSON), 0o644)
	if layers(attempt, "").Get("stages") == nil || layers(attempt, "engine").Get("layer") != "engine" ||
		!panics(func() { layers(attempt, "absent") }) {
		t.Error("layers")
	}
	empty := t.TempDir()
	_ = os.MkdirAll(filepath.Join(empty, "layers"), 0o755)
	_ = os.WriteFile(filepath.Join(empty, "layers", "pipeline.json"), []byte(`{"other":1}`), 0o644)
	if !panics(func() { layers(empty, "engine") }) {
		t.Error("layers without stages")
	}
}

func TestSyncWordsAndEditor(t *testing.T) {
	raw := map[string]any{"words": []any{
		map[string]any{"id": "w1", "page": int64(1), "text": "hi", "origins": []any{}, "boxes": []any{}},
		map[string]any{"id": "w2", "page": int64(1), "text": "ho", "origins": []any{}, "fragments": []any{map[string]any{"page": int64(1), "boxes": []any{}}}}}}
	words := decodeSyncWords(raw, &sourcemap.Map{Words: []sourcemap.Word{{ID: "w1", Page: 1}}})
	if len(words) != 2 || words[0].fragmented || !words[1].fragmented || candidate([]string{"a", "b"}, 1, true, "--match-index") != "b" {
		t.Errorf("sync words = %#v", words)
	}
	for _, f := range []func(){
		func() { candidate([]string{}, 0, true, "--match-index") },
		func() { candidate([]string{"a", "b"}, 0, false, "--match-index") },
		func() { candidate([]string{"a"}, 2, true, "--match-index") },
		func() { openEditor(nil, &sourcemap.Map{}, editorOptions{}) },
		func() { openEditor(nil, nil, editorOptions{sourceRoot: "/x", hasArguments: true}) },
	} {
		if !panics(f) {
			t.Error("sync helper did not fail")
		}
	}
}

func TestReviewFiguresAndClean(t *testing.T) {
	destination := t.TempDir()
	source := filepath.Join(t.TempDir(), "figure.svg")
	_ = os.WriteFile(source, []byte("svg"), 0o644)
	if copyReviewFigure(source, filepath.Join(destination, "copied.svg")) != nil {
		t.Error("copyReviewFigure")
	}
	if copied, skipped := copyReviewFigures(map[string]string{"a.svg": source}, t.TempDir()); copied != 1 || skipped != 0 {
		t.Errorf("copyReviewFigures = %d, %d", copied, skipped)
	}
	if !panics(func() {
		copyReviewFigures(map[string]string{"a.svg": filepath.Join(destination, "absent")}, t.TempDir())
	}) {
		t.Error("copyReviewFigures missing source")
	}
	previous := stopping
	stopping = &stopState{}
	defer func() { stopping = previous }()
	partial := filepath.Join(t.TempDir(), "partial")
	_ = os.WriteFile(partial, []byte("x"), 0o644)
	attempt, output := t.TempDir(), t.TempDir()
	stopping.attempt(attempt)
	stopping.outputDirectory(output)
	stopping.temporary(partial, "")
	stopping.clean()
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Error("clean kept a partial file")
	}
}

// products is an empty verificationProducts whose maps are ready to write.
func products(attempt string) *verificationProducts {
	return &verificationProducts{attempt: attempt, stages: map[string]stageReceipt{}, resolvers: map[string]*artifacts.Resolver{}, bindings: map[string]string{}}
}

func TestProductsStages(t *testing.T) {
	attempt := t.TempDir()
	ordinals := map[string]string{"input": "01", "engine": "02", "reconcile": "03", "export": "06", "publish": "07"}
	for name, ordinal := range ordinals {
		directory := filepath.Join(attempt, "layers", ordinal+"-"+name)
		_ = os.MkdirAll(directory, 0o755)
		out := filepath.Join(directory, "out.txt")
		if err := os.WriteFile(out, []byte("out"), 0o644); err != nil {
			t.Fatal(err)
		}
		receipt := object("layer", name, "status", "complete", "outputs", map[string]any{"out.txt": map[string]any{"sha256": command.FileDigest(out)}})
		if name == "export" {
			receipt = append(receipt, ojson.Pair{"configuration", map[string]any{"formats": []any{"html"}}})
		}
		if err := ojson.WriteFile(filepath.Join(directory, "stage.json"), receipt); err != nil {
			t.Fatal(err)
		}
	}
	v := products(attempt)
	v.loadStages()
	if len(v.stages) != 5 || v.stages["export"].configuration == nil {
		t.Errorf("loadStages = %#v", v.stages)
	}
	if !panics(func() { products(t.TempDir()).loadStages() }) {
		t.Error("loadStages accepted missing stages")
	}
}

func TestProductsPublication(t *testing.T) {
	output := t.TempDir()
	files := map[string]string{"split/index.html": "index", "index.html": "index", "split/ch1.html": "ch1", "ch1.html": "ch1"}
	for name, body := range files {
		path := filepath.Join(output, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	published := fileHashes(output)
	outputs := map[string]string{}
	for _, pair := range published {
		outputs[pair.Key()] = pair.Value().(string)
	}
	if err := ojson.WriteFile(filepath.Join(output, "manifest.json"), published); err != nil {
		t.Fatal(err)
	}
	v := products(output)
	v.output = output
	v.stages["export"] = stageReceipt{outputs: outputs}
	v.bindPublication()
	v.verify()
	if len(v.bindings) == 0 {
		t.Error("bindPublication bound nothing")
	}
	if err := os.WriteFile(filepath.Join(output, "ch1.html"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !panics(v.verify) {
		t.Error("verify accepted a changed artifact")
	}
	split := filepath.Join(output, "split", "ch1.html")
	if err := os.WriteFile(split, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !panics(func() { products(output).bindPublication() }) {
		t.Error("bindPublication accepted a differing chapter")
	}
}

func TestSynctexConfigureAndKeep(t *testing.T) {
	if !panics(func() { (&synctexRun{}).configure(nil, synctexRequest{wait: -1}) }) {
		t.Error("configure accepted a negative wait")
	}
	r := &synctexRun{}
	r.configure([]string{t.TempDir()}, synctexRequest{target: filepath.Join(t.TempDir(), "x.pdf")})
	if r.input == "" || r.pdf == "" {
		t.Errorf("configure = %#v", r)
	}
	r.keep(pipeline.Built{})
	built := pipeline.Built{PDF: filepath.Join(t.TempDir(), "a.pdf"), Synctex: filepath.Join(t.TempDir(), "a.synctex")}
	_ = os.WriteFile(built.PDF, []byte("pdf"), 0o644)
	_ = os.WriteFile(built.Synctex, []byte("synctex"), 0o644)
	r.keep(built)
	if string(r.ours) != "pdf" || string(r.synctex) != "synctex" {
		t.Error("keep")
	}
	r.options = &convertOptions{main: new("main.tex")}
	o := &pipeline.Options{}
	r.adjust(o)
	if o.Products == nil || len(o.SnapshotExclusions) == 0 {
		t.Error("adjust")
	}
	r.pdf = filepath.Join(t.TempDir(), "absent.pdf")
	r.started, r.wait = time.Now(), 0
	if !panics(r.awaitPDF) {
		t.Error("awaitPDF accepted a missing PDF")
	}
}

func TestHelperPathAndReviewPaper(t *testing.T) {
	if helperPath("definitely-not-a-program") != "" {
		t.Error("helperPath found a missing program")
	}
	directory := t.TempDir()
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if paper := reviewPaper(repositoryRoot(t), directory, ""); paper.Name != filepath.Base(directory) || paper.Output == "" {
		t.Errorf("reviewPaper = %#v", paper)
	}
}

func TestMathematicsAndInspectMathML(t *testing.T) {
	result := mathematics(simpleMathML, "all")
	projections := result.Get("projections").(ojson.Object)
	if result.Get("mathml") != simpleMathML || projections.Get("html") == nil || projections.Get("markdown") == nil || projections.Get("typst") == nil {
		t.Errorf("mathematics = %#v", result)
	}
	if one := mathematics(simpleMathML, "html").Get("projections").(ojson.Object); len(one) != 1 {
		t.Errorf("single projection = %#v", one)
	}
	for _, target := range []string{"html", "markdown", "typst"} {
		if projectMath("not mathml", target).Get("kind") == nil {
			t.Errorf("projectMath(%s) = %#v", target, projectMath("not mathml", target))
		}
	}
	var untouched ojson.Object
	unprojected(simpleMathML, "typst", &untouched)
	if untouched != nil || nativeMathML(simpleMathML, "reason").Get("reason") != "reason" {
		t.Error("unprojected or nativeMathML")
	}
	path := filepath.Join(t.TempDir(), "formula.xml")
	_ = os.WriteFile(path, []byte(simpleMathML), 0o644)
	if got := inspectMathML(path, selection{projection: "all"}, map[string]bool{"projection": true}, nil); got.Get("status") != "inspected" {
		t.Errorf("inspectMathML = %#v", got)
	}
	for _, f := range []func(){
		func() { inspectMathML(path, selection{projection: "all"}, map[string]bool{"node": true}, nil) },
		func() { inspectMathML(path, selection{projection: "all"}, nil, map[string]bool{"raw": true}) },
		func() {
			inspectMathML(filepath.Join(filepath.Dir(path), "absent"), selection{projection: "all"}, nil, nil)
		},
	} {
		if !panics(f) {
			t.Error("inspectMathML accepted an invalid request")
		}
	}
}

func TestInspectInlineHelpers(t *testing.T) {
	data := map[string]any{"name": "img", "representations": map[string]any{"png": map[string]any{"data_uri": "data:x", "mime_type": "image/png"}}}
	stripped := withoutDataURIs(data)
	if stripped["representations"].(map[string]any)["png"].(map[string]any)["data_uri"] != nil || without(map[string]any{"a": 1, "b": 2}, "a")["b"] != 2 {
		t.Error("withoutDataURIs or without")
	}
	use := inlineUse{owner: "n1", rawSpan: "raw"}
	inCell := inlineUse{owner: "n1", table: "t1", cell: "c1", inCell: true, rawSpan: "raw"}
	if use.object().Get("span") != "raw" || inCell.object().Get("cell") != "c1" || use.ownerObject("inline_math").Get("via") != "inline_math" || inCell.ownerObject("inline_math").Get("cell") != "c1" {
		t.Error("inlineUse")
	}
}

func TestInspectAsset(t *testing.T) {
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	original := mediamodel.Encoded(png, "image/png")
	asset := map[string]any{"schema_version": "media-1", "sha256": original["sha256"], "metadata": map[string]any{},
		"representations": map[string]any{"original": original}}
	i := testInspection()
	i.doc.Assets = &mediamodel.Inventory{Status: "source_verified", Items: map[string]map[string]any{"sha": asset}}
	result := i.inspectAsset("sha")
	if result.Get("asset") == nil || len(result.Get("uses").([]any)) != 0 || !panics(func() { i.inspectAsset("absent") }) {
		t.Errorf("inspectAsset = %#v", result)
	}
	i.raw = true
	if i.inspectAsset("sha").Get("asset") == nil {
		t.Error("raw inspectAsset")
	}
}

func TestAltPlace(t *testing.T) {
	if !panics(func() { newAltPlace(repositoryRoot(t), []string{"a", "b"}, "") }) {
		t.Error("newAltPlace accepted two directories")
	}
	place := altPlace{directory: t.TempDir(), output: t.TempDir()}
	if !panics(func() { _ = place.document() }) {
		t.Error("altPlace read a missing product")
	}
	if sidecar := place.sidecar(); sidecar == nil || len(sidecar.Entries) != 0 {
		t.Error("altPlace sidecar of a missing file is not empty")
	}
}

func TestSymlinkWorkingDirectoryDoesNotExcludeInput(t *testing.T) {
	base := t.TempDir()
	realPaper := filepath.Join(base, "real", "notes", "03_expectation")
	if err := os.MkdirAll(realPaper, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realPaper, "expectations.tex"), []byte("\\documentclass{article}\\begin{document}hi\\end{document}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkRoot := filepath.Join(base, "rand_alg")
	if err := os.Symlink(filepath.Join(base, "real"), linkRoot); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	linkPaper := filepath.Join(linkRoot, "notes", "03_expectation")
	t.Chdir(linkPaper)
	t.Setenv("PWD", linkPaper)
	t.Setenv("RELATEX_PROJECTS_DIR", filepath.Join(base, "projects"))

	wantReal, err := filepath.EvalSymlinks(realPaper)
	if err != nil {
		t.Fatal(err)
	}
	if got := realpath("."); got != wantReal {
		t.Fatalf("realpath(\".\") = %q, want %q", got, wantReal)
	}
	output := expandPath(".")
	if !outputHoldsInput(output, ".") {
		t.Fatalf("outputHoldsInput(%q, \".\") = false, want true", output)
	}
	places := conversionPlaces(&convertOptions{output: new(output)}, ".", false)
	for _, root := range places.roots {
		if root == wantReal || root == linkPaper {
			t.Fatalf("conversionPlaces put paper directory %q in snapshot exclusions roots %v", root, places.roots)
		}
	}
}
