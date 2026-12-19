package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSource(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func fixtureSource(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("testdata/fixture/fixture.go")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(content)
}

func analyzeFixture(t *testing.T) *analysisResult {
	t.Helper()
	result, err := analyze("testdata/fixture", "testdata/fixture/units.json")
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	return result
}

func findFunction(t *testing.T, result *analysisResult, name string) *functionInfo {
	t.Helper()
	for _, info := range result.Functions {
		if info.Name == name {
			return info
		}
	}
	t.Fatalf("function %q not found", name)
	return nil
}

func writeUnits(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "units.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write units config: %v", err)
	}
	return path
}

func analyzeSingleFile(t *testing.T, name, source string, units string) *analysisResult {
	t.Helper()
	dir := t.TempDir()
	writeSource(t, dir, name, source)
	result, err := analyze(dir, writeUnits(t, dir, units))
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	return result
}

func TestAnalyzeFieldsAndCalls(t *testing.T) {
	result := analyzeFixture(t)
	if result.Exporter != "exporter" {
		t.Fatalf("exporter = %q, want exporter", result.Exporter)
	}
	wantFields := "count,list,other,shared,tags"
	if got := strings.Join(result.Fields, ","); got != wantFields {
		t.Fatalf("fields = %q, want %q", got, wantFields)
	}
	run := findFunction(t, result, "exporter.run")
	if got := strings.Join(sortedStrings(run.Reads), ","); got != wantFields {
		t.Fatalf("run reads = %q, want %q", got, wantFields)
	}
	if got := strings.Join(sortedStrings(run.Writes), ","); got != wantFields {
		t.Fatalf("run writes = %q, want %q", got, wantFields)
	}
	helper := findFunction(t, result, "exporter.helper")
	if got := strings.Join(sortedStrings(helper.CalledBy), ","); got != "exporter.run,top" {
		t.Fatalf("helper called_by = %q, want exporter.run,top", got)
	}
	top := findFunction(t, result, "top")
	if got := strings.Join(sortedStrings(top.Calls), ","); got != "exporter.consume,exporter.helper" {
		t.Fatalf("top calls = %q, want exporter.consume,exporter.helper", got)
	}
	if got := strings.Join(sortedStrings(top.Writes), ","); got != "list" {
		t.Fatalf("top writes = %q, want list", got)
	}
}

func TestUnitsOwnedSharedCalls(t *testing.T) {
	result := analyzeFixture(t)
	if len(result.Units) != 3 {
		t.Fatalf("units = %d, want 3", len(result.Units))
	}
	units := map[string]unitSummary{}
	for _, unit := range result.Units {
		units[unit.Name] = unit
	}
	if result.Units[0].Name != "link" {
		t.Fatalf("first unit = %s, want link (no shared fields)", result.Units[0].Name)
	}
	other, core := units["other"], units["core"]
	if got := strings.Join(other.Files, ","); got != "other.go" || other.Functions != 1 || other.Lines != 10 {
		t.Fatalf("other unit = %+v", other)
	}
	if other.FieldsRead != 2 || other.FieldsWritten != 0 || len(other.Owned) != 0 {
		t.Fatalf("other counts = %+v", other)
	}
	if got := strings.Join(other.SharedRead, ","); got != "shared,tags" {
		t.Fatalf("other shared_read = %q, want shared,tags", got)
	}
	if len(other.SharedWritten) != 0 || len(other.CallsOut) != 0 || other.CalledFrom["core"] != 1 {
		t.Fatalf("other calls = %+v", other)
	}
	if other.PortClass != "ember" {
		t.Fatalf("other port_class = %q, want ember", other.PortClass)
	}
	if got := strings.Join(core.Owned, ","); got != "count,list,other" {
		t.Fatalf("core owned = %q, want count,list,other", got)
	}
	if len(core.SharedRead) != 0 {
		t.Fatalf("core shared_read = %v, want empty", core.SharedRead)
	}
	if got := strings.Join(core.SharedWritten, ","); got != "shared,tags" {
		t.Fatalf("core shared_written = %q, want shared,tags", got)
	}
	if got := strings.Join(core.CallsOut, ","); got != "exporter.consume" || len(core.CalledFrom) != 0 {
		t.Fatalf("core calls_out = %q called_from = %v", core.CallsOut, core.CalledFrom)
	}
	if core.PortClass != "split-or-claude" {
		t.Fatalf("core port_class = %q, want split-or-claude", core.PortClass)
	}
}

