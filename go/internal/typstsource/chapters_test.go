package typstsource

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

func setTestRoots(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestPaperWithoutChaptersIsUnchangedByteForByte(t *testing.T) {
	root := setTestRoots(t)
	doc := decodeFile(t, filepath.Join(root, "test", "fixtures", "typst", "sections.json")).(map[string]any)
	outDir := t.TempDir()
	Write(doc, outDir, root)

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"main.typ", "prefix.typ"}) {
		t.Fatalf("unexpected files for non-chapter paper: %v", names)
	}

	typedDoc := paperdoc.FromMap(doc)
	e := &testWriter{}
	hosted(core.DocFacts{Document: typedDoc, Nodes: typedDoc.Nodes, Directory: t.TempDir(), Root: root}, e)
	indexDocument(e.ctx)
	single := render(e.ctx)
	got, gotErr := os.ReadFile(filepath.Join(outDir, "main.typ"))
	if gotErr != nil {
		t.Fatal(gotErr)
	}
	if string(got) != single {
		t.Errorf("paper main.typ changed when no chapters present")
	}
}

func sampleBookDocument(t *testing.T, root string) map[string]any {
	t.Helper()
	doc := decodeFile(t, filepath.Join(root, "test", "fixtures", "typst", "sections.json")).(map[string]any)
	nid := func(n int) string { return fmt.Sprintf("n-%064x", n) }
	thmSem := func(entity int64) map[string]any {
		return map[string]any{"kind": "theorem", "entity": entity, "environment": "theorem", "title": "Theorem",
			"counter": "theorem", "numbered": true, "counter_register": 333745}
	}
	headingSem := func(counter string, level int64) map[string]any {
		return map[string]any{"kind": "heading", "counter": counter, "level": level, "runin": false}
	}
	chapterHead := func(id, title string) map[string]any {
		return map[string]any{"id": id, "type": "heading", "content": []any{text(title)}, "semantics": headingSem("chapter", 1)}
	}
	paragraph := func(id string, spans ...any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": spans}
	}
	ref := func(targetLabel, targetID, printed string) map[string]any {
		return map[string]any{"type": "reference", "label": targetLabel, "target": targetID, "text": printed}
	}
	mathN := map[string]any{"id": nid(13), "type": "math", "mathml": blockX, "tex": map[string]any{"status": "unavailable"}}
	nodes := map[string]any{
		nid(1):  map[string]any{"id": nid(1), "type": "document", "children": []any{nid(2), nid(3), nid(24), nid(29)}},
		nid(2):  paragraph(nid(2), text("Front note before "), ref("sec:two", nid(19), "2"), text(".")),
		nid(3):  map[string]any{"id": nid(3), "type": "section", "semantics": headingSem("part", 1), "children": []any{nid(4), nid(5), nid(18)}},
		nid(4):  map[string]any{"id": nid(4), "type": "heading", "content": []any{text("Part One")}, "semantics": headingSem("part", 1)},
		nid(5):  map[string]any{"id": nid(5), "type": "section", "semantics": headingSem("chapter", 1), "children": []any{nid(6), nid(7), nid(9), nid(10), nid(14), nid(17)}},
		nid(6):  chapterHead(nid(6), "First"),
		nid(7):  map[string]any{"id": nid(7), "type": "theorem", "semantics": thmSem(1), "children": []any{nid(8)}},
		nid(8):  paragraph(nid(8), text("Theorem 1.1."), text(" Theorem statement.")),
		nid(9):  map[string]any{"id": nid(9), "type": "display_math", "children": []any{nid(13)}, "semantics": map[string]any{"kind": "equation", "entity": int64(3), "environment": "equation"}, "content": []any{map[string]any{"type": "math", "node": nid(13)}, text("(1)")}},
		nid(13): mathN,
		nid(10): map[string]any{"id": nid(10), "type": "figure_float", "children": []any{nid(11), nid(12)}},
		nid(11): paragraph(nid(11), text("Fig one")),
		nid(12): map[string]any{"id": nid(12), "type": "float_caption", "children": []any{nid(15)}},
		nid(15): paragraph(nid(15), text("Figure 1: Captioned.")),
		nid(14): map[string]any{"id": nid(14), "type": "figure_float", "children": []any{nid(16)}},
		nid(16): paragraph(nid(16), text("Uncaptioned")),
		nid(17): paragraph(nid(17), text("End of ch 1.")),
		nid(18): map[string]any{"id": nid(18), "type": "section", "semantics": headingSem("chapter", 1), "children": []any{nid(19), nid(20), nid(22), nid(23)}},
		nid(19): chapterHead(nid(19), "Second"),
		nid(20): map[string]any{"id": nid(20), "type": "theorem", "semantics": thmSem(2), "children": []any{nid(21)}},
		nid(21): paragraph(nid(21), text("Theorem 2.1."), text(" Another theorem.")),
		nid(22): paragraph(nid(22), text("See "), ref("thm:1", nid(8), "1.1"), text(", "), ref("eq:1", nid(9), "(1)"), text(", "), ref("fig:1", nid(15), "1"), text(".")),
		nid(23): map[string]any{"id": nid(23), "type": "figure_float", "children": []any{nid(30), nid(31)}},
		nid(30): paragraph(nid(30), text("Fig two")),
		nid(31): map[string]any{"id": nid(31), "type": "float_caption", "children": []any{nid(32)}},
		nid(32): paragraph(nid(32), text("Figure 2: Second.")),
		nid(24): map[string]any{"id": nid(24), "type": "section", "semantics": headingSem("chapter", 1), "children": []any{nid(25), nid(26)}},
		nid(25): chapterHead(nid(25), "Appendix"),
		nid(26): map[string]any{"id": nid(26), "type": "section", "semantics": headingSem("section", 2), "children": []any{nid(27), nid(28)}},
		nid(27): map[string]any{"id": nid(27), "type": "heading", "content": []any{text("Details")}, "semantics": headingSem("section", 2)},
		nid(28): paragraph(nid(28), text("Appendix body.")),
		nid(29): paragraph(nid(29), text("Afterword referencing "), ref("sec:one", nid(6), "1"), text(".")),
	}
	prov := map[string]any{"inspection_key": "main", "source_hint": "unavailable"}
	for _, entry := range nodes {
		nodeMap := entry.(map[string]any)
		if _, ok := nodeMap["children"]; !ok {
			nodeMap["children"] = []any{}
		}
		if _, ok := nodeMap["provenance"]; !ok {
			nodeMap["provenance"] = prov
		}
	}
	labels := map[string]any{
		"sec:one": map[string]any{"target": nid(6), "number": "1", "status": "verified"},
		"sec:two": map[string]any{"target": nid(19), "number": "2", "status": "verified"},
		"sec:app": map[string]any{"target": nid(25), "number": "A", "status": "verified"},
		"sec:sub": map[string]any{"target": nid(27), "number": "A.1", "status": "verified"},
		"thm:1":   map[string]any{"target": nid(8), "number": "1.1", "status": "verified"},
		"eq:1":    map[string]any{"target": nid(9), "number": "1", "status": "verified"},
		"fig:1":   map[string]any{"target": nid(15), "number": "1", "status": "verified"},
	}
	blockOrder := []any{}
	var collectBlocks func(id string)
	collectBlocks = func(id string) {
		nodeMap := nodes[id].(map[string]any)
		kind := markup.JSONToS(nodeMap["type"])
		if kind == "heading" || kind == "paragraph" || kind == "display_math" {
			blockOrder = append(blockOrder, id)
		}
		for _, child := range nodeMap["children"].([]any) {
			collectBlocks(markup.JSONToS(child))
		}
	}
	collectBlocks(nid(1))
	doc["root"] = nid(1)
	doc["nodes"] = nodes
	doc["block_order"] = blockOrder
	doc["main_block_order"] = blockOrder
	doc["note_order"] = []any{}
	doc["labels"] = labels
	frontmatter := doc["frontmatter"].(map[string]any)
	frontmatter["title"] = "Sample Book"
	delete(frontmatter, "abstract_blocks")
	delete(frontmatter, "abstract")
	return doc
}