func TestUnitConfigErrors(t *testing.T) {
	cases := []struct {
		name, config, want string
	}{
		{"missing", `{"units":{"core":["fixture.go"],"other":["other.go","missing.go"]}}`, "missing.go"},
		{"two-units", `{"units":{"core":["fixture.go","other.go"],"other":["fixture.go"]}}`, "fixture.go"},
		{"no-unit", `{"units":{"core":["fixture.go"]}}`, "link.go"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			path := writeUnits(t, t.TempDir(), testCase.config)
			_, err := analyze("testdata/fixture", path)
			if err == nil {
				t.Fatal("analyze accepted an invalid units config")
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error = %v, want it to name %s", err, testCase.want)
			}
		})
	}
}

func TestMethodCallWrites(t *testing.T) {
	source := `package sample

type item struct{}

func (i *item) ptr() {}
func (i item) val() {}

type unknown struct{}
type external int

type exporter struct {
	ptrs    *item
	addr    item
	val     item
	unknown unknown
	ext     external
	items   map[string]*item
	slice   []item
}

func (e *exporter) run() {
	e.ptrs.val()
	e.addr.ptr()
	e.val.val()
	e.unknown.ptr()
	e.ext.Missing()
	e.items["a"].val()
	e.slice[0].val()
}

func (e *exporter) helper() {}
`
	result := analyzeSingleFile(t, "sample.go", source, `{"units":{"sample":["sample.go"]}}`)
	run := findFunction(t, result, "exporter.run")
	for _, field := range []string{"ptrs", "addr", "unknown", "ext", "items", "slice"} {
		if !run.Writes[field] {
			t.Errorf("run writes misses %s: %v", field, sortedStrings(run.Writes))
		}
	}
	for _, field := range []string{"val"} {
		if run.Writes[field] {
			t.Errorf("run writes has value-receiver read field %s", field)
		}
		if !run.Reads[field] {
			t.Errorf("run reads misses value-receiver read field %s", field)
		}
	}
}

func TestAliasWrites(t *testing.T) {
	source := `package sample

import (
	"maps"
	"slices"
	"sort"
	"strings"
)

type item struct{ level int }

func (i *item) ptr() {}
func (i item) val() {}

type holder struct{ items []string }

type exporter struct {
	mapField    map[string]int
	mapPtr      map[string]*item
	sliceField  []string
	ptrField    *item
	chanField   chan int
	structField holder
	valueField  int
}

func consumeMap(values map[string]int) {}
func unknown(values []string) {}

func (e *exporter) unknownCall() { consumeMap(e.mapField) }

func (e *exporter) boundOnly() {
	local := e.sliceField
	_ = local
	p := e.ptrField
	_ = p
	c := e.chanField
	_ = c
	v := e.valueField
	_ = v
	m := e.mapField
	_ = m
	h := e.structField
	_ = h
	value := e.mapField["x"]
	value = 2
	_ = value
}

func (e *exporter) readOnlyCalls() {
	_ = slices.Contains(e.sliceField, "x")
	_ = slices.Index(e.sliceField, "x")
	_ = slices.Equal(e.sliceField, e.sliceField)
	for key := range maps.Keys(e.mapField) {
		_ = key
	}
	_ = maps.Values(e.mapField)
	_ = strings.Join(e.sliceField, ",")
	_ = len(e.sliceField) + cap(e.sliceField)
	_ = sort.SearchStrings(e.sliceField, "x")
	_ = len(e.mapField)
}

func (e *exporter) boundReadOnly() {
	local := e.sliceField
	_ = slices.Contains(local, "x")
	p := e.ptrField
	p.val()
}

func (e *exporter) mapAliasWrite() {
	m := e.mapField
	m["k"] = 2
}

func (e *exporter) pointerAliasWrite() {
	heading := e.mapPtr["x"]
	heading.level = 2
}

func (e *exporter) pointerAliasRead() {
	heading := e.mapPtr["x"]
	_ = heading != nil && heading.level == 1
}

func (e *exporter) sliceAliasAppend() {
	s := e.sliceField
	s = append(s, "x")
}

func (e *exporter) sliceAppend() { _ = append(e.sliceField, "x") }

func (e *exporter) sliceAliasSort() {
	s := e.sliceField
	sort.Strings(s)
}

func (e *exporter) sliceSort() { sort.Strings(e.sliceField) }

func (e *exporter) sliceAliasUnknown() {
	s := e.sliceField
	unknown(s)
}

func (e *exporter) sliceUnknown() { unknown(e.sliceField) }

func (e *exporter) sliceAliasAddress() {
	s := e.sliceField
	_ = &s
}

func (e *exporter) sliceAliasCopyDst() {
	s := e.sliceField
	copy(s, nil)
}

func (e *exporter) sliceCopyDst() { copy(e.sliceField, nil) }

func (e *exporter) mapAliasDelete() {
	m := e.mapField
	delete(m, "k")
}

func (e *exporter) structAliasWrite() {
	h := e.structField
	h.items[0] = "x"
}

func (e *exporter) pointerMethodWrite() {
	p := e.ptrField
	p.ptr()
}

func (e *exporter) helper() { _ = e.valueField }
`
	result := analyzeSingleFile(t, "sample.go", source, `{"units":{"sample":["sample.go"]}}`)
	expectWrite := func(function string, want bool, fields ...string) {
		t.Helper()
		info := findFunction(t, result, function)
		for _, field := range fields {
			if info.Writes[field] != want {
				t.Errorf("%s writes[%s] = %v, want %v (writes %v)", function, field, info.Writes[field], want, sortedStrings(info.Writes))
			}
		}
	}
	expectWrite("exporter.unknownCall", true, "mapField")
	expectWrite("exporter.boundOnly", false, "mapField", "mapPtr", "sliceField", "ptrField", "chanField", "structField", "valueField")
	expectWrite("exporter.readOnlyCalls", false, "mapField", "mapPtr", "sliceField", "ptrField", "chanField", "structField", "valueField")
	expectWrite("exporter.boundReadOnly", false, "sliceField", "ptrField")
	expectWrite("exporter.mapAliasWrite", true, "mapField")
	expectWrite("exporter.pointerAliasWrite", true, "mapPtr")
	expectWrite("exporter.pointerAliasRead", false, "mapPtr")
	expectWrite("exporter.sliceAliasAppend", true, "sliceField")
	expectWrite("exporter.sliceAppend", true, "sliceField")
	expectWrite("exporter.sliceAliasSort", true, "sliceField")
	expectWrite("exporter.sliceSort", true, "sliceField")
	expectWrite("exporter.sliceAliasUnknown", true, "sliceField")
	expectWrite("exporter.sliceUnknown", true, "sliceField")
	expectWrite("exporter.sliceAliasAddress", true, "sliceField")
	expectWrite("exporter.sliceAliasCopyDst", true, "sliceField")
	expectWrite("exporter.sliceCopyDst", true, "sliceField")
	expectWrite("exporter.mapAliasDelete", true, "mapField")
	expectWrite("exporter.structAliasWrite", true, "structField")
	expectWrite("exporter.pointerMethodWrite", true, "ptrField")
	expectWrite("exporter.helper", false, "valueField")
}

func TestUnresolvedReceivers(t *testing.T) {
	source := `package sample

type other struct {
	shared int
}

type exporter struct {
	shared int
}

func (e *exporter) run() {
	o := &other{}
	o.shared = 2
	_ = e.shared
	_ = missing.shared
}

func (e *exporter) helper() {}
`
	result := analyzeSingleFile(t, "sample.go", source, `{"units":{"sample":["sample.go"]}}`)
	if len(result.Unresolved) != 2 {
		t.Fatalf("unresolved = %v, want 2 entries", result.Unresolved)
	}
	for _, want := range []string{"sample.go:13", "sample.go:15"} {
		found := false
		for _, got := range result.Unresolved {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("unresolved = %v, want %s", result.Unresolved, want)
		}
	}
}