func TestBookSplitsIntoMainAndChapterFiles(t *testing.T) {
	root := setTestRoots(t)
	doc := sampleBookDocument(t, root)
	outDir := t.TempDir()
	Write(doc, outDir, root)

	chapterEntries, err := os.ReadDir(filepath.Join(outDir, "chapters"))
	if err != nil {
		t.Fatal(err)
	}
	gotChapters := make([]string, 0, len(chapterEntries))
	for _, entry := range chapterEntries {
		gotChapters = append(gotChapters, entry.Name())
	}
	slices.Sort(gotChapters)
	wantChapters := []string{"01.typ", "02.typ", "03.typ", "04.typ", "05.typ", "06.typ"}
	if !slices.Equal(gotChapters, wantChapters) {
		t.Fatalf("chapter files = %v, want %v", gotChapters, wantChapters)
	}

	typedDoc := paperdoc.FromMap(doc)
	e := &testWriter{}
	hosted(core.DocFacts{Document: typedDoc, Nodes: typedDoc.Nodes, Directory: t.TempDir(), Root: root}, e)
	indexDocument(e.ctx)
	single := render(e.ctx)
	mainBytes, mainErr := os.ReadFile(filepath.Join(outDir, "main.typ"))
	if mainErr != nil {
		t.Fatal(mainErr)
	}
	mainText := string(mainBytes)
	if !strings.HasPrefix(mainText, header) {
		t.Errorf("split main.typ missing the header")
	}
	lastPos := -1
	for _, name := range wantChapters {
		directive := `#include "chapters/` + name + `"`
		pos := strings.Index(mainText, directive)
		if pos <= lastPos {
			t.Fatalf("main.typ missing or out-of-order %s:\n%s", directive, mainText)
		}
		lastPos = pos
	}

	probeEnd := strings.Index(single, "#let ltd-probe(")
	closeLine := strings.Index(single[probeEnd:], "\n}\n\n")
	singleBody := single[probeEnd+closeLine+4:]

	bodies := make([]string, 0, len(wantChapters))
	seenLets := map[string]bool{}
	for _, name := range wantChapters {
		raw, readErr := os.ReadFile(filepath.Join(outDir, "chapters", name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		textBody := strings.TrimPrefix(string(raw), "#import \"../prefix.typ\": *\n\n")
		textBody = strings.TrimSuffix(textBody, "\n")
		filtered := []string{}
		for line := range strings.SplitSeq(textBody, "\n") {
			if strings.HasPrefix(line, "#let ") && seenLets[line] {
				continue
			}
			if strings.HasPrefix(line, "#let ") {
				seenLets[line] = true
			}
			filtered = append(filtered, line)
		}
		bodies = append(bodies, strings.Join(filtered, "\n"))
	}
	concatenated := strings.Join(bodies, "\n\n") + "\n"
	if concatenated != singleBody {
		t.Errorf("concatenated chapters differ from single-file body:\ngot:\n%s\nwant:\n%s", concatenated, singleBody)
	}

	typstBin, typstErr := exec.LookPath("typst")
	if typstErr != nil {
		t.Skip("typst not installed")
	}
	singleDir := t.TempDir()
	singleMain := filepath.Join(singleDir, "main.typ")
	if writeErr := os.WriteFile(singleMain, []byte(single), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	writeSupportTest(t, singleDir)
	expr := `query(selector(heading).or(math.equation).or(figure).or(ref)).map(el => (func: repr(el.func()), heading: counter(heading).at(el.location()), fig: counter(figure.where(kind: image)).at(el.location()), eq: counter(math.equation).at(el.location())))`
	singleOut, sErr := exec.Command(typstBin, "eval", "--ignore-system-fonts", "--format", "json", "--in", singleMain, expr).CombinedOutput()
	if sErr != nil {
		t.Fatalf("single typst eval failed: %v\n%s", sErr, singleOut)
	}
	splitOut, pErr := exec.Command(typstBin, "eval", "--ignore-system-fonts", "--format", "json", "--in", filepath.Join(outDir, "main.typ"), expr).CombinedOutput()
	if pErr != nil {
		t.Fatalf("split typst eval failed: %v\n%s", pErr, splitOut)
	}
	if string(splitOut) != string(singleOut) {
		t.Errorf("cross-file counters differ from single-file:\nsplit:  %s\nsingle: %s", splitOut, singleOut)
	}
}

// writeSupportTest writes relatex's Typst where an export's main.typ imports it from.
func TestChapterImportsDefinesResetState(t *testing.T) {
	head := "#import \"../prefix.typ\": *\n"
	if got := chapterImports(head, "text", ""); got != head {
		t.Errorf("chapter without reset update changed: %q", got)
	}
	got := chapterImports(head, "#ltd-reset.update(a => a)", "")
	if !strings.Contains(got, "#let ltd-reset = state(\"ltd-reset\", ())") {
		t.Errorf("chapter with reset update lacks the state: %q", got)
	}
	gotGet := chapterImports(head, "#context { for c in ltd-reset.get() { c.update(0) } }", "")
	if !strings.Contains(gotGet, "#let ltd-reset = state(\"ltd-reset\", ())") {
		t.Errorf("chapter with reset get lacks the state: %q", gotGet)
	}
}

// A chapter printing a merged display defines the aligned-tags helper and its state: chapters import only the
// preamble, not main.typ's settings (books/0003 did not compile: unknown variable ltd-aligned-tags).
func TestChapterImportsDefinesAlignedTags(t *testing.T) {
	head := "#import \"../prefix.typ\": *\n"
	if got := chapterImports(head, "text", ""); got != head {
		t.Errorf("chapter without merged displays changed: %q", got)
	}
	got := chapterImports(head, "#ltd-aligned-tags(([(1)],), [x], (lead, pad) => [x])", "")
	for _, want := range []string{"#let ltd-tag-below = state(", "#let ltd-aligned-tags(tags, plain, tagged, "} {
		if !strings.Contains(got, want) {
			t.Errorf("chapter with a merged display lacks %q: %q", want, got)
		}
	}
}

func writeSupportTest(t *testing.T, directory string) {
	t.Helper()
	preamble, err := os.ReadFile(filepath.Join(setTestRoots(t), "lib", "relatex", "typst_source_preamble.typ"))
	if err != nil {
		t.Fatal(err)
	}
	markup.WriteFile(filepath.Join(directory, preambleFile), string(preamble))
}

// So does the chapter with the contents list, for the function its entries are written with (every book with a list failed to compile).
func TestChapterImportsDefinesTheContentsEntries(t *testing.T) {
	const head, rule = "#import \"../prefix.typ\": *\n", "#let ltd-toc(target, depth, body) = body"
	if got := chapterImports(head, "text", rule); got != head {
		t.Errorf("chapter without a contents list changed: %q", got)
	}
	if got := chapterImports(head, "#ltd-toc(<a>, 0)[One]", rule); !strings.Contains(got, rule) {
		t.Errorf("chapter with a contents list lacks its function: %q", got)
	}
}