func TestReportsDeterministicAndComplete(t *testing.T) {
	result := analyzeFixture(t)
	dir := t.TempDir()
	jsonOne := filepath.Join(dir, "one.json")
	mdOne := filepath.Join(dir, "one.md")
	if writeErr := writeReports(result, jsonOne, mdOne); writeErr != nil {
		t.Fatalf("writeReports: %v", writeErr)
	}
	first, readErr := os.ReadFile(jsonOne)
	if readErr != nil {
		t.Fatalf("read JSON: %v", readErr)
	}
	if writeErr := writeReports(result, jsonOne, mdOne); writeErr != nil {
		t.Fatalf("writeReports again: %v", writeErr)
	}
	second, readErr := os.ReadFile(jsonOne)
	if readErr != nil {
		t.Fatalf("read JSON again: %v", readErr)
	}
	if string(first) != string(second) {
		t.Fatal("JSON report is not deterministic")
	}
	for _, needle := range []string{
		`"exporter": "exporter"`,
		`"name": "exporter.run"`,
		`"fields_read": 5`,
		`"unresolved": []`,
		`"shared_written": [`,
		`"uses_out": [`,
		`"used_by": [`,
		`"port_class": "ember"`,
	} {
		if !strings.Contains(string(first), needle) {
			t.Fatalf("JSON report misses %q", needle)
		}
	}
	markdown, err := os.ReadFile(mdOne)
	if err != nil {
		t.Fatalf("read Markdown: %v", err)
	}
	for _, needle := range []string{
		"| File | Functions | Fields read | Fields written |",
		"| `fixture.go` | 7 | 5 | 5 |",
		"## Units",
		"| Unit | Files | Lines | Read | Written | Owned | Shared read | Shared written | Calls out | Uses out | Used by | Port class |",
		"### `other` (ember)",
		"### `link` (split-or-claude)",
		"- Uses out: sharedLimit (core), sharedTag (core), solo (core), writer (core), writer.write (core)",
	} {
		if !strings.Contains(string(markdown), needle) {
			t.Fatalf("Markdown report misses %q", needle)
		}
	}
}

func TestUnitUsesOutAndUsedBy(t *testing.T) {
	result := analyzeFixture(t)
	units := map[string]unitSummary{}
	for _, unit := range result.Units {
		units[unit.Name] = unit
	}
	link := units["link"]
	if got := usesOutCell(link.UsesOut); got != "sharedLimit (core), sharedTag (core), solo (core), writer (core), writer.write (core)" {
		t.Fatalf("link uses out = %q", got)
	}
	if link.PortClass != "split-or-claude" {
		t.Fatalf("link port class = %q, want split-or-claude", link.PortClass)
	}
	if len(link.SharedWritten) != 0 || len(link.SharedRead) != 0 || len(link.CallsOut) != 0 {
		t.Fatalf("link should fail only on uses out: %+v", link)
	}
	core := units["core"]
	if got := usesOutCell(core.UsesOut); got != "linkHelper (link)" {
		t.Fatalf("core uses out = %q", got)
	}
	if len(core.UsedBy) != 5 {
		t.Fatalf("core used by = %+v, want the five names link uses", core.UsedBy)
	}
	if entry := usedByNamed(t, core.UsedBy, "solo"); entry.Unit != "link" || strings.Join(entry.Callers, ",") != "link.go:exporter.link" {
		t.Fatalf("core used by solo = %+v", entry)
	}
	if entry := usedByNamed(t, core.UsedBy, "writer"); strings.Join(entry.Callers, ",") != "link.go:exporter.link,link.go:linkAlias" {
		t.Fatalf("core used by writer = %+v, want the body and the type alias", entry)
	}
	if entry := usedByNamed(t, core.UsedBy, "sharedTag"); strings.Join(entry.Callers, ",") != "link.go:exporter.link,link.go:linkTag" {
		t.Fatalf("core used by sharedTag = %+v, want the body and the var initializer", entry)
	}
	if entry := usedByNamed(t, link.UsedBy, "linkHelper"); entry.Unit != "core" || strings.Join(entry.Callers, ",") != "fixture.go:uncalled" {
		t.Fatalf("link used by linkHelper = %+v", entry)
	}
	other := units["other"]
	if other.PortClass != "ember" || len(other.UsesOut) != 0 || len(other.UsedBy) != 0 {
		t.Fatalf("other = %+v, want ember with no cross-unit names", other)
	}
}

func usedByNamed(t *testing.T, entries []usedByEntry, name string) usedByEntry {
	t.Helper()
	for _, entry := range entries {
		if entry.Name == name {
			return entry
		}
	}
	t.Fatalf("no used_by entry %q in %+v", name, entries)
	return usedByEntry{}
}

// A unit that reads and writes only the core service fields (ctx, env) shares no exporter state: ctx is the Ctx a construct
// is given (decision 204), so it is neither shared nor owned, while an ordinary field touched by two units stays shared.
func TestServiceFieldIsNeverShared(t *testing.T) {
	var summary unitSummary
	reads := map[string]bool{"ctx": true, "env": true, "page": true}
	writes := map[string]bool{"ctx": true, "env": true, "labels": true}
	fillUnitFields(&summary, reads, writes, map[string]int{"ctx": 5, "env": 4, "page": 3, "labels": 2})
	if got := strings.Join(summary.SharedWritten, ","); got != "labels" {
		t.Fatalf("shared_written = %q, want labels", got)
	}
	if got := strings.Join(summary.SharedRead, ","); got != "page" {
		t.Fatalf("shared_read = %q, want page", got)
	}
	if len(summary.Owned) != 0 {
		t.Fatalf("owned = %v, want none", summary.Owned)
	}
}

// A file's counts leave out the service fields: reading ctx and env adds nothing, an exporter field still counts.
func TestFileCountsLeaveOutTheServiceFields(t *testing.T) {
	pkg := &packageData{fileNames: []string{"a.go"}, all: map[string]*functionInfo{
		"exporter.f": {File: "a.go", Reads: map[string]bool{"ctx": true, "env": true, "page": true},
			Writes: map[string]bool{"env": true}},
	}}
	files := summarizeFiles(pkg)
	if len(files) != 1 || files[0].FieldsRead != 1 || files[0].FieldsWritten != 0 {
		t.Fatalf("files = %+v, want a.go with 1 read and 0 written", files)
	}
}

func copyDir(t *testing.T, source, target string) {
	t.Helper()
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatalf("read dir %s: %v", source, err)
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(source, entry.Name())
		targetPath := filepath.Join(target, entry.Name())
		if entry.IsDir() {
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				t.Fatalf("create %s: %v", targetPath, err)
			}
			copyDir(t, sourcePath, targetPath)
			continue
		}
		content, readErr := os.ReadFile(sourcePath)
		if readErr != nil {
			t.Fatalf("read %s: %v", sourcePath, readErr)
		}
		if writeErr := os.WriteFile(targetPath, content, 0o644); writeErr != nil {
			t.Fatalf("write %s: %v", targetPath, writeErr)
		}
	}
}

func copyHostFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyDir(t, "testdata/host", dir)
	return dir
}

func replaceFixtureFile(t *testing.T, pathName, old, replacement string) {
	t.Helper()
	content, err := os.ReadFile(pathName)
	if err != nil {
		t.Fatalf("read %s: %v", pathName, err)
	}
	updated := strings.Replace(string(content), old, replacement, 1)
	if updated == string(content) {
		t.Fatalf("replacement %q not found in %s", old, pathName)
	}
	if writeErr := os.WriteFile(pathName, []byte(updated), 0o644); writeErr != nil {
		t.Fatalf("write %s: %v", pathName, writeErr)
	}
}

func analyzeHostFixture(t *testing.T) *analysisResult {
	t.Helper()
	result, err := analyze("testdata/host", "testdata/host/units.json")
	if err != nil {
		t.Fatalf("analyze host fixture: %v", err)
	}
	return result
}

func TestHostReachClosure(t *testing.T) {
	result := analyzeHostFixture(t)
	methods := map[string]hostMethodSummary{}
	var names []string
	for _, method := range result.RendererMethods {
		methods[method.Name] = method
		names = append(names, method.Name)
	}
	if got := strings.Join(names, ","); got != "Inline,Nested,Own,Read,Render" {
		t.Fatalf("host methods = %q, want sorted Renderer interface methods", got)
	}
	render := methods["Render"]
	if got := strings.Join(render.FieldsReached, ","); got != "count,env" {
		t.Fatalf("Render fields_reached = %q, want count,env", got)
	}
	if got := strings.Join(render.WritesReached, ","); got != "env" {
		t.Fatalf("Render writes_reached = %q, want env", got)
	}
	if !render.HasEnvParam || !render.EnvReached || strings.Join(render.EnvPath, " -> ") != "driver.Render -> exporter.renderNode" {
		t.Fatalf("Render env reach = %+v, want env param path to renderNode", render)
	}
	read := methods["Read"]
	if got := strings.Join(read.FieldsReached, ","); got != "count,placed,scopeDepth" {
		t.Fatalf("Read fields_reached = %q, want transitive closure fields", got)
	}
	if got := strings.Join(read.WritesReached, ","); got != "scopeDepth" {
		t.Fatalf("Read writes_reached = %q, want scopeDepth only", got)
	}
	inline := methods["Inline"]
	if got := strings.Join(inline.FieldsReached, ","); got != "placed" || strings.Join(inline.WritesReached, ",") != "placed" {
		t.Fatalf("Inline reach = %s / %s, want placed", strings.Join(inline.FieldsReached, ","), strings.Join(inline.WritesReached, ","))
	}
	if inline.EnvReached {
		t.Fatal("Inline should not reach env")
	}
	own := methods["Own"]
	if got := strings.Join(own.FieldsReached, ","); got != "owned" || len(own.WritesReached) != 0 {
		t.Fatalf("Own reach = %+v, want owned read only", own)
	}
}

func TestSubpackageHostCallsAndFacts(t *testing.T) {
	result := analyzeHostFixture(t)
	subpackages := map[string]subpackageSummary{}
	var names []string
	for _, subpackageItem := range result.Subpackages {
		subpackages[subpackageItem.Name] = subpackageItem
		names = append(names, subpackageItem.Name)
	}
	if got := strings.Join(names, ","); got != "core,panels,text" {
		t.Fatalf("sub-packages = %q, want core,panels,text (testdata skipped)", got)
	}
	core := subpackages["core"]
	if got := strings.Join(core.RendererMethodsUsed, ","); got != "Inline,Read,Render" {
		t.Fatalf("core host methods = %q, want c.host forwarding methods", got)
	}
	if len(core.FieldsReached) != 0 {
		t.Fatalf("core fields_reached = %v, want empty", core.FieldsReached)
	}
	panels := subpackages["panels"]
	if got := strings.Join(panels.RendererMethodsUsed, ","); got != "Inline,Nested,Read,Render" {
		t.Fatalf("panels host methods = %q, want direct, Ctx forwarding, typed Renderer and local Renderer calls", got)
	}
	if got := strings.Join(panels.FieldsReached, ","); got != "alpha,beta,count,env,miniRef,placed,scopeDepth,widestImg" {
		t.Fatalf("panels fields_reached = %q", got)
	}
	text := subpackages["text"]
	if len(text.RendererMethodsUsed) != 0 || strings.Join(text.FieldsReached, ",") != "gamma" {
		t.Fatalf("text = %+v, want only the textFacts field", text)
	}
	var fixtureFile fileSummary
	for _, file := range result.Files {
		if file.File == "fixture.go" {
			fixtureFile = file
		}
	}
	if fixtureFile.FieldsRead != 9 || fixtureFile.FieldsWritten != 4 {
		t.Fatalf("fixture.go = %+v, want 9 reads and 4 writes with facts builder reads still counted", fixtureFile)
	}
}

func TestHostReportsIncludeReachAndSubpackages(t *testing.T) {
	result := analyzeHostFixture(t)
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "report.json")
	mdPath := filepath.Join(dir, "report.md")
	if err := writeReports(result, jsonPath, mdPath); err != nil {
		t.Fatalf("writeReports: %v", err)
	}
	jsonBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read JSON: %v", err)
	}
	for _, needle := range []string{`"renderer_methods": [`, `"writes_reached": [`, `"subpackages": [`, `"renderer_methods_used": [`} {
		if !strings.Contains(string(jsonBytes), needle) {
			t.Fatalf("JSON report misses %q", needle)
		}
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("read Markdown: %v", err)
	}
	for _, needle := range []string{
		"## Renderer methods", "| Renderer method | Fields reached | Writes reached |", "| `Render` | 2 | 1 |",
		"## Sub-packages", "| Sub-package | Renderer methods used | Fields reached |",
		"| `panels` | Inline, Nested, Read, Render | 8 |",
	} {
		if !strings.Contains(string(mdBytes), needle) {
			t.Fatalf("Markdown report misses %q", needle)
		}
	}
}

func writeHostCore(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core", "core.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A Renderer split into smaller interfaces keeps every method in the set, the embedded ones' included.
func TestRendererEmbeddedInterfacesExpand(t *testing.T) {
	dir := writeHostCore(t, "package core\n\ntype Env struct{}\n\ntype Scope interface {\n\tNested(render func() string) string\n}\n\ntype Renderer interface {\n\tRender(env Env) string\n\tScope\n\tPage() int\n}\n")
	core, err := parseHostCore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(core.methods) != 3 || !core.methods["Render"].HasEnvParam || core.methods["Nested"].Name != "Nested" ||
		core.methods["Page"].Name != "Page" {
		t.Fatalf("methods = %+v, want Render (env), Nested and Page", core.methods)
	}
}

// An embedded interface core.go does not declare fails: its methods would leave the ratchet unseen.
func TestRendererUnknownEmbedFails(t *testing.T) {
	dir := writeHostCore(t, "package core\n\ntype Renderer interface {\n\tElsewhere\n\tPage() int\n}\n")
	if _, err := parseHostCore(dir); err == nil {
		t.Fatal("an unknown embedded interface parsed without error")
	}
}
